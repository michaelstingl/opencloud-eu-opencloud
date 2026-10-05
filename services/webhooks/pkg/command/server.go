package command

import (
	"context"
	"fmt"
	"os/signal"

	"github.com/opencloud-eu/opencloud/pkg/config/configlog"
	"github.com/opencloud-eu/opencloud/pkg/log"
	"github.com/opencloud-eu/opencloud/pkg/runner"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config/parser"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/server/debug"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/service"
	"github.com/spf13/cobra"
)

// Server is the entrypoint for the server command.
func Server(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "server",
		Short: fmt.Sprintf("start the %s service without runtime (unsupervised mode)", cfg.Service.Name),
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return configlog.ReturnFatal(parser.ParseConfig(cfg))
		},
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := cfg.Context
			if ctx == nil {
				var cancel context.CancelFunc
				ctx, cancel = signal.NotifyContext(context.Background(), runner.StopSignals...)
				defer cancel()
			}
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			logger := log.Configure(cfg.Service.Name, cfg.Commons, cfg.LogLevel)
			svc, err := service.New(ctx, cfg, logger)
			if err != nil {
				return err
			}
			defer svc.Close()
			debugServer, err := debug.Server(debug.Logger(logger), debug.Context(ctx), debug.Config(cfg))
			if err != nil {
				return err
			}
			group := runner.NewGroup()
			group.Add(runner.New(cfg.Service.Name+".svc", func() error { return svc.Run(ctx) }, func() { cancel() }))
			group.Add(runner.NewGolangHttpServerRunner(cfg.Service.Name+".debug", debugServer))
			for _, result := range group.Run(ctx) {
				if result.RunnerError != nil {
					return result.RunnerError
				}
			}
			return nil
		},
	}
}
