package sub

import (
	"encoding/base64"
	"fmt"
	"github.com/gin-gonic/gin"
	"html/template"
	"regexp"
	"strings"
)

var ultraToken = regexp.MustCompile("^[0-9a-f]{32}$")
var ultraPage = template.Must(template.New("vpn").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>VPN Ultra</title><style>body{font:16px/1.6 system-ui;max-width:48rem;margin:auto;padding:2rem;color:#15304a}a{display:block;color:#12695c;padding:.5rem 0}pre{white-space:pre-wrap;overflow-wrap:anywhere;padding:1rem;background:#eef5f7;border-radius:.7rem}</style></head>
<body><h1>VPN Ultra</h1>{{range .Files}}<a href="?file={{.Key}}">{{.Label}} · {{.Filename}}</a>{{end}}
{{range .Links}}<pre>{{.}}</pre>{{end}}<a href="?format=raw">Base64</a><a href="?format=clash">Clash</a></body></html>`))

// UltraSubscription never looks up an account by name or by a panel sub ID.
func UltraSubscription(c *gin.Context) {
	token := c.Param("token")
	if !ultraToken.MatchString(token) {
		c.Status(404)
		return
	}
	svc := NewSubService(false, "-ieo")
	host := c.Request.Host
	links, _, usage, err := svc.GetSubs(token, host)
	if err != nil {
		c.Status(404)
		return
	}
	c.Header("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", usage.Up, usage.Down, usage.Total, usage.ExpiryTime/1000))
	if key := c.Query("file"); key != "" {
		file, ok := svc.ConfigFile(token, host, key)
		if !ok {
			c.Status(404)
			return
		}
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file.Filename))
		c.Data(200, "application/octet-stream", []byte(file.Content))
		return
	}
	switch c.Query("format") {
	case "clash":
		body, _, err := NewSubClashService(svc).GetClash(token, host)
		if err != nil {
			c.Status(404)
			return
		}
		c.Data(200, "text/plain; charset=utf-8", []byte(body))
	case "html":
		c.Header("Content-Type", "text/html; charset=utf-8")
		_ = ultraPage.Execute(c.Writer, gin.H{"Links": links, "Files": svc.ConfigFiles(token, host)})
	default:
		c.Data(200, "text/plain; charset=utf-8", []byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")))))
	}
}
