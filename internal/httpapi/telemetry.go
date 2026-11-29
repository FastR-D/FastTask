package httpapi

import (
	"context"
	"net/http"
)

func (s *Server) registerTelemetry() {
	type input struct {
		Body struct {
			Module     string `json:"module" pattern:"^[a-z0-9._-]{1,64}$"`
			MetricType string `json:"metric_type" enum:"active_seconds"`
			Value      int64  `json:"value" minimum:"1" maximum:"300"`
		}
	}
	type output struct {
		Body struct {
			OK bool `json:"ok"`
		}
	}
	register(s.API, "record-activity", http.MethodPost, "/telemetry/activity", "Record foreground application activity", userSecurity(), func(ctx context.Context, in *input) (*output, error) {
		s.auth.RecordActivity(principal(ctx).UserID, in.Body.Module, in.Body.MetricType, in.Body.Value, "", "")
		out := &output{}
		out.Body.OK = true
		return out, nil
	})
}
