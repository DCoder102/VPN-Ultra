package ultra

import (
	"context"
	"database/sql"
	"strings"
	"time"

	stats "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

type bytesUsed struct{ up, down int64 }

func difference(current, last int64) int64 {
	if current < last {
		return current
	}
	return current - last
}

func readVPN() map[string]bytesUsed {
	out := map[string]bytesUsed{}
	db, err := sql.Open("sqlite3", "file:/run/vpn-ultra/vpn-ui.db?mode=ro&_busy_timeout=1000")
	if err != nil {
		return out
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "SELECT email,up,down FROM client_traffics")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var login string
		var v bytesUsed
		if rows.Scan(&login, &v.up, &v.down) == nil && v.up >= 0 && v.down >= 0 {
			out[login] = v
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

func boxStats() []*stats.Stat {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := grpc.NewClient("127.0.0.1:19867", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil
	}
	defer conn.Close()
	var reply stats.QueryStatsResponse
	if err = conn.Invoke(ctx, "/v2ray.core.app.stats.command.StatsService/QueryStats", &stats.QueryStatsRequest{}, &reply); err != nil {
		logger.Warning("sing-box statistics unavailable")
		return nil
	}
	return reply.Stat
}
func readBox(n *nativeSample) map[string]bytesUsed {
	const unit = "vpn-ultra-sing-box.service"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	before := invocation(ctx, unit)
	stats := boxStats()
	if after := invocation(ctx, unit); before != after {
		return nil
	}
	n.boxEpoch = before
	out := map[string]bytesUsed{}
	for _, s := range stats {
		parts := strings.Split(s.Name, ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" || s.Value < 0 {
			continue
		}
		v := out[parts[1]]
		switch parts[3] {
		case "uplink":
			v.up = s.Value
		case "downlink":
			v.down = s.Value
		default:
			continue
		}
		out[parts[1]] = v
	}
	return out
}

// Store the cursor and increments together. A panel reset clears the invoice
// period while leaving cursors intact, so old bytes are never imported again.
func mergeUsage(db *gorm.DB, p model.VPNAccess, email string, vpn, box map[string]bytesUsed, samples ...nativeSample) error {
	var n nativeSample
	if len(samples) > 0 {
		n = samples[0]
	}
	m0, t0 := bytesUsed{p.MieruUp, p.MieruDown}, bytesUsed{p.TrustUp, p.TrustDown}
	m, t := m0, t0
	soft0 := bytesUsed{p.SoftUp, p.SoftDown}
	soft := soft0
	if value, ok := n.soft[p.Login]; ok {
		soft = value
	} else if n.soft != nil {
		soft = bytesUsed{}
	}
	epoch := p.TrustEpoch
	if val, ok := n.mieru[p.Login]; ok {
		m = val
	}
	if val, ok := n.trust[p.Login]; ok {
		t = val
		epoch = n.epoch
		if epoch != p.TrustEpoch {
			t0 = bytesUsed{}
		}
	}

	v, ok := vpn[p.Login]
	if !ok {
		v = bytesUsed{p.VPNUp, p.VPNDown}
	}
	boxEpoch := p.BoxEpoch
	bu, bd := p.BoxUp, p.BoxDown
	b, ok := box[p.Login]
	if ok && n.boxEpoch != "" {
		if boxEpoch != "" && boxEpoch != n.boxEpoch {
			bu, bd = 0, 0
		}
		boxEpoch = n.boxEpoch
	}
	if ok && boxEpoch != "" && n.boxEpoch == "" {
		ok = false
	}
	if !ok {
		b = bytesUsed{p.BoxUp, p.BoxDown}
	}
	up := difference(v.up, p.VPNUp) + difference(b.up, bu)
	down := difference(v.down, p.VPNDown) + difference(b.down, bd)
	up += difference(soft.up, soft0.up)
	down += difference(soft.down, soft0.down)
	up += difference(m.up, m0.up) + difference(t.up, t0.up)
	down += difference(m.down, m0.down) + difference(t.down, t0.down)
	if soft == soft0 && boxEpoch == p.BoxEpoch && m == m0 && t == t0 && epoch == p.TrustEpoch && v == (bytesUsed{p.VPNUp, p.VPNDown}) && b == (bytesUsed{p.BoxUp, p.BoxDown}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.VPNAccess{}).Where("client_id=? AND worker_key=? AND meter_revision=?", p.ClientID, p.WorkerKey, p.MeterRevision).UpdateColumns(map[string]any{"soft_up": soft.up, "soft_down": soft.down, "box_epoch": boxEpoch, "mieru_up": m.up, "mieru_down": m.down, "trust_up": t.up, "trust_down": t.down, "trust_epoch": epoch, "vpn_up": v.up, "vpn_down": v.down, "box_up": b.up, "box_down": b.down, "meter_revision": p.MeterRevision + 1})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrInvalidTransaction
		}
		res = tx.Model(&xray.ClientTraffic{}).Where("email=?", email).UpdateColumns(map[string]any{"up": gorm.Expr("up + ?", up), "down": gorm.Expr("down + ?", down)})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}
