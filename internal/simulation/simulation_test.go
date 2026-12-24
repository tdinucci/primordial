package simulation

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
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
	child := parent.Reproduce(999, 999, parent.X, parent.Y, cfg.Population.MaxEnergy, true, eng.rng)
	for i, v := range child.Brain.State {
		if v != 0 {
			t.Fatalf("child brain neuron %d inherited non-zero state %v", i, v)
		}
	}
}

// Verifies raw physical compound-eye RGB vision (3 sectors), nearest-object occlusion, shade, pain, and pheromones.
func TestRawPhysicalCompoundEyeAndPain(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.Population.InitialSize = 1
	cfg.World.Width = 100
	cfg.World.Height = 100

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.SafeZones = nil
	eng.world.Obstacles = nil
	eng.world.DangerZones = nil

	o := eng.organisms[0]
	o.X, o.Y, o.Heading = 50, 50, 0
	o.Genome.VisionAngle = 1.6

	// 1. A green plant straight ahead lights up Eye Green ahead (sector 1 of 3).
	eng.world.AddFood(60, 50, 12, false)
	eng.world.RebuildFoodIndex()
	eng.rebuildOrganismGrid()

	inp := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	rAhead := inp[organism.InputEyeRedStart+1]
	gAhead := inp[organism.InputEyeGreenStart+1]
	bAhead := inp[organism.InputEyeBlueStart+1]
	if !(gAhead > 0.4 && gAhead > rAhead*3 && gAhead > bAhead*2) {
		t.Fatalf("expected plant ahead to read strongly green, got R=%.2f G=%.2f B=%.2f", rAhead, gAhead, bAhead)
	}

	// 2. Placing a closer crimson hazard ahead occludes the plant behind it (Eye Red > Eye Green).
	eng.world.DangerZones = []world.Zone{{X: 56, Y: 50, Radius: 2.0, MaxLife: 500, LifeTicks: 250}}
	inpHaz := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	if !(inpHaz[organism.InputEyeRedStart+1] > inpHaz[organism.InputEyeGreenStart+1]*2) {
		t.Fatalf("expected closer hazard to read strongly red, got R=%.2f G=%.2f B=%.2f",
			inpHaz[organism.InputEyeRedStart+1], inpHaz[organism.InputEyeGreenStart+1], inpHaz[organism.InputEyeBlueStart+1])
	}

	// 3. Darkness strongly dims eye RGB (to NightLightFloor); cover dims it further and warms Temperature.
	inpOpen := eng.buildInputs(0, o, 30, 1.0, 1.0, 0.0, 0.0)
	inpDark := eng.buildInputs(0, o, 30, 0.0, 1.0, 0.0, 0.0)
	if inpDark[organism.InputEyeRedStart+1] >= inpOpen[organism.InputEyeRedStart+1]*0.25 {
		t.Fatalf("expected midnight eye RGB (%.3f) << daylight eye RGB (%.3f)",
			inpDark[organism.InputEyeRedStart+1], inpOpen[organism.InputEyeRedStart+1])
	}
	inpCover := eng.buildInputs(0, o, 30, 1.0, 1.0, 1.0, 0.0)
	if !(inpCover[organism.InputEyeRedStart+1] < inpOpen[organism.InputEyeRedStart+1] &&
		inpCover[organism.InputTemperature] > inpOpen[organism.InputTemperature]) {
		t.Fatalf("expected cover to dim eye brightness and warm felt temp: open=(%.2f,%.2f) cover=(%.2f,%.2f)",
			inpOpen[organism.InputEyeRedStart+1], inpOpen[organism.InputTemperature],
			inpCover[organism.InputEyeRedStart+1], inpCover[organism.InputTemperature])
	}

	// 4. Hazard drain registers acute Pain, which fades on subsequent ticks.
	o.DrainEnergy(6.0)
	inpPain := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	if inpPain[organism.InputPain] <= 0.3 {
		t.Fatalf("expected acute Pain after damage, got %.2f", inpPain[organism.InputPain])
	}
	o.Step(inpPain, organism.Environment{MaxSpeed: 2.0, Daylight: 1.0})
	if o.Pain >= inpPain[organism.InputPain] {
		t.Fatalf("expected Pain to decay after Step: before=%.2f after=%.2f", inpPain[organism.InputPain], o.Pain)
	}

	// 5. Passive body odor blend follows genome ScentProfile (C = 1-p, D = p) on left/right antennae.
	o.X, o.Y, o.Heading = 50, 50, 0
	for c := 0; c < world.NumChemicals; c++ {
		clear(eng.world.Chemicals[c])
	}
	o.Genome.ScentProfile = 0.85
	eng.depositOrganismScent(&organism.Organism{
		X: 57, Y: 56, Speed: 1.0,
		Genome: o.Genome,
	}, 2.0, 0.0)
	inpChem := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	if !(inpChem[organism.InputChemDRight] > inpChem[organism.InputChemCRight]*4 &&
		inpChem[organism.InputChemCLeft] == 0 && inpChem[organism.InputChemDLeft] == 0) {
		t.Fatalf("expected right antenna to read ~85%% Chem D vs Chem C, got L=(%.3f,%.3f) R=(%.3f,%.3f)",
			inpChem[organism.InputChemCLeft], inpChem[organism.InputChemDLeft],
			inpChem[organism.InputChemCRight], inpChem[organism.InputChemDRight])
	}
}

// Verifies that a closed system of pure carnivores biting each other cannot generate free energy
// or sustain an indefinite cannibalistic population explosion without plant input.
func TestCannibalismCannotGenerateFreeEnergy(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 40
	cfg.World.Height = 40
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 40
	cfg.Population.InitialEnergy = 180
	cfg.Population.MaxEnergy = 400
	cfg.Population.ReproThreshold = 150

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.DangerZones = nil
	eng.world.Obstacles = nil
	eng.world.RebuildFoodIndex()

	// Pack pure carnivores together with strong constant bite bias (OutputBite = neuron 22).
	for i, o := range eng.organisms {
		o.Genome.Herbivory = 0
		o.Genome.Carrion = 0
		o.Genome.Carnivory = 1.0
		o.Genome.BodySize = 1.35
		o.Genome.NormalizeDiet()
		if len(o.Genome.Biases) >= organism.NumInputs+organism.NumOutputs {
			o.Genome.Biases[organism.NumInputs+organism.OutputBite] = 4.0
		}
		if len(o.Brain.Biases) >= organism.NumInputs+organism.NumOutputs {
			o.Brain.Biases[organism.NumInputs+organism.OutputBite] = 4.0
		}
		o.X = 20.0 + float64(i%6)*1.5
		o.Y = 20.0 + float64(i/6)*1.5
		o.MaxEnergy = organism.MaxEnergyForGenome(cfg.Population.MaxEnergy, o.Genome)
		o.Energy = 260
		o.Brain.PlasticityEnabled = false
	}

	totalSystemEnergy := func() float64 {
		sum := 0.0
		for _, o := range eng.organisms {
			if o.Alive {
				sum += o.Energy + o.BodyBiomass()
			}
		}
		for _, f := range eng.world.Foods {
			sum += f.Energy
		}
		return sum
	}

	initialEnergy := totalSystemEnergy()
	for tick := 0; tick < 300; tick++ {
		eng.Step()
		if cur := totalSystemEnergy(); cur > initialEnergy+1e-6 {
			t.Fatalf("tick %d: closed cannibal swarm gained free energy (%.2f > initial %.2f, pop=%d)",
				tick, cur, initialEnergy, len(eng.organisms))
		}
	}
	if predDeaths := eng.nicheCounters[int(organism.NichePredator)].Deaths.Predation; predDeaths == 0 {
		t.Fatalf("expected active cannibal predation during test, got 0 predation deaths")
	}
}
