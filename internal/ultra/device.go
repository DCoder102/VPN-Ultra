package ultra

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

func tokenHash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func devices(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	db := database.GetDB()
	var r model.ClientRecord
	if db.Where("email=?", c.PostForm("email")).First(&r).Error != nil || c.Request.Method != "POST" {
		c.Status(400)
		return
	}
	scope := db.Where("client_id=? AND created=?", r.Id, r.CreatedAt)
	switch c.PostForm("action") {
	case "list":
		var rows []model.DeviceMeter
		if scope.Find(&rows).Error != nil {
			c.Status(500)
			return
		}
		c.JSON(200, gin.H{"success": true, "obj": rows})
	case "remove":
		result := scope.Where("id=?", c.PostForm("id")).Delete(&model.DeviceMeter{})
		if result.Error != nil || result.RowsAffected != 1 {
			c.Status(404)
			return
		}
		c.JSON(200, gin.H{"success": true})
	case "add":
		if c.Request.TLS == nil {
			c.Status(403)
			return
		}
		net, name := c.PostForm("network"), strings.TrimSpace(c.PostForm("device"))
		if (net != "nebula" && net != "headscale") || name == "" || len(name) > 80 {
			c.Status(400)
			return
		}
		token := randomHex(32)
		dev := model.DeviceMeter{ID: randomHex(16), TokenHash: tokenHash(token), ClientID: r.Id, Created: r.CreatedAt, Network: net, Device: name}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("email=?", r.Email).FirstOrCreate(&xray.ClientTraffic{Email: r.Email, Enable: r.Enable, Total: r.TotalGB, ExpiryTime: r.ExpiryTime}).Error; err != nil {
				return err
			}
			return tx.Create(&dev).Error
		})
		if err != nil {
			c.Status(500)
			return
		}
		c.JSON(200, gin.H{"success": true, "obj": gin.H{"id": dev.ID, "token": token}})
	default:
		c.Status(400)
	}
}

var observedCore struct {
	sync.RWMutex
	when    int64
	byEmail map[string]map[string]bool
}

func ObserveCoreSources(observed map[string]map[string]int64) {
	next := map[string]map[string]bool{}
	for name, ips := range observed {
		next[name] = map[string]bool{}
		for raw := range ips {
			if ip, e := netip.ParseAddr(raw); e == nil {
				next[name][ip.Unmap().String()] = true
			}
		}
	}
	observedCore.Lock()
	defer observedCore.Unlock()
	observedCore.byEmail = next
	observedCore.when = time.Now().Unix()
}

type deviceReading struct{ Seq, Up, Down int64 }

func DeviceReport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	h := c.GetHeader("Authorization")
	if c.Request.TLS == nil || !strings.HasPrefix(h, "Bearer ") || len(h) != 71 {
		c.Status(401)
		return
	}
	var v deviceReading
	if json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048)).Decode(&v) != nil || v.Seq <= 0 || v.Up < 0 || v.Down < 0 || v.Up > 1<<60 || v.Down > 1<<60 {
		c.Status(400)
		return
	}
	peer, e := netip.ParseAddrPort(c.Request.RemoteAddr)
	if e != nil {
		c.Status(400)
		return
	}
	allow, err := recordDevice(database.GetDB(), tokenHash(h[7:]), peer.Addr().Unmap().String(), v)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(403)
		} else {
			c.Status(409)
		}
		return
	}
	c.JSON(200, gin.H{"allow": allow, "seq": v.Seq})
}

func recordDevice(db *gorm.DB, hash, ip string, v deviceReading) (bool, error) {
	var allowed bool
	err := db.Transaction(func(tx *gorm.DB) error {
		var d model.DeviceMeter
		if e := tx.Where("token_hash=?", hash).First(&d).Error; e != nil {
			return e
		}
		var r model.ClientRecord
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND created_at=?", d.ClientID, d.Created).First(&r).Error; e != nil {
			return e
		}
		if v.Seq <= d.Seq || v.Up < d.Up || v.Down < d.Down {
			return gorm.ErrInvalidData
		}
		upd := tx.Model(&model.DeviceMeter{}).Where("id=? AND seq=?", d.ID, d.Seq).UpdateColumns(map[string]any{"seq": v.Seq, "up": v.Up, "down": v.Down})
		if upd.Error != nil || upd.RowsAffected != 1 {
			return gorm.ErrInvalidTransaction
		}
		t := tx.Model(&xray.ClientTraffic{}).Where("email=?", r.Email).UpdateColumns(map[string]any{"up": gorm.Expr("up+?", v.Up-d.Up), "down": gorm.Expr("down+?", v.Down-d.Down)})
		if t.Error != nil || t.RowsAffected != 1 {
			return gorm.ErrInvalidTransaction
		}
		now := time.Now().Unix()
		allowed = active(&r) && withinQuota(tx, &r)
		if allowed && r.LimitIP > 0 {
			var recent []string
			if e := tx.Model(&model.DeviceMeter{}).Where("client_id=? AND created=? AND id<>? AND seen>? AND ip<>?", r.Id, d.Created, d.ID, now-15, "").Pluck("ip", &recent).Error; e != nil {
				return e
			}
			seen := map[string]bool{ip: true}
			for _, a := range recent {
				seen[a] = true
			}
			observedCore.RLock()
			if observedCore.when > now-25 {
				for a := range observedCore.byEmail[r.Email] {
					seen[a] = true
				}
			}
			observedCore.RUnlock()
			allowed = len(seen) <= r.LimitIP
		}
		if !allowed {
			now = 0
		}
		return tx.Model(&d).UpdateColumns(map[string]any{"ip": ip, "seen": now}).Error
	})
	return allowed, err
}
