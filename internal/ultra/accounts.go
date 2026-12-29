package ultra

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

type accessState struct {
	IDs            string
	Enabled        bool
	Expires, Bytes int64
	Limit          int
}

var accounts = struct {
	sync.Mutex
	applied map[string]accessState
}{applied: make(map[string]accessState)}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func active(r *model.ClientRecord) bool {
	return r.Enable && (r.ExpiryTime <= 0 || r.ExpiryTime > time.Now().UnixMilli())
}

func clientState(p model.VPNAccess, r *model.ClientRecord) accessState {
	b, _ := json.Marshal(p.Inbounds)
	return accessState{string(b), active(r), r.ExpiryTime, r.TotalGB, r.LimitIP}
}

// Save only via an authenticated panel route. Credentials and private profile
// keys are generated here, never accepted from an inbound editor or a URL.
func access(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	db := database.GetDB()
	if db == nil {
		c.AbortWithStatus(503)
		return
	}
	reply := func(v any, err error) {
		msg := ""
		if err != nil {
			msg = err.Error()
			v = nil
		}
		c.JSON(200, gin.H{"success": err == nil, "msg": msg, "obj": v})
	}
	email := c.Query("email")
	if c.Request.Method == http.MethodPost {
		email = c.PostForm("email")
	}
	if email == "" {
		reply(nil, errors.New("missing client"))
		return
	}
	accounts.Lock()
	defer accounts.Unlock()
	var r model.ClientRecord
	if err := db.Where("email = ?", email).First(&r).Error; err != nil {
		reply(nil, errors.New("client not found"))
		return
	}
	var p model.VPNAccess
	err := db.First(&p, "client_id = ?", r.Id).Error
	fresh := errors.Is(err, gorm.ErrRecordNotFound)
	if !fresh && err != nil {
		reply(nil, err)
		return
	}
	if !fresh && p.Created != r.CreatedAt {
		reply(nil, errors.New("stale client identity, retry after reconciliation"))
		return
	}
	if c.Request.Method == http.MethodGet {
		if fresh {
			p = model.VPNAccess{ClientID: r.Id, Inbounds: []int{}}
		}
		reply(publicAccess(p), nil)
		return
	}
	var ids []int
	if len(c.PostForm("ids")) > 16000 || json.Unmarshal([]byte(c.PostForm("ids")), &ids) != nil || ids == nil || len(ids) > 512 {
		reply(nil, errors.New("invalid VPN selection"))
		return
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 0 && ids[0] <= 0 {
		reply(nil, errors.New("invalid VPN inbound"))
		return
	}
	if err := checkBox(ids); err != nil {
		reply(nil, err)
		return
	}
	if fresh && len(ids) == 0 {
		reply(nil, nil)
		return
	}
	if fresh {
		p = model.VPNAccess{ClientID: r.Id, Created: r.CreatedAt, Login: "vu" + randomHex(7), Password: randomHex(16), WorkerKey: randomHex(16)}
	}
	if !fresh {
		native := readNative()
		var box map[string]bytesUsed
		if boxReady() {
			box = readBox(&native)
		}
		if err := mergeUsage(db, p, r.Email, readVPN(), box, native); err != nil {
			reply(nil, err)
			return
		}
		if err := db.First(&p, "client_id = ?", r.Id).Error; err != nil {
			reply(nil, err)
			return
		}
	}
	if r.TotalGB > 0 {
		if err := db.Where("email = ?", r.Email).FirstOrCreate(&xray.ClientTraffic{Email: r.Email, Enable: r.Enable, ExpiryTime: r.ExpiryTime, Total: r.TotalGB}).Error; err != nil {
			reply(nil, err)
			return
		}
		if !withinQuota(db, &r) {
			r.Enable = false
		}
	}
	prev := p
	p.Inbounds = ids
	if err := apply(c.Request.Context(), p, &r); err != nil {
		// A transport failure can occur after the worker committed. Reassert
		// the previous selection and invalidate its cached generation.
		undo(prev, &r)
		reply(nil, err)
		return
	}
	if len(ids) == 0 {
		err = db.Delete(&p).Error
	} else {
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Save(&p).Error; err != nil {
				return err
			}
			return tx.Where("email = ?", r.Email).FirstOrCreate(&xray.ClientTraffic{Email: r.Email, Enable: r.Enable, ExpiryTime: r.ExpiryTime, Total: r.TotalGB}).Error
		})
	}
	if err != nil {
		undo(prev, &r)
		reply(nil, err)
		return
	}
	if len(ids) == 0 {
		delete(accounts.applied, p.WorkerKey)
	} else {
		accounts.applied[p.WorkerKey] = clientState(p, &r)
	}
	reply(publicAccess(p), nil)
}

func undo(p model.VPNAccess, r *model.ClientRecord) {
	delete(accounts.applied, p.WorkerKey)
	if err := apply(context.Background(), p, r); err != nil {
		logger.Warning("VPN access rollback failed for client ", p.ClientID)
	}
}

func apply(ctx context.Context, p model.VPNAccess, r *model.ClientRecord) error {
	p.Inbounds = slices.DeleteFunc(slices.Clone(p.Inbounds), boxID)
	data := map[string]any{"email": p.Login, "vpnUsername": p.Login, "password": p.Password, "enable": active(r) && len(p.Inbounds) > 0, "subId": p.WorkerKey, "expiryTime": r.ExpiryTime, "limitIp": r.LimitIP, "totalGB": 0}
	b, _ := json.Marshal(map[string]any{"clients": []any{data}})
	form := url.Values{"settings": {string(b)}}
	for _, id := range p.Inbounds {
		form.Add("inboundIds", strconv.Itoa(id))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://worker/account", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("VPN service unavailable")
	}
	defer res.Body.Close()
	var reply struct {
		Success bool
		Msg     string
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&reply) != nil {
		return errors.New("invalid VPN service response")
	}
	if !reply.Success {
		return fmt.Errorf("VPN access: %s", reply.Msg)
	}
	return nil
}

// Reconcile account edits from any source, including bulk, CLI and bot
// operations. Orphaned access is revoked before its database row is removed.
func SyncClients() {
	db := database.GetDB()
	if db == nil || !accounts.TryLock() {
		return
	}
	defer accounts.Unlock()
	var ps []model.VPNAccess
	if db.Order("client_id").Find(&ps).Error != nil {
		return
	}
	if len(ps) == 0 {
		syncBox(nil)
		return
	}
	var clients []model.ClientRecord
	if db.Table("clients").Select("clients.id,clients.email,clients.enable,clients.created_at,clients.limit_ip,clients.total_gb,clients.expiry_time").Joins("JOIN vpn_access ON clients.id=vpn_access.client_id").Scan(&clients).Error != nil {
		return
	}
	known := map[int]model.ClientRecord{}
	for _, r := range clients {
		known[r.Id] = r
	}
	vpn := readVPN()
	native := readNative()
	var box map[string]bytesUsed
	if boxReady() {
		box = readBox(&native)
	}
	var allowed []model.VPNAccess
	for _, p := range ps {
		r, ok := known[p.ClientID]
		gone := !ok || r.CreatedAt != p.Created
		if !gone {
			if err := mergeUsage(db, p, r.Email, vpn, box, native); err != nil {
				logger.Warning("traffic sync pending for client ", r.Id)
				if r.TotalGB > 0 {
					r.Enable = false
				}
			}
			if !withinQuota(db, &r) {
				r.Enable = false
			}
			if active(&r) {
				allowed = append(allowed, p)
			}
		}
		if gone {
			p.Inbounds = nil
			r.Enable = false
		}
		state := clientState(p, &r)
		if old, ok := accounts.applied[p.WorkerKey]; !gone && ok && old == state {
			continue
		}
		if err := apply(context.Background(), p, &r); err != nil {
			logger.Warning("pending VPN access sync for client ", p.ClientID)
			continue
		}
		if gone {
			db.Delete(&p)
			delete(accounts.applied, p.WorkerKey)
		} else {
			accounts.applied[p.WorkerKey] = state
		}
	}
	syncBox(allowed)
}

func withinQuota(db *gorm.DB, r *model.ClientRecord) bool {
	if r.TotalGB <= 0 {
		return true
	}
	var t xray.ClientTraffic
	return db.Select("up,down").Where("email=?", r.Email).First(&t).Error == nil && t.Up < r.TotalGB && t.Down < r.TotalGB-t.Up
}

// Resolve a subscription only through a live primary client. The internal
// key cannot be used directly on the public subscription listener.
func AccessForSub(sub string) (model.VPNAccess, string, bool) {
	db := database.GetDB()
	if db == nil || sub == "" {
		return model.VPNAccess{}, "", false
	}
	var rows []model.ClientRecord
	if db.Select("id,email,enable,created_at,expiry_time,total_gb").Where("sub_id = ?", sub).Limit(2).Find(&rows).Error != nil || len(rows) != 1 || !active(&rows[0]) || !withinQuota(db, &rows[0]) {
		return model.VPNAccess{}, "", false
	}
	var p model.VPNAccess
	if db.Where("client_id = ?", rows[0].Id).Limit(1).Find(&p).Error != nil || p.Created != rows[0].CreatedAt || len(p.Inbounds) == 0 || !tokenPattern.MatchString(p.WorkerKey) {
		return model.VPNAccess{}, "", false
	}
	return p, rows[0].Email, true
}

func ProfileLinks(p model.VPNAccess, host string) []string {
	if !tokenPattern.MatchString(p.WorkerKey) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://worker/sub/"+p.WorkerKey+"?format=raw", nil)
	req.Host = host
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil
	}
	body, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil
	}
	return importableLinks(string(body))
}

func importableLinks(body string) []string {
	var links []string
	seen := map[string]bool{}
	for _, v := range strings.Split(body, "\n") {
		v = strings.TrimSpace(v)
		u, err := url.Parse(v)
		if err != nil || u.Host == "" || seen[v] {
			continue
		}
		// The protocol worker never owns actual Trojan listeners. Its legacy
		// connection cards put credentials in the fragment of a fake proxy.
		switch u.Scheme {
		case "wireguard", "wg", "ssh", "tg", "https", "amneziawg", "awg":
		default:
			continue
		}
		if u.Scheme == "https" && u.Host != "t.me" {
			continue
		}
		seen[v] = true
		links = append(links, v)
	}
	return links
}

// CreateVPNOnly allows a primary account to start on VPNs and attach Xray
// inbounds later. No SQL write transaction spans the local socket call.
func CreateVPNOnly(ctx context.Context, r *model.ClientRecord, ids []int) error {
	if err := checkBox(ids); err != nil {
		return err
	}
	if len(ids) == 0 || len(ids) > 512 {
		return errors.New("invalid VPN selection")
	}
	slices.Sort(ids)
	if ids[0] < 1 {
		return errors.New("invalid VPN inbound")
	}
	accounts.Lock()
	defer accounts.Unlock()
	p := model.VPNAccess{Created: r.CreatedAt, Login: "vu" + randomHex(7), Password: randomHex(16), WorkerKey: randomHex(16), Inbounds: slices.Compact(ids)}
	if err := apply(ctx, p, r); err != nil {
		p.Inbounds = nil
		undo(p, r)
		return err
	}
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		enabled := r.Enable
		if err := tx.Create(r).Error; err != nil {
			return err
		}
		if !enabled {
			if err := tx.Model(r).Update("enable", false).Error; err != nil {
				return err
			}
			r.Enable = false
		}
		p.ClientID = r.Id
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		return tx.Create(&xray.ClientTraffic{Email: r.Email, Enable: enabled, ExpiryTime: r.ExpiryTime, Total: r.TotalGB}).Error
	})
	if err != nil {
		p.Inbounds = nil
		undo(p, r)
		return err
	}
	accounts.applied[p.WorkerKey] = clientState(p, r)
	return nil
}
