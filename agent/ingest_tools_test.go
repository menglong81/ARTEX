package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkerToolsExposeIngestTools(t *testing.T) {
	t.Parallel()
	ts := NewToolSet(nil, "worker")
	got := map[string]bool{}
	for _, tool := range ts.WorkerTools() {
		got[tool.Name()] = true
	}
	for _, name := range []string{"ingest_scan_output", "ingest_bbot"} {
		if !got[name] {
			t.Fatalf("WorkerTools missing %s", name)
		}
	}
}

func TestBuiltinSeedsBindIngestToolsToWorker(t *testing.T) {
	t.Parallel()
	for _, seed := range BuiltinToolSeeds() {
		if seed.Key != "ingest_scan_output" && seed.Key != "ingest_bbot" {
			continue
		}
		found := false
		for _, a := range seed.Agents {
			if a == "worker" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s is not seeded to worker: %v", seed.Key, seed.Agents)
		}
	}
	var sawScan bool
	for _, seed := range BuiltinToolSeeds() {
		if seed.Key != "ingest_scan_output" {
			continue
		}
		sawScan = true
		raw, _ := json.Marshal(seed.Schema)
		for _, format := range []string{"nmap-xml", "nuclei-jsonl", "httpx-jsonl", "ffuf-json"} {
			if !strings.Contains(string(raw), format) {
				t.Fatalf("ingest_scan_output schema missing format %s", format)
			}
		}
	}
	if !sawScan {
		t.Fatal("ingest_scan_output seed not found")
	}
}

func TestScanIngestFactsMarkedObserved(t *testing.T) {
	t.Parallel()
	s := parseScan(t, "nuclei-jsonl", nucleiFixture)
	if len(s.Facts) == 0 {
		t.Fatal("fixture produced no facts")
	}
	for _, f := range s.Facts {
		if f.Confidence != "observed" {
			t.Fatalf("confidence = %q, want observed", f.Confidence)
		}
		if f.Source != factSourceToolOutput {
			t.Fatalf("source = %q, want tool_output", f.Source)
		}
	}
}

func TestBbotIntelFactIsMarkedThirdParty(t *testing.T) {
	t.Parallel()
	res, err := parseBbotJSONL(strings.NewReader(bbotFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Intel) == 0 {
		t.Fatal("fixture produced no intel events")
	}
	for _, ev := range res.Intel {
		f := bbotIntelFact(ev)
		if f.Source != factSourceThirdPartyIntel {
			t.Fatalf("source = %q, want third_party_intel", f.Source)
		}
		if f.Confidence != "observed" {
			t.Fatalf("confidence = %q, want observed", f.Confidence)
		}
	}
}
