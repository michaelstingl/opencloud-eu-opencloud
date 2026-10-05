// Package parser loads and validates webhook configuration.
package parser

import (
	"errors"
	"net"
	"net/url"
	"strings"

	occfg "github.com/opencloud-eu/opencloud/pkg/config"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config/defaults"

	"github.com/opencloud-eu/opencloud/pkg/config/envdecode"
	"github.com/opencloud-eu/reva/v2/pkg/storagespace"
)

// ParseConfig loads configuration from known paths.
func ParseConfig(cfg *config.Config) error {
	err := occfg.BindSourcesToStructs(cfg.Service.Name, cfg)
	if err != nil {
		return err
	}

	defaults.EnsureDefaults(cfg)

	// load all env variables relevant to the config in the current context.
	err = envdecode.Decode(cfg)
	if err != nil {
		// no environment variable set for this config is an expected "error"
		if !errors.Is(err, envdecode.ErrNoTargetFieldsAreSet) {
			return err
		}
	}

	defaults.Sanitize(cfg)

	return Validate(cfg)
}

// Validate validates the configuration
func Validate(cfg *config.Config) error {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.Contains(cfg.Endpoint, "#") {
		return errors.New("webhooks endpoint must be an absolute HTTPS URL without user information or a fragment")
	}
	if u.Port() != "" || strings.HasSuffix(u.Host, ":") {
		port, portErr := net.LookupPort("tcp", u.Port())
		if portErr != nil || port == 0 {
			return errors.New("webhooks endpoint port must be between 1 and 65535")
		}
	}
	provider, space, node, err := storagespace.SplitID(cfg.SpaceID)
	if err != nil || provider == "" || space == "" || node != "" || strings.ContainsAny(cfg.SpaceID, "! /\\\t\r\n") || strings.Count(cfg.SpaceID, "$") != 1 {
		return errors.New("webhooks space ID must contain a provider and Space ID without a resource suffix")
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return errors.New("webhooks token is required")
	}
	for _, c := range cfg.Token {
		if c < 0x21 || c > 0x7e {
			return errors.New("webhooks token must contain printable ASCII without whitespace")
		}
	}
	if (cfg.Events.AuthUsername == "") != (cfg.Events.AuthPassword == "") {
		return errors.New("webhooks event broker username and password must be configured together")
	}
	return nil
}
