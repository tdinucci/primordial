package simulation

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
)

// Phase 1 exit criterion: identical config and seed produce identical snapshots at tick N.
func TestDeterministicReplay(t *testing.T) {
	cfg, err := experiment.LoadConfig(filepath.Join("..", "..", "configs", "baseline.json"))
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	cfg.Population.InitialSize = 160
	cfg.Population.MaximumSize = 400
	cfg.World.Width = 120
	cfg.World.Height = 120

	engA, err := New(cfg)
	if err != nil {
		t.Fatalf("New(A) failed: %v", err)
	}
	engB, err := New(cfg)
	if err != nil {
		t.Fatalf("New(B) failed: %v", err)
	}

	for i := 0; i < 250; i++ {
		engA.Step()
		engB.Step()
	}

	snapA, _ := json.Marshal(engA.Snapshot())
	snapB, _ := json.Marshal(engB.Snapshot())
	if !bytes.Equal(snapA, snapB) {
		t.Fatal("two runs with identical config and seed diverged")
	}
}

// Verifies Save/Load preserves exact tick, PRNG, and brain state so resumed trajectories match.
func TestSaveLoadExactResume(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.Population.InitialSize = 120
	cfg.Population.MaximumSize = 300
	cfg.World.Width = 120
	cfg.World.Height = 120

	orig, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	for i := 0; i < 120; i++ {
		orig.Step()
	}

	saveFile := filepath.Join(t.TempDir(), "checkpoint.json")
	if err := orig.Save(saveFile); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	resumed, err := New(cfg)
	if err != nil {
		t.Fatalf("New(resumed) failed: %v", err)
	}
	if err := resumed.Load(saveFile); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	for i := 0; i < 150; i++ {
		orig.Step()
		resumed.Step()
	}

	snapOrig, _ := json.Marshal(orig.Snapshot())
	snapResumed, _ := json.Marshal(resumed.Snapshot())
	if !bytes.Equal(snapOrig, snapResumed) {
		t.Fatal("resumed simulation diverged after Save/Load")
	}
}

// Verifies the strict inheritance rule: offspring never inherit parent's live brain state.
func TestOffspringDoesNotInheritLiveBrainState(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.Population.InitialSize = 10
	cfg.Population.MaximumSize = 50
	cfg.World.Width = 60
	cfg.World.Height = 60

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	for i := 0; i < 10; i++ {
		eng.Step()
	}

	parent := eng.organisms[0]
	child := parent.Reproduce(999, 999, parent.X, parent.Y, cfg.Population.MaxEnergy, 32, true, eng.rng)
	for i, v := range child.Brain.State {
		if v != 0 {
			t.Fatalf("child brain neuron %d inherited non-zero state %v", i, v)
		}
	}
}
