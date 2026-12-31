package simulation

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/genetics"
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

// Verifies two-eye compound RGB vision (4 sectors: 2 per eye), binocular stereo overlap,
// frontal blind spot for wide-set eyes, nearest-object occlusion, shade, pain, and pheromones.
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

	o := eng.organisms[0]
	o.X, o.Y, o.Heading = 50, 50, 0
	// Converged binocular eyes: 90° cone per eye, aimed ±20° outward (50° forward binocular overlap).
	o.Genome.VisionAngle = 90.0 * math.Pi / 180.0
	o.Genome.EyeAngle = 20.0 * math.Pi / 180.0

	const summerPhase = 0.375
	const winterPhase = 0.875
	bgR, bgG, bgB := GroundColor(summerPhase)

	// 1. A green plant straight ahead raises Green strongly above sunlit ground and lowers Red on both inner eyes.
	eng.world.AddFood(60, 50, 12, false)
	eng.world.RebuildFoodIndex()
	eng.rebuildOrganismGrid()

	inp := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	rLIn := inp[organism.InputEyeRedStart+1]
	gLIn := inp[organism.InputEyeGreenStart+1]
	bLIn := inp[organism.InputEyeBlueStart+1]
	gRIn := inp[organism.InputEyeGreenStart+2]
	if !(gLIn > bgG+0.25 && gRIn > bgG+0.25 && rLIn < bgR-0.15 && gLIn > bLIn*2) {
		t.Fatalf("expected plant ahead to read strongly green vs sunlit ground (%.2f,%.2f,%.2f), got L=(%.2f,%.2f,%.2f) R_G=%.2f",
			bgR, bgG, bgB, rLIn, gLIn, bLIn, gRIn)
	}

	// 2. Placing a closer amber carcass ahead occludes the plant behind it (Red rises sharply above ground, Blue drops).
	eng.world.AddFood(55, 50, 20, true)
	eng.world.RebuildFoodIndex()
	inpCorp := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if !(inpCorp[organism.InputEyeRedStart+1] > bgR+0.20 && inpCorp[organism.InputEyeRedStart+2] > bgR+0.20 &&
		inpCorp[organism.InputEyeBlueStart+1] < bgB-0.05) {
		t.Fatalf("expected closer amber carcass to occlude plant vs ground (%.2f,%.2f,%.2f), got L=(%.2f,%.2f,%.2f) R_R=%.2f",
			bgR, bgG, bgB,
			inpCorp[organism.InputEyeRedStart+1], inpCorp[organism.InputEyeGreenStart+1], inpCorp[organism.InputEyeBlueStart+1],
			inpCorp[organism.InputEyeRedStart+2])
	}

	// 3. Darkness dims ambient light and contracts visual range; cover shade dims brightness and warms Temperature.
	inpOpen := eng.buildInputs(0, o, 30, 1.0, summerPhase, 1.0, 0.0, 0.0)
	inpDark := eng.buildInputs(0, o, 30, 0.0, summerPhase, 1.0, 0.0, 0.0)
	if inpDark[organism.InputEyeRedStart+1] >= inpOpen[organism.InputEyeRedStart+1]*0.40 {
		t.Fatalf("expected midnight eye RGB (%.3f) significantly dimmer than daylight (%.3f)",
			inpDark[organism.InputEyeRedStart+1], inpOpen[organism.InputEyeRedStart+1])
	}
	inpCover := eng.buildInputs(0, o, 30, 1.0, summerPhase, 1.0, 1.0, 0.0)
	if !(inpCover[organism.InputEyeRedStart+1] < inpOpen[organism.InputEyeRedStart+1]*0.5 &&
		inpCover[organism.InputTemperature] > inpOpen[organism.InputTemperature]) {
		t.Fatalf("expected cover to dim eye brightness and warm felt temp: open=(%.2f,%.2f) cover=(%.2f,%.2f)",
			inpOpen[organism.InputEyeRedStart+1], inpOpen[organism.InputTemperature],
			inpCover[organism.InputEyeRedStart+1], inpCover[organism.InputTemperature])
	}

	// 4. Directional bite damage registers acute Pain on the struck quadrant(s), which fades on subsequent ticks.
	o.TakeBiteDamage(15.0, -math.Pi/4) // Front-left bite
	inpPain := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if inpPain[organism.InputPainFrontLeft] <= 0.5 || inpPain[organism.InputPainFrontLeft] <= inpPain[organism.InputPainRearRight] {
		t.Fatalf("expected acute Front-Left pain after front-left bite, got FL=%.2f FR=%.2f RL=%.2f RR=%.2f",
			inpPain[organism.InputPainFrontLeft], inpPain[organism.InputPainFrontRight],
			inpPain[organism.InputPainRearLeft], inpPain[organism.InputPainRearRight])
	}
	o.Step(inpPain, organism.Environment{MaxSpeed: 2.0, Daylight: 1.0})
	if o.Pain[organism.PainQuadFrontLeft] >= inpPain[organism.InputPainFrontLeft] {
		t.Fatalf("expected Pain to decay after Step: before=%.2f after=%.2f",
			inpPain[organism.InputPainFrontLeft], o.Pain[organism.PainQuadFrontLeft])
	}

	// 5. Wide-set eyes open a real frontal blind spot (seeing pure ambient ground) while preserving flank vision,
	//    and converged binocular eyes detect distant frontal targets beyond monocular range.
	eng.world.Foods = eng.world.Foods[:0]
	o.X, o.Y, o.Heading = 50, 50, 0
	// Place a plant dead ahead at distance 10 (inside frontal blind spot for wide-set eyes).
	eng.world.AddFood(60, 50, 12, false)
	eng.world.RebuildFoodIndex()

	o.Genome.VisionAngle = 100.0 * math.Pi / 180.0
	o.Genome.EyeAngle = 80.0 * math.Pi / 180.0 // 60° frontal blind spot [-30°, +30°]
	inpBlind := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	for sec := 0; sec < world.NumVisionSectors; sec++ {
		if math.Abs(inpBlind[organism.InputEyeGreenStart+sec]-bgG) > 1e-9 {
			t.Fatalf("expected plant dead ahead to fall inside frontal blind spot (pure ground %.3f), got sector %d green=%.3f",
				bgG, sec, inpBlind[organism.InputEyeGreenStart+sec])
		}
	}

	// Place a plant on the right flank (+80° = right eye axis): wide-set right eye sees it clearly above ground.
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.AddFood(50+10*math.Cos(80*math.Pi/180), 50+10*math.Sin(80*math.Pi/180), 12, false)
	eng.world.RebuildFoodIndex()
	inpFlank := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if inpFlank[organism.InputEyeGreenStart+2] <= bgG+0.15 && inpFlank[organism.InputEyeGreenStart+3] <= bgG+0.15 {
		t.Fatalf("expected wide-set right eye to see plant on right flank above bg %.3f, got R sectors=(%.3f,%.3f)",
			bgG, inpFlank[organism.InputEyeGreenStart+2], inpFlank[organism.InputEyeGreenStart+3])
	}

	// Distant plant at 1.15x monocular range straight ahead: visible to converged binocular eyes,
	// indistinguishable from ground when eyes have no binocular overlap.
	o.Genome.VisionAngle = 90.0 * math.Pi / 180.0
	monoRange := o.VisionRange(28.0, 1.0) // exactly 28.0
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.AddFood(50+monoRange*1.15, 50, 12, false)
	eng.world.RebuildFoodIndex()

	o.Genome.EyeAngle = 15.0 * math.Pi / 180.0 // 60° binocular overlap -> range = 1.30 * monoRange
	inpBino := eng.buildInputs(0, o, 28.0, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if inpBino[organism.InputEyeGreenStart+1] <= bgG+0.02 || inpBino[organism.InputEyeGreenStart+2] <= bgG+0.02 {
		t.Fatalf("expected converged binocular eyes to spot plant at 1.15x monocular range above bg %.3f, got L_in=%.3f R_in=%.3f",
			bgG, inpBino[organism.InputEyeGreenStart+1], inpBino[organism.InputEyeGreenStart+2])
	}
	o.Genome.EyeAngle = 45.0 * math.Pi / 180.0 // Touching cones, zero binocular overlap
	inpNoBino := eng.buildInputs(0, o, 28.0, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if math.Abs(inpNoBino[organism.InputEyeGreenStart+1]-bgG) > 1e-9 || math.Abs(inpNoBino[organism.InputEyeGreenStart+2]-bgG) > 1e-9 {
		t.Fatalf("expected non-overlapping eyes to see pure ground %.3f at 1.15x monocular range, got L_in=%.3f R_in=%.3f",
			bgG, inpNoBino[organism.InputEyeGreenStart+1], inpNoBino[organism.InputEyeGreenStart+2])
	}

	// 6. Dark cave mouth produces strong negative contrast against sunlit ground, and Winter frost is paler than Summer earth.
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.RebuildFoodIndex()
	o.Genome.EyeAngle = 20.0 * math.Pi / 180.0
	wBgR, wBgG, wBgB := GroundColor(winterPhase)
	if !(wBgB > bgB+0.25 && wBgG > bgG+0.15) {
		t.Fatalf("expected frosty Winter ground (%.2f,%.2f,%.2f) paler/cooler than Summer (%.2f,%.2f,%.2f)",
			wBgR, wBgG, wBgB, bgR, bgG, bgB)
	}
	eng.world.SafeZones = []world.Zone{{X: 60, Y: 50, Radius: 6}}
	inpCave := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if !(inpCave[organism.InputEyeRedStart+1] < bgR*0.45 &&
		inpCave[organism.InputEyeGreenStart+1] < bgG*0.45 &&
		inpCave[organism.InputEyeBlueStart+1] < bgB*0.55) {
		t.Fatalf("expected dark cave ahead to drop RGB sharply below ground (%.2f,%.2f,%.2f), got (%.2f,%.2f,%.2f)",
			bgR, bgG, bgB,
			inpCave[organism.InputEyeRedStart+1], inpCave[organism.InputEyeGreenStart+1], inpCave[organism.InputEyeBlueStart+1])
	}
	eng.world.SafeZones = nil

	// 7. Evolvable organism cuticle RGB: pitch-black (0,0,0) stands out as a dark silhouette in daylight
	//    (not an invisibility cloak) and does not depend on diet.
	otherG := o.Genome.Clone(2)
	otherG.ColorR, otherG.ColorG, otherG.ColorB = 0.0, 0.0, 0.0
	otherG.Herbivory, otherG.Carrion, otherG.Carnivory = 0.0, 0.0, 1.0
	blackOrg := organism.New(2, 0, 2, 0, 56, 50, 0, 150, 300, otherG)
	eng.organisms = append(eng.organisms, blackOrg)
	eng.rebuildOrganismGrid()
	inpBlack := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if !(inpBlack[organism.InputEyeRedStart+1] < bgR*0.35 && inpBlack[organism.InputEyeGreenStart+1] < bgG*0.35) {
		t.Fatalf("expected pitch-black organism to stand out as a dark silhouette vs sunlit ground (%.2f,%.2f), got (%.2f,%.2f)",
			bgR, bgG, inpBlack[organism.InputEyeRedStart+1], inpBlack[organism.InputEyeGreenStart+1])
	}
	eng.organisms = eng.organisms[:1]
	eng.rebuildOrganismGrid()

	// 7b. Continuous carcass color decay: fresh carcass inherits dead body color (or warm ochre fallback)
	//     and fades smoothly toward cool bruised violet-slate as Decay -> 1.
	eng.world.Foods = []world.Food{{ID: 10, X: 56, Y: 50, Energy: 40, Corpse: true, Age: 0, Decay: 0}}
	eng.world.RebuildFoodIndex()
	inpFresh := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	eng.world.Foods[0].Age = world.CorpseFullRotTicks
	eng.world.Foods[0].Decay = 1.0
	inpRot := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
	if !(inpRot[organism.InputEyeBlueStart+1] > inpFresh[organism.InputEyeBlueStart+1]+0.20 &&
		inpRot[organism.InputEyeRedStart+1] < inpFresh[organism.InputEyeRedStart+1]-0.20) {
		t.Fatalf("expected rotting carcass RGB (%.2f,%.2f,%.2f) cooler/more blue & less red than fresh (%.2f,%.2f,%.2f)",
			inpRot[organism.InputEyeRedStart+1], inpRot[organism.InputEyeGreenStart+1], inpRot[organism.InputEyeBlueStart+1],
			inpFresh[organism.InputEyeRedStart+1], inpFresh[organism.InputEyeGreenStart+1], inpFresh[organism.InputEyeBlueStart+1])
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.RebuildFoodIndex()

	// 8. Passive body odor blend follows genome ScentProfile (C = 1-p, D = p) on left/right antennae.
	o.X, o.Y, o.Heading = 50, 50, 0
	for c := 0; c < world.NumChemicals; c++ {
		clear(eng.world.Chemicals[c])
	}
	o.Genome.ScentProfile = 0.85
	eng.depositOrganismScent(&organism.Organism{
		X: 57, Y: 56, Speed: 1.0,
		Genome: o.Genome,
	}, 2.0, 0.0)
	inpChem := eng.buildInputs(0, o, 30, 1.0, summerPhase, 0.0, 0.0, 0.0)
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
	eng.world.Obstacles = nil
	eng.world.RebuildFoodIndex()

	// Pack pure carnivores together with strong constant bite bias (OutputBite = neuron 22).
	for i, o := range eng.organisms {
		o.Genome.Herbivory = 0
		o.Genome.Carrion = 0
		o.Genome.Carnivory = 1.0
		o.Genome.JawPower = 1.0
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

// Verifies bite-sized foraging: full organisms do not waste food, carcasses persist across
// multiple bites, and low-carrion herbivores barely nibble carcasses while scavengers feed well.
func TestBiteSizedForagingAndScavengerCarcassPersistence(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 80
	cfg.World.Height = 80
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 3

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil

	herb := eng.organisms[0]
	herb.Genome.Herbivory, herb.Genome.Carrion, herb.Genome.Carnivory = 0.85, 0.10, 0.05
	herb.Genome.BodySize = 1.0
	herb.X, herb.Y = 40, 40
	herb.Energy = 100
	herb.BiteEffort = 1.0

	scav := eng.organisms[1]
	scav.Genome.Herbivory, scav.Genome.Carrion, scav.Genome.Carnivory = 0.05, 0.90, 0.05
	scav.Genome.BodySize = 1.0
	scav.X, scav.Y = 40, 40
	scav.Energy = 100
	scav.BiteEffort = 1.0

	// Place a 50-energy fully rotted carcass at (40, 40).
	eng.world.Foods = append(eng.world.Foods, world.Food{
		ID: 1, X: 40.0, Y: 40.0, Energy: 50, Corpse: true, Age: world.CorpseFullRotTicks, Decay: 1.0,
	})
	eng.world.RebuildFoodIndex()

	// Herbivore with mouth closed (BiteEffort=0) does not graze/scavenge passively.
	herb.BiteEffort = 0
	if eng.handleForaging(herb) || eng.world.Foods[0].Energy != 50.0 {
		t.Fatalf("expected closed-mouth organism not to eat passively, remaining=%.2f", eng.world.Foods[0].Energy)
	}
	herb.BiteEffort = 1.0

	// Herbivore with tiny Carrion affinity (C=0.10) takes a partial nibble (< half a full bite), leaving the bulk intact.
	eng.handleForaging(herb)
	if eng.world.Foods[0].Energy < 44.0 {
		t.Fatalf("expected low-carrion herbivore to leave carcass mostly intact, remaining=%.2f", eng.world.Foods[0].Energy)
	}

	// Proto-scavenger stepping stone (C=0.25) already reaches a full physical mouthful (~12 raw).
	proto := eng.organisms[2]
	proto.Genome.Herbivory, proto.Genome.Carrion, proto.Genome.Carnivory = 0.70, 0.25, 0.05
	proto.Genome.BodySize = 1.0
	proto.X, proto.Y = 40, 40
	proto.Energy = 100
	proto.BiteEffort = 1.0
	remBeforeProto := eng.world.Foods[0].Energy
	eng.handleForaging(proto)
	protoTaken := remBeforeProto - eng.world.Foods[0].Energy
	if protoTaken < 11.0 {
		t.Fatalf("expected C=0.25 proto-scavenger to take a full stepping-stone bite (>=11 raw), taken=%.2f", protoTaken)
	}

	// Specialist scavenger takes a proper bite (~12 raw) while leaving the remainder on the ground.
	remBefore := eng.world.Foods[0].Energy
	eng.handleForaging(scav)
	taken := remBefore - eng.world.Foods[0].Energy
	if !(taken > 8.0 && eng.world.Foods[0].Energy > 15.0) {
		t.Fatalf("expected scavenger to take one bite leaving remainder, taken=%.2f rem=%.2f", taken, eng.world.Foods[0].Energy)
	}

	// A full organism does not consume any food.
	scav.Energy = scav.MaxEnergy
	remFull := eng.world.Foods[0].Energy
	eng.handleForaging(scav)
	if eng.world.Foods[0].Energy != remFull {
		t.Fatalf("expected full organism not to consume carcass, before=%.2f after=%.2f", remFull, eng.world.Foods[0].Energy)
	}
}

// Verifies directional forward jaw cone, rear offspring spawning (neither parent nor newborn
// starts inside the other's jaw cone), and predators finishing fresh carcasses while ignoring rotten ones.
func TestForwardJawConeRearSpawnAndFreshCarcassFeeding(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 3

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil

	pred := eng.organisms[0]
	pred.Genome.Herbivory, pred.Genome.Carrion, pred.Genome.Carnivory = 0.05, 0.05, 0.90
	pred.Genome.JawPower = 0.8
	pred.Genome.BodySize = 1.0
	pred.X, pred.Y, pred.Heading = 50, 50, 0
	pred.Energy = 120
	pred.BiteEffort = 1.0
	pred.AttackCooldown = 0

	// 1. Targets behind (-180°) or on flank (+90°) are outside the forward jaw cone.
	behind := eng.organisms[1]
	behind.X, behind.Y = 48.0, 50.0
	flank := eng.organisms[2]
	flank.X, flank.Y = 50.0, 52.0
	eng.rebuildOrganismGrid()

	if idx, ok := eng.nearestBiteTarget(0, pred); ok {
		t.Fatalf("expected targets behind/flanking predator not to be biteable, got idx=%d", idx)
	}

	// Moving target in front (+30°) brings it into the forward jaw cone; lethal bite drops fresh carcass.
	flank.X = 50.0 + 2.0*math.Cos(math.Pi/6.0)
	flank.Y = 50.0 + 2.0*math.Sin(math.Pi/6.0)
	flank.Energy = 20.0
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if flank.Alive {
		t.Fatalf("expected forward target inside jaw cone to be killed by predator")
	}
	eng.reapDeadOrganisms()
	eng.world.RebuildFoodIndex()
	if len(eng.world.Foods) != 1 || !eng.world.Foods[0].Corpse {
		t.Fatalf("expected lethal bite to leave 1 fresh carcass, got %+v", eng.world.Foods)
	}

	// 2. Predator can finish eating the fresh carcass (Decay=0) while ignoring fully rotted ones (Decay=1),
	//    and the dropped carcass preserves 100% of the victim's conserved structural biomass and body color.
	pred.X, pred.Y = eng.world.Foods[0].X, eng.world.Foods[0].Y
	pred.Energy = 100
	eng.world.Foods = append(eng.world.Foods, world.Food{
		ID: 999, X: pred.X, Y: pred.Y, Energy: 30, Corpse: true, Age: world.CorpseFullRotTicks, Decay: 1.0,
	})
	eng.world.RebuildFoodIndex()

	eng.handleForaging(pred)
	if pred.Energy <= 100 {
		t.Fatalf("expected predator to finish eating fresh carcass, got energy=%.2f", pred.Energy)
	}
	// The rotting carcass should remain untouched by the pure predator.
	if eng.world.Foods[1].Energy != 30 {
		t.Fatalf("expected pure predator to ignore rotting carcass, got energy=%.2f", eng.world.Foods[1].Energy)
	}

	// 3. Rear offspring spawning: neither parent nor newborn starts inside the other's forward jaw cone.
	pred.X, pred.Y, pred.Heading = 50, 50, 0.7
	pred.Energy = pred.MaxEnergy
	eng.organisms = []*organism.Organism{pred}
	eng.newborns = eng.newborns[:0]
	child := eng.spawnOffspring(pred)
	eng.organisms = append(eng.organisms, child)
	eng.rebuildOrganismGrid()

	if _, ok := eng.nearestBiteTarget(0, pred); ok {
		t.Fatalf("expected newborn spawned behind parent to be outside parent's forward jaw cone")
	}
	if _, ok := eng.nearestBiteTarget(1, child); ok {
		t.Fatalf("expected parent to be outside newborn's forward jaw cone")
	}
}

// Verifies physical bite whiff cost/cooldown and honest active combat (no free passive retaliation).
func TestBiteWhiffCostAndActiveCombat(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 2

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil

	pred := eng.organisms[0]
	pred.Genome.Herbivory, pred.Genome.Carrion, pred.Genome.Carnivory = 0.0, 0.0, 1.0
	pred.Genome.BodySize = 1.0
	pred.MaxEnergy = organism.MaxEnergyForGenome(cfg.Population.MaxEnergy, pred.Genome)
	pred.X, pred.Y, pred.Heading = 50, 50, 0
	pred.Energy = 180
	pred.BiteEffort = 1.0
	pred.AttackCooldown = 0

	// 1. Whiffing on empty air pays lighter energy and triggers a short whiff cooldown.
	eng.organisms[1].X, eng.organisms[1].Y = 80, 80
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.AttackCooldown != organism.BiteWhiffCooldownTicks {
		t.Fatalf("expected whiffed bite to trigger whiff cooldown %d, got %d", organism.BiteWhiffCooldownTicks, pred.AttackCooldown)
	}
	whiffCost := 180 - pred.Energy
	if whiffCost <= 0 || whiffCost >= organism.BiteEnergyCost*0.5 {
		t.Fatalf("expected whiffed bite to spend lighter energy, got %.4f", whiffCost)
	}

	// 2. Biting a target (even an armed one that is not biting) incurs no free passive counter-damage.
	rival := eng.organisms[1]
	rival.Genome.Herbivory, rival.Genome.Carrion, rival.Genome.Carnivory = 0.0, 0.0, 1.0
	rival.Genome.BodySize = 1.0
	rival.X, rival.Y, rival.Heading = 52.0, 50.0, math.Pi
	rival.Energy = 200
	pred.Energy = 140
	pred.Pain = [organism.NumPainQuadrants]float64{}
	pred.AttackCooldown = 0
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.TotalPain() != 0 {
		t.Fatalf("expected no free passive counter-damage when target does not bite, got pain=%v", pred.Pain)
	}
	if pred.Energy <= 140 {
		t.Fatalf("expected successful bite to yield net energy gain, got %.2f", pred.Energy)
	}
}

// Verifies seasonal climate phase aligns peak warmth/growth to mid-Summer and deepest cold to mid-Winter.
func TestSeasonalClimatePhaseAlignment(t *testing.T) {
	const (
		dayCycle    = 400
		seasonCycle = 32000
	)
	// Noon (tick % 400 == 100) near mid-Summer (phase ~0.375 -> tick 12100) and mid-Winter (phase ~0.875 -> tick 28100).
	_, _, _, _, sumName, _, sumGrowth, sumCold := ClimateAtTick(12100, dayCycle, seasonCycle)
	_, _, _, _, winName, _, winGrowth, winCold := ClimateAtTick(28100, dayCycle, seasonCycle)
	if sumName != "Summer" || winName != "Winter" {
		t.Fatalf("expected Summer/Winter at ticks 12100/28100, got %s/%s", sumName, winName)
	}
	if sumGrowth < 1.44 || sumCold > 0.02 {
		t.Fatalf("expected peak warmth/growth at mid-Summer, got growth=%.3f cold=%.3f", sumGrowth, sumCold)
	}
	if winGrowth > 0.32 || winCold < 0.64 {
		t.Fatalf("expected deepest cold/min growth at mid-Winter, got growth=%.3f cold=%.3f", winGrowth, winCold)
	}
	// Late Summer (tick 15300, phase ~0.478) should still be warmer/higher-growth than mid-Autumn (tick 20100, phase ~0.628).
	_, _, _, _, lateSum, _, lateSumGrowth, lateSumCold := ClimateAtTick(15300, dayCycle, seasonCycle)
	_, _, _, _, midAut, _, midAutGrowth, midAutCold := ClimateAtTick(20100, dayCycle, seasonCycle)
	if lateSum != "Summer" || midAut != "Autumn" || lateSumGrowth <= midAutGrowth || lateSumCold >= midAutCold {
		t.Fatalf("expected late Summer (%s g=%.2f c=%.2f) warmer than mid Autumn (%s g=%.2f c=%.2f)",
			lateSum, lateSumGrowth, lateSumCold, midAut, midAutGrowth, midAutCold)
	}
}

// Verifies lineage origin metadata, diet vs trait fork reasons, drift breakdown, and established fork promotion.
func TestLineageOriginForkReasonsDriftAndEstablishment(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.Population.InitialSize = 4

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	// 1. All initial organisms start as primordial seeds.
	snap0 := eng.Snapshot()
	if snap0.Stats.SeedLineages != 4 || snap0.Stats.ForkedLineages != 0 {
		t.Fatalf("expected 4 seed / 0 forked lineages at tick 0, got seed=%d forked=%d",
			snap0.Stats.SeedLineages, snap0.Stats.ForkedLineages)
	}
	detail0, ok := eng.InspectOrganism(eng.organisms[0].ID)
	if !ok {
		t.Fatal("InspectOrganism failed for initial organism")
	}
	if detail0.LineageOrigin.Origin != "seed" || detail0.LineageDrift.DietThreshold != LineageForkDietDist {
		t.Fatalf("unexpected initial organism lineage metadata: origin=%+v drift=%+v", detail0.LineageOrigin, detail0.LineageDrift)
	}

	// 2. Diet-triggered fork records parent lineage, trigger="diet", reason containing "+P", and detail.
	parent := eng.organisms[0]
	parent.Genome.Herbivory, parent.Genome.Carrion, parent.Genome.Carnivory = 0.80, 0.10, 0.10
	parent.Genome.BodySize = 1.0
	parent.Genome.Armor = 0.05
	eng.lineageFounders[parent.LineageID] = seedFounderFromGenome(parent.Genome)

	dietChild := organism.New(100, parent.ID, parent.LineageID, 1, 50, 50, 0, 120, cfg.Population.MaxEnergy, parent.Genome.Clone(100))
	dietChild.Genome.Herbivory, dietChild.Genome.Carrion, dietChild.Genome.Carnivory = 0.50, 0.10, 0.40 // L1 = 0.60 >= 0.40
	eng.tick = 250
	eng.maybeForkLineage(dietChild)
	if dietChild.LineageID != dietChild.ID {
		t.Fatalf("expected diet divergence to fork new lineage, kept %d", dietChild.LineageID)
	}
	df := eng.lineageFounders[dietChild.LineageID]
	if df.Origin != "fork" || df.ParentLineageID != parent.LineageID || df.Trigger != "diet" || df.FoundedTick != 250 {
		t.Fatalf("unexpected diet fork metadata: %+v", df)
	}
	if df.Reason == "" || df.Detail == "" {
		t.Fatalf("expected non-empty fork reason and detail, got reason=%q detail=%q", df.Reason, df.Detail)
	}

	// 3. Combined trait-triggered fork (diet < 0.40, combined >= 0.58) records trigger="traits".
	traitChild := organism.New(101, parent.ID, parent.LineageID, 1, 52, 50, 0, 120, cfg.Population.MaxEnergy, parent.Genome.Clone(101))
	traitChild.Genome.Herbivory, traitChild.Genome.Carrion, traitChild.Genome.Carnivory = 0.65, 0.25, 0.10 // L1 = 0.30 < 0.40
	traitChild.Genome.BodySize = 1.65                                                                      // 0.5*ln(1.65) ≈ 0.25
	traitChild.Genome.Armor = 0.45                                                                         // 0.4*0.40 = 0.16 -> total ≈ 0.71 >= 0.58
	eng.tick = 300
	eng.maybeForkLineage(traitChild)
	if traitChild.LineageID != traitChild.ID {
		t.Fatalf("expected combined trait divergence to fork new lineage, kept %d", traitChild.LineageID)
	}
	tf := eng.lineageFounders[traitChild.LineageID]
	if tf.Origin != "fork" || tf.Trigger != "traits" {
		t.Fatalf("expected trait fork trigger=\"traits\", got %+v", tf)
	}

	// 4. Promoting an established fork once it reaches EstablishedForkMinPop living members.
	sibling1 := organism.New(102, dietChild.ID, dietChild.LineageID, 2, 54, 50, 0, 120, cfg.Population.MaxEnergy, dietChild.Genome.Clone(102))
	sibling2 := organism.New(103, dietChild.ID, dietChild.LineageID, 2, 56, 50, 0, 120, cfg.Population.MaxEnergy, dietChild.Genome.Clone(103))
	// Give sibling2 slight drift toward next fork so InspectOrganism drift breakdown is non-zero.
	sibling2.Genome.BodySize = 1.20
	eng.organisms = append(eng.organisms, dietChild, traitChild, sibling1, sibling2)
	eng.newborns = []*organism.Organism{sibling1, sibling2}
	eng.tick = 360
	eng.checkEstablishedForks()

	forks := eng.EstablishedForks()
	if len(forks) != 1 || forks[0].LineageID != dietChild.LineageID || forks[0].Pop != 3 {
		t.Fatalf("expected 1 established fork for lineage %d (pop=3), got %+v", dietChild.LineageID, forks)
	}

	snapAfter := eng.Snapshot()
	if snapAfter.Stats.SeedLineages != 4 || snapAfter.Stats.ForkedLineages != 2 {
		t.Fatalf("expected 4 seed / 2 forked lineages, got seed=%d forked=%d",
			snapAfter.Stats.SeedLineages, snapAfter.Stats.ForkedLineages)
	}
	if len(snapAfter.RecentForks) != 1 {
		t.Fatalf("expected 1 recent fork in snapshot, got %d", len(snapAfter.RecentForks))
	}

	sibDetail, ok := eng.InspectOrganism(sibling2.ID)
	if !ok {
		t.Fatal("InspectOrganism failed for forked descendant")
	}
	if sibDetail.LineageOrigin.Origin != "fork" || sibDetail.LineageOrigin.ParentLineageID != parent.LineageID {
		t.Fatalf("expected forked origin on descendant, got %+v", sibDetail.LineageOrigin)
	}
	if sibDetail.LineageDrift.SizeScore <= 0 || sibDetail.LineageDrift.TopTrait == "" {
		t.Fatalf("expected non-zero size drift on descendant, got %+v", sibDetail.LineageDrift)
	}
}

// Verifies TelemetrySample records accurate per-niche mean traits for active niches only.
func TestTelemetryPerNicheTraits(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.Population.InitialSize = 2

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	herb := eng.organisms[0]
	herb.Genome.Herbivory, herb.Genome.Carrion, herb.Genome.Carnivory = 0.95, 0.05, 0.0
	herb.Genome.BodySize = 0.70
	herb.Genome.Armor = 0.90
	herb.Genome.Metabolism = 0.05
	herb.Genome.EyeAngle = 50.0 * math.Pi / 180.0

	pred := eng.organisms[1]
	pred.Genome.Herbivory, pred.Genome.Carrion, pred.Genome.Carnivory = 0.0, 0.05, 0.95
	pred.Genome.BodySize = 3.20
	pred.Genome.Armor = 0.05
	pred.Genome.Metabolism = 0.16
	pred.Genome.EyeAngle = 15.0 * math.Pi / 180.0

	sample := eng.TelemetrySample()
	if len(sample.NicheTraits) != 2 {
		t.Fatalf("expected exactly 2 active niches in NicheTraits, got %+v", sample.NicheTraits)
	}
	ht, okH := sample.NicheTraits["herbivore"]
	pt, okP := sample.NicheTraits["predator"]
	if !okH || !okP {
		t.Fatalf("expected herbivore and predator entries in NicheTraits, got %+v", sample.NicheTraits)
	}
	if math.Abs(ht.AvgBodySize-0.70) > 1e-6 || math.Abs(ht.AvgArmor-0.90) > 1e-6 || math.Abs(ht.AvgEyeAngleDeg-50.0) > 1e-6 {
		t.Fatalf("unexpected herbivore niche traits: %+v", ht)
	}
	if math.Abs(pt.AvgBodySize-3.20) > 1e-6 || math.Abs(pt.AvgArmor-0.05) > 1e-6 || math.Abs(pt.AvgMetabolism-0.16) > 1e-6 || math.Abs(pt.AvgEyeAngleDeg-15.0) > 1e-6 {
		t.Fatalf("unexpected predator niche traits: %+v", pt)
	}
}

// Verifies all preset biome configs validate and run cleanly, thermal_gradient modulates
// local felt temperature and ground RGB, ambient_light_scale dims vision, and Save/Load preserves both.
func TestBiomeConfigsAndLocalEnvironmentPhysics(t *testing.T) {
	presetFiles := []string{
		"../../configs/baseline.json",
		"../../configs/tundra_gradient.json",
		"../../configs/canyon.json",
		"../../configs/twilight.json",
		"../../configs/desert.json",
	}
	for _, p := range presetFiles {
		cfg, err := experiment.LoadConfig(p)
		if err != nil {
			t.Fatalf("LoadConfig(%s) failed: %v", p, err)
		}
		cfg.Population.InitialSize = 12
		eng, err := New(cfg)
		if err != nil {
			t.Fatalf("New(%s) failed: %v", p, err)
		}
		for i := 0; i < 5; i++ {
			eng.Step()
		}
		snap := eng.Snapshot()
		if len(snap.Obstacles) != cfg.World.ObstacleCount {
			t.Fatalf("%s: obstacles=%d want %d", p, len(snap.Obstacles), cfg.World.ObstacleCount)
		}
		if len(snap.FoodZones) != cfg.World.FoodZoneCount {
			t.Fatalf("%s: food_zones=%d want %d", p, len(snap.FoodZones), cfg.World.FoodZoneCount)
		}
	}

	// Thermal gradient gives equatorial organisms warmer Temperature and warmer brown ground RGB than polar organisms.
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 200
	cfg.World.Height = 120
	cfg.World.FoodDensity = 0
	cfg.World.ThermalGradient = 0.80
	cfg.Population.InitialSize = 2
	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New thermal world failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil
	eng.world.RebuildFoodIndex()

	eqOrg := eng.organisms[0]
	poleOrg := eng.organisms[1]
	eqOrg.X, eqOrg.Y, eqOrg.Heading = 100, 60, 0
	poleOrg.X, poleOrg.Y, poleOrg.Heading = 100, 2, 0
	eqOrg.Genome.VisionAngle, poleOrg.Genome.VisionAngle = 90*math.Pi/180, 90*math.Pi/180
	eqOrg.Genome.EyeAngle, poleOrg.Genome.EyeAngle = 20*math.Pi/180, 20*math.Pi/180
	eng.rebuildOrganismGrid()

	summerPhase := 0.375
	eqCold := eng.world.LocalAmbientCold(0.40, eqOrg.Y)
	poleCold := eng.world.LocalAmbientCold(0.40, poleOrg.Y)
	inpEq := eng.buildInputs(0, eqOrg, 28, 1.0, summerPhase, eqCold, 0, 0)
	inpPole := eng.buildInputs(1, poleOrg, 28, 1.0, summerPhase, poleCold, 0, 0)
	if !(inpEq[organism.InputTemperature] > inpPole[organism.InputTemperature]+0.8) {
		t.Fatalf("expected equator Temperature (%.2f) >> pole Temperature (%.2f)",
			inpEq[organism.InputTemperature], inpPole[organism.InputTemperature])
	}
	if !(inpPole[organism.InputEyeBlueStart+1] > inpEq[organism.InputEyeBlueStart+1]+0.15) {
		t.Fatalf("expected polar frosty ground blue (%.2f) > equatorial brown ground blue (%.2f)",
			inpPole[organism.InputEyeBlueStart+1], inpEq[organism.InputEyeBlueStart+1])
	}

	// AmbientLightScale < 1.0 dims visual daylight range while Save/Load preserves world config.
	cfg.World.AmbientLightScale = 0.30
	twiEng, err := New(cfg)
	if err != nil {
		t.Fatalf("New twilight world failed: %v", err)
	}
	if twiEng.visionDaylight(1.0) != 0.30 {
		t.Fatalf("expected visionDaylight(1.0)=0.30, got %.3f", twiEng.visionDaylight(1.0))
	}
	savePath := filepath.Join(t.TempDir(), "twilight.json.gz")
	if err := twiEng.Save(savePath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	resumed, err := New(experiment.DefaultConfig())
	if err != nil {
		t.Fatalf("New resumed failed: %v", err)
	}
	if err := resumed.Load(savePath); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if resumed.world.ThermalGradient != 0.80 || resumed.cfg.World.AmbientLightScale != 0.30 {
		t.Fatalf("expected Save/Load to preserve thermal_gradient=0.80 and ambient_light_scale=0.30, got %.2f / %.2f",
			resumed.world.ThermalGradient, resumed.cfg.World.AmbientLightScale)
	}
}

// Verifies dopamine-style baseline-centered RPE plasticity:
//  1. Steady cruising converges AvgEnergyDelta to routine burn so RPE -> ~0 instead of chronically eroding weights.
//  2. A meal produces a positive RPE burst that strengthens the active synapse.
//  3. A predator bite taken between turns IS observed in delta and delivers a negative RPE dip.
//  4. Spending energy to reproduce does NOT trigger a false negative RPE penalty on the following tick.
func TestRPEPlasticityAndBitePunishment(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 1
	cfg.Brain.PlasticityEnabled = true

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil
	eng.world.RebuildFoodIndex()

	// Replace organism 0 with a clean 1-synapse Energy -> Move brain so pre*post > 0 every tick.
	g := eng.organisms[0].Genome.Clone(1)
	g.NeuronCount = organism.NumInputs + organism.NumOutputs
	g.Biases = make([]float64, g.NeuronCount)
	g.LearningRate = 0.05
	g.ForgetRate = 0.0
	g.Connections = []genetics.GeneConnection{{
		From:   organism.InputEnergy,
		To:     organism.NumInputs + organism.OutputMove,
		Weight: 1.0,
	}}
	o := organism.New(1, 0, 1, 0, 50, 50, 0, 300, cfg.Population.MaxEnergy, g)
	o.Brain.PlasticityEnabled = true
	eng.organisms[0] = o

	// 1. Steady cruising for 150 ticks: AvgEnergyDelta converges to routine burn (~negative),
	//    so weight drift flattens out instead of linearly eroding forever.
	o.Energy = 300
	o.PrevEnergy = 300
	var inp [organism.NumInputs]float64
	inp[organism.InputEnergy] = 0.8
	for tick := 0; tick < 150; tick++ {
		o.Brain.Step(inp[:])
		o.Energy -= 0.05
		eng.applyLifetimePlasticity(o)
		o.PrevEnergy = o.Energy
	}
	if o.AvgEnergyDelta >= -0.04 {
		t.Fatalf("expected AvgEnergyDelta to track routine burn (-0.05), got %.5f", o.AvgEnergyDelta)
	}
	wAfterCruise := o.Brain.Connections[0].Weight
	// Additional 20 ticks of identical steady cruising should barely move the weight (~0 RPE).
	for tick := 0; tick < 20; tick++ {
		o.Brain.Step(inp[:])
		o.Energy -= 0.05
		eng.applyLifetimePlasticity(o)
		o.PrevEnergy = o.Energy
	}
	if math.Abs(o.Brain.Connections[0].Weight-wAfterCruise) > 0.002 {
		t.Fatalf("expected ~0 weight drift once baseline adapted to steady burn: delta=%.6f",
			o.Brain.Connections[0].Weight-wAfterCruise)
	}

	// 2. Feeding produces a strong positive RPE burst that strengthens the active synapse.
	wBeforeMeal := o.Brain.Connections[0].Weight
	o.Brain.Step(inp[:])
	o.Energy += 8.0
	eng.applyLifetimePlasticity(o)
	o.PrevEnergy = o.Energy
	if o.Brain.Connections[0].Weight <= wBeforeMeal+0.01 {
		t.Fatalf("expected meal to strengthen active synapse via +RPE: before=%.5f after=%.5f",
			wBeforeMeal, o.Brain.Connections[0].Weight)
	}

	// 3. Bite taken between turns lowers o.Energy before next turn; next turn's Step captures it as -RPE.
	wBeforeBite := o.Brain.Connections[0].Weight
	o.TakeBiteDamage(30.0, 0)
	o.Brain.Step(inp[:])
	eng.applyLifetimePlasticity(o)
	o.PrevEnergy = o.Energy
	if o.Brain.Connections[0].Weight >= wBeforeBite-0.01 {
		t.Fatalf("expected incoming bite between turns to weaken active synapse via -RPE: before=%.5f after=%.5f",
			wBeforeBite, o.Brain.Connections[0].Weight)
	}

	// 3b. Phasic nociceptive punishment: even with zero energy change, a rock bruise (AcutePain)
	//     delivers a strong negative teaching signal once, and does NOT keep punishing on the next decaying tick.
	o.AvgEnergyDelta = 0
	o.PrevEnergy = o.Energy
	o.Brain.Step(inp[:])
	wBeforeRock := o.Brain.Connections[0].Weight
	o.AddDirectionalPain(0.40, 0)
	eng.applyLifetimePlasticity(o)
	wAfterRock := o.Brain.Connections[0].Weight
	if wAfterRock >= wBeforeRock-0.005 {
		t.Fatalf("expected phasic AcutePain to weaken active synapse via nociceptive punishment: before=%.5f after=%.5f",
			wBeforeRock, wAfterRock)
	}
	// Next tick (pain still decaying in quadrants, but AcutePain was consumed): no further punishment.
	o.PrevEnergy = o.Energy
	eng.applyLifetimePlasticity(o)
	if math.Abs(o.Brain.Connections[0].Weight-wAfterRock) > 1e-4 {
		t.Fatalf("expected consumed AcutePain not to punish subsequent decaying ticks: afterRock=%.5f nextTick=%.5f",
			wAfterRock, o.Brain.Connections[0].Weight)
	}

	// 4. Reproducing inside Engine.Step snapshots PrevEnergy after division so giving birth
	//    does not cause a massive negative delta on the next tick.
	o.Energy = o.MaxEnergy
	o.PrevEnergy = o.Energy
	o.AvgEnergyDelta = -0.05
	o.Age = organism.MinReproAge
	eng.Step()
	if len(eng.organisms) < 2 {
		t.Fatalf("expected organism to reproduce during Step, pop=%d", len(eng.organisms))
	}
	if math.Abs(o.PrevEnergy-o.Energy) > 1e-9 {
		t.Fatalf("expected PrevEnergy (%.2f) to equal post-reproduction Energy (%.2f)", o.PrevEnergy, o.Energy)
	}
}

// Verifies per-niche brain & plasticity metrics (recurrent, plastic_delta, learning_rate)
// are recorded accurately in TelemetrySample().NicheTraits and Snapshot().Stats.Species.
func TestPerNicheBrainAndPlasticityTelemetry(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.Population.InitialSize = 2
	cfg.Brain.RecurrentConnections = true
	cfg.Brain.PlasticityEnabled = true

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil
	eng.world.RebuildFoodIndex()

	// Organism 0: pure herbivore with 1 hidden unit, 2 recurrent edges, LR=0.004, small plastic delta.
	gh := eng.organisms[0].Genome.Clone(1)
	gh.Herbivory, gh.Carrion, gh.Carnivory = 1.0, 0.0, 0.0
	gh.LearningRate = 0.004
	gh.NeuronCount = organism.NumInputs + organism.NumOutputs + 1
	gh.Biases = make([]float64, gh.NeuronCount)
	h0 := organism.NumInputs + organism.NumOutputs
	gh.Connections = []genetics.GeneConnection{
		{From: organism.InputEnergy, To: h0, Weight: 0.5},
		{From: h0, To: h0, Weight: 0.4}, // recurrent self-loop
		{From: h0, To: organism.NumInputs + organism.OutputMove, Weight: 0.8},
	}
	oh := organism.New(1, 0, 1, 0, 20, 20, 0, 200, cfg.Population.MaxEnergy, gh)
	oh.Brain.Connections[0].Weight += 0.03 // mean delta = 0.03 / 3 = 0.01

	// Organism 1: pure predator with 0 recurrent edges, LR=0.020, large plastic delta.
	gp := eng.organisms[1].Genome.Clone(2)
	gp.Herbivory, gp.Carrion, gp.Carnivory = 0.0, 0.0, 1.0
	gp.LearningRate = 0.020
	gp.NeuronCount = organism.NumInputs + organism.NumOutputs
	gp.Biases = make([]float64, gp.NeuronCount)
	gp.Connections = []genetics.GeneConnection{
		{From: organism.InputEnergy, To: organism.NumInputs + organism.OutputBite, Weight: 1.0},
	}
	op := organism.New(2, 0, 2, 0, 80, 80, 0, 200, cfg.Population.MaxEnergy, gp)
	op.Brain.Connections[0].Weight += 0.20 // mean delta = 0.20

	eng.organisms[0] = oh
	eng.organisms[1] = op

	ts := eng.TelemetrySample()
	ht, okH := ts.NicheTraits["herbivore"]
	pt, okP := ts.NicheTraits["predator"]
	if !okH || !okP {
		t.Fatalf("expected herbivore and predator in NicheTraits, got %+v", ts.NicheTraits)
	}
	if math.Abs(ht.AvgRecurrent-1.0) > 1e-9 || math.Abs(pt.AvgRecurrent-0.0) > 1e-9 {
		t.Fatalf("unexpected per-niche AvgRecurrent: H=%.3f P=%.3f", ht.AvgRecurrent, pt.AvgRecurrent)
	}
	if math.Abs(ht.AvgPlasticDelta-0.01) > 1e-9 || math.Abs(pt.AvgPlasticDelta-0.20) > 1e-9 {
		t.Fatalf("unexpected per-niche AvgPlasticDelta: H=%.4f P=%.4f", ht.AvgPlasticDelta, pt.AvgPlasticDelta)
	}
	if math.Abs(ht.AvgLearningRate-0.004) > 1e-9 || math.Abs(pt.AvgLearningRate-0.020) > 1e-9 {
		t.Fatalf("unexpected per-niche AvgLearningRate: H=%.5f P=%.5f", ht.AvgLearningRate, pt.AvgLearningRate)
	}

	// Snapshot().Stats.Species must carry the same per-niche plasticity/LR averages.
	snap := eng.Snapshot()
	byNiche := make(map[string]int)
	for i, sp := range snap.Stats.Species {
		byNiche[sp.Niche] = i
	}
	spH := snap.Stats.Species[byNiche["herbivore"]]
	spP := snap.Stats.Species[byNiche["predator"]]
	if math.Abs(spH.AvgPlasticDelta-0.01) > 1e-9 || math.Abs(spH.AvgLearningRate-0.004) > 1e-9 {
		t.Fatalf("unexpected herbivore SpeciesStats plasticity: %+v", spH)
	}
	if math.Abs(spP.AvgPlasticDelta-0.20) > 1e-9 || math.Abs(spP.AvgLearningRate-0.020) > 1e-9 {
		t.Fatalf("unexpected predator SpeciesStats plasticity: %+v", spP)
	}
}

// Verifies unified active biting for herbivores:
//  1. Standing on a plant with BiteEffort=0 yields zero energy and zero jaw cost.
//  2. Activating BiteEffort scales plant intake proportionally and pays the light graze jaw cost.
//  3. Firing BiteEffort on empty air (or while full) still burns the base jaw cost so clamping Bite=1 is penalized.
//  4. Small Carnivory mutations cannot dodge empty-air bite cost (strictly >= pure herbivore cost).
func TestActiveBiteGrazingAndAirSnapCost(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 2

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = []world.Food{{ID: 1, X: 40, Y: 40, Energy: 20, Corpse: false}}
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil
	eng.world.RebuildFoodIndex()

	herb := eng.organisms[0]
	herb.Genome.Herbivory, herb.Genome.Carrion, herb.Genome.Carnivory = 1.0, 0.0, 0.0
	herb.Genome.BodySize = 1.0
	herb.X, herb.Y = 40, 40
	herb.Energy = 100

	// Move organism 1 far away so no prey interaction occurs.
	omni := eng.organisms[1]
	omni.Genome.Herbivory, omni.Genome.Carrion, omni.Genome.Carnivory = 0.90, 0.0, 0.10
	omni.Genome.BodySize = 1.0
	omni.X, omni.Y = 85, 85
	omni.Energy = 100
	eng.rebuildOrganismGrid()

	// 1. Mouth closed on plant: eats nothing, spends nothing.
	herb.BiteEffort = 0.0
	eng.handleBite(0, herb)
	if herb.Energy != 100 || eng.world.Foods[0].Energy != 20 {
		t.Fatalf("expected closed mouth to neither eat nor burn energy: E=%.4f food=%.4f", herb.Energy, eng.world.Foods[0].Energy)
	}

	// 2. Half-effort grazing follows concave sqrt(effort) intake without triggering strike cooldown.
	herb.BiteEffort = 0.5
	eng.handleBite(0, herb)
	halfTaken := 20 - eng.world.Foods[0].Energy
	wantHalf := mouthVolumeBase * plantEnergyDensityFrac * math.Sqrt(0.5)
	if math.Abs(halfTaken-wantHalf) > 1e-6 {
		t.Fatalf("expected half-effort bite to take %.4f plant energy, got %.4f", wantHalf, halfTaken)
	}
	if herb.AttackCooldown != 0 {
		t.Fatalf("expected grazing bite not to trigger predatory strike cooldown, got %d", herb.AttackCooldown)
	}

	// 2b. Unified forward jaw cone for grazing: a plant behind the tail (outside body overlap) is not eaten until facing it.
	herb.X, herb.Y, herb.Heading = 40, 40, 0                                           // facing +X
	eng.world.Foods = []world.Food{{ID: 2, X: 38.2, Y: 40, Energy: 20, Corpse: false}} // directly behind at dist=1.8
	eng.world.RebuildFoodIndex()
	herb.BiteEffort = 1.0
	herb.AttackCooldown = 0
	if eng.handleForaging(herb) || eng.world.Foods[0].Energy != 20 {
		t.Fatalf("expected plant behind tail not to be grazed, remaining=%.2f", eng.world.Foods[0].Energy)
	}
	herb.Heading = math.Pi // turn to face -X (plant now straight ahead)
	if !eng.handleForaging(herb) || eng.world.Foods[0].Energy >= 20 {
		t.Fatalf("expected facing plant inside jaw cone to be grazed, remaining=%.2f", eng.world.Foods[0].Energy)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.RebuildFoodIndex()

	// 3. Chomping empty air burns base jaw cost + jaw-scaled whiff cost; heavier JawPower pays strictly more.
	herb.Genome.JawPower = 0.0
	herb.X, herb.Y = 10, 10
	herb.Energy = 100
	herb.BiteEffort = 1.0
	herb.AttackCooldown = 0
	eng.handleBite(0, herb)
	herbAirCost := 100 - herb.Energy
	if herbAirCost <= organism.GrazeBiteEnergyCost {
		t.Fatalf("expected empty-air snap cost (%.5f) > base graze cost (%.5f)", herbAirCost, organism.GrazeBiteEnergyCost)
	}

	omni.Genome.JawPower = 0.8
	omni.BiteEffort = 1.0
	omni.AttackCooldown = 0
	eng.handleBite(1, omni)
	omniAirCost := 100 - omni.Energy
	if omniAirCost <= herbAirCost {
		t.Fatalf("expected heavy-jaw air-snap cost (%.5f) > light-mouth air-snap cost (%.5f)", omniAirCost, herbAirCost)
	}

	// 4. Herbivore self-defense: pure herbivore (Carnivory=0) biting an attacker in its forward jaw cone
	//    inflicts real physical damage & Pain without gaining meat energy.
	herb.X, herb.Y, herb.Heading = 50, 50, 0
	herb.Energy = 150
	herb.AttackCooldown = 0
	herb.BiteEffort = 1.0
	omni.X, omni.Y, omni.Heading = 52.0, 50.0, 0 // Facing away (+X) so herbivore bites omni from directly behind
	omni.Energy = 150
	omni.Pain = [organism.NumPainQuadrants]float64{}
	eng.rebuildOrganismGrid()
	eng.handleBite(0, herb)
	if omni.Energy >= 150 || omni.TotalPain() <= 0 {
		t.Fatalf("expected herbivore defensive bite to inflict damage & Pain, got E=%.2f pain=%v", omni.Energy, omni.Pain)
	}
	if omni.Pain[organism.PainQuadRearLeft] <= 0 || omni.Pain[organism.PainQuadFrontLeft] > 1e-9 {
		t.Fatalf("expected rear bite to fire rear pain quadrants only, got %v", omni.Pain)
	}
	if herb.Energy > 150 {
		t.Fatalf("expected pure herbivore (Carnivory=0) not to gain meat energy from defensive bite, got E=%.2f", herb.Energy)
	}

	// 5. Continuous decay bridge: a half-rotted carcass (Decay=0.5) is smoothly edible by BOTH predators and scavengers.
	eng.world.Foods = []world.Food{{ID: 3, X: 51.0, Y: 50.0, Energy: 40, Corpse: true, Age: world.CorpseFullRotTicks / 2, Decay: 0.5}}
	eng.world.RebuildFoodIndex()
	omni.X, omni.Y, omni.Heading = 50, 50, 0
	omni.Genome.Herbivory, omni.Genome.Carrion, omni.Genome.Carnivory = 0, 0, 1.0
	omni.Energy = 100
	omni.BiteEffort = 1.0
	if !eng.handleForaging(omni) || omni.Energy <= 100 {
		t.Fatalf("expected pure predator to still digest half-rotted carcass (Decay=0.5), E=%.2f", omni.Energy)
	}
	omni.Genome.Herbivory, omni.Genome.Carrion, omni.Genome.Carnivory = 0, 1.0, 0
	omni.Energy = 100
	if !eng.handleForaging(omni) || omni.Energy <= 100 {
		t.Fatalf("expected pure scavenger to already digest half-rotted carcass (Decay=0.5), E=%.2f", omni.Energy)
	}
}

// Verifies capsule ridges project across broadside compound-eye sectors and survive Save/Load intact.
func TestCapsuleRidgeVisionAndSaveLoad(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 200
	cfg.World.Height = 120
	cfg.World.FoodDensity = 0
	cfg.World.ObstacleCount = 10
	cfg.World.RidgeShare = 0.50
	cfg.Population.InitialSize = 1

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.SafeZones = nil
	eng.world.Obstacles = []world.Zone{
		{X: 112, Y: 60, Radius: 4, HalfLen: 20, Angle: math.Pi * 0.5},
	}
	eng.world.RebuildObstacleCache()

	o := eng.organisms[0]
	o.X, o.Y, o.Heading = 100, 60, 0 // facing directly broadside toward vertical ridge 8u ahead
	o.Genome.VisionAngle = 90 * math.Pi / 180
	o.Genome.EyeAngle = 20 * math.Pi / 180
	eng.rebuildOrganismGrid()

	summerPhase := 0.375
	inp := eng.buildInputs(0, o, 28, 1.0, summerPhase, 0.0, 0.0, 0.0)
	// Rock reflectance (0.58, 0.60, 0.63) is much bluer than Summer brown ground (0.48, 0.33, 0.20),
	// and a broadside 40u-long ridge 8u away should illuminate both inner eye sectors (1 and 2).
	bgR, bgG, bgB := GroundColor(summerPhase)
	_ = bgR
	_ = bgG
	if inp[organism.InputEyeBlueStart+1] <= bgB+0.20 || inp[organism.InputEyeBlueStart+2] <= bgB+0.20 {
		t.Fatalf("expected broadside capsule ridge to project clearly onto both inner eye sectors (bgB=%.2f), got B=(%.2f, %.2f)",
			bgB, inp[organism.InputEyeBlueStart+1], inp[organism.InputEyeBlueStart+2])
	}

	// Save/Load preserves capsule HalfLen/Angle and rebuilds obstacle scent blocking.
	savePath := filepath.Join(t.TempDir(), "capsule.json.gz")
	if err := eng.Save(savePath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	resumed, err := New(experiment.DefaultConfig())
	if err != nil {
		t.Fatalf("New resumed failed: %v", err)
	}
	if err := resumed.Load(savePath); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(resumed.world.Obstacles) != 1 || !resumed.world.Obstacles[0].IsCapsule() || resumed.world.Obstacles[0].HalfLen != 20 {
		t.Fatalf("expected Save/Load to preserve capsule obstacle, got %+v", resumed.world.Obstacles)
	}
	// Verify scent blocking is active immediately after Load.
	resumed.world.DepositChemical(world.ChemCuticle1, 112, 60, 1.0) // inside ridge -> blocked
	if got := resumed.world.ChemicalAt(world.ChemCuticle1, 112, 60); got != 0 {
		t.Fatalf("expected solid scent mask rebuilt on Load to block interior deposit, got %.4f", got)
	}
}

// Verifies configurable ecological knobs (summer_growth_bonus, winter_growth_drop,
// corpse_full_rot_ticks, corpse_decay_ticks) apply cleanly and survive Save/Load.
func TestConfigurableClimateAndCarcassKnobs(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 120
	cfg.World.Height = 80
	cfg.World.FoodDensity = 0
	cfg.World.SummerGrowthBonus = 0.90
	cfg.World.WinterGrowthDrop = 0.85
	cfg.World.CorpseFullRotTicks = 120
	cfg.World.CorpseDecayTicks = 300
	cfg.Population.InitialSize = 1

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	// Peak Summer (tick 12000 of 32000) -> 1.90x; deep Winter (tick 28000) -> 0.15x.
	eng.tick = 12000
	_, _, _, _, _, _, sumGrowth, _ := eng.dayAndSeason()
	eng.tick = 28000
	_, _, _, _, _, _, winGrowth, _ := eng.dayAndSeason()
	if math.Abs(sumGrowth-1.90) > 1e-3 || math.Abs(winGrowth-0.15) > 1e-3 {
		t.Fatalf("expected custom seasonal growth (1.90 / 0.15), got (%.3f / %.3f)", sumGrowth, winGrowth)
	}

	// Carcass reaches Decay=1 at CorpseFullRotTicks=120 and decomposes at CorpseDecayTicks=300.
	eng.world.Foods = []world.Food{{ID: 1, X: 60, Y: 40, Energy: 50, Corpse: true}}
	eng.world.RebuildFoodIndex()
	for i := 0; i < 45; i++ {
		eng.world.CompactAndRegrow(eng.rng, 0.0, true, 1.0, 0.0, 0.375)
	}
	if len(eng.world.Foods) != 1 || eng.world.Foods[0].DecayProgress() < 0.99 {
		t.Fatalf("expected carcass to reach full rot (Decay=1) with custom CorpseFullRotTicks=120, got %+v", eng.world.Foods)
	}
	for i := 0; i < 70; i++ {
		eng.world.CompactAndRegrow(eng.rng, 0.0, true, 1.0, 0.0, 0.375)
	}
	if len(eng.world.Foods) != 0 {
		t.Fatalf("expected carcass to decompose after custom CorpseDecayTicks=300, got %+v", eng.world.Foods)
	}

	savePath := filepath.Join(t.TempDir(), "knobs.json.gz")
	if err := eng.Save(savePath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	resumed, err := New(experiment.DefaultConfig())
	if err != nil {
		t.Fatalf("New resumed failed: %v", err)
	}
	if err := resumed.Load(savePath); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if resumed.world.CorpseFullRotTicks != 120 || resumed.world.CorpseDecayTicks != 300 ||
		resumed.cfg.World.SummerGrowthBonus != 0.90 || resumed.cfg.World.WinterGrowthDrop != 0.85 {
		t.Fatalf("expected Save/Load to preserve climate & carcass knobs, got world=(%d,%d) cfg=(%.2f,%.2f)",
			resumed.world.CorpseFullRotTicks, resumed.world.CorpseDecayTicks,
			resumed.cfg.World.SummerGrowthBonus, resumed.cfg.World.WinterGrowthDrop)
	}
}

// Verifies running into a solid rock obstacle inside Engine.Step registers Pain and slows the organism.
func TestRockCollisionPainInSimulation(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.World.FoodDensity = 0
	cfg.Population.InitialSize = 1

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.SafeZones = nil
	eng.world.Obstacles = []world.Zone{{X: 60, Y: 50, Radius: 8}}
	eng.world.RebuildObstacleCache()

	o := eng.organisms[0]
	o.Genome.Connections = nil
	o.Genome.Biases = make([]float64, o.Genome.NeuronCount)
	o.Genome.Biases[organism.NumInputs+organism.OutputMove] = 5.0 // full speed straight ahead
	o.Brain = organism.New(o.ID, o.ParentID, o.LineageID, o.Generation, o.X, o.Y, 0, o.Energy, cfg.Population.MaxEnergy, o.Genome).Brain
	o.X, o.Y, o.Heading = 50.8, 50.0, 0 // right outside rock edge (60 - 8 - 1 = 51)
	o.Speed = 2.0
	o.Pain = [organism.NumPainQuadrants]float64{}

	eng.Step()
	if o.TotalPain() <= 0 {
		t.Fatalf("expected ramming into solid rock obstacle to register Pain > 0, got %v (pos=%.2f,%.2f)", o.Pain, o.X, o.Y)
	}
	if o.Pain[organism.PainQuadFrontLeft] <= 0 || o.Pain[organism.PainQuadFrontRight] <= 0 ||
		o.Pain[organism.PainQuadRearLeft] > 1e-9 || o.Pain[organism.PainQuadRearRight] > 1e-9 {
		t.Fatalf("expected head-on rock hit to fire front quadrants only, got %v", o.Pain)
	}
	if o.AcutePain != 0 {
		t.Fatalf("expected AcutePain to be consumed during Step plasticity update, got %.4f", o.AcutePain)
	}

	// Glancing right-shoulder hit: rock is at (60, 50), organism moves east just north of rock center
	// so the rock strikes its front-right (+Y = right when heading East / 0).
	o.X, o.Y, o.Heading = 53.0, 44.0, 0
	o.Speed = 2.0
	o.Pain = [organism.NumPainQuadrants]float64{}
	eng.Step()
	if o.Pain[organism.PainQuadFrontRight] <= o.Pain[organism.PainQuadFrontLeft] {
		t.Fatalf("expected glancing hit on right shoulder to peak in Front-Right over Front-Left, got %v", o.Pain)
	}
}

// Verifies InputChemELeft/Right expose the localized burrow earth scent in buildInputs,
// distinguishing a sheltered burrow interior from open terrain.
func TestBurrowEarthScentSensoryInputs(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 520
	cfg.World.Height = 320
	cfg.World.FoodDensity = 0
	cfg.Population.InitialSize = 1

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.Obstacles = nil
	eng.world.SafeZones = []world.Zone{{X: 160, Y: 160, Radius: 12}}
	eng.world.RebuildObstacleCache()
	for tick := 0; tick < 80; tick++ {
		eng.world.DecayChemicals()
		eng.world.EmitBurrowScent()
	}

	o := eng.organisms[0]
	o.Genome.SmellGain = 1.0
	o.X, o.Y, o.Heading = 160, 160, 0
	inBurrow := eng.buildInputs(0, o, cfg.Population.VisionRange, 0.0, 0.75, 0.85, 1.0, 0.0)
	if inBurrow[organism.InputChemELeft] <= 0.40 || inBurrow[organism.InputChemERight] <= 0.40 {
		t.Fatalf("expected strong ChemE inside burrow even at midnight, got L=%.4f R=%.4f",
			inBurrow[organism.InputChemELeft], inBurrow[organism.InputChemERight])
	}

	o.X, o.Y, o.Heading = 360, 160, 0
	inOpen := eng.buildInputs(0, o, cfg.Population.VisionRange, 0.0, 0.75, 0.85, 0.0, 0.0)
	if inOpen[organism.InputChemELeft] != 0 || inOpen[organism.InputChemERight] != 0 {
		t.Fatalf("expected zero ChemE in far open terrain, got L=%.4f R=%.4f",
			inOpen[organism.InputChemELeft], inOpen[organism.InputChemERight])
	}
}
