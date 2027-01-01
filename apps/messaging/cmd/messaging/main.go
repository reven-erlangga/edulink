package main

import (
	"context"
	"os"
	"time"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/messaging/internal/conf"
	announcementsbiz "github.com/edulink/messaging/internal/feature/announcements/biz"
	announcementsdata "github.com/edulink/messaging/internal/feature/announcements/data"
	announcementsservice "github.com/edulink/messaging/internal/feature/announcements/service"
	notificationsbiz "github.com/edulink/messaging/internal/feature/notifications/biz"
	notificationsdata "github.com/edulink/messaging/internal/feature/notifications/data"
	notificationsservice "github.com/edulink/messaging/internal/feature/notifications/service"
	"github.com/edulink/messaging/internal/server"
	"github.com/edulink/messaging/internal/shared/authctx"
)

var (
	name    = "edulink-messaging"
	version = "1.0.0"
)

func main() {
	configPath := os.Getenv("MESSAGING_CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/config.yaml"
	}
	cfg, err := conf.Load(configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	logger := log.With(log.NewStdLogger(os.Stdout),
		"ts", log.DefaultTimestamp,
		"caller", log.DefaultCaller,
		"service.id", name,
		"service.name", name,
		"service.version", version,
	)
	verifier, err := authctx.NewVerifier(authctx.Config{
		Secret: cfg.Auth.JWTSecret, Issuer: cfg.Auth.JWTIssuer,
		Audience: cfg.Auth.JWTAudience, Leeway: cfg.Auth.JWTLeeway.Duration,
		IntrospectionURL:          cfg.Auth.IntrospectionURL,
		IntrospectionClientID:     cfg.Auth.IntrospectionClientID,
		IntrospectionClientSecret: cfg.Auth.IntrospectionClientSecret,
		IntrospectionTimeout:      cfg.Auth.IntrospectionTimeout.Duration,
	})
	if err != nil {
		log.Fatalf("init auth verifier: %v", err)
	}
	var (
		notifRepo notificationsbiz.Repository
		annRepo   announcementsbiz.Repository
		closeRepo func()
	)
	initCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	switch cfg.Database.Store {
	case "postgres":
		pool, err := pgxpool.New(initCtx, cfg.Database.URL)
		if err != nil {
			log.Fatalf("init postgres pool: %v", err)
		}
		if err := pool.Ping(initCtx); err != nil {
			pool.Close()
			log.Fatalf("ping postgres: %v", err)
		}
		notifRepo = notificationsdata.NewPostgresRepository(pool)
		annRepo = announcementsdata.NewPostgresRepository(pool)
		closeRepo = pool.Close
	default:
		notifRepo = notificationsdata.NewMemoryRepository()
		annRepo = announcementsdata.NewMemoryRepository()
		closeRepo = func() {}
		log.Warn("MESSAGING_DB_STORE=memory: using in-memory repositories; do not use in production")
	}
	defer closeRepo()

	notifUC := notificationsbiz.NewUsecase(notifRepo, notificationsbiz.Policy{
		MaxTitleLen: cfg.Notification.MaxTitleLen, MaxBodyLen: cfg.Notification.MaxBodyLen, FetchLimit: cfg.Notification.FetchLimit,
	})
	annUC := announcementsbiz.NewUsecase(annRepo, notifUC, announcementsbiz.Policy{
		MaxTitleLen: cfg.Announcement.MaxTitleLen, MaxBodyLen: cfg.Announcement.MaxBodyLen, FetchLimit: cfg.Announcement.FetchLimit,
	})
	notifSvc := notificationsservice.New(notifUC, logger)
	annSvc := announcementsservice.New(annUC, logger)
	httpSrv := server.NewHTTPServer(cfg, verifier, logger, func(r *khttp.Router) {
		notifSvc.Register(r)
		annSvc.Register(r)
	})
	app := kratos.New(
		kratos.ID(name), kratos.Name(name), kratos.Version(version),
		kratos.Metadata(map[string]string{"service": "messaging"}),
		kratos.Logger(logger), kratos.Server(httpSrv),
	)
	if err := app.Run(); err != nil {
		log.Fatalf("run messaging service: %v", err)
	}
}
