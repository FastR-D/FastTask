package httpapi

import (
	"context"
	"github.com/FastR-D/FastTask/internal/application"
	"github.com/FastR-D/FastTask/internal/config"
	"github.com/FastR-D/FastTask/internal/persistence"
	platformauth "github.com/FastR-D/FastTask/internal/platform/auth"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTelemetryRouteAuthenticationAndBounds(t *testing.T) {
	store, err := persistence.Open(filepath.Join(t.TempDir(), "activity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{PublicURL: "http://localhost", JWTSecret: strings.Repeat("s", 40), AccessTTL: time.Hour, RefreshTTL: time.Hour, AdminIdentifier: "activity-admin", AdminPassword: "test-only-password", AdminName: "Admin", WebDist: t.TempDir()}
	auth := platformauth.New(store, cfg)
	defer auth.Close()
	if err = auth.EnsureAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	_, access, _, err := auth.Login(ctx, cfg.AdminIdentifier, cfg.AdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := New(application.New(store), auth, cfg, nil)
	for _, tc := range []struct {
		body, token string
		want        int
	}{
		{`{"module":"account","metric_type":"active_seconds","value":7}`, "", 401},
		{`{"module":"account","metric_type":"active_seconds","value":7}`, access, 202},
		{`{"module":"account","metric_type":"active_seconds","value":301}`, access, 422},
		{`{"module":"account","metric_type":"active_seconds","value":0}`, access, 422},
		{`{"module":"account","metric_type":"tasks_completed","value":1}`, access, 422},
		{`{"module":"invalid/path","metric_type":"active_seconds","value":1}`, access, 422},
	} {
		req := httptest.NewRequest("POST", "/api/v1/telemetry/activity", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		res := httptest.NewRecorder()
		server.Engine.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Fatalf("got %d want %d: %s", res.Code, tc.want, res.Body.String())
		}
	}
}
