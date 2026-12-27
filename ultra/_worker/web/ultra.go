package web

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/config"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/web/controller"
	"github.com/mhsanaei/3x-ui/v2/web/job"
	"github.com/mhsanaei/3x-ui/v2/web/locale"
	"github.com/mhsanaei/3x-ui/v2/web/service"
	"github.com/robfig/cron/v3"
)

// RunUltra serves a root-only systemd RuntimeDirectory. This process is the
// sole writer of the v2 database. The panel retains its own database and Xray.
func RunUltra(subscription gin.HandlerFunc) error {
	const socket = "/run/vpn-ultra/worker.sock"
	if err := os.MkdirAll(config.GetDBFolderPath(), 0700); err != nil {
		return err
	}
	if err := database.InitDB(config.GetDBPath()); err != nil {
		return err
	}
	s := NewServer()
	if err := locale.InitLocalizer(i18nFS, &s.settingService); err != nil {
		return err
	}
	if !s.settingService.HasRecordedProvisionedProtocols() {
		if err := s.settingService.SetProvisionedProtocols([]string{}); err != nil {
			return err
		}
	}
	if _, err := service.RefreshInstalledDaemons(); err != nil {
		return err
	}
	if err := controller.InitUltraState(); err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	var checkpoint sync.Mutex
	flush := func() error {
		checkpoint.Lock()
		defer checkpoint.Unlock()
		cmd := exec.Command("/usr/local/x-ui/x-ui", "ultra-state", "save")
		if output, err := cmd.CombinedOutput(); err != nil {
			log.Printf("saving VPN runtime failed: %s", output)
			return err
		}
		return nil
	}
	engine.Use(func(c *gin.Context) {
		c.Next()
		if c.Request.Method == "POST" {
			_ = flush()
		}
	})
	engine.Use(gin.Recovery(), func(c *gin.Context) {
		c.Set("localizer", locale.LocalizerWeb)
		c.Set("I18n", locale.I18n)
		c.Next()
	})
	engine.GET("/sub/:token", subscription)
	controller.UltraRoutes(engine)
	s.cron = cron.New(cron.WithSeconds())
	s.initUltra()
	defer s.Stop()
	if err := controller.RestoreUltraPauses(); err != nil {
		return err
	}
	s.cron.AddJob("@every 10s", cron.SkipIfStillRunning(cron.DefaultLogger)(job.NewXrayTrafficJob(&s.radiusService)))
	s.cron.AddFunc("@every 60s", s.radiusService.CleanStaleSessions)
	for _, period := range []string{"hourly", "daily", "weekly", "monthly"} {
		s.cron.AddJob("@"+period, job.NewPeriodicTrafficResetJob(job.Period(period)))
	}
	if err := flush(); err != nil {
		return err
	}
	defer flush()
	s.cron.AddFunc("@every 30s", func() { _ = flush() })
	s.cron.Start()
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(socket, 0600); err != nil {
		return err
	}
	server := &http.Server{Handler: engine, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(drain)
	}
}
