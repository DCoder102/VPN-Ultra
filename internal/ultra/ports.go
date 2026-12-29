package ultra

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func boxPort(port int) bool {
	if port == 19869 {
		return true
	}
	if port == 19867 && boxReady() {
		return true
	}
	reg, err := readBoxRegistry()
	if err != nil {
		return true
	}
	for _, row := range reg.Rows {
		if row.Enable && row.Port == port && listenerReady(row.Protocol) {
			return true
		}
	}
	return false
}

// ReservedPort includes enabled, local listeners even while a daemon is restarting.
func ReservedPort(ctx context.Context, port int, ignoreID int, ignoreBox bool) (string, error) {
	if port <= 0 {
		return "", nil
	}
	if !ignoreBox && (boxReady() || nativeReady("mieru") || nativeReady("trusttunnel")) && boxPort(port) {
		return "VPN Ultra", nil
	}
	for _, id := range []string{"headscale", "nebula", "softether"} {
		if _, err := os.Stat("/etc/systemd/system/vpn-ultra-" + id + ".service"); err != nil {
			continue
		}
		if data, err := os.ReadFile("/etc/vpn-ultra/" + id + "/listener.port"); err == nil && strings.TrimSpace(string(data)) == strconv.Itoa(port) {
			return id, nil
		}
	}
	const path = "/run/vpn-ultra/vpn-ui.db"
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro&_busy_timeout=1500")
	if err != nil {
		return "", err
	}
	defer db.Close()
	var protocol string
	err = db.QueryRowContext(ctx, "SELECT protocol FROM inbounds WHERE enable=1 AND port=? AND id<>? AND protocol<>'gre' LIMIT 1", port, ignoreID).Scan(&protocol)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return protocol, err
}

func checkListener(ctx context.Context, port, ignoreID int, ignoreBox bool) error {
	if port < 1 || port > 65535 {
		return errors.New("invalid listener port")
	}
	owner, err := ReservedPort(ctx, port, ignoreID, ignoreBox)
	if err != nil {
		return errors.New("cannot verify VPN port reservations")
	}
	if owner != "" {
		return fmt.Errorf("port %d is reserved by %s", port, owner)
	}
	db := database.GetDB().WithContext(ctx)
	var count int64
	if err = db.Model(&model.Inbound{}).Where("node_id IS NULL AND enable = ? AND port = ?", true, port).Count(&count).Error; err != nil {
		return errors.New("cannot verify Xray ports")
	}
	if count > 0 {
		return fmt.Errorf("port %d is reserved by Xray", port)
	}
	var settings []model.Setting
	if err = db.Where("key IN ?", []string{"webPort", "subPort"}).Find(&settings).Error; err != nil {
		return errors.New("cannot verify panel ports")
	}
	ports := map[string]int{"webPort": 2053, "subPort": 2096}
	for _, s := range settings {
		if n, e := strconv.Atoi(s.Value); e == nil {
			ports[s.Key] = n
		}
	}
	for key, n := range ports {
		if n == port {
			return fmt.Errorf("port %d is reserved by %s", port, key)
		}
	}
	return nil
}
