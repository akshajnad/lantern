package replay

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sample() *Fixture {
	t0 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	return &Fixture{
		Manifest: Manifest{IncidentID: "inc_0123456789ab", RecordedAt: t0.Add(time.Hour),
			Window: Window{Start: t0, End: t0.Add(20 * time.Minute)}, AlertTime: t0.Add(10 * time.Minute), Recorder: "test"},
		Snapshot: Snapshot{TakenAt: t0,
			Services:    []ServiceInfo{{Name: "currencyservice", ClusterIP: "10.96.0.10", Ports: []string{"7000/TCP"}, Type: "ClusterIP"}},
			Deployments: []DeploymentInfo{{Name: "frontend", Image: "lantern/frontend:v0.10.7", Replicas: 1, Env: map[string]string{"CURRENCY_SERVICE_ADDR": "currencyservice:7000"}}},
		},
		Alerts:  []AlertInterval{{Name: "ServiceErrorRateHigh", Service: "frontend", Labels: map[string]string{"alertname": "ServiceErrorRateHigh"}, FiringAt: t0.Add(10 * time.Minute)}},
		Changes: []Change{{TS: t0.Add(8 * time.Minute), Kind: "deployment", Namespace: "boutique", Name: "frontend", Verb: "update", Summary: "image v0.10.7 -> v0.10.8"}},
		Logs: []LogRecord{
			{TS: t0.Add(9 * time.Minute), Service: "frontend", Body: "request error: rpc error: code = Unavailable"},
			{TS: t0.Add(1 * time.Minute), Service: "frontend", Body: "request complete"},
		},
		Events:  []Event{{TS: t0.Add(8 * time.Minute), Type: "Normal", Reason: "ScalingReplicaSet", Kind: "Deployment", Namespace: "boutique", Name: "frontend"}},
		Metrics: []Series{{Metric: "server_error_ratio", Labels: map[string]string{"service": "frontend"}, Points: []Point{{T: t0.Unix(), V: 0}, {T: t0.Unix() + 15, V: 0.4}}}},
		Spans:   []Span{{TraceID: "t1", SpanID: "s1", Service: "frontend", Name: "GET /", Kind: "server", Start: t0, End: t0.Add(time.Second), Status: "error"}},
	}
}

func TestWriteLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	fx := sample()
	dir, err := Write(root, fx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Logs, fx.Logs) || !reflect.DeepEqual(got.Spans, fx.Spans) || !reflect.DeepEqual(got.Metrics, fx.Metrics) {
		t.Fatalf("round trip mismatch")
	}
	if !got.Logs[0].TS.Before(got.Logs[1].TS) {
		t.Fatal("logs not time-sorted")
	}
	if ps := Verify(got); len(ps) != 0 {
		t.Fatalf("clean fixture has problems: %v", ps)
	}
}

func TestWriteIsDeterministic(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if _, err := Write(a, sample()); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(b, sample()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{fLogs, fMetrics, fTraces, fAlerts, fChanges, fSnapshot} {
		x, _ := os.ReadFile(filepath.Join(a, "inc_0123456789ab", f))
		y, _ := os.ReadFile(filepath.Join(b, "inc_0123456789ab", f))
		if string(x) != string(y) {
			t.Errorf("%s differs between identical writes", f)
		}
	}
}

func TestLoadDetectsTampering(t *testing.T) {
	dir, err := Write(t.TempDir(), sample())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fAlerts), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampering not detected: %v", err)
	}
}

func TestVerifyCatchesFingerprints(t *testing.T) {
	leaks := map[string]func(*Fixture){
		"infra pod in logs":      func(fx *Fixture) { fx.Logs[0].Pod = "faultgate-7d9c-abcde" },
		"direct service in snap": func(fx *Fixture) { fx.Snapshot.Services[0].Name = "currencyservice-direct" },
		"chaos ns in events":     func(fx *Fixture) { fx.Events[0].Namespace = "lantern-chaos" },
		"managedFields in chg":   func(fx *Fixture) { fx.Changes[0].Diff = []string{`managedFields[0].manager: kubectl`} },
		"toxiproxy in span":      func(fx *Fixture) { fx.Spans[0].Attrs = map[string]string{"server.address": "toxiproxy"} },
		"expired secret name":    func(fx *Fixture) { fx.Changes[0].Name = "edge-tls-expired" },
	}
	for name, mutate := range leaks {
		t.Run(name, func(t *testing.T) {
			fx := sample()
			mutate(fx)
			if ps := Verify(fx); len(ps) == 0 {
				t.Fatal("leak not detected")
			}
		})
	}
}

func TestVerifyStructural(t *testing.T) {
	fx := sample()
	fx.Alerts = nil
	fx.Manifest.AlertTime = fx.Manifest.Window.End.Add(time.Minute)
	ps := Verify(fx)
	if len(ps) < 2 {
		t.Fatalf("want >=2 problems, got %v", ps)
	}
}

func TestNaNIsReportedAndWriteLeavesNoTmp(t *testing.T) {
	fx := sample()
	fx.Metrics[0].Points = append(fx.Metrics[0].Points, Point{T: 1, V: math.NaN()})
	if ps := Verify(fx); len(ps) == 0 {
		t.Fatal("NaN point not reported by Verify")
	}
	root := t.TempDir()
	if _, err := Write(root, fx); err == nil {
		t.Fatal("expected write error for NaN")
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("half-written fixture left behind: %v", entries)
	}
}

func TestFingerprintsIgnoreRandomIDs(t *testing.T) {
	fx := sample()
	fx.Spans[0].SpanID = "Xdchaos+qeU="
	fx.Spans[0].TraceID = "injectAbc123=="
	if ps := Verify(fx); len(ps) != 0 {
		t.Fatalf("base64 IDs flagged as fingerprints: %v", ps)
	}
	fx.Logs[0].Body = "chaos experiment injected latency"
	if ps := Verify(fx); len(ps) == 0 {
		t.Fatal("real fingerprint missed")
	}
}
