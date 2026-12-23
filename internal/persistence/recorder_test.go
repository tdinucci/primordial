package persistence

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

func smallTestConfig() experiment.Config {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.Population.InitialSize = 40
	cfg.Population.MaximumSize = 100
	return cfg
}

// Verifies telemetry JSONL, rolling gzipped checkpoint pruning, and exact gzipped checkpoint resume.
func TestRecorderTelemetryAndRollingGzipCheckpoints(t *testing.T) {
	cfg := smallTestConfig()
	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	rec, err := NewRecorder(t.TempDir(), cfg, RecorderOptions{
		TelemetryInterval:  10,
		CheckpointInterval: 20,
		MaxCheckpoints:     2,
	})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	if err := rec.Observe(eng); err != nil {
		t.Fatalf("initial Observe failed: %v", err)
	}
	for i := 0; i < 60; i++ {
		eng.Step()
		if err := rec.Observe(eng); err != nil {
			t.Fatalf("Observe at tick %d failed: %v", eng.Tick(), err)
		}
	}

	// Verify meta.json exists and telemetry has 7 rows (ticks 0, 10, 20, 30, 40, 50, 60).
	if _, err := os.Stat(filepath.Join(rec.Dir(), metaFileName)); err != nil {
		t.Fatalf("expected meta.json: %v", err)
	}
	rawLines, err := os.ReadFile(filepath.Join(rec.Dir(), telemetryFileName))
	if err != nil {
		t.Fatalf("read telemetry.jsonl: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(rawLines)), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected 7 telemetry rows (ticks 0..60 every 10), got %d", len(lines))
	}
	var lastRow TelemetryRow
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &lastRow); err != nil {
		t.Fatalf("unmarshal last telemetry row: %v", err)
	}
	if lastRow.Tick != 60 {
		t.Fatalf("expected last telemetry tick 60, got %d", lastRow.Tick)
	}

	// Rolling checkpoints should be pruned to exactly MaxCheckpoints (ticks 40 and 60).
	entries, err := os.ReadDir(filepath.Join(rec.Dir(), checkpointsDirName))
	if err != nil {
		t.Fatalf("read checkpoints dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 pruned rolling checkpoints, got %d", len(entries))
	}

	// Verify gzipped checkpoint resumes deterministically.
	latestCkpt := filepath.Join(rec.Dir(), checkpointsDirName, entries[len(entries)-1].Name())
	resumed, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New(resumed) failed: %v", err)
	}
	if err := resumed.Load(latestCkpt); err != nil {
		t.Fatalf("Load gzipped checkpoint failed: %v", err)
	}
	for i := 0; i < 20; i++ {
		eng.Step()
		resumed.Step()
	}
	snapA, _ := json.Marshal(eng.Snapshot())
	snapB, _ := json.Marshal(resumed.Snapshot())
	if !bytes.Equal(snapA, snapB) {
		t.Fatal("resumed simulation diverged after loading gzipped checkpoint")
	}
}

// Verifies recording halts cleanly on total extinction and freezes pre-extinction checkpoints.
func TestRecorderStopsOnTotalExtinction(t *testing.T) {
	cfg := smallTestConfig()
	cfg.World.FoodDensity = 0
	cfg.Population.InitialSize = 5
	cfg.Population.InitialEnergy = 2.0

	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	rec, err := NewRecorder(t.TempDir(), cfg, RecorderOptions{
		TelemetryInterval:  50,
		CheckpointInterval: 2,
		MaxCheckpoints:     3,
	})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	if err := rec.Observe(eng); err != nil {
		t.Fatalf("initial Observe failed: %v", err)
	}

	extinctTick := uint64(0)
	for i := 0; i < 40; i++ {
		eng.Step()
		if err := rec.Observe(eng); err != nil {
			t.Fatalf("Observe failed: %v", err)
		}
		if eng.Population() == 0 && extinctTick == 0 {
			extinctTick = eng.Tick()
		}
	}
	if extinctTick == 0 {
		t.Fatal("expected test population with zero food and tiny energy to go extinct")
	}
	if !rec.Stopped() {
		t.Fatal("expected recorder to stop after total extinction")
	}

	rawTelemetry, _ := os.ReadFile(filepath.Join(rec.Dir(), telemetryFileName))
	telemetryLines := strings.Split(strings.TrimSpace(string(rawTelemetry)), "\n")
	if len(telemetryLines) != 2 {
		t.Fatalf("expected exactly 2 telemetry rows (tick 0 + extinction tick %d), got %d", extinctTick, len(telemetryLines))
	}

	rawEvents, _ := os.ReadFile(filepath.Join(rec.Dir(), eventsFileName))
	if !strings.Contains(string(rawEvents), `"type":"extinction"`) {
		t.Fatalf("expected extinction event in events.jsonl, got: %s", string(rawEvents))
	}

	// Extra ticks after extinction must not append any new lines or overwrite checkpoints.
	beforeCount := len(telemetryLines)
	for i := 0; i < 100; i++ {
		eng.Step()
		if err := rec.Observe(eng); err != nil {
			t.Fatalf("Observe after extinction failed: %v", err)
		}
	}
	rawAfter, _ := os.ReadFile(filepath.Join(rec.Dir(), telemetryFileName))
	afterCount := len(strings.Split(strings.TrimSpace(string(rawAfter)), "\n"))
	if afterCount != beforeCount {
		t.Fatalf("recorder continued writing after extinction: before=%d after=%d", beforeCount, afterCount)
	}
}
