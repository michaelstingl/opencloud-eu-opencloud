package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/opencloud-eu/opencloud/pkg/log"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config"
	"github.com/opencloud-eu/reva/v2/pkg/events/raw"
)

type message struct {
	jetstream.Msg
	body     []byte
	acks     int
	ackError error
}

func (m *message) Data() []byte                              { return m.body }
func (m *message) Metadata() (*jetstream.MsgMetadata, error) { return &jetstream.MsgMetadata{}, nil }
func (m *message) Ack() error                                { m.acks++; return m.ackError }

func TestDelivery(t *testing.T) {
	for _, status := range []int{204, 200, 302, 401, 403, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("invalid request")
				}
				body, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(body), `"id":"original-id"`) {
					t.Error("missing payload")
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(status)
			}))
			defer server.Close()
			client := server.Client()
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			s := &Service{cfg: &config.Config{Endpoint: server.URL, SpaceID: "provider$space", Token: "secret"}, logger: log.NopLogger(), client: client}
			m := &message{body: uploadEnvelope(t, nil)}
			s.process(context.Background(), m)
			want := 0
			if status == 204 {
				want = 1
			}
			if m.acks != want || calls != 1 {
				t.Fatalf("acks=%d calls=%d", m.acks, calls)
			}
		})
	}
}

func TestRetainsResponsibility(t *testing.T) {
	for _, kind := range []string{"tls", "timeout", "cancel", "lost response", "malformed", "ack failure"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch kind {
				case "timeout":
					select {
					case <-r.Context().Done():
					case <-time.After(200 * time.Millisecond):
					}
					return
				case "lost response":
					c, _, err := w.(http.Hijacker).Hijack()
					if err == nil {
						c.Close()
					}
					return
				}
				w.WriteHeader(204)
			}))
			defer server.Close()
			client := server.Client()
			if kind == "tls" {
				client = &http.Client{}
			}
			if kind == "timeout" {
				client.Timeout = 20 * time.Millisecond
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancel" {
				cancel()
			}
			s := &Service{cfg: &config.Config{Endpoint: server.URL, SpaceID: "provider$space", Token: "secret"}, logger: log.NopLogger(), client: client}
			m := &message{body: uploadEnvelope(t, nil)}
			if kind == "malformed" {
				m.body = []byte("{")
			}
			if kind == "ack failure" {
				m.ackError = errors.New("disconnected")
			}
			s.process(ctx, m)
			want := 0
			if kind == "ack failure" {
				want = 1
			}
			if m.acks != want {
				t.Fatalf("acks=%d", m.acks)
			}
		})
	}
}

func TestExcludedAcknowledged(t *testing.T) {
	s := &Service{cfg: &config.Config{SpaceID: "provider$space"}, logger: log.NopLogger()}
	m := &message{body: uploadEnvelope(t, func(u map[string]any, e *raw.RawEvent) { u["Failed"] = true })}
	s.process(context.Background(), m)
	if m.acks != 1 {
		t.Fatal("exclusion not acknowledged")
	}
}

func TestBrokerConnectionErrorDoesNotExposeCredentials(t *testing.T) {
	cfg := &config.Config{Events: config.Events{Endpoint: "nats://user:private-secret@localhost:invalid"}}
	_, err := New(context.Background(), cfg, log.NopLogger())
	if err == nil || strings.Contains(err.Error(), "private-secret") {
		t.Fatalf("unsafe connection error: %v", err)
	}
}
