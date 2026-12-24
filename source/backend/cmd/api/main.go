package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"siak/internal/auth"
	"siak/internal/billing"
	"siak/internal/brand"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/fx"
	"siak/internal/group"
	"siak/internal/integration"
	"siak/internal/ledger"
	siakmail "siak/internal/mail"
	"siak/internal/operator"
	"siak/internal/platform/httpx"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.LogLevel))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.Migrate(ctx, cfg.OwnerURL); err != nil {
		alert(cfg.AlertWebhookURL, "Intelligent Accounting System API gagal start: migration gagal: "+err.Error())
		return err
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	ropt, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	rdb := redis.NewClient(ropt)
	defer rdb.Close()
	mailer := siakmail.SMTP{Addr: cfg.SMTPAddr, From: cfg.MailFrom, User: cfg.SMTPUser, Password: cfg.SMTPPassword,
		Name: func(ctx context.Context) string { return brand.Custom(ctx, pool) }}
	svc := auth.New(pool, mailer, cfg)
	ah := auth.NewHandler(svc, rdb, auth.NewEraya(cfg))
	cs := company.New(pool, svc, mailer, cfg)
	ch := company.NewHandler(cs, ah)
	led := ledger.New(cs).WithMail(mailer)
	lh := ledger.NewHandler(led, ah)
	isvc := integration.New(pool, cs, led, cfg.SecretKey, rdb)
	if cfg.SSOProvider == "hr" && len(cfg.SSOClientSecret) >= 32 {
		isvc.EnableHR(cfg.SSOClientSecret)
	}
	ih := integration.NewHandler(isvc, ah)
	isvc.StartWorker(ctx, nil)
	gh := group.NewHandler(group.New(pool), ah)
	osvc := operator.New(pool)
	oh := operator.NewHandler(osvc, ah)
	if isvc.HREnabled() {
		oh.EnableHR()
	}
	fxsvc := fx.New(pool, cs, fx.NewProvider(cfg.FXProvider, cfg.FXBaseURL, cfg.FXAPIKey, nil))
	fh := fx.NewHandler(fxsvc, ah, osvc)
	fxsvc.StartScheduler(ctx)
	led.WithRates(fxsvc.RefreshIfStale)
	bh := billing.NewHandler(billing.New(pool, billing.NewProvider(cfg.PaymentProvider)), ah)
	billingRoutes := bh.Routes
	if cfg.BillingOff() {
		billingRoutes = func(chi.Router) {}
	}
	ready := httpx.Ready(map[string]func(context.Context) error{
		"db":         pool.Ping,
		"redis":      func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		"migrations": func(ctx context.Context) error { return db.MigrationsCurrent(ctx, pool) },
	})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: httpx.NewRouter(pool, cfg.TrustedProxies, ah.Routes, ch.Routes, lh.Routes, gh.Routes, oh.Routes, billingRoutes, fh.Routes, ih.Routes, ready), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = srv.Shutdown(sctx)
	}()
	slog.Info("api listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// alert posts a short message to an optional webhook (Slack/Discord/Mattermost-compatible {"text":...}); best effort.
func alert(url, text string) {
	if url == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"text": text})
	c := http.Client{Timeout: 5 * time.Second}
	if r, err := c.Post(url, "application/json", bytes.NewReader(body)); err == nil {
		r.Body.Close()
	}
}
