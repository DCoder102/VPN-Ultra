package ultra

import (
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
	"path/filepath"
	"testing"
	"time"
)

func TestDeviceMeter(t *testing.T) {
	t.Setenv("XUI_DB_TYPE", "sqlite")
	if err := database.InitDB(filepath.Join(t.TempDir(), "meter.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	r := model.ClientRecord{Email: "lab", Enable: true, LimitIP: 1, TotalGB: 100, CreatedAt: time.Now().UnixMilli()}
	if e := db.Create(&r).Error; e != nil {
		t.Fatal(e)
	}
	if e := db.Create(&xray.ClientTraffic{Email: r.Email, Enable: true, Up: 20}).Error; e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"headscale", "nebula"} {
		if e := db.Create(&model.DeviceMeter{ID: id, ClientID: r.Id, Created: r.CreatedAt, TokenHash: id}).Error; e != nil {
			t.Fatal(e)
		}
	}
	check := func(id, ip string, seq, up int64, want bool) {
		t.Helper()
		got, e := recordDevice(db, id, ip, deviceReading{seq, up, 0})
		if e != nil || got != want {
			t.Fatal(id, seq, got, e)
		}
	}
	check("nebula", "192.0.2.1", 1, 15, true)
	check("headscale", "192.0.2.2", 1, 5, false)
	check("headscale", "192.0.2.1", 2, 5, true)
	if _, e := recordDevice(db, "nebula", "192.0.2.1", deviceReading{1, 15, 0}); e == nil {
		t.Fatal("replay")
	}
	ObserveCoreSources(map[string]map[string]int64{"lab": {"192.0.2.3": 1}})
	defer ObserveCoreSources(nil)
	check("nebula", "192.0.2.1", 2, 20, false)
	ObserveCoreSources(nil)
	check("nebula", "192.0.2.1", 3, 74, true)
	check("nebula", "192.0.2.1", 4, 75, false)
	check("headscale", "192.0.2.1", 3, 5, false)
	if e := db.Exec("UPDATE client_traffics SET up=0,down=0 WHERE email=?", r.Email).Error; e != nil {
		t.Fatal(e)
	}
	check("nebula", "192.0.2.1", 5, 75, true)
	var row xray.ClientTraffic
	if e := db.Where("email=?", r.Email).First(&row).Error; e != nil || row.Up != 0 {
		t.Fatal(e, row.Up)
	}
}
