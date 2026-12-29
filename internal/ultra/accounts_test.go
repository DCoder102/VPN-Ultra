package ultra

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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
		if r.URL.Path == "/live-ips" {
			var a model.VPNAccess
			db.First(&a)
			now := time.Now().Unix()
			json.NewEncoder(w).Encode([]observation{{2, a.Login, "::ffff:192.0.2.1", now}, {4, a.Login, "192.0.2.1", now}, {3, a.Login, "192.0.2.2", now}, {2, a.Login, "10.0.0.1", now}, {2, "other", "192.0.2.4", now}})
			return
		}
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
	if ips := LiveClientIPs(); len(ips) != 1 || len(ips[r.Email]) != 1 || ips[r.Email]["192.0.2.1"] == 0 {
		t.Fatal("incorrect source mapping", ips)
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
	sample := nativeSample{epoch: "one", mieru: parseMieru([]byte("info {\"users\":{\"" + p.Login + "\":{\"UploadBytes\":3,\"DownloadBytes\":4}}}"))}
	if err := sample.parseTrust(strings.NewReader("[{\"username\":\""+p.Login+"\",\"sessions\":1,\"ip\":\"192.0.2.1\",\"inbound\":8,\"outbound\":5}]"), naiveID); err != nil || len(sample.sources) != 1 {
		t.Fatal("trust sample")
	}
	for range 2 {
		if err := mergeUsage(db, p, r.Email, vpn, box, sample); err != nil {
			t.Fatal(err)
		}
		if err := db.First(&p, "client_id=?", r.Id).Error; err != nil {
			t.Fatal(err)
		}
	}
	r.TotalGB = 20
	if withinQuota(db, r) {
		t.Fatal("native counters omitted")
	}
	r.TotalGB = 21
	if !withinQuota(db, r) {
		t.Fatal("native counters duplicated")
	}
	// Adopting a generation must preserve the prior cursor. A restart
	// may accumulate more bytes than the previous process before polling.
	for _, step := range []struct {
		id              string
		up, down, total int64
	}{
		{"first", 3, 7, 20}, {"second", 5, 9, 34}, {"second", 5, 9, 34}, {"second", 6, 10, 36},
	} {
		sample.boxEpoch = step.id
		box[p.Login] = bytesUsed{step.up, step.down}
		if err := mergeUsage(db, p, r.Email, vpn, box, sample); err != nil {
			t.Fatal(err)
		}
		if err := db.First(&p, "client_id=?", r.Id).Error; err != nil {
			t.Fatal(err)
		}
		r.TotalGB = step.total
		if withinQuota(db, r) {
			t.Fatal("missing usage after restart", step)
		}
		r.TotalGB++
		if !withinQuota(db, r) {
			t.Fatal("replayed usage", step)
		}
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
	if boxConfig(nil, initialBox().Rows) != nil {
		t.Fatal("empty listener")
	}
	data := boxConfig([]model.VPNAccess{{Login: "user", Password: "test-password", Inbounds: []int{anyID, naiveID}}}, initialBox().Rows)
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

func TestDynamicBoxListeners(t *testing.T) {
	r := initialBox()
	for _, proto := range []string{"Trojan", "Hysteria2", "AnyTLS", "NaiveProxy"} {
		if err := r.add(proto, "office", 30000+len(r.Rows)); err != nil {
			t.Fatal(err)
		}
	}
	if r.add("AnyTLS", "", 10443) == nil || r.add("unknown", "", 4488) == nil || r.add("Trojan", "", 19867) == nil {
		t.Fatal("invalid port or protocol accepted")
	}
	profile := []model.VPNAccess{{Login: "user", Password: "test-password", Inbounds: []int{r.Rows[2].ID, r.Rows[3].ID}}}
	r.Rows[2].Enable = false
	r.Rows[3].Enable = false
	if boxConfig(profile, r.Rows) != nil {
		t.Fatal("paused listeners still bind")
	}
	r.Rows[2].Enable = true
	r.Rows[3].Enable = true
	data := boxConfig(profile, r.Rows)
	var cfg struct {
		Inbounds []struct {
			Type string
			Port int `json:"listen_port"`
		}
	}
	if json.Unmarshal(data, &cfg) != nil || len(cfg.Inbounds) != 2 || cfg.Inbounds[0].Type != "trojan" || cfg.Inbounds[0].Port != 30002 || cfg.Inbounds[1].Type != "hysteria2" {
		t.Fatal("incorrect assignments")
	}
}

func TestBoxRegistryPersistence(t *testing.T) {
	t.Setenv("XUI_DB_TYPE", "sqlite")
	if err := database.InitDB(filepath.Join(t.TempDir(), "panel.db")); err != nil {
		t.Fatal(err)
	}
	reg, err := readBoxRegistry()
	if err != nil || len(reg.Rows) != 2 {
		t.Fatal("missing legacy inbounds", err)
	}
	for _, port := range []int{23421, 23422} {
		if err = reg.add("AnyTLS", "custom", port); err != nil {
			t.Fatal(err)
		}
		if err = saveBoxRegistry(reg); err != nil {
			t.Fatal(err)
		}
	}
	got, err := readBoxRegistry()
	if err != nil || len(got.Rows) != 4 || got.Rows[3].Port != 23422 || got.Next != reg.Next {
		t.Fatal("persistence failed", err)
	}
}

func TestTUICCredentialMatchesProfile(t *testing.T) {
	reg := initialBox()
	if err := reg.add("TUIC", "test", 35241); err != nil {
		t.Fatal(err)
	}
	p := model.VPNAccess{Login: "vu123", Password: "test", WorkerKey: "not-public", Inbounds: []int{reg.Rows[2].ID}}
	var config struct {
		Inbounds []struct {
			Type  string
			Users []map[string]string
		}
	}
	var profile map[string]any
	raw, err := json.Marshal(publicAccess(p))
	if err != nil || json.Unmarshal(raw, &profile) != nil || json.Unmarshal(boxConfig([]model.VPNAccess{p}, reg.Rows), &config) != nil || len(config.Inbounds) != 1 || len(config.Inbounds[0].Users) != 1 {
		t.Fatal("invalid configuration")
	}
	u := config.Inbounds[0].Users[0]
	if config.Inbounds[0].Type != "tuic" || u["uuid"] == "" || u["uuid"] != profile["tuicId"] || u["name"] != p.Login || u["uuid"] == tuicID("vu456") || profile["WorkerKey"] != nil {
		t.Fatal("invalid TUIC identity")
	}
}

func TestNativeAssignmentIsolation(t *testing.T) {
	r := initialBox()
	if err := r.add("Mieru", "test", 41234); err != nil {
		t.Fatal(err)
	}
	if err := r.add("Mieru", "second", 41235); err == nil {
		t.Fatal("duplicate independent listener")
	}
	row := r.Rows[2]
	profiles := []model.VPNAccess{{Login: "one", Password: "a", Inbounds: []int{row.ID}}, {Login: "two", Password: "b", Inbounds: []int{anyID}}}
	files, err := nativeFiles(row, profiles)
	var cfg struct {
		Users        []struct{ Name string }
		PortBindings []struct{ Port int }
	}
	if err != nil || json.Unmarshal(files["mita.json"], &cfg) != nil || len(cfg.Users) != 1 || cfg.Users[0].Name != "one" || len(cfg.PortBindings) != 2 {
		t.Fatal("incorrect Mieru config")
	}
	if boxConfig(profiles[:1], r.Rows) != nil {
		t.Fatal("native listener sent to sing-box")
	}
	row.Enable = false
	if f, err := nativeFiles(row, profiles); err != nil || f != nil {
		t.Fatal("disabled listener")
	}
}

func TestBoxSource(t *testing.T) {
	v, ok := boxSource("live>>>account>>>naive-2147483647>>>2001:db8::1", 12)
	if !ok || v.ID != naiveID || v.Login != "account" || v.IP != "2001:db8::1" {
		t.Fatal(v)
	}
	for _, name := range []string{"user>>>account>>>traffic>>>uplink", "live>>>account>>>tuic-2>>>192.0.2.1"} {
		if _, ok := boxSource(name, 12); ok {
			t.Fatal(name)
		}
	}
}
