package main

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/observability"
	"github.com/vietanhrs/flodraw/services/backend/internal/serve"
	"github.com/vietanhrs/flodraw/services/backend/internal/server"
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

	_ = viper.BindPFlags(cmd.Flags())

	return cmd
}

func runServe(parentCtx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	injector := do.New()
	defer func() { _ = injector.Shutdown() }()

	do.ProvideValue(injector, cfg)
	do.Provide(injector, func(i do.Injector) (*slog.Logger, error) {
		return observability.NewLogger(do.MustInvoke[*config.Config](i))
	})
	do.Provide(injector, func(i do.Injector) (*server.Server, error) {
		return server.New(do.MustInvoke[*slog.Logger](i)), nil
	})
	do.Provide(injector, func(i do.Injector) (*serve.Server, error) {
		return serve.New(
			do.MustInvoke[*config.Config](i),
			do.MustInvoke[*slog.Logger](i),
			do.MustInvoke[*server.Server](i),
			serve.BuildInfo{Version: version, Commit: commit, Date: date},
		), nil
	})

	srv, err := do.Invoke[*serve.Server](injector)
	if err != nil {
		return err
	}

	return srv.Run(ctx)
}
