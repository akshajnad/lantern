// Package replay defines Lantern's recorded-incident fixtures and reads and
// writes them. obs-mcp serves the same tool contract from a fixture as from
// live backends (ADR-003), so evaluation is deterministic and free.
//
// A fixture never contains the ground-truth label (ADR-005).
//
// Layout of fixtures/v<SchemaVersion>/<incident_id>/:
//
//	manifest.json        window, alert time, per-file checksums
//	snapshot.json        pre-incident topology: services, deployments, configmaps
//	alerts.json          alert firing intervals in the window
//	changes.json         change records (audit log + ReplicaSet history)
//	logs.jsonl.zst       application log lines
//	events.jsonl.zst     Kubernetes events
//	metrics.jsonl.zst    metric catalog, 15 s step
//	traces.jsonl.zst     spans (all error traces + slow + a sample)
package replay

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// SchemaVersion is the fixture format version (the fixtures/v<N> directory).
const SchemaVersion = 1

// Window is the recorded time range.
type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Contains reports whether t is within the window.
func (w Window) Contains(t time.Time) bool { return !t.Before(w.Start) && !t.After(w.End) }

// FileInfo describes one fixture file.
type FileInfo struct {
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
	Records int    `json:"records"`
}

// Manifest is fixture metadata. AlertTime is "now" at the start of an
// investigation; replay never serves data later than AlertTime + elapsed.
type Manifest struct {
	SchemaVersion int                 `json:"schema_version"`
	IncidentID    string              `json:"incident_id"`
	RecordedAt    time.Time           `json:"recorded_at"`
	Window        Window              `json:"window"`
	AlertTime     time.Time           `json:"alert_time"`
	Files         map[string]FileInfo `json:"files"`
	Recorder      string              `json:"recorder"`
}

// LogRecord is one log line.
type LogRecord struct {
	TS        time.Time         `json:"ts"`
	Service   string            `json:"service"`
	Pod       string            `json:"pod,omitempty"`
	Container string            `json:"container,omitempty"`
	Severity  string            `json:"severity,omitempty"`
	Body      string            `json:"body"`
	Attrs     map[string]string `json:"attrs,omitempty"`
}

// Event is a Kubernetes event, sanitized (no managedFields).
type Event struct {
	TS        time.Time `json:"ts"`
	Type      string    `json:"type"` // Normal | Warning
	Reason    string    `json:"reason"`
	Message   string    `json:"message"`
	Kind      string    `json:"kind"` // involved object kind
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Count     int       `json:"count,omitempty"`
	Source    string    `json:"source,omitempty"`
}

// Series is one metric series from the catalog.
type Series struct {
	Metric string            `json:"metric"` // catalog name, e.g. "server_error_ratio"
	Labels map[string]string `json:"labels"`
	Points []Point           `json:"points"`
}

// Point is a sample: unix-seconds timestamp and value.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Span is one span, flattened from OTLP.
type Span struct {
	TraceID  string            `json:"trace_id"`
	SpanID   string            `json:"span_id"`
	ParentID string            `json:"parent_id,omitempty"`
	Service  string            `json:"service"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind"`
	Start    time.Time         `json:"start"`
	End      time.Time         `json:"end"`
	Status   string            `json:"status,omitempty"` // "", "ok", "error"
	Message  string            `json:"message,omitempty"`
	Attrs    map[string]string `json:"attrs,omitempty"`
}

// AlertInterval is one alert instance's firing interval.
type AlertInterval struct {
	Name     string            `json:"name"`
	Service  string            `json:"service,omitempty"`
	Labels   map[string]string `json:"labels"`
	FiringAt time.Time         `json:"firing_at"`
	// ResolvedAt is zero if the alert was still firing at window end.
	ResolvedAt time.Time `json:"resolved_at,omitzero"`
	Summary    string    `json:"summary,omitempty"`
}

// Change is one change to the system, as an SRE's change log would show it.
type Change struct {
	TS        time.Time `json:"ts"`
	Kind      string    `json:"kind"` // deployment | configmap | secret | service
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Verb      string    `json:"verb"`
	User      string    `json:"user,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Revision  string    `json:"revision,omitempty"`
	Cause     string    `json:"cause,omitempty"` // kubernetes.io/change-cause
	Summary   string    `json:"summary"`
	Diff      []string  `json:"diff,omitempty"` // human-readable field diffs
}

// Snapshot is the pre-incident system state used for topology.
type Snapshot struct {
	TakenAt     time.Time           `json:"taken_at"`
	Services    []ServiceInfo       `json:"services"`
	Deployments []DeploymentInfo    `json:"deployments"`
	ConfigMaps  map[string]string   `json:"configmaps"` // "ns/name/key" -> content
	Extra       map[string][]string `json:"extra,omitempty"`
}

// ServiceInfo is a Kubernetes Service.
type ServiceInfo struct {
	Name      string   `json:"name"`
	ClusterIP string   `json:"cluster_ip"`
	Ports     []string `json:"ports"`
	Type      string   `json:"type"`
}

// DeploymentInfo is a Deployment's serving template.
type DeploymentInfo struct {
	Name      string            `json:"name"`
	Image     string            `json:"image"`
	Replicas  int32             `json:"replicas"`
	Env       map[string]string `json:"env"`
	Resources map[string]string `json:"resources"`
	Revision  string            `json:"revision"`
}

// Fixture is a fully loaded incident.
type Fixture struct {
	Manifest Manifest
	Snapshot Snapshot
	Alerts   []AlertInterval
	Changes  []Change
	Logs     []LogRecord
	Events   []Event
	Metrics  []Series
	Spans    []Span
}

// File names.
const (
	fManifest = "manifest.json"
	fSnapshot = "snapshot.json"
	fAlerts   = "alerts.json"
	fChanges  = "changes.json"
	fLogs     = "logs.jsonl.zst"
	fEvents   = "events.jsonl.zst"
	fMetrics  = "metrics.jsonl.zst"
	fTraces   = "traces.jsonl.zst"
)

// Write writes a fixture into dir/<incident_id>/ and returns the directory.
// The manifest's Files map is filled in.
func Write(root string, fx *Fixture) (string, error) {
	if fx.Manifest.IncidentID == "" {
		return "", errors.New("manifest.incident_id is empty")
	}
	dir := filepath.Join(root, fx.Manifest.IncidentID)
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(tmp) // never leave a half-written fixture behind
		}
	}()
	fx.Manifest.SchemaVersion = SchemaVersion
	fx.Manifest.Files = map[string]FileInfo{}
	sortFixture(fx)

	jsonFiles := []struct {
		name string
		v    any
		n    int
	}{
		{fSnapshot, fx.Snapshot, len(fx.Snapshot.Services) + len(fx.Snapshot.Deployments)},
		{fAlerts, fx.Alerts, len(fx.Alerts)},
		{fChanges, fx.Changes, len(fx.Changes)},
	}
	for _, f := range jsonFiles {
		b, err := json.MarshalIndent(f.v, "", "  ")
		if err != nil {
			return "", err
		}
		if err := writeFile(filepath.Join(tmp, f.name), b, f.n, fx.Manifest.Files); err != nil {
			return "", err
		}
	}
	if err := writeJSONL(filepath.Join(tmp, fLogs), fx.Logs, fx.Manifest.Files); err != nil {
		return "", err
	}
	if err := writeJSONL(filepath.Join(tmp, fEvents), fx.Events, fx.Manifest.Files); err != nil {
		return "", err
	}
	if err := writeJSONL(filepath.Join(tmp, fMetrics), fx.Metrics, fx.Manifest.Files); err != nil {
		return "", err
	}
	if err := writeJSONL(filepath.Join(tmp, fTraces), fx.Spans, fx.Manifest.Files); err != nil {
		return "", err
	}
	mb, _ := json.MarshalIndent(fx.Manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, fManifest), mb, 0o644); err != nil {
		return "", err
	}
	_ = os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	ok = true
	return dir, nil
}

// sortFixture makes output byte-stable for identical inputs.
func sortFixture(fx *Fixture) {
	sort.SliceStable(fx.Logs, func(i, j int) bool { return fx.Logs[i].TS.Before(fx.Logs[j].TS) })
	sort.SliceStable(fx.Events, func(i, j int) bool { return fx.Events[i].TS.Before(fx.Events[j].TS) })
	sort.SliceStable(fx.Changes, func(i, j int) bool { return fx.Changes[i].TS.Before(fx.Changes[j].TS) })
	sort.SliceStable(fx.Alerts, func(i, j int) bool { return fx.Alerts[i].FiringAt.Before(fx.Alerts[j].FiringAt) })
	sort.SliceStable(fx.Spans, func(i, j int) bool {
		if fx.Spans[i].TraceID != fx.Spans[j].TraceID {
			return fx.Spans[i].TraceID < fx.Spans[j].TraceID
		}
		return fx.Spans[i].Start.Before(fx.Spans[j].Start)
	})
	sort.SliceStable(fx.Metrics, func(i, j int) bool {
		if fx.Metrics[i].Metric != fx.Metrics[j].Metric {
			return fx.Metrics[i].Metric < fx.Metrics[j].Metric
		}
		return labelKey(fx.Metrics[i].Labels) < labelKey(fx.Metrics[j].Labels)
	})
}

func labelKey(l map[string]string) string {
	ks := make([]string, 0, len(l))
	for k := range l {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	for _, k := range ks {
		sb.WriteString(k + "=" + l[k] + ",")
	}
	return sb.String()
}

func writeFile(path string, b []byte, records int, files map[string]FileInfo) error {
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	files[filepath.Base(path)] = FileInfo{SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(b)), Records: records}
	return nil
}

func writeJSONL[T any](path string, items []T, files map[string]FileInfo) error {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	for i := range items {
		if err := enc.Encode(&items[i]); err != nil {
			return err
		}
	}
	zw, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	b := zw.EncodeAll([]byte(buf.String()), nil)
	zw.Close()
	return writeFile(path, b, len(items), files)
}

// Load reads and verifies a fixture directory.
func Load(dir string) (*Fixture, error) {
	fx := &Fixture{}
	if err := readJSON(filepath.Join(dir, fManifest), &fx.Manifest); err != nil {
		return nil, err
	}
	if fx.Manifest.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%s: schema_version %d, this build reads %d", dir, fx.Manifest.SchemaVersion, SchemaVersion)
	}
	for name, fi := range fx.Manifest.Files {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != fi.SHA256 {
			return nil, fmt.Errorf("%s/%s: checksum mismatch", dir, name)
		}
	}
	if err := readJSON(filepath.Join(dir, fSnapshot), &fx.Snapshot); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, fAlerts), &fx.Alerts); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, fChanges), &fx.Changes); err != nil {
		return nil, err
	}
	var err error
	if fx.Logs, err = readJSONL[LogRecord](filepath.Join(dir, fLogs)); err != nil {
		return nil, err
	}
	if fx.Events, err = readJSONL[Event](filepath.Join(dir, fEvents)); err != nil {
		return nil, err
	}
	if fx.Metrics, err = readJSONL[Series](filepath.Join(dir, fMetrics)); err != nil {
		return nil, err
	}
	if fx.Spans, err = readJSONL[Span](filepath.Join(dir, fTraces)); err != nil {
		return nil, err
	}
	return fx, nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func readJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var out []T
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var v T
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, v)
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return out, nil
}
