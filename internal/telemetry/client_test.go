package telemetry

import (
	"context"
	"encoding/json"
	"github.com/FastR-D/FastTask/internal/config"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestActivityDeliveryIdentityAndEncoding(t *testing.T) {
	var received []Event
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
		if !ok || id != "task+client" || secret != "secret+%: space" || r.URL.Path != "/api/v1/telemetry/events" {
			t.Error("invalid OAuth authentication")
		}
		var body struct {
			Events []Event `json:"events"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		received = append(received, body.Events...)
		w.WriteHeader(202)
	}))
	defer upstream.Close()
	reporter := New(config.Config{FastCASIssuer: upstream.URL, FastCASClientID: "task+client", FastCASClientSecret: "secret+%: space"}, func(_ context.Context, id string) string {
		if id == "local-user" {
			return "cas-subject"
		}
		return ""
	})
	reporter.Emit(Event{Subject: "local-user", Module: "account", MetricType: "active_seconds", Value: 7})
	reporter.Emit(Event{Subject: "unlinked", Module: "tasks", MetricType: "tasks_created", Value: 1})
	reporter.Close()
	if len(received) != 1 {
		t.Fatalf("got %d events", len(received))
	}
	e := received[0]
	if e.Subject != "cas-subject" || e.Value != 7 || e.Unit != "seconds" || e.Module != "account" || e.IdempotencyKey == "" || e.OccurredAt.IsZero() {
		t.Fatalf("invalid event: %+v", e)
	}
}
