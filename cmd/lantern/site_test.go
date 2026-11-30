package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/akshajnad/lantern/internal/chaos/label"
)

// Every fact the viewer shows must link to the evidence item it came from,
// and the incident data must survive a JSON round trip.
func TestSiteIncidentResolvesFactEvidence(t *testing.T) {
	ls, err := label.ReadFile("../../labels/ci.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ls[:2] {
		inc, err := buildSiteIncident(context.Background(), l, "../../fixtures/ci", nil)
		if err != nil {
			t.Fatalf("%s: %v", l.IncidentID, err)
		}
		if len(inc.Facts) == 0 || inc.Window.Start.IsZero() || inc.AlertTime.IsZero() {
			t.Fatalf("%s: incomplete incident: %d facts, window %v, alert %v", l.IncidentID, len(inc.Facts), inc.Window, inc.AlertTime)
		}
		for _, f := range inc.Facts {
			for _, id := range f.Evidence {
				e, ok := inc.Evidence[id]
				if !ok {
					t.Fatalf("%s: fact %s cites %s, which was not captured", l.IncidentID, f.Signal, id)
				}
				if !strings.HasPrefix(id, "ev:") || e.Kind == "" {
					t.Fatalf("%s: bad evidence entry %s: %+v", l.IncidentID, id, e)
				}
			}
		}
		b, err := json.Marshal(inc)
		if err != nil {
			t.Fatal(err)
		}
		var back siteIncident
		if err := json.Unmarshal(b, &back); err != nil || back.ID != l.IncidentID || len(back.Facts) != len(inc.Facts) {
			t.Fatalf("%s: round trip: %v", l.IncidentID, err)
		}
	}
}

func TestSitePageIsAFragmentWithItsOwnTitle(t *testing.T) {
	if !strings.HasPrefix(siteIndexHTML, "<title>") || strings.Contains(strings.ToLower(siteIndexHTML), "<!doctype") || strings.Contains(siteIndexHTML, "<body") {
		t.Fatal("siteassets/index.html must be a fragment starting with <title>; lantern site adds the document wrapper")
	}
	if siteKey("inc_de83ef46a51e") != "de83ef46a51e" {
		t.Fatal("siteKey")
	}
}
