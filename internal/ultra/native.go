package ultra

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

var nativeIssues sync.Map // service ID to a non-sensitive diagnostic code

const nativeDir = "/etc/vpn-ultra/managed/"

func nativeID(proto string) string {
	switch proto {
	case "Mieru":
		return "mieru"
	case "TrustTunnel":
		return "trusttunnel"
	}
	return ""
}
func nativeReady(id string) bool {
	if id != "mieru" && id != "trusttunnel" {
		return false
	}
	_, err := os.Stat(nativeDir + id + "/.panel")
	return err == nil
}
func listenerReady(proto string) bool {
	if id := nativeID(proto); id != "" {
		return nativeReady(id)
	}
	return boxReady()
}

func nativeFiles(row boxListener, profiles []model.VPNAccess) (map[string][]byte, error) {
	if !row.Enable {
		return nil, nil
	}
	var users []map[string]string
	var credentials strings.Builder
	for _, p := range profiles {
		if !slices.Contains(p.Inbounds, row.ID) {
			continue
		}
		users = append(users, map[string]string{"name": p.Login, "password": p.Password})
		fmt.Fprintf(&credentials, "[[client]]\nusername=%q\npassword=%q\n", p.Login, p.Password)
	}
	if len(users) == 0 {
		return nil, nil
	}
	if row.Protocol == "Mieru" {
		data, err := json.Marshal(map[string]any{"portBindings": []any{map[string]any{"port": row.Port, "protocol": "TCP"}, map[string]any{"port": row.Port, "protocol": "UDP"}}, "users": users})
		return map[string][]byte{"mita.json": data}, err
	}
	if row.Protocol != "TrustTunnel" {
		return nil, errors.New("unsupported service")
	}
	cert, key, ok := panelPair()
	if !ok {
		return nil, errors.New("missing panel certificate")
	}
	a, e1 := os.ReadFile(cert)
	b, e2 := os.ReadFile(key)
	pair, err := tls.X509KeyPair(a, b)
	if e1 != nil || e2 != nil || err != nil || pair.Leaf == nil {
		return nil, errors.New("invalid panel certificate")
	}
	var host string
	if len(pair.Leaf.DNSNames) > 0 {
		host = pair.Leaf.DNSNames[0]
	} else if len(pair.Leaf.IPAddresses) > 0 {
		host = pair.Leaf.IPAddresses[0].String()
	}
	if host == "" || strings.Contains(host, "*") {
		return nil, errors.New("a specific certificate name is required")
	}
	settings := fmt.Sprintf("listen_address=\"0.0.0.0:%d\"\ncredentials_file=\"credentials.toml\"\nrules_file=\"rules.toml\"\n[metrics]\naddress=\"127.0.0.1:19869\"\nper_client_metrics=true\n[forward_protocol.direct]\n[listen_protocols.http1]\n[listen_protocols.http2]\n[listen_protocols.quic]\n", row.Port)
	hosts := fmt.Sprintf("[[main_hosts]]\nhostname=%q\ncert_chain_path=\"cert.pem\"\nprivate_key_path=\"key.pem\"\n", host)
	return map[string][]byte{"vpn.toml": []byte(settings), "hosts.toml": []byte(hosts), "credentials.toml": []byte(credentials.String()), "rules.toml": {}, "cert.pem": a, "key.pem": b}, nil
}

func writeNative(dir string, files map[string][]byte, gid int) (bool, error) {
	changed := false
	for name, data := range files {
		path := dir + name
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(data, old) {
			continue
		}
		tmp, err := os.CreateTemp(dir, ".next-")
		if err != nil {
			return false, err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(data)
		if err == nil {
			if !nativeGroup(tmp, gid) {
				err = tmp.Chown(-1, gid)
			}
		}
		if err == nil {
			err = tmp.Chmod(0640)
		}
		closeErr := tmp.Close()
		if err != nil || closeErr != nil || os.Rename(tmp.Name(), path) != nil {
			return false, errors.New("cannot update service configuration")
		}
		changed = true
	}
	return changed, nil
}

// Only the dedicated units created by our installer consume generated files.
// Imported system services keep their existing config, credentials and users.
func syncNative(ps []model.VPNAccess, rows []boxListener) {
	for _, id := range []string{"mieru", "trusttunnel"} {
		if !nativeReady(id) {
			continue
		}
		var row boxListener
		for _, v := range rows {
			if nativeID(v.Protocol) == id {
				row = v
				break
			}
		}
		files, err := nativeFiles(row, ps)
		issue := ""
		switch {
		case !row.Enable:
			issue = "listener"
		case err != nil:
			issue = "certificate"
		case len(files) == 0:
			issue = "client"
		}
		dir := nativeDir + id + "/"
		mainFile := "vpn.toml"
		group := "vu-trusttunnel"
		if id == "mieru" {
			mainFile = "mita.json"
			group = "mita"
		}
		var changed bool
		if err == nil && len(files) > 0 {
			var g *user.Group
			g, err = user.LookupGroup(group)
			if err == nil {
				var gid int
				gid, err = strconv.Atoi(g.Gid)
				if err == nil {
					changed, err = writeNative(dir, files, gid)
				}
			}
		}
		if err != nil && issue == "" {
			issue = "write"
		}
		if issue == "" {
			nativeIssues.Delete(id)
		} else {
			nativeIssues.Store(id, issue)
		}
		op := "try-restart"
		if err != nil || len(files) == 0 {
			if err != nil {
				logger.Warning("Cannot generate config for ", id, ": ", err)
			}
			if _, statErr := os.Stat(dir + mainFile); errors.Is(statErr, os.ErrNotExist) && err == nil {
				continue
			}
			op = "stop"
		} else if !changed {
			continue
		} else if exec.Command("systemctl", "is-enabled", "--quiet", "vpn-ultra-"+id+".service").Run() == nil {
			op = "restart"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		runErr := exec.CommandContext(ctx, "systemctl", op, "vpn-ultra-"+id+".service").Run()
		cancel()
		if runErr != nil {
			nativeIssues.Store(id, "service")
			logger.Warning("Service reconciliation failed: ", id)
			if op == "try-restart" {
				_ = os.Remove(dir + mainFile)
			}
			continue
		}
		if op == "stop" {
			for _, name := range []string{mainFile, "credentials.toml", "key.pem", "cert.pem", "hosts.toml", "rules.toml"} {
				_ = os.Remove(dir + name)
			}
		}
	}
}
