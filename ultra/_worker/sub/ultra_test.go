package sub

import (
	"encoding/base64"
	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUltraSubscription(t *testing.T) {
	t.Setenv("VPNUI_LOG_FOLDER", t.TempDir())
	newSubTestDB(t)
	const token = "1234567890abcdef1234567890abcdef"
	seedSubInbound(t, model.L2TP, 1701, "VPN", subClient("first", token), subClient("second", "abcdef0123456789abcdef0123456789"))
	r := gin.New()
	r.GET("/sub/:token", UltraSubscription)
	for _, key := range []string{"short", "bbb4567890abcdef1234567890abcdef", token, token + "?format=html"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "https://vpn.test/sub/"+key, nil))
		if !strings.HasPrefix(key, token) {
			if w.Code != 404 {
				t.Errorf("%s got %d", key, w.Code)
			}
			continue
		}
		body := w.Body.String()
		if key == token {
			b, err := base64.StdEncoding.DecodeString(body)
			if err != nil {
				t.Fatal(err)
			}
			body = string(b)
		}
		if w.Code != 200 || !strings.Contains(body, "first") || strings.Contains(body, "second") {
			t.Errorf("subscription mismatch %d %q", w.Code, body)
		}
	}
}
