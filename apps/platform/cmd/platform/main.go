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

	"github.com/edulink/platform/internal/conf"
	activationbiz "github.com/edulink/platform/internal/feature/activation/biz"
	activationdata "github.com/edulink/platform/internal/feature/activation/data"
	activationservice "github.com/edulink/platform/internal/feature/activation/service"
	guardiansbiz "github.com/edulink/platform/internal/feature/guardians/biz"
	guardiansdata "github.com/edulink/platform/internal/feature/guardians/data"
	guardiansservice "github.com/edulink/platform/internal/feature/guardians/service"
	operationsbiz "github.com/edulink/platform/internal/feature/operations/biz"
	operationsdata "github.com/edulink/platform/internal/feature/operations/data"
	operationsservice "github.com/edulink/platform/internal/feature/operations/service"
	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	parentsdata "github.com/edulink/platform/internal/feature/parents/data"
	parentsservice "github.com/edulink/platform/internal/feature/parents/service"
	profilebiz "github.com/edulink/platform/internal/feature/profile/biz"
	profileservice "github.com/edulink/platform/internal/feature/profile/service"
	schoolsettingsbiz "github.com/edulink/platform/internal/feature/schoolsettings/biz"
	schoolsettingsdata "github.com/edulink/platform/internal/feature/schoolsettings/data"
	schoolsettingsservice "github.com/edulink/platform/internal/feature/schoolsettings/service"
	settingsbiz "github.com/edulink/platform/internal/feature/settings/biz"
	settingsdata "github.com/edulink/platform/internal/feature/settings/data"
	settingsservice "github.com/edulink/platform/internal/feature/settings/service"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	staffdata "github.com/edulink/platform/internal/feature/staff/data"
	staffservice "github.com/edulink/platform/internal/feature/staff/service"
	studentimportsbiz "github.com/edulink/platform/internal/feature/studentimports/biz"
	studentimportsservice "github.com/edulink/platform/internal/feature/studentimports/service"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	studentsdata "github.com/edulink/platform/internal/feature/students/data"
	studentsservice "github.com/edulink/platform/internal/feature/students/service"
	teachersbiz "github.com/edulink/platform/internal/feature/teachers/biz"
	teachersdata "github.com/edulink/platform/internal/feature/teachers/data"
	teachersservice "github.com/edulink/platform/internal/feature/teachers/service"
	ticketsbiz "github.com/edulink/platform/internal/feature/tickets/biz"
	ticketsdata "github.com/edulink/platform/internal/feature/tickets/data"
	ticketsservice "github.com/edulink/platform/internal/feature/tickets/service"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
	usersdata "github.com/edulink/platform/internal/feature/users/data"
	usersservice "github.com/edulink/platform/internal/feature/users/service"
	"github.com/edulink/platform/internal/server"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/mailer"
	"github.com/edulink/platform/internal/shared/temporalclient"
)

var (
	name    = "edulink-platform"
	version = "1.0.0"
)

// userEmailGetter adapts the users usecase to activation's email resolver.
type userEmailGetter struct {
	users *usersbiz.Usecase
}

func (g userEmailGetter) EmailByID(ctx context.Context, id string) (string, error) {
	user, err := g.users.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return user.Email, nil
}

func main() {
	configPath := os.Getenv("PLATFORM_CONFIG_PATH")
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

	var (
		usersRepo      usersbiz.Repository
		staffRepo      staffbiz.Repository
		studentsRepo   studentsbiz.Repository
		parentsRepo    parentsbiz.Repository
		ticketsRepo    ticketsbiz.Repository
		settingsRepo   settingsbiz.Repository
		schoolsRepo    schoolsettingsbiz.Repository
		guardiansRepo  guardiansbiz.Repository
		teachersRepo   teachersbiz.Repository
		activationRepo activationbiz.Repository
		operationsRepo operationsbiz.Repository
		closeRepo      func()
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
		usersRepo = usersdata.NewPostgresRepository(pool)
		staffRepo = staffdata.NewPostgresRepository(pool)
		studentsRepo = studentsdata.NewPostgresRepository(pool)
		parentsRepo = parentsdata.NewPostgresRepository(pool)
		ticketsRepo = ticketsdata.NewPostgresRepository(pool)
		settingsRepo = settingsdata.NewPostgresRepository(pool)
		schoolsRepo = schoolsettingsdata.NewPostgresRepository(pool)
		guardiansRepo = guardiansdata.NewPostgresRepository(pool)
		teachersRepo = teachersdata.NewPostgresRepository(pool)
		activationRepo = activationdata.NewPostgresRepository(pool)
		operationsRepo = operationsdata.NewPostgresRepository(pool)
		closeRepo = pool.Close
	default:
		usersRepo = usersdata.NewMemoryRepository()
		staffRepo = staffdata.NewMemoryRepository()
		studentsRepo = studentsdata.NewMemoryRepository()
		parentsRepo = parentsdata.NewMemoryRepository()
		ticketsRepo = ticketsdata.NewMemoryRepository()
		settingsRepo = settingsdata.NewMemoryRepository()
		schoolsRepo = schoolsettingsdata.NewMemoryRepository()
		guardiansRepo = guardiansdata.NewMemoryRepository()
		teachersRepo = teachersdata.NewMemoryRepository()
		activationRepo = activationdata.NewMemoryRepository()
		operationsRepo = operationsdata.NewMemoryRepository()
		closeRepo = func() {}
		log.Warn("PLATFORM_DB_STORE=memory: using in-memory repositories; do not use in production")
	}
	defer closeRepo()

	usersUC := usersbiz.NewUsecase(usersRepo)
	staffUC := staffbiz.NewUsecase(staffRepo, usersUC)
	studentsUC := studentsbiz.NewUsecase(studentsRepo, usersUC)
	parentsUC := parentsbiz.NewUsecase(parentsRepo, usersUC)
	ticketsUC := ticketsbiz.NewUsecase(ticketsRepo, usersUC)
	settingsUC := settingsbiz.NewUsecase(settingsRepo)
	schoolSettingsUC := schoolsettingsbiz.NewUsecase(schoolsRepo)
	profileUC := profilebiz.NewUsecase(usersUC, staffUC, studentsUC, parentsUC)
	guardiansUC := guardiansbiz.NewUsecase(guardiansRepo, studentsUC, parentsUC)
	teachersUC := teachersbiz.NewUsecase(teachersRepo, usersUC)
	activationUC := activationbiz.NewUsecase(activationRepo, studentsUC, parentsUC)
	activationUC.SetUserGetter(userEmailGetter{users: usersUC})

	// Temporal activation workflow (optional): when TEMPORAL_ADDRESS is set,
	// issue starts a durable workflow that emails the activation link, waits
	// for completion in the app, then emails a confirmation.
	var mailSender *mailer.Sender
	if cfg.Mail.Host != "" {
		mailSender = mailer.New(mailer.Config{
			Host:       cfg.Mail.Host,
			Port:       cfg.Mail.Port,
			Username:   cfg.Mail.Username,
			Password:   cfg.Mail.Password,
			Encryption: cfg.Mail.Encryption,
			From:       cfg.Mail.From,
		})
	}
	var workflowStarter activationservice.WorkflowStarter
	if cfg.Temporal.Address != "" {
		temporalClient, err := temporalclient.New(cfg.Temporal.Address, cfg.Temporal.Namespace)
		if err != nil {
			log.Warnf("temporal activation workflow disabled (dial %s): %v", cfg.Temporal.Address, err)
		} else {
			defer temporalClient.Close()
			temporalClient.RegisterActivities(activationservice.NewActivities(activationUC, mailSender, logger))
			if err := temporalClient.Start(); err != nil {
				log.Warnf("temporal activation worker disabled: %v", err)
			} else {
				workflowStarter = temporalClient
				log.Infof("temporal activation workflow enabled address=%s namespace=%s", cfg.Temporal.Address, cfg.Temporal.Namespace)
			}
		}
	} else {
		log.Warn("temporal activation workflow disabled (PLATFORM_TEMPORAL_ADDRESS empty)")
	}
	studentImportsUC := studentimportsbiz.NewUsecase(studentsRepo, usersUC)
	operationsUC := operationsbiz.NewUsecase(operationsRepo, usersUC, studentsUC)

	usersSvc := usersservice.New(usersUC, logger)
	staffSvc := staffservice.New(staffUC, logger)
	studentsSvc := studentsservice.New(studentsUC, logger)
	parentsSvc := parentsservice.New(parentsUC, logger)
	ticketsSvc := ticketsservice.New(ticketsUC, logger)
	settingsSvc := settingsservice.New(settingsUC, logger)
	schoolSettingsSvc := schoolsettingsservice.New(schoolSettingsUC, logger)
	profileSvc := profileservice.New(profileUC, logger)
	guardiansSvc := guardiansservice.New(guardiansUC, logger)
	teachersSvc := teachersservice.New(teachersUC, logger)
	activationSvc := activationservice.NewWithOptions(activationUC, logger, activationservice.Options{
		Workflow:          workflowStarter,
		Mailer:            mailSender,
		ActivationBaseURL: cfg.Activation.BaseURL,
		DefaultSubdomain:  cfg.Activation.Subdomain,
	})
	studentImportsSvc := studentimportsservice.New(studentImportsUC, logger)
	operationsSvc := operationsservice.New(operationsUC, logger)

	registerHTTP := func(r *khttp.Router) {
		usersSvc.RegisterHTTP(r)
		staffSvc.RegisterHTTP(r)
		studentsSvc.RegisterHTTP(r)
		parentsSvc.RegisterHTTP(r)
		ticketsSvc.RegisterHTTP(r)
		settingsSvc.RegisterHTTP(r)
		schoolSettingsSvc.RegisterHTTP(r)
		profileSvc.RegisterHTTP(r)
		guardiansSvc.RegisterHTTP(r)
		teachersSvc.RegisterHTTP(r)
		activationSvc.RegisterHTTP(r)
		studentImportsSvc.RegisterHTTP(r)
		operationsSvc.RegisterHTTP(r)
	}
	registerGRPC := func(s *kgrpc.Server) {
		usersSvc.RegisterGRPC(s)
		staffSvc.RegisterGRPC(s)
		studentsSvc.RegisterGRPC(s)
		parentsSvc.RegisterGRPC(s)
		ticketsSvc.RegisterGRPC(s)
		settingsSvc.RegisterGRPC(s)
		profileSvc.RegisterGRPC(s)
	}

	httpSrv := server.NewHTTPServer(cfg, verifier, logger, registerHTTP)
	grpcSrv := server.NewGRPCServer(cfg, verifier, logger, registerGRPC)

	app := kratos.New(
		kratos.ID(name),
		kratos.Name(name),
		kratos.Version(version),
		kratos.Metadata(map[string]string{"service": "platform"}),
		kratos.Logger(logger),
		kratos.Server(httpSrv, grpcSrv),
	)
	if err := app.Run(); err != nil {
		log.Fatalf("run platform service: %v", err)
	}
}
