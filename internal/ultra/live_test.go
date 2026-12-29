package ultra

import (
	"golang.org/x/net/proxy"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestBoxLiveLoopback(t *testing.T) {
	bin := os.Getenv("ULTRA_TEST_SING_BOX")
	if bin == "" {
		t.Skip("requires instrumented sing-box")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	path := t.TempDir() + "/test.json"
	config := `{"inbounds":[{"type":"socks","tag":"socks-2147483647","listen":"127.0.0.1","listen_port":19868,"users":[{"username":"fixture","password":"fixture"}]}],"experimental":{"v2ray_api":{"listen":"127.0.0.1:19867","stats":{"enabled":true,"users":["fixture"]}}}}`
	if err = os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-c", path)
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	dial, err := proxy.SOCKS5("tcp", "127.0.0.1:19868", &proxy.Auth{User: "fixture", Password: "fixture"}, &net.Dialer{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	var conn net.Conn
	for range 40 {
		time.Sleep(50 * time.Millisecond)
		conn, err = dial.Dial("tcp", ln.Addr().String())
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	check := func(want bool) {
		for range 12 {
			found := false
			stats := boxStats()
			for _, s := range stats {
				if s.Name == "live>>>fixture>>>socks-2147483647>>>127.0.0.1" && s.Value == 1 {
					found = true
				}
			}
			if len(stats) > 0 && found == want {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("expected live=%v", want)
	}
	check(true)
	conn.Close()
	peer.Close()
	check(false)
}

func TestMieruSourceDedup(t *testing.T) {
	raw := []byte(`{"ultraSources":{"a":{"192.0.2.1:12":true,"[::ffff:192.0.2.1]:13":true,"bad":true,"192.0.2.2:3":false}}}`)
	v := mieruSources(raw, 42)
	if len(v) != 1 || v[0].ID != 42 || v[0].Login != "a" || v[0].IP != "192.0.2.1" {
		t.Fatal(v)
	}
}

func TestTrustDistinctSources(t *testing.T) {
	var n nativeSample
	err := n.parseTrust(strings.NewReader(`[{"username":"demo","sessions":3,"inbound":21,"outbound":45,"ips":["192.0.2.1","::ffff:192.0.2.1","192.0.2.2"]},{"username":"offline","sessions":0,"ips":["192.0.2.3"]}]`), 7)
	if err != nil || len(n.sources) != 2 || n.trust["demo"] != (bytesUsed{21, 45}) {
		t.Fatal(err, n)
	}
}
