package ultra

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

type boxListener struct {
	ID       int    `json:"id"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	Remark   string `json:"remark"`
	Enable   bool   `json:"enable"`
}

type boxRegistry struct {
	Next int
	Rows []boxListener
}

const listenerKey = "vpnUltraBoxListeners"
const firstBoxID = 2147000000

func initialBox() boxRegistry {
	return boxRegistry{anyID - 1, []boxListener{
		{anyID, "AnyTLS", 10443, "sing-box", true},
		{naiveID, "NaiveProxy", 11443, "sing-box", true},
	}}
}

func readBoxRegistry() (boxRegistry, error) {
	var setting model.Setting
	err := database.GetDB().Where("key = ?", listenerKey).Limit(1).Find(&setting).Error
	if err != nil {
		return boxRegistry{}, err
	}
	if setting.Id == 0 {
		return initialBox(), nil
	}
	var reg boxRegistry
	err = json.Unmarshal([]byte(setting.Value), &reg)
	return reg, err
}

func (r *boxRegistry) add(protocol, remark string, port int) error {
	if nativeID(protocol) != "" && slices.ContainsFunc(r.Rows, func(v boxListener) bool { return v.Protocol == protocol }) {
		return errors.New("one listener per native service")
	}
	if !slices.Contains([]string{"AnyTLS", "NaiveProxy", "Trojan", "Hysteria2", "TUIC", "Mieru", "TrustTunnel"}, protocol) || port < 1 || port > 65535 || port == 19867 || port == 19869 || len(remark) > 96 || len(r.Rows) >= 256 || r.Next <= firstBoxID {
		return errors.New("invalid sing-box listener")
	}
	if slices.ContainsFunc(r.Rows, func(v boxListener) bool { return v.Port == port }) {
		return errors.New("port already reserved by sing-box")
	}
	if remark == "" {
		remark = "sing-box"
	}
	r.Rows = append(r.Rows, boxListener{r.Next, protocol, port, remark, true})
	r.Next--
	return nil
}

// Called with coreMu held. Never reuse IDs from deleted listeners.
func boxListeners(c *gin.Context) {
	fail := func(msg string) { c.JSON(200, gin.H{"success": false, "msg": msg}) }
	reg, err := readBoxRegistry()
	if err != nil {
		fail("Cannot read sing-box listeners")
		return
	}
	if c.Request.Method == http.MethodGet {
		reg.Rows = slices.DeleteFunc(reg.Rows, func(v boxListener) bool { return !listenerReady(v.Protocol) })
		if port := softPort(); port > 0 {
			reg.Rows = append(reg.Rows, boxListener{softID, "SoftEther", port, "DEFAULT", true})
		}
		c.JSON(200, gin.H{"success": true, "obj": reg.Rows})
		return
	}

	action := c.PostForm("action")
	switch action {
	case "enable", "disable", "delete":
		id, _ := strconv.Atoi(c.PostForm("id"))
		idx := slices.IndexFunc(reg.Rows, func(v boxListener) bool { return v.ID == id })
		if idx < 0 {
			fail("Unknown listener")
			return
		}
		if action != "delete" {
			row := &reg.Rows[idx]
			if action == "enable" {
				if !listenerReady(row.Protocol) {
					fail("Core unavailable")
					return
				}
				if err = checkListener(c.Request.Context(), row.Port, 0, true); err != nil {
					fail(err.Error())
					return
				}
			}
			row.Enable = action == "enable"
			break
		}
		var profiles []model.VPNAccess
		if database.GetDB().Select("inbounds").Find(&profiles).Error != nil {
			fail("Cannot check assignments")
			return
		}
		for _, p := range profiles {
			if slices.Contains(p.Inbounds, id) {
				fail("Unassign clients before deleting this listener")
				return
			}
		}
		reg.Rows = slices.Delete(reg.Rows, idx, idx+1)
	case "", "add":
		if !listenerReady(c.PostForm("protocol")) {
			fail("Install the selected core first")
			return
		}
		if c.PostForm("protocol") == "TrustTunnel" {
			if _, _, ok := panelPair(); !ok {
				fail("Set a valid panel certificate first")
				return
			}
		}
		port, _ := strconv.Atoi(c.PostForm("port"))
		if err = reg.add(c.PostForm("protocol"), strings.TrimSpace(c.PostForm("remark")), port); err != nil {
			fail(err.Error())
			return
		}
		if err = checkListener(c.Request.Context(), port, 0, true); err != nil {
			fail(err.Error())
			return
		}
	default:
		fail("Unknown listener action")
		return
	}
	if err = saveBoxRegistry(reg); err != nil {
		fail("Cannot save listeners")
		return
	}
	if port := softPort(); port > 0 {
		reg.Rows = append(reg.Rows, boxListener{softID, "SoftEther", port, "DEFAULT", true})
	}
	c.JSON(200, gin.H{"success": true, "obj": reg.Rows})
}

func saveBoxRegistry(reg boxRegistry) error {
	data, err := json.Marshal(reg)
	if err != nil {
		return err
	}
	return database.GetDB().Where("key = ?", listenerKey).Assign(model.Setting{Key: listenerKey, Value: string(data)}).FirstOrCreate(&model.Setting{}).Error
}
