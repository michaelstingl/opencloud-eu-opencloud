package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config/defaults"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		change func(*config.Config)
	}{
		{"http", func(c *config.Config) { c.Endpoint = "http://example.org" }},
		{"port range", func(c *config.Config) { c.Endpoint = "https://example.org:65536/hook" }},
		{"zero port", func(c *config.Config) { c.Endpoint = "https://example.org:0/hook" }},
		{"relative", func(c *config.Config) { c.Endpoint = "/hook" }},
		{"userinfo", func(c *config.Config) { c.Endpoint = "https://user:password@example.org" }},
		{"fragment", func(c *config.Config) { c.Endpoint = "https://example.org/#" }},
		{"bare space", func(c *config.Config) { c.SpaceID = "space" }},
		{"resource", func(c *config.Config) { c.SpaceID = "provider$space!node" }},
		{"empty token", func(c *config.Config) { c.Token = "" }},
		{"header injection", func(c *config.Config) { c.Token = "secret\r\nHeader:value" }},
		{"broker auth", func(c *config.Config) { c.Events.AuthUsername = "user" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := defaults.FullDefaultConfig()
			c.Endpoint = "https://example.org/hook?key=value"
			c.SpaceID = "provider$space"
			c.Token = "secret"
			if err := Validate(c); err != nil {
				t.Fatal(err)
			}
			tt.change(c)
			if Validate(c) == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
	if Validate(defaults.FullDefaultConfig()) == nil {
		t.Fatal("empty config accepted")
	}
}

func TestConfigSources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OC_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "webhooks.yaml"), []byte("endpoint: https://yaml.example.org/hook\nspace_id: provider$space\ntoken: yaml-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := defaults.FullDefaultConfig()
	if err := ParseConfig(c); err != nil {
		t.Fatal(err)
	}
	if c.Token != "yaml-secret" || c.Debug.Addr != "127.0.0.1:9290" || c.Events.Endpoint != "127.0.0.1:9233" {
		t.Fatal("YAML/defaults mismatch")
	}
	t.Setenv("WEBHOOKS_TOKEN", "env-secret")
	c = defaults.FullDefaultConfig()
	if err := ParseConfig(c); err != nil {
		t.Fatal(err)
	}
	if c.Token != "env-secret" {
		t.Fatal("environment did not override YAML")
	}
}
