package auth

import "github.com/FastR-D/FastTask/internal/telemetry"

// Only authenticated local users are accepted. The worker resolves their active CAS link.
func (s *Service) RecordActivity(userID, module, metric string, value int64, resource, key string) {
	s.telemetry.Emit(telemetry.Event{Subject: userID, Module: module, MetricType: metric, Value: value, ResourceID: resource, IdempotencyKey: key})
}
func (s *Service) Close() { s.telemetry.Close() }
