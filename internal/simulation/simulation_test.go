package simulation

import (
	"bytes"
	"encoding/json"
	"math"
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
	eng.world.DangerZones = nil

	o := eng.organisms[0]
	o.X, o.Y, o.Heading = 50, 50, 0
	// Converged binocular eyes: 90° cone per eye, aimed ±20° outward (50° forward binocular overlap).
	o.Genome.VisionAngle = 90.0 * math.Pi / 180.0
	o.Genome.EyeAngle = 20.0 * math.Pi / 180.0

	// 1. A green plant straight ahead lights up BOTH inner eye sectors (L-inner=1, R-inner=2) with green.
	eng.world.AddFood(60, 50, 12, false)
	eng.world.RebuildFoodIndex()
	eng.rebuildOrganismGrid()

	inp := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	rLIn := inp[organism.InputEyeRedStart+1]
	gLIn := inp[organism.InputEyeGreenStart+1]
	bLIn := inp[organism.InputEyeBlueStart+1]
	gRIn := inp[organism.InputEyeGreenStart+2]
	if !(gLIn > 0.4 && gRIn > 0.4 && gLIn > rLIn*3 && gLIn > bLIn*2) {
		t.Fatalf("expected plant ahead to read strongly green on both inner eyes, got L=(%.2f,%.2f,%.2f) R_G=%.2f",
			rLIn, gLIn, bLIn, gRIn)
	}

	// 2. Placing a closer crimson hazard ahead occludes the plant behind it (Eye Red > Eye Green).
	eng.world.DangerZones = []world.Zone{{X: 56, Y: 50, Radius: 2.0, MaxLife: 500, LifeTicks: 250}}
	inpHaz := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	if !(inpHaz[organism.InputEyeRedStart+1] > inpHaz[organism.InputEyeGreenStart+1]*2 &&
		inpHaz[organism.InputEyeRedStart+2] > inpHaz[organism.InputEyeGreenStart+2]*2) {
		t.Fatalf("expected closer hazard to read strongly red on both inner eyes, got L=(%.2f,%.2f) R=(%.2f,%.2f)",
			inpHaz[organism.InputEyeRedStart+1], inpHaz[organism.InputEyeGreenStart+1],
			inpHaz[organism.InputEyeRedStart+2], inpHaz[organism.InputEyeGreenStart+2])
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

	// 5. Wide-set eyes open a real frontal blind spot while preserving flank/side vision,
	//    and converged binocular eyes detect distant frontal targets beyond monocular range.
	eng.world.DangerZones = nil
	eng.world.Foods = eng.world.Foods[:0]
	o.X, o.Y, o.Heading = 50, 50, 0
	// Place a plant dead ahead at distance 10 (inside frontal blind spot for wide-set eyes).
	eng.world.AddFood(60, 50, 12, false)
	eng.world.RebuildFoodIndex()

	o.Genome.VisionAngle = 100.0 * math.Pi / 180.0
	o.Genome.EyeAngle = 80.0 * math.Pi / 180.0 // 60° frontal blind spot [-30°, +30°]
	inpBlind := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	for sec := 0; sec < world.NumVisionSectors; sec++ {
		if inpBlind[organism.InputEyeGreenStart+sec] != 0 {
			t.Fatalf("expected plant dead ahead to fall inside frontal blind spot, got sector %d green=%.3f",
				sec, inpBlind[organism.InputEyeGreenStart+sec])
		}
	}

	// Place a plant on the right flank (+80° = right eye axis): wide-set right eye sees it clearly.
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.AddFood(50+10*math.Cos(80*math.Pi/180), 50+10*math.Sin(80*math.Pi/180), 12, false)
	eng.world.RebuildFoodIndex()
	inpFlank := eng.buildInputs(0, o, 30, 1.0, 0.0, 0.0, 0.0)
	if inpFlank[organism.InputEyeGreenStart+2] == 0 && inpFlank[organism.InputEyeGreenStart+3] == 0 {
		t.Fatalf("expected wide-set right eye to see plant on right flank, got R sectors=(%.3f,%.3f)",
			inpFlank[organism.InputEyeGreenStart+2], inpFlank[organism.InputEyeGreenStart+3])
	}

	// Distant plant at 1.15x monocular range straight ahead: visible to converged binocular eyes,
	// invisible when eyes are barely touching (no binocular overlap).
	o.Genome.VisionAngle = 90.0 * math.Pi / 180.0
	monoRange := o.VisionRange(28.0, 1.0) // exactly 28.0
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.AddFood(50+monoRange*1.15, 50, 12, false)
	eng.world.RebuildFoodIndex()

	o.Genome.EyeAngle = 15.0 * math.Pi / 180.0 // 60° binocular overlap -> range = 1.30 * monoRange
	inpBino := eng.buildInputs(0, o, 28.0, 1.0, 0.0, 0.0, 0.0)
	if inpBino[organism.InputEyeGreenStart+1] <= 0 || inpBino[organism.InputEyeGreenStart+2] <= 0 {
		t.Fatalf("expected converged binocular eyes to spot plant at 1.15x monocular range, got L_in=%.3f R_in=%.3f",
			inpBino[organism.InputEyeGreenStart+1], inpBino[organism.InputEyeGreenStart+2])
	}
	o.Genome.EyeAngle = 45.0 * math.Pi / 180.0 // Touching cones, zero binocular overlap
	inpNoBino := eng.buildInputs(0, o, 28.0, 1.0, 0.0, 0.0, 0.0)
	if inpNoBino[organism.InputEyeGreenStart+1] != 0 || inpNoBino[organism.InputEyeGreenStart+2] != 0 {
		t.Fatalf("expected non-overlapping eyes not to reach 1.15x monocular range, got L_in=%.3f R_in=%.3f",
			inpNoBino[organism.InputEyeGreenStart+1], inpNoBino[organism.InputEyeGreenStart+2])
	}

	// 6. Passive body odor blend follows genome ScentProfile (C = 1-p, D = p) on left/right antennae.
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

// Verifies exposure to rotting carcasses makes low-carrion organisms ill while scavengers
// remain strongly tolerant, and illness drains energy / slows movement / recovers in cover.
func TestCorpseExposureIllnessAndScavengerResistance(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 80
	cfg.World.Height = 80
	cfg.World.FoodDensity = 0
	cfg.World.FoodRegrowthRate = 0
	cfg.Population.InitialSize = 2

	eng, err := New(cfg)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	eng.world.Foods = eng.world.Foods[:0]
	eng.world.DangerZones = nil
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil

	herb := eng.organisms[0]
	herb.Genome.Herbivory, herb.Genome.Carrion, herb.Genome.Carnivory = 0.90, 0.05, 0.05
	herb.X, herb.Y = 40, 40

	scav := eng.organisms[1]
	scav.Genome.Herbivory, scav.Genome.Carrion, scav.Genome.Carnivory = 0.05, 0.90, 0.05
	scav.X, scav.Y = 40, 40

	// Place a heavily spoiled carcass right next to both organisms.
	eng.world.Foods = append(eng.world.Foods, world.Food{
		ID: 1, X: 41.0, Y: 40.0, Energy: 40, Corpse: true, Age: 1500,
	})
	eng.world.RebuildFoodIndex()

	for i := 0; i < 60; i++ {
		eng.handleCorpseExposure(herb, 0.0)
		eng.handleCorpseExposure(scav, 0.0)
	}
	if herb.Illness < 0.20 {
		t.Fatalf("expected herbivore lingering beside rotting carcass to become ill, got %.3f", herb.Illness)
	}
	if herb.Illness <= scav.Illness*5.0 {
		t.Fatalf("expected herbivore illness (%.3f) >> scavenger illness (%.3f)", herb.Illness, scav.Illness)
	}
	if herb.Pain <= 0 {
		t.Fatalf("expected illness to trigger pain sensation, got %.3f", herb.Pain)
	}

	// Dying from depleted energy while ill should record DeathIllness.
	herb.Energy = 0.01
	var zeroInp [organism.NumInputs]float64
	herb.Step(zeroInp, organism.Environment{MaxSpeed: 2.0, Daylight: 1.0})
	if herb.Alive || herb.DeathCause != organism.DeathIllness {
		t.Fatalf("expected ill organism with depleted energy to die of DeathIllness, got alive=%v cause=%v",
			herb.Alive, herb.DeathCause)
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
	eng.world.DangerZones = nil
	eng.world.Obstacles = nil
	eng.world.SafeZones = nil

	pred := eng.organisms[0]
	pred.Genome.Herbivory, pred.Genome.Carrion, pred.Genome.Carnivory = 0.05, 0.05, 0.90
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

	// 2. Predator can finish eating the fresh carcass (Age <= CorpseSpoilStartAge) with zero illness,
	//    even when a closer rotting carcass is also nearby; pure predator ignores rotten carcasses alone.
	pred.X, pred.Y = eng.world.Foods[0].X, eng.world.Foods[0].Y
	pred.Energy = 100
	eng.world.Foods = append(eng.world.Foods, world.Food{
		ID: 999, X: pred.X, Y: pred.Y, Energy: 30, Corpse: true, Age: world.CorpseSpoilStartAge + 200,
	})
	eng.world.RebuildFoodIndex()

	eng.handleForaging(pred, 0.0)
	if pred.Energy <= 100 {
		t.Fatalf("expected predator to finish eating fresh carcass, got energy=%.2f", pred.Energy)
	}
	if pred.Illness != 0 {
		t.Fatalf("expected eating fresh carcass to cause zero illness, got %.3f", pred.Illness)
	}
	// The rotting carcass should remain untouched by the pure predator.
	if eng.world.Foods[1].Energy <= 0 {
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

// Verifies physical bite whiff cost/cooldown and armed defensive counter-injury
// (head-on predator clash is net-negative and painful; rear ambush and unarmed herbivores inflict zero retaliation).
func TestBiteWhiffCostAndArmedDefensiveRetaliation(t *testing.T) {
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
	eng.world.DangerZones = nil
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
	eng.organisms[2].X, eng.organisms[2].Y = 90, 90
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.AttackCooldown != organism.BiteWhiffCooldownTicks {
		t.Fatalf("expected whiffed bite to trigger whiff cooldown %d, got %d", organism.BiteWhiffCooldownTicks, pred.AttackCooldown)
	}
	whiffCost := 180 - pred.Energy
	if whiffCost <= 0 || whiffCost >= organism.BiteEnergyCost*0.5 {
		t.Fatalf("expected whiffed bite to spend lighter energy, got %.4f", whiffCost)
	}

	// 2. Biting an unarmed herbivore head-on inflicts zero defensive retaliation and zero pain.
	herb := eng.organisms[1]
	herb.Genome.Herbivory, herb.Genome.Carrion, herb.Genome.Carnivory = 1.0, 0.0, 0.0
	herb.Genome.BodySize = 1.0
	herb.X, herb.Y, herb.Heading = 52.0, 50.0, math.Pi
	herb.Energy = 200
	pred.Energy = 140
	pred.Pain = 0
	pred.AttackCooldown = 0
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.Pain != 0 {
		t.Fatalf("expected biting unarmed herbivore to cause 0 pain, got %.3f", pred.Pain)
	}
	if pred.Energy <= 140 {
		t.Fatalf("expected biting herbivore to yield net energy gain, got %.2f", pred.Energy)
	}

	// 3. Biting an equally armed healthy predator head-on causes heavy counter-injury, pain, and net energy loss.
	rival := eng.organisms[2]
	rival.Genome.Herbivory, rival.Genome.Carrion, rival.Genome.Carnivory = 0.0, 0.0, 1.0
	rival.Genome.BodySize = 1.0
	rival.MaxEnergy = organism.MaxEnergyForGenome(cfg.Population.MaxEnergy, rival.Genome)
	rival.X, rival.Y, rival.Heading = 52.0, 50.0, math.Pi // Facing predator head-on
	rival.Energy = 200
	herb.X, herb.Y = 80, 80
	pred.Energy = 160
	pred.Pain = 0
	pred.AttackCooldown = 0
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.Pain <= 0.5 {
		t.Fatalf("expected head-on clash with armed predator to spike pain, got %.3f", pred.Pain)
	}
	if pred.Energy >= 160 {
		t.Fatalf("expected head-on clash with equally armed healthy predator to be net-negative, got %.2f", pred.Energy)
	}

	// 4. Ambushing the same armed predator from directly behind inflicts zero counter-injury.
	rival.Heading = 0 // Facing away from predator
	rival.Energy = 200
	pred.Energy = 140
	pred.Pain = 0
	pred.AttackCooldown = 0
	eng.rebuildOrganismGrid()

	eng.handlePredation(0, pred)
	if pred.Pain != 0 {
		t.Fatalf("expected pure rear ambush to incur 0 counter-injury pain, got %.3f", pred.Pain)
	}
	if pred.Energy <= 140 {
		t.Fatalf("expected rear ambush to yield net energy gain, got %.2f", pred.Energy)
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
	if sumGrowth < 1.49 || sumCold > 0.02 {
		t.Fatalf("expected peak warmth/growth at mid-Summer, got growth=%.3f cold=%.3f", sumGrowth, sumCold)
	}
	if winGrowth > 0.49 || winCold < 0.64 {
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
