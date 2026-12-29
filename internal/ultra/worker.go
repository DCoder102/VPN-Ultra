// Package ultra connects the v3 panel to its local Linux protocol worker.
package ultra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

const socket = "/run/vpn-ultra/worker.sock"

var client = &http.Client{
	Timeout:       90 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}},
}

var (
	reads  = regexp.MustCompile(`^/(overview|progress|inbounds|outbounds|(logs|defaults)/[a-z0-9]+|profile/[1-9][0-9]*/(ovpn/(tcp|udp)|wgc|awg|gre|ssh))$`)
	writes = regexp.MustCompile(`^/(core/[a-z0-9]+/(install|uninstall|enable|disable|restart)|inbounds(/[1-9][0-9]*)?|delete/[1-9][0-9]*|certificate/(openvpn|openconnect|sstp|ikev2)|outbound/(vpn|ssh)/(save|delete|status))$`)
)

// Register must be called on the authenticated, scope-checked and CSRF-protected
// panel API group. Never proxy arbitrary URLs, cookies, tokens or headers.
func Register(api *gin.RouterGroup) {
	api.GET("/ultra/*operation", forward)
	api.POST("/ultra/*operation", forward)
}

func forward(c *gin.Context) {
	op := c.Param("operation")
	if op == "/devices" {
		devices(c)
		return
	}
	if op == "/services" {
		serviceAction(c)
		return
	}
	if strings.HasPrefix(op, "/sing-box/") {
		coreAction(c, op)
		return
	}
	if op == "/sing-box" && c.Request.Method == http.MethodGet {
		c.JSON(200, gin.H{"success": true, "obj": boxReady()})
		return
	}
	if op == "/access" {
		access(c)
		return
	}
	method := c.Request.Method
	if (method != http.MethodGet || !reads.MatchString(op)) && (method != http.MethodPost || !writes.MatchString(op)) {
		c.AbortWithStatus(404)
		return
	}
	c.Header("Cache-Control", "no-store")
	var body io.Reader
	if method == http.MethodPost {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
		if err := c.Request.ParseForm(); err != nil {
			c.AbortWithStatus(400)
			return
		}
		form := c.Request.PostForm
		for _, vs := range form {
			if len(vs) != 1 {
				c.AbortWithStatus(400)
				return
			}
		}
		if strings.HasPrefix(op, "/inbounds") && form.Get("enable") != "false" && form.Get("protocol") != "gre" {
			port, _ := strconv.Atoi(form.Get("port"))
			id, _ := strconv.Atoi(strings.TrimPrefix(op, "/inbounds/"))
			if err := checkListener(c.Request.Context(), port, id, false); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "msg": err.Error()})
				return
			}
		}
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), method, "http://worker"+op, body)
	if err != nil {
		c.AbortWithStatus(400)
		return
	}
	req.Host = c.Request.Host
	req.Header.Set("X-Ultra-Managed", "1")
	if email := c.Query("email"); email != "" {
		req.URL.RawQuery = url.Values{"email": {email}}.Encode()
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		c.JSON(503, gin.H{"success": false, "msg": "VPN Ultra worker unavailable. Check vpn-ultra.service."})
		return
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Type") == "application/x-openvpn-profile" {
		c.Header("Content-Disposition", "attachment; filename=client.ovpn")
		c.DataFromReader(200, res.ContentLength, "application/x-openvpn-profile", res.Body, nil)
		return
	}
	c.DataFromReader(res.StatusCode, res.ContentLength, "application/json", res.Body, nil)
}

type bridges struct {
	Inbounds  []xray.InboundConfig `json:"inbounds"`
	Outbounds []json.RawMessage    `json:"outbounds"`
	Routing   struct {
		Rules []json.RawMessage `json:"rules"`
	} `json:"routing"`
}

var state struct {
	sync.RWMutex
	raw []byte
	cfg bridges
}

// Refresh retains the last complete snapshot during a transient worker restart.
func Refresh() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://worker/bridges", nil)
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return false
	}
	state.Lock()
	defer state.Unlock()
	if bytes.Equal(state.raw, data) {
		return false
	}
	var next bridges
	if json.Unmarshal(data, &next) != nil {
		return false
	}
	changed := len(next.Inbounds)+len(next.Outbounds)+len(state.cfg.Inbounds)+len(state.cfg.Outbounds) > 0
	state.raw, state.cfg = data, next
	return changed
}

func Inject(cfg *xray.Config) error {
	state.RLock()
	add := state.cfg
	state.RUnlock()
	return merge(cfg, add)
}

// Validate the entire addition before modifying any part of the panel config.
func merge(cfg *xray.Config, add bridges) error {
	if len(add.Inbounds)+len(add.Outbounds) == 0 {
		return nil
	}
	tags := map[string]bool{}
	ports := map[int]bool{}
	for _, in := range cfg.InboundConfigs {
		tags[in.Tag] = true
		ports[in.Port] = true
	}
	for _, in := range add.Inbounds {
		switch in.Protocol {
		case "tun":
			if !strings.HasPrefix(in.Tag, "carrier-ultra-") {
				return errors.New("invalid VPN carrier")
			}
		case "socks", "dokodemo-door":
			if !strings.HasPrefix(in.Tag, "ultra-") || ports[in.Port] || in.Port < 1 || in.Port > 65535 {
				return fmt.Errorf("invalid or conflicting VPN port %d", in.Port)
			}
			if in.Protocol == "socks" && string(in.Listen) != `"127.0.0.1"` {
				return errors.New("VPN SOCKS must use loopback")
			}
			ports[in.Port] = true
		default:
			return errors.New("unsupported VPN bridge")
		}
		if tags[in.Tag] {
			return fmt.Errorf("duplicate listener %q", in.Tag)
		}
		tags[in.Tag] = true
	}
	outs := cfg.OutboundConfigs
	if len(add.Outbounds) > 0 {
		var current []json.RawMessage
		if err := json.Unmarshal(outs, &current); err != nil {
			return err
		}
		for i, raw := range append(current, add.Outbounds...) {
			var ob struct{ Tag, Protocol string }
			if err := json.Unmarshal(raw, &ob); err != nil {
				return err
			}
			if i >= len(current) {
				if tags[ob.Tag] || !strings.HasPrefix(ob.Tag, "ultra-") {
					return fmt.Errorf("invalid or duplicate outbound %q", ob.Tag)
				}
				switch ob.Protocol {
				case "socks", "freedom", "blackhole":
				default:
					return errors.New("unsupported VPN egress")
				}
			}
			tags[ob.Tag] = true
		}
		merged, err := json.Marshal(append(current, add.Outbounds...))
		if err != nil {
			return err
		}
		outs = merged
	}
	routing := cfg.RouterConfig
	if len(add.Routing.Rules) > 0 {
		var router map[string]json.RawMessage
		if err := json.Unmarshal(routing, &router); err != nil || router == nil {
			return errors.New("invalid router")
		}
		var rules []json.RawMessage
		if v := router["rules"]; len(v) > 0 {
			if err := json.Unmarshal(v, &rules); err != nil {
				return err
			}
		}
		router["rules"], _ = json.Marshal(append(append([]json.RawMessage{}, add.Routing.Rules...), rules...))
		merged, err := json.Marshal(router)
		if err != nil {
			return err
		}
		routing = merged
	}
	cfg.OutboundConfigs = outs
	cfg.RouterConfig = routing
	cfg.InboundConfigs = append(cfg.InboundConfigs, add.Inbounds...)
	return nil
}
