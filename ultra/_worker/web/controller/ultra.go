package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
	"gorm.io/gorm"
)

// An empty snapshot also matters: a paused core must not accept new listeners.
type ultraPause struct {
	Core string `gorm:"primaryKey"`
	IDs  []int  `gorm:"serializer:json"`
}

func InitUltraState() error { return database.GetDB().AutoMigrate(&ultraPause{}) }

func ultraProtocol(name string) string {
	switch name {
	case "l2tp", "pptp", "openvpn", "openconnect", "sstp", "ikev2", "gre", "mtproto", "ssh", "awg":
		return name
	case "wgc":
		return "wg-c"
	}
	return ""
}

func paused(name string) (bool, error) {
	var count int64
	err := database.GetDB().Model(&ultraPause{}).Where("core = ?", name).Count(&count).Error
	return count > 0, err
}

// Restore only listeners that were active before the pause, even across a reboot.
func toggleUltra(core string, disable bool) error {
	p := ultraProtocol(core)
	if p == "" {
		return errors.New("unknown core")
	}
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var snapshot ultraPause
		if disable {
			snapshot.Core = core
			if err := tx.Model(&model.Inbound{}).Where("protocol = ? AND enable = ?", p, true).Pluck("id", &snapshot.IDs).Error; err != nil {
				return err
			}
			if err := tx.Create(&snapshot).Error; err != nil {
				return err
			}
		} else {
			if err := tx.First(&snapshot, "core = ?", core).Error; err != nil {
				return err
			}
			if err := tx.Delete(&snapshot).Error; err != nil {
				return err
			}
		}
		if len(snapshot.IDs) == 0 {
			return nil
		}
		return tx.Model(&model.Inbound{}).Where("protocol = ? AND id IN ?", p, snapshot.IDs).Update("enable", !disable).Error
	})
}

// Rebuild generated configs and routing before a paused listener is brought
// back. IKEv2 shares charon with L2TP and GRE, so it must use syncCharon.
func (a *InboundController) reconcileUltra(name string) {
	switch name {
	case "l2tp":
		a.onL2tpChanged()
	case "pptp":
		a.onPptpChanged()
	case "openvpn":
		a.onOpenVpnChanged()
	case "openconnect":
		a.onOcservChanged()
	case "sstp":
		a.onSstpChanged()
	case "ikev2":
		a.onIkev2Changed()
	case "wgc":
		a.onWgcChanged()
	case "awg":
		a.onAwgChanged()
	case "gre":
		a.onGreChanged()
	case "mtproto":
		a.onMtprotoChanged()
	case "ssh":
		a.onSshChanged()
	}
}

func RestoreUltraPauses() error {
	var names []string
	if err := database.GetDB().Model(&ultraPause{}).Pluck("core", &names).Error; err != nil {
		return err
	}
	var core service.CoreService
	for _, name := range names {
		if name != "ikev2" {
			if err := core.StopCore(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func UltraRoutes(r *gin.Engine) {
	var a InboundController
	var core service.CoreService
	var x XraySettingController
	var mu sync.Mutex
	// Only the v3 authenticated admin API can reach this root-private socket.
	// No cookie/token from a browser is accepted here.
	r.Use(func(c *gin.Context) {
		c.Set("LOGIN_USER_ROW", &model.User{Id: 1, Enable: true, IsSuperAdmin: true})
		if c.Request.Method == "POST" {
			mu.Lock()
			defer mu.Unlock()
			if core.ProvisionState().Running || core.CoreUninstallStatus().Running {
				jsonMsg(c, "", errors.New("a core operation is in progress"))
				c.Abort()
				return
			}
		}
		c.Next()
	})
	r.GET("/live-ips", func(c *gin.Context) { c.JSON(200, service.UltraLiveIPs()) })
	r.GET("/bridges", func(c *gin.Context) {
		cfg, err := service.UltraBridges()
		if err != nil {
			c.Status(503)
			return
		}
		c.JSON(200, cfg)
	})
	r.GET("/overview", func(c *gin.Context) {
		options := []service.CoreOption{}
		statuses := []service.CoreStatus{}
		for _, o := range core.CoreCatalog() {
			if ultraProtocol(o.Name) != "" {
				options = append(options, o)
			}
		}
		for _, s := range core.GetCoresStatus() {
			if s.Name != "xray" {
				statuses = append(statuses, s)
			}
		}
		var disabled []string
		if err := database.GetDB().Model(&ultraPause{}).Pluck("core", &disabled).Error; err != nil {
			jsonObj(c, nil, err)
			return
		}
		jsonObj(c, gin.H{"catalog": options, "status": statuses, "disabled": disabled, "system": core.GetSystemStatus()}, nil)
	})
	r.GET("/progress", func(c *gin.Context) {
		jsonObj(c, gin.H{"install": core.ProvisionState(), "uninstall": core.CoreUninstallStatus()}, nil)
	})
	r.GET("/logs/:core", func(c *gin.Context) {
		k := c.Param("core")
		if ultraProtocol(k) == "" && k != "radius" && k != "ipsec" {
			c.Status(404)
			return
		}
		jsonObj(c, core.CoreLogs(k), nil)
	})
	r.POST("/core/:core/:action", func(c *gin.Context) {
		name, op := c.Param("core"), c.Param("action")
		if ultraProtocol(name) == "" {
			c.Status(404)
			return
		}
		off, err := paused(name)
		if err != nil {
			jsonObj(c, nil, err)
			return
		}
		for _, o := range core.CoreCatalog() {
			if o.Name != name {
				continue
			}
			switch {
			case op == "install" && !o.Installed && !o.Builtin:
				if len(o.Conflicts) > 0 && c.PostForm("confirm") != "yes" {
					err = errors.New("review host conflicts before installing")
				} else if !core.StartProvision([]string{name}) {
					err = errors.New("setup already running")
				}
			case op == "uninstall" && o.Installed && !o.Builtin && !off:
				var started bool
				started, err = core.StartCoreUninstall([]string{name}, "")
				if !started && err == nil {
					err = errors.New("uninstall already running")
				}
			case op == "disable" && o.Installed && !off:
				if err = toggleUltra(name, true); err == nil && o.Inbounds > 0 {
					a.reconcileUltra(name)
					if name != "ikev2" {
						err = core.StopCore(name)
					}
				}
			case op == "enable" && o.Installed && off:
				if err = toggleUltra(name, false); err == nil && o.Inbounds > 0 {
					a.reconcileUltra(name)
				}
			case op == "restart" && o.Installed && !off:
				err = core.RestartCore(name)
			default:
				err = fmt.Errorf("invalid action for %s in its current state", name)
			}
			jsonObj(c, nil, err)
			return
		}
		c.Status(404)
	})
	// Internal endpoint. The public proxy never accepts /account or worker keys.
	r.POST("/account", func(c *gin.Context) {
		ids, _ := postedMembershipIds(c, 0)
		for _, id := range ids {
			in, err := a.inboundService.GetInbound(id)
			if err != nil || in == nil {
				jsonObj(c, nil, errors.New("VPN inbound missing"))
				return
			}
			code := string(in.Protocol)
			if code == "wg-c" {
				code = "wgc"
			}
			if ultraProtocol(code) == "" {
				jsonObj(c, nil, errors.New("unsupported VPN protocol"))
				return
			}
		}
		a.saveAccountClient(c)
	})
	r.GET("/inbounds", a.getInbounds)
	r.GET("/defaults/:core", func(c *gin.Context) {
		p := ultraProtocol(c.Param("core"))
		if p == "" {
			c.Status(404)
			return
		}
		settings, err := service.DefaultSettingsFor(model.Protocol(p))
		jsonObj(c, settings, err)
	})
	save := func(c *gin.Context) {
		if err := c.Request.ParseForm(); err != nil {
			c.Status(400)
			return
		}
		for k := range c.Request.PostForm {
			switch k {
			case "protocol", "remark", "enable", "listen", "port", "settings", "expiryTime", "total", "trafficReset":
			default:
				c.Status(400)
				return
			}
		}
		if listen := c.PostForm("listen"); listen != "" && net.ParseIP(listen) == nil {
			jsonObj(c, nil, errors.New("invalid listener IP"))
			return
		}
		p := c.PostForm("protocol")
		name := p
		if p == "wg-c" {
			name = "wgc"
		}
		if p == "" || ultraProtocol(name) != p {
			c.Status(http.StatusBadRequest)
			return
		}
		if off, err := paused(name); err != nil || off {
			jsonMsg(c, "", errors.New("core unavailable or disabled"))
			return
		}
		// The primary client screen owns memberships. Preserve them on edits,
		// even when an operator submits an old copy of inbound settings.
		if raw := c.PostForm("settings"); raw != "" && c.GetHeader("X-Ultra-Managed") == "1" {
			var next map[string]any
			if json.Unmarshal([]byte(raw), &next) != nil || next == nil {
				c.Status(400)
				return
			}
			next["clients"] = []any{}
			if id := c.Param("id"); id != "" {
				n, err := strconv.Atoi(id)
				if err != nil || n < 1 {
					c.Status(400)
					return
				}
				old, err := a.inboundService.GetInbound(n)
				var config map[string]any
				if err != nil || old == nil || json.Unmarshal([]byte(old.Settings), &config) != nil {
					c.Status(400)
					return
				}
				if existing := config["clients"]; existing != nil {
					next["clients"] = existing
				}
			}
			encoded, _ := json.Marshal(next)
			c.Request.PostForm.Set("settings", string(encoded))
			c.Request.Form.Set("settings", string(encoded))
		}
		if id := c.Param("id"); id != "" {
			n, err := strconv.Atoi(id)
			if err != nil || n <= 0 {
				c.Status(400)
				return
			}
			old, err := a.inboundService.GetInbound(n)
			if err != nil || old == nil || string(old.Protocol) != p {
				c.Status(400)
				return
			}
			a.updateInbound(c)
		} else {
			a.addInbound(c)
		}
	}
	r.POST("/inbounds", save)
	r.POST("/inbounds/:id", save)
	r.POST("/delete/:id", a.delInbound)
	r.POST("/certificate/openvpn", a.generateOpenVpnCerts)
	r.POST("/certificate/openconnect", a.generateOcservCert)
	r.POST("/certificate/sstp", a.generateSstpCert)
	r.POST("/certificate/ikev2", a.generateIkev2Cert)
	r.GET("/profile/:id/ovpn/:proto", a.downloadOvpn)
	r.GET("/profile/:id/wgc", a.getWgcConfigs)
	r.GET("/profile/:id/awg", a.getAwgConfigs)
	r.GET("/profile/:id/gre", a.getGreConfigs)
	r.GET("/profile/:id/ssh", a.getSshConfigs)
	r.GET("/outbounds", func(c *gin.Context) {
		jsonObj(c, gin.H{"vpn": x.VpnOutboundService.List(), "ssh": x.SshOutboundService.List(), "kinds": vpnOutKindList()}, nil)
	})
	r.POST("/outbound/:kind/:action", func(c *gin.Context) {
		if !strings.HasPrefix(c.PostForm("tag"), "ultra-") || (c.PostForm("via") != "" && !strings.HasPrefix(c.PostForm("via"), "ultra-")) {
			jsonMsg(c, "", errors.New("tag must begin with ultra-"))
			return
		}
		switch c.Param("kind") {
		case "ssh":
			x.sshoutbound(c)
		case "vpn":
			x.vpnoutbound(c)
		default:
			c.Status(404)
		}
	})
}
