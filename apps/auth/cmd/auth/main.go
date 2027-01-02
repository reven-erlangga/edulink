package main

import (
	"context"
	"os"
	"time"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/feature/auth/service"
	"github.com/edulink/auth/internal/server"
	"github.com/edulink/auth/internal/shared/metrics"
)

var (
	name    = "edulink-auth"
	version = "1.0.0"
)

func main() {
	configPath := os.Getenv("AUTH_CONFIG_PATH")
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var (
		users     biz.UserRepository
		resets    biz.PasswordResetRepository
		closeRepo func()
	)
	switch cfg.Database.UserStore {
	case "postgres":
		repo, err := data.NewPostgresUserRepository(ctx, cfg.Database.URL)
		if err != nil {
			log.Fatalf("init postgres user repository: %v", err)
		}
		users = repo
		resets = repo
		closeRepo = repo.Close
	default:
		repo := data.NewMemoryUserRepository(data.DemoUsers())
		users = repo
		resets = repo
		closeRepo = func() {}
		log.Warn("AUTH_USER_STORE=memory: using dev demo users; do not use in production")
	}
	defer closeRepo()

	var auditSink *data.FileAuditSink
	if cfg.Audit.LogPath != "" {
		sink, err := data.NewFileAuditSink(cfg.Audit.LogPath)
		if err != nil {
			log.Fatalf("init audit sink: %v", err)
		}
		auditSink = sink
		defer func() { _ = auditSink.Close() }()
	}

	hydra := data.NewHydraClient(cfg.Hydra)
	plunk := data.NewPlunkClient(cfg.Plunk)
	options := []biz.UsecaseOption{
		biz.WithPasswordReset(resets, plunk, biz.PasswordResetPolicy{
			ResetURL:           cfg.PasswordReset.URL,
			ResetURLTemplate:   cfg.PasswordReset.URLTemplate,
			TokenTTL:           cfg.PasswordReset.TokenTTL.Duration,
			Cooldown:           cfg.PasswordReset.Cooldown.Duration,
			MinPasswordLength:  cfg.PasswordReset.MinPasswordLength,
			IPMaxRequests:      cfg.PasswordReset.IPMaxRequests,
			AccountMaxRequests: cfg.PasswordReset.AccountMaxRequests,
			RateWindow:         cfg.PasswordReset.RateWindow.Duration,
		}),
		biz.WithPasswordPolicy(biz.PasswordPolicy{
			MinLength:        cfg.PasswordPolicy.MinLength,
			MaxLength:        cfg.PasswordPolicy.MaxLength,
			RequireUppercase: cfg.PasswordPolicy.RequireUppercase,
			RequireLowercase: cfg.PasswordPolicy.RequireLowercase,
			RequireDigit:     cfg.PasswordPolicy.RequireDigit,
			RequireSymbol:    cfg.PasswordPolicy.RequireSymbol,
		}),
		biz.WithInvitationMailer(plunk),
		biz.WithSecurityNotifier(plunk),
		biz.WithPolicy(biz.SecurityPolicy{
			LoginMaxAttempts:            cfg.Security.LoginMaxAttempts,
			LoginLockDuration:           time.Duration(cfg.Security.LoginLockMinutes) * time.Minute,
			IPMaxAttempts:               cfg.Security.IPMaxAttempts,
			IPWindow:                    time.Duration(cfg.Security.IPWindowSeconds) * time.Second,
			SessionTTL:                  cfg.Security.SessionTTL.Duration,
			InvitationTTL:               cfg.Invitations.TTL.Duration,
			InvitationURL:               cfg.Invitations.URL,
			ActivationTTL:               cfg.Security.ActivationTTL.Duration,
			MinPasswordLength:           cfg.PasswordReset.MinPasswordLength,
			IntrospectionTTL:            cfg.Security.IntrospectionCacheTTL.Duration,
			IntrospectionCacheMax:       cfg.Security.IntrospectionCacheMax,
			MFAEnabled:                  cfg.Security.MFAEnabled,
			MFARequiredRoles:            cfg.Security.MFARequiredRoles,
			MFAPendingTTLMinutes:        cfg.Security.MFAPendingTTLMinutes,
			MFATotpPeriodSeconds:        cfg.Security.MFATotpPeriodSeconds,
			MFATotpDigits:               cfg.Security.MFATotpDigits,
			MFAMaxAttempts:              cfg.Security.MFAMaxAttempts,
			EmailVerificationTTLMinutes: cfg.Security.EmailVerificationTTLMinutes,
		}),
		biz.WithRefreshGraceWindow(cfg.Security.RefreshGrace.Duration),
	}
	if auditSink != nil {
		options = append(options, biz.WithAuditSink(auditSink))
	}
	if cfg.LegacyJWT.Secret != "" {
		options = append(options, biz.WithLegacyJWT(cfg.LegacyJWT.Secret, cfg.LegacyJWT.Issuer))
	}
	if cfg.Platform.URL != "" {
		// Organization auth policies come from the platform config engine;
		// any resolution failure falls back to the local values above.
		options = append(options, biz.WithPolicyResolver(data.NewPlatformPolicyClient(
			cfg.Platform.URL, cfg.Platform.InternalSecret, cfg.Platform.Timeout.Duration)))
	}
	registry := metrics.NewRegistry()
	options = append(options, biz.WithMetrics(registry))
	options = append(options, biz.WithEnvironment(cfg.Environment))
	uc := biz.NewUsecase(users, hydra, cfg.Hydra.PublicURL, options...)
	svc := service.NewHTTPService(uc, logger)
	svc.SetInternalSecret(cfg.Internal.Secret)
	svc.SetMetrics(registry)
	httpSrv := server.NewHTTPServer(cfg, svc, logger)

	app := kratos.New(
		kratos.ID(name),
		kratos.Name(name),
		kratos.Version(version),
		kratos.Metadata(map[string]string{"service": "auth"}),
		kratos.Logger(logger),
		kratos.Server(httpSrv),
	)
	if err := app.Run(); err != nil {
		log.Fatalf("run auth service: %v", err)
	}
}
