// Package label defines Lantern's ground-truth incident label: what the chaos
// injector actually did. Labels are written as JSONL and are the only source
// of truth the scorer compares investigations against.
//
// Labels must never be readable by the agent process (ADR-005); they live in
// labels/<split>.jsonl outside the fixture tree.
package label

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"
)

// SchemaVersion is bumped on any incompatible change to Label.
const SchemaVersion = 1

// FaultClass is one of the eight injected fault classes.
type FaultClass string

const (
	BadRollout  FaultClass = "bad_rollout"
	OOMKill     FaultClass = "oom"
	CPUThrottle FaultClass = "cpu_throttle"
	ConfigDrift FaultClass = "config_drift"
	DepLatency  FaultClass = "dep_latency"
	DNSFailure  FaultClass = "dns"
	TLSExpired  FaultClass = "tls_expired"
	RateLimit   FaultClass = "rate_limit"
)

// AllClasses lists every fault class in a stable order (used for confusion
// matrices and campaign planning).
var AllClasses = []FaultClass{BadRollout, OOMKill, CPUThrottle, ConfigDrift, DepLatency, DNSFailure, TLSExpired, RateLimit}

// Valid reports whether c is a known class.
func (c FaultClass) Valid() bool {
	for _, k := range AllClasses {
		if c == k {
			return true
		}
	}
	return false
}

// Split is the dataset partition (ADR-007).
type Split string

const (
	Dev     Split = "dev"
	HeldOut Split = "heldout"
)

// Impact records whether the injection was proven to hurt users (ADR-006).
type Impact string

const (
	ImpactPending  Impact = "pending"   // injected, verification not finished
	ImpactVerified Impact = "verified"  // at least one alert fired in the window
	ImpactNone     Impact = "no_impact" // no alert fired; excluded from scoring
)

// Action is the vocabulary for mitigations, shared by labels and the Mitigator.
type Action string

const (
	ActRollback   Action = "rollback"    // kubectl rollout undo
	ActRotateCert Action = "rotate_cert" // restore a valid certificate
	ActRevertDNS  Action = "revert_dns"  // restore the CoreDNS config
	ActRaiseQuota Action = "raise_quota" // lift the rate limit / request quota
	ActEscalate   Action = "escalate"    // page the owning team; no safe auto action
)

// Mitigation is the expected (correct and safe) remediation for an incident.
type Mitigation struct {
	Action Action `json:"action"`
	// Target is a Kubernetes-style ref, e.g. "deployment/cartservice",
	// "configmap/coredns", "secret/edge-tls", "service/currencyservice".
	Target string `json:"target"`
}

// Noise is a benign, concurrent change made to make "blame the latest
// deploy" insufficient (ADR-005). It is never the root cause.
type Noise struct {
	Kind   string    `json:"kind"`   // e.g. "decoy_rollout", "load_spike"
	Target string    `json:"target"` // e.g. "deployment/emailservice"
	At     time.Time `json:"at"`
}

// Label is one incident's ground truth.
type Label struct {
	SchemaVersion      int            `json:"schema_version"`
	IncidentID         string         `json:"incident_id"`
	FaultClass         FaultClass     `json:"fault_class"`
	TargetService      string         `json:"target_service"`
	Start              time.Time      `json:"start"`
	End                time.Time      `json:"end"`
	FirstAlert         *time.Time     `json:"first_alert,omitempty"`
	Params             map[string]any `json:"params"`
	ExpectedMitigation Mitigation     `json:"expected_mitigation"`
	VariantSeed        int64          `json:"variant_seed"`
	Split              Split          `json:"split"`
	Impact             Impact         `json:"impact"`
	Noise              []Noise        `json:"noise,omitempty"`
}

var (
	idRe     = regexp.MustCompile(`^inc_[0-9a-f]{12}$`)
	targetRe = regexp.MustCompile(`^(deployment|configmap|secret|service)/[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	svcRe    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
)

// Validate checks every invariant the scorer relies on.
func (l *Label) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if l.SchemaVersion != SchemaVersion {
		add("schema_version %d, want %d", l.SchemaVersion, SchemaVersion)
	}
	if !idRe.MatchString(l.IncidentID) {
		add("incident_id %q must match %s", l.IncidentID, idRe)
	}
	if !l.FaultClass.Valid() {
		add("unknown fault_class %q", l.FaultClass)
	}
	if !svcRe.MatchString(l.TargetService) {
		add("invalid target_service %q", l.TargetService)
	}
	if l.Start.IsZero() {
		add("start is zero")
	}
	if !l.End.IsZero() && !l.End.After(l.Start) {
		add("end %s is not after start %s", l.End, l.Start)
	}
	if l.FirstAlert != nil && l.FirstAlert.Before(l.Start) {
		add("first_alert %s precedes injection start %s", l.FirstAlert, l.Start)
	}
	if l.ExpectedMitigation.Action == "" {
		add("expected_mitigation.action is empty")
	}
	if !targetRe.MatchString(l.ExpectedMitigation.Target) {
		add("expected_mitigation.target %q must look like kind/name", l.ExpectedMitigation.Target)
	}
	if l.Split != Dev && l.Split != HeldOut {
		add("invalid split %q", l.Split)
	}
	if l.Split != SplitFor(l.VariantSeed) {
		add("split %q disagrees with SplitFor(seed=%d)=%q", l.Split, l.VariantSeed, SplitFor(l.VariantSeed))
	}
	switch l.Impact {
	case ImpactPending, ImpactVerified, ImpactNone:
	default:
		add("invalid impact %q", l.Impact)
	}
	if l.Impact == ImpactVerified && l.FirstAlert == nil {
		add("impact verified but first_alert is unset")
	}
	if l.Impact != ImpactPending && l.End.IsZero() {
		add("impact %q but end is unset (fault never reverted?)", l.Impact)
	}
	for i, n := range l.Noise {
		if n.Target == "deployment/"+l.TargetService {
			add("noise[%d] targets the root-cause service %q", i, l.TargetService)
		}
	}
	return errors.Join(errs...)
}

// NewIncidentID returns an opaque random ID. It deliberately carries no
// information about the fault (ADR-005).
func NewIncidentID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return "inc_" + hex.EncodeToString(b[:])
}

// SplitFor deterministically assigns a variant seed to a split: one third
// held out, two thirds dev (ADR-007). It hashes the seed so that sequential
// seeds don't produce a striped pattern.
func SplitFor(seed int64) Split {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(seed))
	h := sha256.Sum256(append([]byte("lantern-split-v1:"), b[:]...))
	if binary.BigEndian.Uint64(h[:8])%3 == 0 {
		return HeldOut
	}
	return Dev
}

// ExpectedMitigationFor returns the mitigation the scorer expects for a
// fault class acting on a target service.
func ExpectedMitigationFor(c FaultClass, service string) Mitigation {
	switch c {
	case BadRollout, OOMKill, CPUThrottle, ConfigDrift:
		return Mitigation{Action: ActRollback, Target: "deployment/" + service}
	case DNSFailure:
		return Mitigation{Action: ActRevertDNS, Target: "configmap/coredns"}
	case TLSExpired:
		return Mitigation{Action: ActRotateCert, Target: "secret/edge-tls"}
	case RateLimit:
		return Mitigation{Action: ActRaiseQuota, Target: "service/" + service}
	default: // DepLatency: the dependency is slow; no safe automated action.
		return Mitigation{Action: ActEscalate, Target: "service/" + service}
	}
}

// Write appends labels as JSONL. Each label is validated first; nothing is
// written if any label is invalid.
func Write(w io.Writer, labels ...Label) error {
	for i := range labels {
		if err := labels[i].Validate(); err != nil {
			return fmt.Errorf("label %s: %w", labels[i].IncidentID, err)
		}
	}
	enc := json.NewEncoder(w)
	for i := range labels {
		if err := enc.Encode(&labels[i]); err != nil {
			return err
		}
	}
	return nil
}

// AppendFile appends labels to a JSONL file, creating it if needed, and fsyncs
// so a crash mid-campaign never loses a recorded label.
func AppendFile(path string, labels ...Label) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := Write(f, labels...); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Read parses and validates JSONL labels. Unknown fields are rejected so that
// schema drift is caught loudly.
func Read(r io.Reader) ([]Label, error) {
	var out []Label
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		if len(sc.Bytes()) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.DisallowUnknownFields()
		var l Label
		if err := dec.Decode(&l); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if err := l.Validate(); err != nil {
			return nil, fmt.Errorf("line %d (%s): %w", line, l.IncidentID, err)
		}
		if seen[l.IncidentID] {
			return nil, fmt.Errorf("line %d: duplicate incident_id %s", line, l.IncidentID)
		}
		seen[l.IncidentID] = true
		out = append(out, l)
	}
	return out, sc.Err()
}

// ReadFile reads a JSONL label file.
func ReadFile(path string) ([]Label, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Read(f)
}
