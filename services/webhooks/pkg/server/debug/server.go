package debug

import (
	"context"
	"fmt"
	"net/http"

	natsclient "github.com/nats-io/nats.go"
	"github.com/opencloud-eu/opencloud/pkg/checks"
	"github.com/opencloud-eu/opencloud/pkg/handlers"
	"github.com/opencloud-eu/opencloud/pkg/nats"
	"github.com/opencloud-eu/opencloud/pkg/service/debug"
	"github.com/opencloud-eu/opencloud/pkg/version"
)

// Server initializes the debug service and server.
func Server(opts ...Option) (*http.Server, error) {
	options := newOptions(opts...)

	secureOption := nats.Secure(
		options.Config.Events.EnableTLS,
		options.Config.Events.TLSInsecure,
		options.Config.Events.TLSRootCACertificate,
	)
	optionsList := []natsclient.Option{}
	if secureOption != nil {
		optionsList = append(optionsList, secureOption)
	}
	if options.Config.Events.AuthUsername != "" {
		optionsList = append(optionsList, natsclient.UserInfo(options.Config.Events.AuthUsername, options.Config.Events.AuthPassword))
	}
	check := checks.NewNatsCheck(options.Config.Events.Endpoint, optionsList...)
	safeCheck := func(ctx context.Context) error {
		err := check(ctx)
		if err != nil {
			return fmt.Errorf("webhook broker readiness check failed (%T)", err)
		}
		return nil
	}
	readyHandlerConfiguration := handlers.NewCheckHandlerConfiguration().
		WithLogger(options.Logger).
		WithCheck("nats reachability", safeCheck)

	return debug.NewService(
		debug.Logger(options.Logger),
		debug.Name(options.Config.Service.Name),
		debug.Version(version.GetString()),
		debug.Address(options.Config.Debug.Addr),
		debug.Token(options.Config.Debug.Token),
		debug.Pprof(options.Config.Debug.Pprof),
		debug.Zpages(options.Config.Debug.Zpages),
		debug.Ready(handlers.NewCheckHandler(readyHandlerConfiguration)),
	), nil
}
