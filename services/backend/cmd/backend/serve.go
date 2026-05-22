package main

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/database"
	"github.com/vietanhrs/flodraw/services/backend/internal/observability"
	"github.com/vietanhrs/flodraw/services/backend/internal/realtime"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
	"github.com/vietanhrs/flodraw/services/backend/internal/serve"
	"github.com/vietanhrs/flodraw/services/backend/internal/server"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

func newServeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP API and WebSocket server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd.Context())
		},
	}

	cmd.Flags().String("http.addr", ":8080", "HTTP listen address")
	cmd.Flags().String("http.public-origin", "http://localhost:5173", "Public app origin allowed for CORS and WebSocket upgrades")
	cmd.Flags().Duration("http.read-timeout", 0, "HTTP read timeout (0 = config default)")
	cmd.Flags().Duration("http.write-timeout", 0, "HTTP write timeout (0 = config default)")
	cmd.Flags().Duration("http.shutdown-timeout", 0, "Graceful shutdown timeout (0 = config default)")
	cmd.Flags().String("database.dsn", "", "PostgreSQL DSN (e.g. postgres://user:pass@host:5432/flodraw?sslmode=disable)")
	cmd.Flags().String("auth.csrf-secret", "", "HMAC secret for CSRF tokens (>= 32 bytes)")

	_ = viper.BindPFlags(cmd.Flags())

	return cmd
}

func runServe(parentCtx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Fail loudly at startup if the configured public-origin list
	// has any entry that doesn't parse to a strict
	// (http|https)://host[:port] form. The realtime websocket
	// upgrader matches against the same list, and a typo like
	// "*.foo.com" used to slip through as a wildcard.
	if err := realtime.ValidatePublicOrigins(cfg.HTTP.PublicOrigin); err != nil {
		return fmt.Errorf("http.public-origin: %w", err)
	}

	ctx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger, err := observability.NewLogger(cfg)
	if err != nil {
		return err
	}

	// Install the OpenTelemetry tracer + W3C propagator globally. No
	// exporter is configured: spans are still created and trace ids
	// flow through context (and into logs), but nothing leaves the
	// process. Wiring an exporter later only touches SetupTracer.
	tracerShutdown, err := observability.SetupTracer(ctx, "flodraw-backend", version)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tracerShutdown(shutdownCtx); err != nil {
			logger.Warn("tracer shutdown error", slog.Any("error", err))
		}
	}()

	metrics := observability.NewMetrics()

	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	logger.Info("database pool ready", slog.Int("max_conns", int(cfg.Database.MaxConns)))
	metrics.RegisterPGXPool(pool)

	injector := do.New()
	defer func() {
		if err := injector.Shutdown(); err != nil {
			logger.Warn("dependency injector shutdown error", slog.Any("error", err))
		}
	}()

	do.ProvideValue(injector, cfg)
	do.ProvideValue(injector, logger)
	do.ProvideValue(injector, pool)
	do.ProvideValue(injector, metrics)

	registerAuthGraph(injector)
	registerHTTP(injector)

	srv, err := do.Invoke[*serve.Server](injector)
	if err != nil {
		return err
	}

	// Start the hub's defensive idle-room sweeper in parallel with the
	// HTTP listener. Both terminate together when ctx is cancelled by
	// the SIGINT/SIGTERM signal handler installed above.
	hub, err := do.Invoke[*realtime.Hub](injector)
	if err != nil {
		return err
	}
	go hub.Run(ctx)

	return srv.Run(ctx)
}

func registerAuthGraph(injector do.Injector) {
	do.Provide(injector, func(i do.Injector) (*auth.CSRF, error) {
		cfg := do.MustInvoke[*config.Config](i)
		return auth.NewCSRF(cfg.Auth.CSRFSecret, cfg.Auth.CSRFTokenTTL), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.UserRepo, error) { return repository.NewUserRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.UserIdentityRepo, error) {
		return repository.NewUserIdentityRepo(), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.SessionRepo, error) { return repository.NewSessionRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.TeamRepo, error) { return repository.NewTeamRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.EmailVerificationRepo, error) {
		return repository.NewEmailVerificationRepo(), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.OAuthStateRepo, error) {
		return repository.NewOAuthStateRepo(), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.CategoryRepo, error) { return repository.NewCategoryRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.TemplateRepo, error) { return repository.NewTemplateRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.PageRepo, error) { return repository.NewPageRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.FolderRepo, error) { return repository.NewFolderRepo(), nil })
	do.Provide(injector, func(_ do.Injector) (*repository.PageVersionRepo, error) {
		return repository.NewPageVersionRepo(), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.PagePublishEventRepo, error) {
		return repository.NewPagePublishEventRepo(), nil
	})
	do.Provide(injector, func(_ do.Injector) (*repository.PageCollaborationRepo, error) {
		return repository.NewPageCollaborationRepo(), nil
	})

	do.Provide(injector, func(_ do.Injector) (service.HTMLSanitizer, error) {
		return service.NewPreviewHTMLSanitizer(), nil
	})
	do.Provide(injector, func(i do.Injector) (service.VerificationEmailSender, error) {
		return service.NewVerificationEmailSender(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.CategoryService, error) {
		return service.NewCategoryService(
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.CategoryRepo](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.TemplateService, error) {
		return service.NewTemplateService(
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.TemplateRepo](i),
			do.MustInvoke[service.HTMLSanitizer](i),
		), nil
	})

	do.Provide(injector, func(i do.Injector) (*service.AuthService, error) {
		return service.NewAuthService(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.UserRepo](i),
			do.MustInvoke[*repository.UserIdentityRepo](i),
			do.MustInvoke[*repository.TeamRepo](i),
			do.MustInvoke[*repository.SessionRepo](i),
			do.MustInvoke[*repository.EmailVerificationRepo](i),
			do.MustInvoke[*repository.OAuthStateRepo](i),
			do.MustInvoke[*auth.CSRF](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.EmailVerificationService, error) {
		return service.NewEmailVerificationService(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.UserRepo](i),
			do.MustInvoke[*repository.EmailVerificationRepo](i),
			do.MustInvoke[service.VerificationEmailSender](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.UserService, error) {
		return service.NewUserService(
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.UserRepo](i),
			do.MustInvoke[*repository.TeamRepo](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.PageService, error) {
		return service.NewPageService(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.PageRepo](i),
			do.MustInvoke[*repository.FolderRepo](i),
			do.MustInvoke[*repository.PageVersionRepo](i),
			do.MustInvoke[*repository.PagePublishEventRepo](i),
			do.MustInvoke[*repository.TemplateRepo](i),
			do.MustInvoke[*repository.UserRepo](i),
			do.MustInvoke[*repository.TeamRepo](i),
			do.MustInvoke[*repository.PageCollaborationRepo](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.FolderService, error) {
		return service.NewFolderService(
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.FolderRepo](i),
			do.MustInvoke[*repository.PageRepo](i),
			do.MustInvoke[*repository.UserRepo](i),
			do.MustInvoke[*repository.TeamRepo](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*service.TeamService, error) {
		teams := service.NewTeamService(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.TeamRepo](i),
			do.MustInvoke[*repository.UserRepo](i),
		)
		// Wire the cross-cutting hooks: signup validates the invite
		// claim through TeamService before creating the user, and
		// email verification auto-accepts the stored claim on success.
		do.MustInvoke[*service.AuthService](i).SetInviteLookup(teams)
		do.MustInvoke[*service.EmailVerificationService](i).SetInviteAcceptor(teams)
		return teams, nil
	})
}

func registerHTTP(injector do.Injector) {
	do.Provide(injector, func(i do.Injector) (*realtime.Hub, error) {
		pageSvc := do.MustInvoke[*service.PageService](i)
		// Periodic reauth: adapt PageService.ResolvePageAccess into the
		// hub's AuthorizeFunc closure type. The hub kicks connections
		// whose role changes or whose access is revoked mid-session.
		authorize := func(ctx context.Context, pageID, userID uuid.UUID) (string, error) {
			access, err := pageSvc.ResolvePageAccess(ctx, pageID, userID)
			if err != nil {
				return "", err
			}
			return access.Role, nil
		}
		hub := realtime.NewHub(
			do.MustInvoke[*pgxpool.Pool](i),
			do.MustInvoke[*repository.PageCollaborationRepo](i),
			do.MustInvoke[*repository.PageRepo](i),
			do.MustInvoke[*slog.Logger](i),
			authorize,
		)
		// Page PATCH gates on whether a room is active for the page;
		// wire the hub into PageService so the 409 fires immediately.
		pageSvc.SetRealtimeProbe(hub)
		// Wire the metrics collectors so /metrics exposes the live
		// room/connection counts and per-message-type frame counters.
		metrics := do.MustInvoke[*observability.Metrics](i)
		metrics.RegisterRealtimeStats(hub.Stats)
		hub.SetFrameObserver(metrics)
		return hub, nil
	})
	do.Provide(injector, func(i do.Injector) (*server.Server, error) {
		return server.New(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*service.AuthService](i),
			do.MustInvoke[*service.EmailVerificationService](i),
			do.MustInvoke[*service.UserService](i),
			do.MustInvoke[*service.CategoryService](i),
			do.MustInvoke[*service.TemplateService](i),
			do.MustInvoke[*service.PageService](i),
			do.MustInvoke[*service.FolderService](i),
			do.MustInvoke[*service.TeamService](i),
			do.MustInvoke[*realtime.Hub](i),
		), nil
	})
	do.Provide(injector, func(i do.Injector) (*serve.Server, error) {
		return serve.New(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*server.Server](i),
			serve.BuildInfo{Version: version, Commit: commit, Date: date},
			do.MustInvoke[*observability.Metrics](i),
			do.MustInvoke[*pgxpool.Pool](i),
		), nil
	})
}
