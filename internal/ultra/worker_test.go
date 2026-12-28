package ultra

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestUltraRouteBoundary(t *testing.T) {
	r := gin.New()
	Register(r.Group("/panel/api"))
	for _, test := range []struct{ method, path string }{
		{"GET", "/bridges"}, {"GET", "/core/ssh/disable"}, {"POST", "/core/xray/reboot"}, {"POST", "/../login"}, {"GET", "/logs/../../etc"}, {"POST", "/outbound/vpn/run"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(test.method, "/panel/api/ultra"+test.path, nil))
		if w.Code != 404 {
			t.Errorf("%s: got %d", test.path, w.Code)
		}
	}
}

func TestUltraMerge(t *testing.T) {
	var c xray.Config
	if err := json.Unmarshal([]byte(`{"inbounds":[{"port":443,"tag":"keep","protocol":"vless"}],"outbounds":[{"tag":"direct","protocol":"freedom"}],"routing":{"domainStrategy":"AsIs","rules":[{"outboundTag":"direct"}]}}`), &c); err != nil {
		t.Fatal(err)
	}
	var add bridges
	if err := json.Unmarshal([]byte(`{"inbounds":[{"tag":"ultra-ssh-1","protocol":"socks","listen":"127.0.0.1","port":1444}],"outbounds":[{"tag":"ultra-vpn","protocol":"blackhole"}]}`), &add); err != nil {
		t.Fatal(err)
	}
	if err := merge(&c, add); err != nil {
		t.Fatal(err)
	}
	if len(c.InboundConfigs) != 2 || c.InboundConfigs[0].Tag != "keep" || !strings.Contains(string(c.OutboundConfigs), "direct") || !strings.Contains(string(c.RouterConfig), "AsIs") {
		t.Fatal("base panel changed")
	}
	before, _ := json.Marshal(c)
	if err := merge(&c, add); err == nil {
		t.Fatal("duplicate port accepted")
	}
	after, _ := json.Marshal(c)
	if string(before) != string(after) {
		t.Fatal("partial configuration applied")
	}
	add.Inbounds[0].Listen = []byte(`"0.0.0.0"`)
	add.Inbounds[0].Port = 1445
	add.Inbounds[0].Tag = "ultra-ssh-2"
	add.Outbounds = nil
	if err := merge(&c, add); err == nil {
		t.Fatal("public SOCKS allowed")
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func TestUltraRefresh(t *testing.T) {
	old := client
	defer func() { client = old; state.cfg = bridges{}; state.raw = nil }()
	body := `{"inbounds":[{"tag":"ultra-wg-c-1","port":5555,"protocol":"dokodemo-door"}]}`
	client = &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.WriteString(body)
		return w.Result(), nil
	})}
	if !Refresh() || Refresh() {
		t.Fatal("expected exactly one change")
	}
	body = "invalid"
	if Refresh() || len(state.cfg.Inbounds) != 1 {
		t.Fatal("discarded complete snapshot")
	}
	body = `{"inbounds":[]}`
	if !Refresh() {
		t.Fatal("did not remove last bridge")
	}
}
