package ultra

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

type nativeSample struct {
	soft, mieru, trust map[string]bytesUsed
	epoch, boxEpoch    string
	sources            []observation
}

var lastNative atomic.Pointer[nativeSample]

func mieruSources(raw []byte, id int) []observation {
	var m struct{ UltraSources map[string]map[string]bool }
	i := bytes.IndexByte(raw, '{')
	if i < 0 || json.NewDecoder(bytes.NewReader(raw[i:])).Decode(&m) != nil {
		return nil
	}
	var out []observation
	now := time.Now().Unix()
	for login, endpoints := range m.UltraSources {
		seen := map[netip.Addr]bool{}
		for remote, active := range endpoints {
			endpoint, err := netip.ParseAddrPort(remote)
			ip := endpoint.Addr().Unmap()
			if err != nil || !active || login == "" || seen[ip] || endpoint.Port() == 0 {
				continue
			}
			seen[ip] = true
			out = append(out, observation{id, login, ip.String(), now})
		}
	}
	return out
}

func parseMieru(raw []byte) map[string]bytesUsed {
	var m struct {
		Users map[string]struct{ UploadBytes, DownloadBytes int64 }
	}
	i := bytes.IndexByte(raw, '{')
	if i < 0 || json.NewDecoder(bytes.NewReader(raw[i:])).Decode(&m) != nil {
		return nil
	}
	out := map[string]bytesUsed{}
	for k, v := range m.Users {
		if v.UploadBytes >= 0 && v.DownloadBytes >= 0 {
			out[k] = bytesUsed{v.UploadBytes, v.DownloadBytes}
		}
	}
	return out
}

func (n *nativeSample) parseTrust(r io.Reader, id int) error {
	var users []struct {
		Username, IP                string
		IPs                         []string
		Sessions, Inbound, Outbound int64
	}
	if err := json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&users); err != nil {
		return err
	}
	n.trust = map[string]bytesUsed{}
	for _, v := range users {
		if v.Username == "" || v.Inbound < 0 || v.Outbound < 0 {
			continue
		}
		n.trust[v.Username] = bytesUsed{v.Inbound, v.Outbound}
		if v.Sessions <= 0 {
			continue
		}
		if v.IPs == nil {
			v.IPs = []string{v.IP}
		}
		seen := map[netip.Addr]bool{}
		for _, raw := range v.IPs {
			addr, err := netip.ParseAddr(raw)
			addr = addr.Unmap()
			if err != nil || seen[addr] || addr.Zone() != "" {
				continue
			}
			seen[addr] = true
			n.sources = append(n.sources, observation{id, v.Username, addr.String(), time.Now().Unix()})
		}
	}
	return nil
}

func invocation(ctx context.Context, unit string) string {
	data, err := exec.CommandContext(ctx, "systemctl", "show", "--value", "-p", "InvocationID", unit).Output()
	id := strings.TrimSpace(string(data))
	if err != nil || len(id) != 32 || id == strings.Repeat("0", 32) {
		return ""
	}
	return id
}

func readNative() nativeSample {
	n := nativeSample{}
	softPoll(&n, nil)
	defer func() { lastNative.Store(&n) }()
	reg, err := readBoxRegistry()
	if err != nil {
		return n
	}
	for _, row := range reg.Rows {
		id := nativeID(row.Protocol)
		if !row.Enable || !nativeReady(id) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		switch id {
		case "mieru":
			cmd := exec.CommandContext(ctx, "/opt/vpn-ultra/mieru/mita", "get", "metrics")
			cmd.Env = append(os.Environ(), "MITA_CONFIG_JSON_FILE="+nativeDir+"mieru/mita.json", "MITA_UDS_PATH=/run/vpn-ultra-mieru/mita.sock")
			if raw, err := cmd.CombinedOutput(); err == nil {
				n.mieru = parseMieru(raw)
				n.sources = append(n.sources, mieruSources(raw, row.ID)...)
			}
		case "trusttunnel":
			const unit = "vpn-ultra-trusttunnel.service"
			epoch := invocation(ctx, unit)
			if epoch == "" {
				cancel()
				continue
			}
			n.epoch = epoch
			req, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:19869/clients", nil)
			client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			if res, err := client.Do(req); err == nil {
				start := len(n.sources)
				if res.StatusCode == 200 {

					_ = n.parseTrust(res.Body, row.ID)
				}
				res.Body.Close()
				if invocation(ctx, unit) != epoch {
					n.trust = nil
					n.sources = n.sources[:start]
				}
			}
		}
		cancel()
	}
	return n
}
