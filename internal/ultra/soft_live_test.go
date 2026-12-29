package ultra

import (
	"context"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSoftLiveQuota(t *testing.T) {
	if os.Getenv("VU_ISOLATED_SOFT_TEST") != "1" {
		t.Skip()
	}
	here, e := os.Readlink("/proc/self/ns/net")
	host, err := os.Readlink("/proc/1/ns/net")
	if e != nil || err != nil || here == host {
		t.Fatal("requires isolated network")
	}
	port, _ := strconv.Atoi(os.Getenv("VU_TEST_PORT"))
	a, err := newSoftAPI(softRoot, port)
	if err != nil {
		t.Fatal(err)
	}
	defer a.client.CloseIdleConnections()
	t.Setenv("XUI_DB_TYPE", "sqlite")
	if err := database.InitDB(filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	check := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	r := model.ClientRecord{Email: "lab", Enable: true, LimitIP: 1, CreatedAt: time.Now().UnixMilli()}
	check(db.Create(&r).Error)
	p := model.VPNAccess{ClientID: r.Id, Created: r.CreatedAt, Login: "vucheck", Inbounds: []int{softID}, WorkerKey: "test"}
	check(db.Create(&p).Error)
	check(db.Create(&xray.ClientTraffic{Email: r.Email, Enable: true, Up: 20}).Error)
	ctx := context.Background()
	var n nativeSample
	check(a.snapshot(ctx, &n))
	lastNative.Store(&n)
	ips := LiveClientIPs()[r.Email]
	if len(ips) != 2 {
		t.Fatal("expected 2 IPs", len(ips))
	}
	if len(ips) > r.LimitIP {
		DisconnectSoftIPs(r.Email, []model.ClientIpEntry{{IP: "192.0.2.2"}})
	}
	time.Sleep(time.Second)
	var left nativeSample
	check(a.snapshot(ctx, &left))
	if len(left.sources) != 1 || left.sources[0].IP != "192.0.2.1" {
		t.Fatal("selective disconnect", len(left.sources))
	}
	b := left.soft[p.Login]
	total := b.up + b.down
	if total == 0 {
		t.Fatal("empty traffic")
	}
	check(mergeUsage(db, p, r.Email, nil, nil, left))
	check(db.First(&p).Error)
	check(mergeUsage(db, p, r.Email, nil, nil, left))
	r.TotalGB = total + 21
	if !withinQuota(db, &r) {
		t.Fatal("double charge")
	}
	r.TotalGB--
	if withinQuota(db, &r) {
		t.Fatal("quota missed")
	}
	check(a.reconcile(ctx, nil))
	time.Sleep(time.Second)
	var end nativeSample
	check(a.snapshot(ctx, &end))
	if len(end.sources) != 0 || len(end.soft) != 0 {
		t.Fatal("access remains")
	}
	t.Log("verified 2 -> 1 -> 0, bytes", total)
}
