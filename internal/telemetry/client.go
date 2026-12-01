// Package telemetry provides bounded, best-effort reporting without delaying requests.
package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/FastR-D/FastTask/internal/config"
)

type Event struct {
	IdempotencyKey string    `json:"idempotency_key"`
	Subject        string    `json:"subject"`
	Module         string    `json:"module"`
	MetricType     string    `json:"metric_type"`
	Value          int64     `json:"value"`
	Unit           string    `json:"unit"`
	ResourceID     string    `json:"resource_id,omitempty"`
	OccurredAt     time.Time `json:"occurred_at"`
}
type Client struct {
	issuer, clientID, secret string
	eventsHTTP               *http.Client
	resolve                  func(context.Context, string) string
	mu                       sync.Mutex
	queue                    []Event
	running, closed          bool
	workers                  sync.WaitGroup
}

func New(c config.Config, resolve func(context.Context, string) string) *Client {
	if c.FastCASDisabled {
		return nil
	}
	return &Client{issuer: strings.TrimRight(c.FastCASIssuer, "/"), clientID: c.FastCASClientID, secret: c.FastCASClientSecret, resolve: resolve,
		eventsHTTP: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *Client) Configured() bool {
	return c != nil && c.issuer != "" && c.clientID != "" && c.secret != ""
}

// Emit never waits on network I/O. A full queue drops new events; telemetry must
// not exhaust resources or interfere with the application during an outage.
func (c *Client) Emit(e Event) {
	if !c.Configured() || e.Subject == "" {
		return
	}
	if e.IdempotencyKey == "" {
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			return
		}
		e.IdempotencyKey = hex.EncodeToString(key[:])
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now().UTC()
	}
	if e.Unit == "" {
		e.Unit = "count"
		if e.MetricType == "active_seconds" {
			e.Unit = "seconds"
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || len(c.queue) >= 1000 {
		return
	}
	c.queue = append(c.queue, e)
	if !c.running {
		c.running = true
		c.workers.Add(1)
		go c.run()
	}
}
func (c *Client) run() {
	defer c.workers.Done()
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	<-timer.C
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.running = false
			c.mu.Unlock()
			return
		}
		n := min(len(c.queue), 100)
		batch := append([]Event(nil), c.queue[:n]...)
		c.queue = c.queue[n:]
		c.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		resolved := make([]Event, 0, len(batch))
		for _, event := range batch {
			event.Subject = c.resolve(ctx, event.Subject)
			if event.Subject != "" {
				resolved = append(resolved, event)
			}
		}
		cancel()
		if len(resolved) == 0 {
			continue
		}
		payload, _ := json.Marshal(struct {
			Events []Event `json:"events"`
		}{resolved})
		// Best effort, with no unbounded retries during a provider outage.
		req, err := http.NewRequest(http.MethodPost, c.issuer+"/api/v1/telemetry/events", bytes.NewReader(payload))
		if err != nil {
			continue
		}
		req.SetBasicAuth(url.QueryEscape(c.clientID), url.QueryEscape(c.secret))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-FastCAS-Activity-Aggregation", "daily")
		if res, err := c.eventsHTTP.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
			res.Body.Close()
		}
	}
}

// Close stops accepting events and waits for the bounded queue to drain.
func (c *Client) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.workers.Wait()
}
