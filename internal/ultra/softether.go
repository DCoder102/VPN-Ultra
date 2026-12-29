package ultra

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"io"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const softID = firstBoxID
const softRoot = "/etc/vpn-ultra/softether/"
const softMarker = "VPN Ultra managed account"

func softPort() int {
	b, e := os.ReadFile(softRoot + "listener.port")
	port, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if e != nil || err != nil || port < 1024 || port > 65535 {
		return 0
	}
	return port
}

type softAPI struct {
	url, key string
	client   *http.Client
}

func newSoftAPI(dir string, port int) (*softAPI, error) {
	pass, e := os.ReadFile(dir + "admin-password")
	if e != nil {
		return nil, e
	}
	cfg, e := os.ReadFile(dir + "vpn_server.config")
	if e != nil {
		return nil, e
	}
	var pin []byte
	for _, line := range strings.Split(string(cfg), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "byte" && f[1] == "ServerCert" {
			pin, e = base64.StdEncoding.DecodeString(f[2])
			break
		}
	}
	key := strings.TrimSpace(string(pass))
	if e != nil || len(pin) == 0 || len(key) < 32 {
		return nil, errors.New("invalid SoftEther identity")
	}
	// The dedicated server uses a local self-signed certificate. Verify its
	// exact DER before sending any RPC credentials, never follow redirects.
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 || !bytes.Equal(pin, state.PeerCertificates[0].Raw) {
			return errors.New("SoftEther certificate mismatch")
		}
		return nil
	}}}
	return &softAPI{"https://127.0.0.1:" + strconv.Itoa(port) + "/api/", key, &http.Client{Transport: transport, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (a *softAPI) call(ctx context.Context, method string, params map[string]any, out any) error {
	params["HubName_str"] = "DEFAULT"
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("X-VPNADMIN-PASSWORD", a.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct {
		Result json.RawMessage
		Error  *json.RawMessage
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&reply) != nil || reply.Error != nil || len(reply.Result) == 0 {
		return errors.New("SoftEther RPC failed")
	}
	if out != nil {
		return json.Unmarshal(reply.Result, out)
	}
	return nil
}

type softUser struct {
	Login             string `json:"Name_str"`
	Note              string `json:"Note_utf"`
	Filled            bool   `json:"IsTrafficFilled_bool"`
	Received          int64  `json:"Ex.Recv.UnicastBytes_u64"`
	ReceivedBroadcast int64  `json:"Ex.Recv.BroadcastBytes_u64"`
	Sent              int64  `json:"Ex.Send.UnicastBytes_u64"`
	SentBroadcast     int64  `json:"Ex.Send.BroadcastBytes_u64"`
}
type softSession struct {
	Name  string `json:"Name_str"`
	Login string `json:"Username_str"`
	IP    string `json:"ClientIP_ip"`
}

func (a *softAPI) snapshot(ctx context.Context, n *nativeSample) error {
	var users struct{ UserList []softUser }
	if e := a.call(ctx, "EnumUser", map[string]any{"GetTraffic_bool": true}, &users); e != nil {
		return e
	}
	n.soft = map[string]bytesUsed{}
	for _, u := range users.UserList {
		if u.Note != softMarker || !u.Filled {
			continue
		}
		n.soft[u.Login] = bytesUsed{u.Received + u.ReceivedBroadcast, u.Sent + u.SentBroadcast}
	}
	var sessions struct{ SessionList []softSession }
	if e := a.call(ctx, "EnumSession", map[string]any{}, &sessions); e != nil {
		return e
	}
	for _, s := range sessions.SessionList {
		if _, ok := n.soft[s.Login]; ok {
			n.sources = append(n.sources, observation{softID, s.Login, s.IP, time.Now().Unix()})
		}
	}
	return nil
}
func (a *softAPI) reconcile(ctx context.Context, allowed []model.VPNAccess) error {
	var users struct{ UserList []softUser }
	if err := a.call(ctx, "EnumUser", map[string]any{}, &users); err != nil {
		return err
	}
	desired := map[string]string{}
	for _, p := range allowed {
		if slices.Contains(p.Inbounds, softID) {
			desired[p.Login] = p.Password
		}
	}
	remove := map[string]bool{}
	for _, u := range users.UserList {
		if _, ok := desired[u.Login]; ok {
			delete(desired, u.Login)
			continue
		}
		if u.Note == softMarker {
			remove[u.Login] = true
		}
	}
	if len(remove) > 0 {
		var sessions struct{ SessionList []softSession }
		if err := a.call(ctx, "EnumSession", map[string]any{}, &sessions); err != nil {
			return err
		}
		for _, s := range sessions.SessionList {
			if remove[s.Login] {
				if err := a.call(ctx, "DeleteSession", map[string]any{"Name_str": s.Name}, nil); err != nil {
					return err
				}
			}
		}
		for name := range remove {
			if err := a.call(ctx, "DeleteUser", map[string]any{"Name_str": name}, nil); err != nil {
				return err
			}
		}
	}
	for name, password := range desired {
		if err := a.call(ctx, "CreateUser", map[string]any{"Name_str": name, "Note_utf": softMarker, "AuthType_u32": 1, "Auth_Password_str": password}, nil); err != nil {
			return err
		}
	}
	return nil
}
func softPoll(n *nativeSample, ps []model.VPNAccess) {
	port := softPort()
	if port == 0 {
		return
	}
	a, err := newSoftAPI(softRoot, port)
	if err != nil {
		return
	}
	defer a.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if n != nil {
		_ = a.snapshot(ctx, n)
		return
	}
	if err = a.reconcile(ctx, ps); err != nil && slices.ContainsFunc(ps, func(p model.VPNAccess) bool { return slices.Contains(p.Inbounds, softID) }) {
		logger.Warning("SoftEther account reconciliation pending")
	}
}

func DisconnectSoftIPs(email string, entries []model.ClientIpEntry) {
	port := softPort()
	if port == 0 || len(entries) == 0 {
		return
	}
	var p model.VPNAccess
	db := database.GetDB()
	if db == nil || db.Table("vpn_access AS v").Select("v.*").Joins("JOIN clients AS c ON c.id=v.client_id AND c.created_at=v.created").Where("c.email=?", email).Take(&p).Error != nil || !slices.Contains(p.Inbounds, softID) {
		return
	}
	a, err := newSoftAPI(softRoot, port)
	if err != nil {
		return
	}
	defer a.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if a.dropIPs(ctx, p.Login, entries) != nil {
		logger.Warning("SoftEther session disconnect pending")
	}
}

func (a *softAPI) dropIPs(ctx context.Context, login string, entries []model.ClientIpEntry) error {
	var n nativeSample
	if err := a.snapshot(ctx, &n); err != nil {
		return err
	}
	if _, ok := n.soft[login]; !ok {
		return nil
	}
	blocked := map[netip.Addr]bool{}
	for _, v := range entries {
		if ip, e := netip.ParseAddr(v.IP); e == nil {
			blocked[ip.Unmap()] = true
		}
	}
	var sessions struct{ SessionList []softSession }
	if err := a.call(ctx, "EnumSession", map[string]any{}, &sessions); err != nil {
		return err
	}
	for _, s := range sessions.SessionList {
		ip, e := netip.ParseAddr(s.IP)
		if e == nil && s.Login == login && blocked[ip.Unmap()] {
			if err := a.call(ctx, "DeleteSession", map[string]any{"Name_str": s.Name}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
