package controller

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

func TestUltraRoutes(t *testing.T) {
	t.Setenv("VPNUI_LOG_FOLDER", t.TempDir())
	newPermTestDB(t)
	if err := InitUltraState(); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	UltraRoutes(r)
	for _, p := range []string{"l2tp", "pptp", "openvpn", "openconnect", "sstp", "ikev2", "wgc", "awg", "gre", "mtproto", "ssh"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/defaults/"+p, nil))
		var v struct {
			Success bool
			Obj     string
		}
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || !v.Success || !json.Valid([]byte(v.Obj)) {
			t.Errorf("%s: %s", p, w.Body)
		}
	}
	for _, p := range []string{"xray", "vless", "vmess", "wireguard", "unknown"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/inbounds", strings.NewReader("protocol="+p))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("%s accepted", p)
		}
	}
	for _, p := range []string{"/bridges", "/inbounds", "/progress"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}
}
func TestUltraPause(t *testing.T) {
	t.Setenv("VPNUI_LOG_FOLDER", t.TempDir())
	newPermTestDB(t)
	if err := InitUltraState(); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	for i, proto := range []model.Protocol{model.L2TP, model.L2TP, model.PPTP} {
		if err := db.Create(&model.Inbound{Protocol: proto, UserId: 1, Tag: []string{"a", "b", "c"}[i], Port: 10100 + i, Settings: "{}", Enable: i != 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, pause := range []bool{true, false} {
		if err := toggleUltra("l2tp", pause); err != nil {
			t.Fatal(err)
		}
		b, err := service.UltraBridges()
		if err != nil {
			t.Fatal(err)
		}
		count := 2
		if pause {
			count = 1
		}
		if len(b.InboundConfigs) != count {
			t.Fatal(b.InboundConfigs)
		}
		for _, in := range b.InboundConfigs {
			if in.Tag == "ultra-l2tp-2" || in.Protocol != "dokodemo-door" {
				t.Fatal(in)
			}
		}
	}
}

func TestUltraSSHListenerLifecycle(t *testing.T) {
	t.Setenv("VPNUI_LOG_FOLDER", t.TempDir())
	newPermTestDB(t)
	if err := InitUltraState(); err != nil {
		t.Fatal(err)
	}
	var ssh service.SshService
	defer ssh.StopServices()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	r := gin.New()
	UltraRoutes(r)
	post := func(path string, data url.Values) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(data.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ServeHTTP(w, req)
		var reply struct {
			Success bool
			Msg     string
		}
		if json.Unmarshal(w.Body.Bytes(), &reply) != nil || !reply.Success {
			t.Fatalf("%s: %d %s", path, w.Code, reply.Msg)
		}
	}
	post("/inbounds", url.Values{"protocol": {"ssh"}, "enable": {"true"}, "port": {strconv.Itoa(port)}, "listen": {"127.0.0.1"}, "settings": {`{"clients":[{"email":"ultra-test","id":"local","password":"temporary","enable":true}]}`}})
	for _, op := range []string{"", "disable", "enable"} {
		if op != "" {
			post("/core/ssh/"+op, nil)
		}
		cfg, err := service.UltraBridges()
		if err != nil {
			t.Fatal(err)
		}
		enabled := op != "disable"
		if (len(cfg.InboundConfigs) == 1) != enabled {
			t.Fatalf("%s: unexpected bridge count %d", op, len(cfg.InboundConfigs))
		}
		conn, err := net.Dial("tcp", ln.Addr().String())
		if conn != nil {
			conn.Close()
		}
		if (err == nil) != enabled {
			t.Fatalf("%s: listener mismatch %v", op, err)
		}
	}
}
