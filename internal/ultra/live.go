package ultra

import (
	"context"
	"encoding/json"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

type observation struct {
	ID        int
	Login, IP string
	Seen      int64
}

func LiveClientIPs() map[string]map[string]int64 {
	db := database.GetDB()
	if db == nil || !db.Migrator().HasTable(&model.VPNAccess{}) {
		return nil
	}
	var rows []struct {
		Login, Email string
		Inbounds     []int `gorm:"serializer:json"`
	}
	now := time.Now()
	if db.Table("vpn_access AS v").Joins("JOIN clients AS c ON c.id=v.client_id AND c.created_at=v.created").Select("v.login,c.email,v.inbounds").Where("c.enable=? AND (c.expiry_time<=0 OR c.expiry_time>?)", true, now.UnixMilli()).Find(&rows).Error != nil || len(rows) == 0 {
		return nil
	}
	sources := workerIPs()
	if n := lastNative.Load(); n != nil {
		sources = append(sources, n.sources...)
	}
	if boxReady() {
		for _, gauge := range boxStats() {
			if gauge.Value <= 0 {
				continue
			}
			if source, ok := boxSource(gauge.Name, now.Unix()); ok {
				sources = append(sources, source)
			}
		}
	}
	index := map[string]int{}
	for i, r := range rows {
		index[r.Login] = i
	}
	out := map[string]map[string]int64{}
	for _, s := range sources {
		i, ok := index[s.Login]
		if !ok || s.ID <= 0 || !slices.Contains(rows[i].Inbounds, s.ID) || s.Seen < now.Unix()-25 || s.Seen > time.Now().Unix() {
			continue
		}
		a, err := netip.ParseAddr(s.IP)
		a = a.Unmap()
		if err != nil || !a.IsGlobalUnicast() || a.IsPrivate() || a.Zone() != "" {
			continue
		}
		email := rows[i].Email
		if out[email] == nil {
			out[email] = map[string]int64{}
		}
		out[email][a.String()] = max(out[email][a.String()], s.Seen)
	}
	return out
}

func workerIPs() []observation {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://worker/live-ips", nil)
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var sources []observation
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&sources) != nil {
		return nil
	}

	return slices.DeleteFunc(sources, func(s observation) bool { return boxID(s.ID) })
}

func boxSource(name string, now int64) (observation, bool) {
	parts := strings.Split(name, ">>>")
	if len(parts) != 4 || parts[0] != "live" || parts[1] == "" {
		return observation{}, false
	}
	i := strings.LastIndexByte(parts[2], '-')
	if i <= 0 {
		return observation{}, false
	}
	id, err := strconv.Atoi(parts[2][i+1:])
	if err != nil || !boxID(id) {
		return observation{}, false
	}
	return observation{id, parts[1], parts[3], now}, true
}
