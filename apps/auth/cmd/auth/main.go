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
		closeRepo func()
	)
	switch cfg.Database.UserStore {
	case "postgres":
		repo, err := data.NewPostgresUserRepository(ctx, cfg.Database.URL)
		if err != nil {
			log.Fatalf("init postgres user repository: %v", err)
		}
		users = repo
		closeRepo = repo.Close
	default:
		users = data.NewMemoryUserRepository(data.DemoUsers())
		closeRepo = func() {}
		log.Warn("AUTH_USER_STORE=memory: using dev demo users; do not use in production")
	}
	defer closeRepo()

	hydra := data.NewHydraClient(cfg.Hydra)
	uc := biz.NewUsecase(users, hydra, cfg.Hydra.PublicURL)
	svc := service.NewHTTPService(uc, logger)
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
