// Package faultgate is a small fault-injecting reverse proxy (ADR-011).
//
// It sits permanently in front of selected Online Boutique services in
// passthrough mode. The chaos injector flips rules on through an admin API:
//
//   - error injection: a share of gRPC calls get a status code such as
//     RESOURCE_EXHAUSTED (or HTTP 429 on the HTTP edge),
//   - added latency with jitter,
//   - dropping all live connections, so clients reconnect (and re-resolve
//     DNS, or re-handshake TLS),
//   - a TLS edge whose certificate is reloaded from disk, so rotating the
//     backing Secret to an expired certificate breaks new handshakes.
//
// Faultgate never logs to stdout per request and its admin API is not
// scraped, so injections leave no fingerprints in the recorded telemetry
// (ADR-005).
package faultgate

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"
)

// Rule is the active fault for one listener. The zero value is passthrough.
type Rule struct {
	// ErrorRate is the probability in [0,1] that a request is rejected.
	ErrorRate float64 `json:"error_rate"`
	// GRPCCode is the gRPC status code returned for rejected gRPC calls
	// (8 = RESOURCE_EXHAUSTED). Ignored for HTTP listeners.
	GRPCCode int `json:"grpc_code,omitempty"`
	// HTTPStatus is returned for rejected plain-HTTP requests (default 429).
	HTTPStatus int `json:"http_status,omitempty"`
	// Message is the error message sent to the client.
	Message string `json:"message,omitempty"`
	// LatencyMs is added before forwarding (or rejecting) each request.
	LatencyMs int `json:"latency_ms,omitempty"`
	// JitterMs adds uniform random latency in [0, JitterMs).
	JitterMs int `json:"jitter_ms,omitempty"`
}

// Passthrough reports whether the rule changes nothing.
func (r Rule) Passthrough() bool {
	return r.ErrorRate == 0 && r.LatencyMs == 0 && r.JitterMs == 0
}

// Validate rejects nonsensical rules.
func (r Rule) Validate() error {
	var errs []error
	if r.ErrorRate < 0 || r.ErrorRate > 1 {
		errs = append(errs, fmt.Errorf("error_rate %v outside [0,1]", r.ErrorRate))
	}
	if r.GRPCCode < 0 || r.GRPCCode > 16 {
		errs = append(errs, fmt.Errorf("grpc_code %d outside 0..16", r.GRPCCode))
	}
	if r.HTTPStatus != 0 && (r.HTTPStatus < 400 || r.HTTPStatus > 599) {
		errs = append(errs, fmt.Errorf("http_status %d is not an error status", r.HTTPStatus))
	}
	if r.LatencyMs < 0 || r.LatencyMs > 60_000 || r.JitterMs < 0 || r.JitterMs > 60_000 {
		errs = append(errs, errors.New("latency_ms and jitter_ms must be within 0..60000"))
	}
	return errors.Join(errs...)
}

// delay returns the latency to add for one request.
func (r Rule) delay(rng func() float64) time.Duration {
	d := time.Duration(r.LatencyMs) * time.Millisecond
	if r.JitterMs > 0 {
		d += time.Duration(rng() * float64(r.JitterMs) * float64(time.Millisecond))
	}
	return d
}

// reject decides whether to reject one request.
func (r Rule) reject(rng func() float64) bool {
	return r.ErrorRate > 0 && rng() < r.ErrorRate
}

// ruleStore holds one listener's active rule.
type ruleStore struct {
	mu      sync.RWMutex
	rule    Rule
	since   time.Time
	rejects uint64
	total   uint64
	rng     func() float64
}

func newRuleStore() *ruleStore { return &ruleStore{rng: rand.Float64} }

func (s *ruleStore) get() Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rule
}

func (s *ruleStore) set(r Rule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rule, s.since = r, time.Now()
}

func (s *ruleStore) count(rejected bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total++
	if rejected {
		s.rejects++
	}
}
