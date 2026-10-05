// Package config defines the webhook service configuration.
package config

import (
	"context"

	"github.com/opencloud-eu/opencloud/pkg/shared"
)

// Config combines all available configuration parts.
type Config struct {
	Commons  *shared.Commons `yaml:"-"` // don't use this directly as configuration for a service
	Service  Service         `yaml:"-"`
	LogLevel string          `yaml:"loglevel" env:"OC_LOG_LEVEL;WEBHOOKS_LOG_LEVEL" desc:"The log level. Valid values are: 'panic', 'fatal', 'error', 'warn', 'info', 'debug', 'trace'." introductionVersion:"%%NEXT%%"`
	Debug    Debug           `yaml:"debug"`

	Events   Events `yaml:"events"`
	Endpoint string `yaml:"endpoint" env:"WEBHOOKS_ENDPOINT" desc:"The HTTPS endpoint receiving upload events." introductionVersion:"%%NEXT%%"`
	SpaceID  string `yaml:"space_id" env:"WEBHOOKS_SPACE_ID" desc:"The provider-qualified ID of the Project Space to subscribe to." introductionVersion:"%%NEXT%%"`
	Token    string `yaml:"token" env:"WEBHOOKS_TOKEN" desc:"The bearer token sent to the webhook endpoint." introductionVersion:"%%NEXT%%" mask:"password"`

	Context context.Context `yaml:"-"`
}

// Events combines the configuration options for the event bus.
type Events struct {
	Endpoint             string `yaml:"endpoint" env:"OC_EVENTS_ENDPOINT;WEBHOOKS_EVENTS_ENDPOINT" desc:"The address of the event system. The event system is the message queuing service. It is used as message broker for the microservice architecture." introductionVersion:"%%NEXT%%"`
	Cluster              string `yaml:"cluster" env:"OC_EVENTS_CLUSTER;WEBHOOKS_EVENTS_CLUSTER" desc:"The clusterID of the event system. The event system is the message queuing service. It is used as message broker for the microservice architecture. Mandatory when using NATS as event system." introductionVersion:"%%NEXT%%"`
	TLSInsecure          bool   `yaml:"tls_insecure" env:"OC_INSECURE;OC_EVENTS_TLS_INSECURE;WEBHOOKS_EVENTS_TLS_INSECURE" desc:"Whether to verify the server TLS certificates." introductionVersion:"%%NEXT%%"`
	TLSRootCACertificate string `yaml:"tls_root_ca_certificate" env:"OC_EVENTS_TLS_ROOT_CA_CERTIFICATE;WEBHOOKS_EVENTS_TLS_ROOT_CA_CERTIFICATE" desc:"The root CA certificate used to validate the server's TLS certificate. If provided WEBHOOKS_EVENTS_TLS_INSECURE will be seen as false." introductionVersion:"%%NEXT%%"`
	EnableTLS            bool   `yaml:"enable_tls" env:"OC_EVENTS_ENABLE_TLS;WEBHOOKS_EVENTS_ENABLE_TLS" desc:"Enable TLS for the connection to the events broker. The events broker is the OpenCloud service which receives and delivers events between the services." introductionVersion:"%%NEXT%%"`
	AuthUsername         string `yaml:"username" env:"OC_EVENTS_AUTH_USERNAME;WEBHOOKS_EVENTS_AUTH_USERNAME" desc:"The username to authenticate with the events broker. The events broker is the OpenCloud service which receives and delivers events between the services." introductionVersion:"%%NEXT%%"`
	AuthPassword         string `yaml:"password" env:"OC_EVENTS_AUTH_PASSWORD;WEBHOOKS_EVENTS_AUTH_PASSWORD" desc:"The password to authenticate with the events broker. The events broker is the OpenCloud service which receives and delivers events between the services." introductionVersion:"%%NEXT%%" mask:"password"`
}
