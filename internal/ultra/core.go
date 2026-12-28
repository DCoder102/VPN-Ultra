package ultra

import (
	"bytes"
	"context"
	"crypto/tls"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

var coreMu sync.Mutex

func panelPair() (string, string, bool) {
	var settings []model.Setting
	if database.GetDB().Where("key IN ?", []string{"webCertFile", "webKeyFile"}).Find(&settings).Error != nil {
		return "", "", false
	}
	var cert, key string
	for _, s := range settings {
		if s.Key == "webCertFile" {
			cert = s.Value
		} else {
			key = s.Value
		}
	}
	if !filepath.IsAbs(cert) || !filepath.IsAbs(key) {
		return "", "", false
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	return cert, key, err == nil && pair.Leaf != nil && time.Now().Before(pair.Leaf.NotAfter) && time.Now().After(pair.Leaf.NotBefore)
}

func coreAction(c *gin.Context, op string) {
	c.Header("Cache-Control", "no-store")
	coreMu.Lock()
	defer coreMu.Unlock()
	if op == "/sing-box/inbounds" {
		boxListeners(c)
		return
	}
	cert, key, ok := panelPair()
	if c.Request.Method == http.MethodGet && op == "/sing-box/status" {
		_, err := os.Stat("/usr/local/bin/vpn-ultra-sing-box")
		_, bundleErr := os.Stat("/usr/local/x-ui/sing-box-core")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		running := exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "vpn-ultra-sing-box.service").Run() == nil
		c.JSON(http.StatusOK, gin.H{"success": true, "obj": gin.H{"mieru": nativeReady("mieru"), "trusttunnel": nativeReady("trusttunnel"), "installed": err == nil, "enabled": boxReady(), "running": running, "certificate": ok, "bundled": bundleErr == nil}})
		return
	}
	action := strings.TrimPrefix(op, "/sing-box/")
	args := []string{"--quiet", "--wait", "--collect", "--unit=vpn-ultra-box-action", "--", "/bin/bash", "/usr/local/x-ui/sing-box.sh", action}
	switch action {
	case "install":
		if !ok {
			c.JSON(http.StatusOK, gin.H{"success": false, "msg": "Configure a valid panel TLS certificate first"})
			return
		}
		if _, err := os.Stat("/usr/local/x-ui/sing-box-core"); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "msg": "Install the full VPN Ultra bundle first"})
			return
		}
		args = append(args, cert, key)
	case "disable", "enable", "remove":
	default:
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if c.Request.Method != http.MethodPost {
		c.AbortWithStatus(http.StatusMethodNotAllowed)
		return
	}
	if action == "enable" || action == "install" {
		reg, err := readBoxRegistry()
		if err != nil {
			c.JSON(200, gin.H{"success": false, "msg": "Cannot load sing-box listeners"})
			return
		}
		ports := []int{19867}
		for _, row := range reg.Rows {
			if row.Enable && nativeID(row.Protocol) == "" {
				ports = append(ports, row.Port)
			}
		}
		for _, port := range ports {
			if err := checkListener(c.Request.Context(), port, 0, true); err != nil {
				c.JSON(http.StatusOK, gin.H{"success": false, "msg": err.Error()})
				return
			}
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "systemd-run", args...).Run() != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "msg": "Check journalctl -u vpn-ultra-box-action"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// Retain the last working pair during non-atomic ACME renewals.
func refreshPair() bool {
	cert, key, ok := panelPair()
	if !ok {
		return false
	}
	a, err := os.ReadFile(cert)
	if err != nil {
		return false
	}
	b, err := os.ReadFile(key)
	if err != nil {
		return false
	}
	if _, err = tls.X509KeyPair(a, b); err != nil {
		return false
	}
	oldCert, _ := os.ReadFile(boxDir + "cert.pem")
	oldKey, _ := os.ReadFile(boxDir + "key.pem")
	if bytes.Equal(a, oldCert) && bytes.Equal(b, oldKey) {
		return false
	}
	for name, data := range map[string][]byte{"cert.pem": a, "key.pem": b} {
		path := boxDir + name
		if os.WriteFile(path+".next", data, 0o600) != nil || os.Rename(path+".next", path) != nil {
			return false
		}
	}
	return true
}
