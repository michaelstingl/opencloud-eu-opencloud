package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/opencloud-eu/opencloud/pkg/generators"
	"github.com/opencloud-eu/opencloud/pkg/log"
	ocnats "github.com/opencloud-eu/opencloud/pkg/nats"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config"
	"github.com/opencloud-eu/reva/v2/pkg/events"
)

const (
	consumerName   = "webhooks"
	connectTimeout = 5 * time.Second
	setupTimeout   = 10 * time.Second
	ackWait        = 30 * time.Second
	httpTimeout    = 10 * time.Second
)

// Service serially delivers events and retains broker responsibility until HTTP 204.
type Service struct {
	cfg      *config.Config
	logger   log.Logger
	conn     *nats.Conn
	consumer jetstream.Consumer
	client   *http.Client
}

// New opens an owned broker connection and resumes the dedicated durable consumer.
func New(ctx context.Context, cfg *config.Config, logger log.Logger) (*Service, error) {
	opts := []nats.Option{
		nats.Name(generators.GenerateConnectionName(cfg.Service.Name, generators.NTypeBus)),
		nats.Timeout(connectTimeout),
	}
	if secure := ocnats.Secure(cfg.Events.EnableTLS, cfg.Events.TLSInsecure, cfg.Events.TLSRootCACertificate); secure != nil {
		opts = append(opts, secure)
	}
	if cfg.Events.AuthUsername != "" {
		opts = append(opts, nats.UserInfo(cfg.Events.AuthUsername, cfg.Events.AuthPassword))
	}
	conn, err := nats.Connect(cfg.Events.Endpoint, opts...)
	if err != nil {
		return nil, fmt.Errorf("connect to webhook event broker (%T)", err)
	}
	s := &Service{cfg: cfg, logger: logger, conn: conn, client: &http.Client{
		Timeout:       httpTimeout,
		Transport:     http.DefaultTransport.(*http.Transport).Clone(),
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}}
	js, err := jetstream.New(conn)
	if err != nil {
		s.Close()
		return nil, err
	}
	setupCtx, cancel := context.WithTimeout(ctx, setupTimeout)
	defer cancel()
	s.consumer, err = js.CreateOrUpdateConsumer(setupCtx, events.MainQueueName, jetstream.ConsumerConfig{
		Durable: consumerName, DeliverPolicy: jetstream.DeliverNewPolicy,
		AckPolicy: jetstream.AckExplicitPolicy, AckWait: ackWait,
		MaxAckPending: 1, MaxDeliver: -1,
	})
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("initialize webhook consumer: %w", err)
	}
	return s, nil
}

// Close releases local resources without deleting the consumer or acknowledging pending messages.
func (s *Service) Close() {
	s.conn.Close()
	s.client.CloseIdleConnections()
}

// Run processes at most one message/request at a time. The broker owns redelivery timing.
func (s *Service) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		pullCtx, cancel := context.WithTimeout(ctx, time.Second)
		msg, err := s.consumer.Next(jetstream.FetchContext(pullCtx))
		cancel()
		if ctx.Err() != nil {
			return nil //nolint:nilerr // Shutdown cancellation is expected to interrupt the pull.
		}
		if errors.Is(err, nats.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
			continue
		}
		if err != nil {
			return fmt.Errorf("receive webhook event: %w", err)
		}
		s.process(ctx, msg)
	}
	return nil
}

func (s *Service) process(ctx context.Context, msg jetstream.Msg) {
	body, id, err := payload(msg.Data(), s.cfg.SpaceID)
	entry := s.logger.With().Str("event_id", id)
	meta, metaErr := msg.Metadata()
	if metaErr == nil {
		entry = entry.Uint64("stream_sequence", meta.Sequence.Stream)
	}
	logger := entry.Logger()
	if err != nil {
		logger.Error().Err(err).Msg("Invalid webhook event; leaving unacknowledged")
		return
	}
	if body != nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.Endpoint, bytes.NewReader(body))
		if err != nil {
			logger.Error().Msg("Failed to construct webhook request")
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
		resp, err := s.client.Do(req)
		if err != nil {
			// HTTP errors can contain the endpoint query. Log only the error type.
			logger.Error().Str("error_type", fmt.Sprintf("%T", err)).Msg("Webhook request failed; leaving unacknowledged")
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			logger.Warn().Int("status", resp.StatusCode).Msg("Webhook receiver did not confirm delivery")
			return
		}
	}
	if ctx.Err() != nil {
		return
	}
	err = msg.Ack()
	if err != nil {
		logger.Error().Err(err).Msg("Failed to acknowledge webhook event")
		return
	}
	if body != nil {
		logger.Info().Msg("Webhook delivered")
	}
}
