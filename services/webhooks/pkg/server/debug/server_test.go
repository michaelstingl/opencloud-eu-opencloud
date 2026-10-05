package debug

import (
	"net/http/httptest"
	"testing"
	"time"

	nserver "github.com/nats-io/nats-server/v2/server"
	"github.com/opencloud-eu/opencloud/services/webhooks/pkg/config/defaults"
)

func TestReadinessWithAuthenticatedBroker(t *testing.T) {
	broker, err := nserver.NewServer(&nserver.Options{Host: "127.0.0.1", Port: -1, Username: "webhooks", Password: "test-secret", NoSigs: true, NoLog: true})
	if err != nil {
		t.Fatal(err)
	}
	go broker.Start()
	defer broker.Shutdown()
	if !broker.ReadyForConnections(5 * time.Second) {
		t.Fatal("broker unavailable")
	}
	cfg := defaults.FullDefaultConfig()
	cfg.Events.Endpoint = broker.ClientURL()
	cfg.Events.AuthUsername = "webhooks"
	cfg.Events.AuthPassword = "test-secret"
	server, err := Server(Config(cfg))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRecorder()
	server.Handler.ServeHTTP(r, httptest.NewRequest("GET", "/readyz", nil))
	if r.Code != 200 {
		t.Fatalf("readiness=%d body=%s", r.Code, r.Body.String())
	}
}
