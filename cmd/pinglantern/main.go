package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/JeanRGW/PingLantern/internal/backup"
	"github.com/JeanRGW/PingLantern/internal/checker"
	"github.com/JeanRGW/PingLantern/internal/config"
	"github.com/JeanRGW/PingLantern/internal/metrics"
	"github.com/JeanRGW/PingLantern/internal/notifier"
	"github.com/JeanRGW/PingLantern/internal/server"
	"github.com/JeanRGW/PingLantern/internal/store"
	"github.com/JeanRGW/PingLantern/web"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	var err error
	switch cmd {
	case "serve":
		err = runServe()
	case "check":
		if len(os.Args) < 3 {
			err = errors.New("usage: pinglantern check <url>")
		} else {
			err = runCheckCLI(os.Args[2])
		}
	case "backup":
		err = runBackupCLI()
	case "restore":
		err = runRestoreCLI()
	case "help", "-h", "--help":
		printUsage()
		return
	default:
		printUsage()
		err = fmt.Errorf("unknown command %q", cmd)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "pinglantern: %v\n", err)
		os.Exit(1)
	}
}

func runServe() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.ValidateServerAuth(); err != nil {
		return err
	}
	logger := newLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	m := metrics.New()
	prober := checker.NewProber(cfg.AllowPrivateIPs)
	disp := notifier.NewDispatcher(st, m, logger, cfg.AllowPrivateIPs)
	sched := checker.NewScheduler(st, prober, disp, m, logger, cfg.MaxConcurrency, cfg.RetentionDays, cfg.SSLAlertDays)

	var bkpMgr *backup.Manager
	if cfg.Backup.Enabled {
		bkpMgr, err = backup.NewManager(ctx, cfg.Backup, st, m, logger)
		if err != nil {
			return fmt.Errorf("init backup manager: %w", err)
		}
		go bkpMgr.RunLoop(ctx)
		logger.Info("sqlite snapshot backup enabled", "bucket", cfg.Backup.Bucket, "interval", cfg.Backup.Interval.String())
	}

	go sched.Run(ctx)

	webFS, err := web.DistFS()
	if err != nil {
		return fmt.Errorf("load embedded web fs: %w", err)
	}

	srv := server.New(cfg, st, sched, disp, m, bkpMgr, logger, webFS)
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("pinglantern server listening", "addr", cfg.Addr, "db", cfg.DBPath)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down gracefully")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func runCheckCLI(target string) error {
	mType := store.MonitorTypeHTTP
	switch {
	case strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://"):
		mType = store.MonitorTypeHTTP
	case strings.HasPrefix(target, "tcp://"):
		mType = store.MonitorTypeTCP
	case strings.HasPrefix(target, "ping://") || strings.HasPrefix(target, "icmp://"):
		mType = store.MonitorTypePing
	default:
		if _, _, err := net.SplitHostPort(target); err == nil {
			mType = store.MonitorTypeTCP
		} else {
			mType = store.MonitorTypePing
		}
	}

	prober := checker.NewProber(true)
	res := prober.Probe(context.Background(), store.Monitor{
		Type:            mType,
		URL:             target,
		Method:          http.MethodGet,
		TimeoutSeconds:  10,
		ExpectedStatus:  200,
		CheckSSL:        mType == store.MonitorTypeHTTP,
		FollowRedirects: true,
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.Up {
		os.Exit(2)
	}
	return nil
}

func runBackupCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if !cfg.Backup.Enabled {
		return errors.New("set PINGLANTERN_BACKUP_ENABLED=true and S3/R2 credentials to run backup")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	mgr, err := backup.NewManager(ctx, cfg.Backup, st, nil, newLogger(cfg.LogLevel))
	if err != nil {
		return err
	}
	key, err := mgr.RunOnce(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("Snapshot uploaded: %s\n", key)
	return nil
}

func runRestoreCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if !cfg.Backup.Enabled {
		return errors.New("set PINGLANTERN_BACKUP_ENABLED=true and S3/R2 credentials to run restore")
	}
	ctx := context.Background()
	mgr, err := backup.NewManager(ctx, cfg.Backup, nil, nil, newLogger(cfg.LogLevel))
	if err != nil {
		return err
	}
	key, err := mgr.RestoreLatest(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	fmt.Printf("Restored %s -> %s\n", key, cfg.DBPath)
	return nil
}

func newLogger(level string) *slog.Logger {
	lvl := slog.LevelInfo
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

func printUsage() {
	fmt.Println(`PingLantern - Lightweight Uptime & SSL Monitor

Usage:
  pinglantern serve           Start HTTP server, scheduler, metrics and embedded UI (default)
  pinglantern check <url>     Run a one-off HTTP(S)/SSL probe and print JSON result
  pinglantern backup          Run an immediate SQLite VACUUM INTO snapshot to S3/R2
  pinglantern restore         Restore the latest SQLite snapshot from S3/R2`)
}
