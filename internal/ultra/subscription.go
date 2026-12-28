package ultra

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

var tokenPattern = regexp.MustCompile("^[0-9a-f]{32}$")

// Subscription is mounted only on the configured subscription listener,
// under its rate limiter. No free-form request paths reach the worker.
func Subscription(c *gin.Context, host string) {
	token := c.Param("subid")
	if !tokenPattern.MatchString(token) {
		c.Status(404)
		return
	}
	format := c.Query("format")
	if format == "" && strings.Contains(c.GetHeader("Accept"), "text/html") {
		format = "html"
	}
	q := url.Values{"format": {format}, "file": {c.Query("file")}}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, "http://worker/sub/"+token+"?"+q.Encode(), nil)
	if err != nil {
		c.Status(400)
		return
	}
	req.Host = host
	res, err := client.Do(req)
	if err != nil {
		c.Status(503)
		return
	}
	defer res.Body.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	for _, key := range []string{"Content-Disposition", "Subscription-Userinfo"} {
		if val := res.Header.Get(key); val != "" {
			c.Header(key, val)
		}
	}
	c.DataFromReader(res.StatusCode, res.ContentLength, res.Header.Get("Content-Type"), res.Body, nil)
}
