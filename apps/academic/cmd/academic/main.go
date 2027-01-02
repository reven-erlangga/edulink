package main

import (
	"context"
	"os"
	"time"

	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/academic/internal/conf"
	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	academicsdata "github.com/edulink/academic/internal/feature/academics/data"
	academicsservice "github.com/edulink/academic/internal/feature/academics/service"
	assessmentsbiz "github.com/edulink/academic/internal/feature/assessments/biz"
	assessmentsdata "github.com/edulink/academic/internal/feature/assessments/data"
	assessmentsservice "github.com/edulink/academic/internal/feature/assessments/service"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	assignmentsdata "github.com/edulink/academic/internal/feature/assignments/data"
	assignmentsservice "github.com/edulink/academic/internal/feature/assignments/service"
	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
	attendancedata "github.com/edulink/academic/internal/feature/attendance/data"
	attendanceservice "github.com/edulink/academic/internal/feature/attendance/service"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/server"
	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/internal/shared/memdb"
)

var (
	name    = "edulink-academic"
	version = "1.0.0"
)

func main() {
	configPath := os.Getenv("ACADEMIC_CONFIG_PATH")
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
		Secret:                    cfg.Auth.JWTSecret,
		Issuer:                    cfg.Auth.JWTIssuer,
		Audience:                  cfg.Auth.JWTAudience,
		Leeway:                    cfg.Auth.JWTLeeway.Duration,
		IntrospectionURL:          cfg.Auth.IntrospectionURL,
		IntrospectionClientID:     cfg.Auth.IntrospectionClientID,
		IntrospectionClientSecret: cfg.Auth.IntrospectionClientSecret,
		IntrospectionTimeout:      cfg.Auth.IntrospectionTimeout.Duration,
	})
	if err != nil {
		log.Fatalf("init auth verifier: %v", err)
	}

	storage, err := integration.NewStorage(cfg.Integration.StorageDriver, cfg.Integration.StorageDir)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}
	platform := integration.NewHTTPPlatformClient(cfg.Integration.PlatformBaseURL, cfg.Integration.PlatformTimeout.Duration)
	thresholds := integration.NewResolver(cfg.Academic, platform)
	notifier := integration.NewHTTPNotifier(cfg.Integration.MessagingBaseURL, cfg.Integration.MessagingTimeout.Duration, cfg.Integration.MessagingInternalSecret)

	var (
		academicsRepo   academicsbiz.Repository
		assessmentsRepo assessmentsbiz.Repository
		assignmentsRepo assignmentsbiz.Repository
		attendanceRepo  attendancebiz.Repository
		closeRepo       func()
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
		academicsRepo = academicsdata.NewPostgresRepository(pool)
		assessmentsRepo = assessmentsdata.NewPostgresRepository(pool)
		assignmentsRepo = assignmentsdata.NewPostgresRepository(pool)
		attendanceRepo = attendancedata.NewPostgresRepository(pool)
		closeRepo = pool.Close
	default:
		store := memdb.NewStore()
		academicsRepo = academicsdata.NewMemoryRepositoryWithStore(store)
		assessmentsRepo = assessmentsdata.NewMemoryRepositoryWithStore(store)
		assignmentsRepo = assignmentsdata.NewMemoryRepositoryWithStore(store)
		attendanceRepo = attendancedata.NewMemoryRepositoryWithStore(store)
		closeRepo = func() {}
		log.Warn("ACADEMIC_DB_STORE=memory: using in-memory repositories; do not use in production")
	}
	defer closeRepo()

	academicsUC := academicsbiz.NewUsecase(academicsRepo, cfg.Academic, academicsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		Timezone:          cfg.Integration.Timezone,
	}, platform, thresholds)
	assessmentsUC := assessmentsbiz.NewUsecase(assessmentsRepo, cfg.Academic, assessmentsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		PublicBaseURL:     cfg.Integration.PublicBaseURL,
	}, platform, thresholds, storage)
	assignmentsUC := assignmentsbiz.NewUsecase(assignmentsRepo, cfg.Academic, assignmentsbiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		FrontendURL:   cfg.Integration.FrontendURL,
		Subdomain:     cfg.Integration.Subdomain,
	}, platform, thresholds, storage).WithNotifier(notifier)

	academicsSvc := academicsservice.New(academicsUC, logger)
	assessmentsSvc := assessmentsservice.New(assessmentsUC, logger)
	assignmentsSvc := assignmentsservice.New(assignmentsUC, logger)
	attendanceUC := attendancebiz.NewUsecase(attendanceRepo, cfg.Academic, attendancebiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		Timezone:      cfg.Integration.Timezone,
	}, platform, storage).WithNotifier(notifier)
	attendanceSvc := attendanceservice.New(attendanceUC, logger)

	registerHTTP := func(r *khttp.Router) {
		academicsSvc.RegisterHTTP(r)
		assessmentsSvc.RegisterHTTP(r)
		assignmentsSvc.RegisterHTTP(r)
		attendanceSvc.RegisterHTTP(r)
	}
	registerGRPC := func(s *kgrpc.Server) {
		academicsSvc.RegisterGRPC(s)
		assessmentsSvc.RegisterGRPC(s)
		assignmentsSvc.RegisterGRPC(s)
	}

	httpSrv := server.NewHTTPServer(cfg, verifier, logger, registerHTTP)
	grpcSrv := server.NewGRPCServer(cfg, verifier, logger, registerGRPC)

	app := kratos.New(
		kratos.ID(name),
		kratos.Name(name),
		kratos.Version(version),
		kratos.Metadata(map[string]string{"service": "academic"}),
		kratos.Logger(logger),
		kratos.Server(httpSrv, grpcSrv),
	)
	if err := app.Run(); err != nil {
		log.Fatalf("run academic service: %v", err)
	}
}
