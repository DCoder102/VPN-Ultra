package ultra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const (
	anyID   = 2147483646
	naiveID = 2147483647
	boxDir  = "/etc/vpn-ultra/sing-box/"
)

func boxReady() bool    { _, err := os.Stat(boxDir + "enabled"); return err == nil }
func boxID(id int) bool { return id == anyID || id == naiveID }
func boxConfig(ps []model.VPNAccess) []byte {
	var ins []any
	var users []string
	for _, p := range ps {
		if slices.ContainsFunc(p.Inbounds, boxID) {
			users = append(users, p.Login)
		}
	}
	for _, id := range []int{anyID, naiveID} {
		kind, port := "anytls", 10443
		if id == naiveID {
			kind, port = "naive", 11443
		}
		var auth []any
		for _, p := range ps {
			if !slices.Contains(p.Inbounds, id) {
				continue
			}
			u := map[string]string{"password": p.Password}
			if id == anyID {
				u["name"] = p.Login
			} else {
				u["username"] = p.Login
			}
			auth = append(auth, u)
		}
		if len(auth) == 0 {
			continue
		}
		ins = append(ins, map[string]any{"type": kind, "tag": kind, "listen": "0.0.0.0", "listen_port": port, "users": auth, "tls": map[string]any{"enabled": true, "certificate_path": boxDir + "cert.pem", "key_path": boxDir + "key.pem"}})
	}
	if len(ins) == 0 {
		return nil
	}
	cfg := map[string]any{"inbounds": ins, "experimental": map[string]any{"v2ray_api": map[string]any{"listen": "127.0.0.1:19867", "stats": map[string]any{"enabled": true, "users": users}}}}
	data, _ := json.Marshal(cfg)
	return data
}

func syncBox(ps []model.VPNAccess) {
	if !coreMu.TryLock() {
		return
	}
	defer coreMu.Unlock()
	if !boxReady() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data := boxConfig(ps)
	path := boxDir + "config.json"
	prev, _ := os.ReadFile(path)
	if !refreshPair() && bytes.Equal(prev, data) && (len(data) == 0 || exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "vpn-ultra-sing-box.service").Run() == nil) {
		return
	}
	run := func(op string) error {
		return exec.CommandContext(ctx, "systemctl", op, "vpn-ultra-sing-box.service").Run()
	}
	if len(data) == 0 {
		if run("stop") == nil {
			os.Remove(path)
		}
		return
	}
	tmp := path + ".new.json"
	defer os.Remove(tmp)
	if os.WriteFile(tmp, data, 0o600) != nil || exec.CommandContext(ctx, "/usr/local/bin/vpn-ultra-sing-box", "check", "-c", tmp).Run() != nil || os.Rename(tmp, path) != nil {
		logger.Warning("sing-box configuration rejected")
		if run("stop") == nil {
			os.Remove(path)
		}
		return
	}
	if run("restart") != nil {
		os.Remove(path)
		logger.Warning("sing-box restart failed")
	}
}

func checkBox(ids []int) error {
	if slices.ContainsFunc(ids, boxID) && !boxReady() {
		return errors.New("install and enable sing-box first")
	}
	return nil
}
