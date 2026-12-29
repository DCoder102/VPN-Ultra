package ultra

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Only dedicated, administrator-provisioned units can be managed here.
// Never take a unit, command line or configuration path from an HTTP request.
type serviceCore struct {
	SyncIssue   string `json:"syncIssue,omitempty"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Unit        string `json:"unit"`
	State       string `json:"state"`
	Boot        string `json:"boot"`
	NeedsConfig string `json:"needsConfig,omitempty"`
}

// An operator can explicitly opt in a distribution unit using the local CLI.
// A file only selects a fixed name. Its contents cannot become a command.
func serviceCatalog() []serviceCore {
	rows := dedicatedServices()
	for i, row := range rows {
		if _, err := os.Stat("/etc/vpn-ultra/managed-services/" + row.ID); err == nil {
			rows[i].Unit = map[string]string{"trusttunnel": "trusttunnel.service", "mieru": "mita.service", "nebula": "nebula.service", "headscale": "headscale.service", "softether": "softether-vpnserver.service"}[row.ID]
		}
	}
	return rows
}
func dedicatedServices() []serviceCore {
	return []serviceCore{
		{ID: "trusttunnel", Name: "TrustTunnel", Unit: "vpn-ultra-trusttunnel.service"},
		{ID: "mieru", Name: "Mieru", Unit: "vpn-ultra-mieru.service"},
		{ID: "softether", Name: "SoftEther VPN", Unit: "vpn-ultra-softether.service"},
		{ID: "nebula", Name: "Nebula", Unit: "vpn-ultra-nebula.service"},
		{ID: "headscale", Name: "Headscale", Unit: "vpn-ultra-headscale.service"},
	}
}

type unitCommand func(context.Context, ...string) ([]byte, error)

func systemUnit(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "systemctl", args...).Output()
}

func serviceStatus(ctx context.Context, row serviceCore, run unitCommand) serviceCore {
	row.State = "unknown"
	out, err := run(ctx, "show", "--property=LoadState,ActiveState,UnitFileState", row.Unit)
	if err != nil {
		return row
	}
	props := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			props[k] = v
		}
	}
	row.Boot = props["UnitFileState"]
	switch props["LoadState"] {
	case "loaded":
		row.State = props["ActiveState"]
	case "not-found":
		row.State = "missing"
	case "masked":
		row.State = "masked"
	}
	return row
}

func changeService(ctx context.Context, id, action string, run unitCommand) error {
	switch action {
	case "start", "stop", "restart", "enable", "disable":
	default:
		return errors.New("invalid action")
	}
	for _, row := range serviceCatalog() {
		if row.ID != id {
			continue
		}
		state := serviceStatus(ctx, row, run).State
		switch state {
		case "active", "inactive", "failed":
		default:
			return errors.New("unit unavailable or changing state")
		}
		_, err := run(ctx, action, row.Unit)
		if err != nil {
			return errors.New("service action failed; check the unit journal")
		}
		return nil
	}
	return errors.New("unknown service")
}

var installMu sync.Mutex

func provisionCore(ctx context.Context, id, action string) error {
	if action != "install" && action != "remove" {
		return errors.New("invalid package operation")
	}
	if !installMu.TryLock() {
		return errors.New("package operation already running")
	}
	defer installMu.Unlock()
	for _, row := range serviceCatalog() {
		if row.ID != id {
			continue
		}
		if action == "remove" {
			reg, err := readBoxRegistry()
			if err != nil {
				return errors.New("cannot verify assignments")
			}
			for _, in := range reg.Rows {
				if nativeID(in.Protocol) == id {
					return errors.New("delete the inbound before removing its core")
				}
			}
		}
		if row.Unit != "vpn-ultra-"+id+".service" || (action == "install" && serviceStatus(ctx, row, systemUnit).State != "missing") {
			return errors.New("detach or remove the existing service first")
		}
		cmd := exec.CommandContext(ctx, "systemd-run", "--quiet", "--wait", "--collect", "--unit=vpn-ultra-install-"+id, "--property=RuntimeMaxSec=240", "--", "/bin/bash", "/usr/local/x-ui/service-install.sh", id, action)
		if cmd.Run() != nil {
			return errors.New("operation not confirmed; check journalctl -u vpn-ultra-install-" + id)
		}
		return nil
	}
	return errors.New("unknown service")
}

func missingConfig(row serviceCore) string {
	if row.Unit != "vpn-ultra-"+row.ID+".service" || row.State == "missing" {
		return ""
	}
	file := map[string]string{"trusttunnel": "managed/trusttunnel/vpn.toml", "mieru": "managed/mieru/mita.json", "nebula": "nebula/nebula.yml", "headscale": "headscale/config.yaml", "softether": "softether/vpn_server.config"}[row.ID]
	path := "/etc/vpn-ultra/" + file
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return path
	}
	return ""
}

var controlHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}[a-zA-Z0-9]$`)

func setupArgs(id, host string, port int) ([]string, error) {
	if port < 1024 || port > 65535 {
		return nil, errors.New("use a port between 1024 and 65535")
	}
	switch id {
	case "headscale":
		if !controlHost.MatchString(host) || strings.Contains(host, "..") {
			return nil, errors.New("provide a valid HTTPS hostname")
		}
	case "nebula":
		if host != "" {
			prefix, err := netip.ParsePrefix(host)
			if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() < 8 || prefix.Bits() > 30 || prefix.Masked().Addr() == prefix.Addr() {
				return nil, errors.New("enter a private IPv4 host CIDR")
			}
		}
	case "softether":
		host = ""
	default:
		return nil, errors.New("unknown setup target")
	}
	args := []string{"--quiet", "--wait", "--collect", "--unit=vpn-ultra-setup-" + id, "--property=PrivateNetwork=yes", "--property=RuntimeMaxSec=55", "--", "/usr/bin/python3", "-I", "/usr/local/x-ui/service-setup.py", id, strconv.Itoa(port)}
	if host != "" {
		args = append(args, host)
	}
	return args, nil
}

func setupService(ctx context.Context, id, host string, port int) error {
	args, err := setupArgs(id, host, port)
	if err != nil {
		return err
	}
	if !installMu.TryLock() {
		return errors.New("package operation in progress")
	}
	defer installMu.Unlock()
	for _, row := range serviceCatalog() {
		if row.ID != id {
			continue
		}
		if row.Unit != "vpn-ultra-"+id+".service" || serviceStatus(ctx, row, systemUnit).State != "inactive" || missingConfig(row) == "" {
			return errors.New("only an unconfigured inactive dedicated service can be initialized")
		}
		if err = checkListener(ctx, port, 0, false); err != nil {
			return err
		}
		if exec.CommandContext(ctx, "systemd-run", args...).Run() != nil {
			return errors.New("setup failed; check journalctl -u vpn-ultra-setup-" + id)
		}
		return nil
	}
	return errors.New("service unavailable")
}

func serviceAction(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	timeout := 20 * time.Second
	install := c.Request.Method == http.MethodPost && c.PostForm("action") == "install"
	if c.Request.Method == http.MethodPost && c.PostForm("action") == "setup" {
		timeout = 65 * time.Second
	}
	if install {
		timeout = 250 * time.Second
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()
	if c.Request.Method == http.MethodPost {
		if !install {
			if !coreMu.TryLock() {
				c.JSON(200, gin.H{"success": false, "msg": "Another core action is in progress"})
				return
			}
			defer coreMu.Unlock()
		}
		var err error
		if c.PostForm("action") == "setup" {
			port, _ := strconv.Atoi(c.PostForm("port"))
			err = setupService(ctx, c.PostForm("id"), c.PostForm("host"), port)
		} else if install || c.PostForm("action") == "remove" {
			err = provisionCore(ctx, c.PostForm("id"), c.PostForm("action"))
		} else {
			action := c.PostForm("action")
			if action == "start" || action == "restart" || action == "enable" {
				for _, row := range serviceCatalog() {
					if row.ID == c.PostForm("id") && missingConfig(row) != "" {
						c.JSON(200, gin.H{"success": false, "msg": "Configure the core before starting it"})
						return
					}
				}
			}
			err = changeService(ctx, c.PostForm("id"), action, systemUnit)
		}
		if err != nil {
			c.JSON(200, gin.H{"success": false, "msg": err.Error()})
			return
		}
	}
	rows := serviceCatalog()
	for i, row := range rows {
		rows[i] = serviceStatus(ctx, row, systemUnit)
		rows[i].NeedsConfig = missingConfig(rows[i])
		if issue, ok := nativeIssues.Load(row.ID); ok && rows[i].NeedsConfig != "" {
			rows[i].SyncIssue = issue.(string)
		}
	}
	c.JSON(200, gin.H{"success": true, "obj": rows})
}
