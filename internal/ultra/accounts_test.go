package ultra

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

type accountTransport struct {
	target string
}

func (a accountTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := req.Clone(req.Context())
	next.URL.Host = a.target
	return http.DefaultTransport.RoundTrip(next)
}

func TestPrimaryClientAccess(t *testing.T) {
	t.Setenv("XUI_DB_TYPE", "sqlite")
	if err := database.InitDB(filepath.Join(t.TempDir(), "panel.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	type call struct {
		IDs     []string
		Enabled bool
		Login   string
	}
	events := make(chan call, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/account" || r.Method != http.MethodPost {
			t.Error("unexpected request")
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var body struct {
			Clients []struct {
				Enable      bool
				VPNUsername string
			}
		}
		if json.Unmarshal([]byte(r.FormValue("settings")), &body) != nil || len(body.Clients) != 1 {
			t.Error("invalid payload")
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		events <- call{r.PostForm["inboundIds"], body.Clients[0].Enable, body.Clients[0].VPNUsername}
		w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	old := client
	client = &http.Client{Transport: accountTransport{server.Listener.Addr().String()}, Timeout: time.Second * 3}
	defer func() { client = old }()
	r := &model.ClientRecord{Email: "local-demo", SubID: randomHex(16), Enable: true, CreatedAt: time.Now().UnixMilli()}
	if err := CreateVPNOnly(context.Background(), r, []int{4, 2, 2}); err != nil {
		t.Fatal(err)
	}
	first := <-events
	if len(first.IDs) != 2 || first.IDs[0] != "2" || first.IDs[1] != "4" || !first.Enabled || first.Login == "" {
		t.Fatal("invalid binding")
	}
	p, _, ok := AccessForSub(r.SubID)
	if !ok || p.Login != first.Login || len(p.Inbounds) != 2 {
		t.Fatal("subscription unavailable")
	}
	vpn := map[string]bytesUsed{p.Login: {4, 6}}
	box := map[string]bytesUsed{p.Login: {3, 7}}
	if err := mergeUsage(db, p, r.Email, vpn, box); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&p, "client_id=?", r.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := mergeUsage(db, p, r.Email, vpn, box); err != nil {
		t.Fatal(err)
	}
	r.TotalGB = 20
	if withinQuota(db, r) {
		t.Fatal("combined quota was not enforced")
	}
	r.TotalGB = 21
	if !withinQuota(db, r) {
		t.Fatal("duplicate count")
	}
	if err := db.Exec("UPDATE client_traffics SET up=0,down=0 WHERE email=?", r.Email).Error; err != nil {
		t.Fatal(err)
	}
	if err := mergeUsage(db, p, r.Email, vpn, box); err != nil {
		t.Fatal(err)
	}
	r.TotalGB = 1
	if !withinQuota(db, r) {
		t.Fatal("reset replayed usage")
	}
	r.TotalGB = 0
	if _, _, ok := AccessForSub(p.WorkerKey); ok {
		t.Fatal("internal token exposed")
	}
	if err := db.Model(r).Updates(map[string]any{"enable": false, "email": "renamed"}).Error; err != nil {
		t.Fatal(err)
	}
	SyncClients()
	if len(events) != 1 {
		t.Fatal("missing disable")
	}
	if v := <-events; v.Enabled || v.Login != first.Login {
		t.Fatal("disable changed identity")
	}
	if _, _, ok := AccessForSub(r.SubID); ok {
		t.Fatal("inactive subscription available")
	}
	if err := db.Delete(r).Error; err != nil {
		t.Fatal(err)
	}
	SyncClients()
	if len(events) != 1 {
		t.Fatal("missing revoke")
	}
	if v := <-events; v.Enabled || len(v.IDs) != 0 {
		t.Fatal("incomplete revoke")
	}
	var count int64
	if err := db.Model(&model.VPNAccess{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("stale binding", err)
	}
}

func TestBoxConfig(t *testing.T) {
	if boxConfig(nil) != nil {
		t.Fatal("empty listener")
	}
	data := boxConfig([]model.VPNAccess{{Login: "user", Password: "test-password", Inbounds: []int{anyID, naiveID}}})
	var cfg struct {
		Inbounds []struct {
			Type  string
			Users []map[string]string
		}
	}
	if json.Unmarshal(data, &cfg) != nil || len(cfg.Inbounds) != 2 || cfg.Inbounds[0].Users[0]["name"] != "user" || cfg.Inbounds[1].Users[0]["username"] != "user" {
		t.Fatal("invalid listeners")
	}
}

func TestWorkerProfileFiltersSyntheticCards(t *testing.T) {
	got := importableLinks("trojan://fake@host:123#password\nssh://user@host:22\nssh://user@host:22\nhttps://invalid.example/\n")
	if len(got) != 1 || got[0] != "ssh://user@host:22" {
		t.Fatalf("invalid worker profile %q", got)
	}
}
