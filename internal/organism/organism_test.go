package organism

import (
	"math"
	"testing"

	"github.com/tdinucci/primordial/internal/genetics"
)

func testGenome() genetics.Genome {
	return genetics.Genome{
		ID:                    1,
		NeuronCount:           NumInputs + NumOutputs,
		Metabolism:            DefaultMetabolism,
		ReproductionThreshold: 130,
		VisionAngle:           math.Pi,
		BodySize:              1.0,
		Herbivory:             0.2,
		Carrion:               0.1,
		Carnivory:             0.7,
		Connections: []genetics.GeneConnection{
			{From: InputPlantStart, To: NumInputs + OutputThrust, Weight: 2.0}, // Drive forward thrust
		},
	}
}

// Verifies juveniles and senescent elders move slower, hit softer, and take more damage than prime adults.
func TestInfancyAndOldAgeWeakness(t *testing.T) {
	makeOrg := func(maturity, bioAgeFrac float64) *Organism {
		o := New(1, 0, 1, 0, 50, 50, 0, 100, 200, maturity, testGenome())
		o.BioAge = o.MaxBioAge * bioAgeFrac
		return o
	}

	infant := makeOrg(InitialJuvenileMaturity, 0.0)
	adult := makeOrg(1.0, 0.2)
	elder := makeOrg(1.0, 1.0)

	if math.Abs(elder.Vitality()-0.40) > 1e-9 {
		t.Fatalf("expected elder vitality 0.40, got %v", elder.Vitality())
	}
	if infant.Vulnerability() <= adult.Vulnerability() || elder.Vulnerability() <= adult.Vulnerability() {
		t.Fatalf("expected infant (%v) and elder (%v) to be more vulnerable than adult (%v)",
			infant.Vulnerability(), elder.Vulnerability(), adult.Vulnerability())
	}
	if infant.BiteDamage() >= adult.BiteDamage() || elder.BiteDamage() >= adult.BiteDamage() {
		t.Fatalf("expected infant (%v) and elder (%v) bite damage below adult (%v)",
			infant.BiteDamage(), elder.BiteDamage(), adult.BiteDamage())
	}

	var inputs [NumInputs]float64
	inputs[InputPlantStart] = 1.0
	ix, iy := infant.Step(inputs, 2.0, 1.0, 0.25, 0.0, 0.0)
	ax, ay := adult.Step(inputs, 2.0, 1.0, 0.25, 0.0, 0.0)
	ex, ey := elder.Step(inputs, 2.0, 1.0, 0.25, 0.0, 0.0)

	iSpd, aSpd, eSpd := math.Hypot(ix, iy), math.Hypot(ax, ay), math.Hypot(ex, ey)
	if iSpd >= aSpd || eSpd >= aSpd {
		t.Fatalf("expected infant (%v) and elder (%v) slower than adult (%v)", iSpd, eSpd, aSpd)
	}
}

// Verifies a well-fed adult entering an 8,000-tick Winter (250/280 energy) survives unfed in deep torpor,
// while a poorly-fed adult (110/280) runs out mid-Winter (creating pressure to fatten up in Autumn).
func TestHibernationSurvivesFullWinter(t *testing.T) {
	g := genetics.Genome{
		ID:                    2,
		NeuronCount:           NumInputs + NumOutputs,
		Metabolism:            DefaultMetabolism,
		ReproductionThreshold: 130,
		VisionAngle:           math.Pi,
		BodySize:              1.0,
		Herbivory:             0.90,
		Carrion:               0.05,
		Carnivory:             0.05,
		Connections: []genetics.GeneConnection{
			{From: InputEnergy, To: NumInputs + OutputThrust, Weight: -5.0}, // Brake hard to rest when energy is positive
		},
	}
	var inputs [NumInputs]float64
	inputs[InputEnergy] = 1.0

	wellFed := New(1, 0, 1, 0, 50, 50, 0, 250, 280, 1.0, g)
	for tick := 0; tick < 8000; tick++ {
		wellFed.Step(inputs, 2.0, 0.0, 1.0, 1.0, 0.0)
		if !wellFed.Alive {
			t.Fatalf("well-fed hibernating organism died at tick %d (cause=%v, energy=%v, bioAge=%v/%v)",
				tick, wellFed.DeathCause, wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
		}
	}
	if wellFed.Energy <= 0 || wellFed.BioAge >= wellFed.MaxBioAge {
		t.Fatalf("expected positive energy and remaining lifespan after Winter, got energy=%v bioAge=%v/%v",
			wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
	}

	underFed := New(2, 0, 1, 0, 50, 50, 0, 110, 280, 1.0, g)
	for tick := 0; tick < 8000 && underFed.Alive; tick++ {
		underFed.Step(inputs, 2.0, 0.0, 1.0, 1.0, 0.0)
	}
	if underFed.Alive {
		t.Fatalf("expected under-fed organism (110/280) to require mid-Winter foraging, but it survived all 8000t with %v energy left", underFed.Energy)
	}
}

// Verifies slowing down inside cover, entering cover depth, sprint effort, and diet/bite curves are all smooth (no cliffs).
func TestSmoothGradientsAndWinterDayCold(t *testing.T) {
	makeAtSpeed := func(weight float64, coverFactor, ambientCold float64) (energyBurn, bioAgeDelta float64) {
		g := genetics.Genome{
			ID:                    10,
			NeuronCount:           NumInputs + NumOutputs,
			Metabolism:            DefaultMetabolism,
			ReproductionThreshold: 130,
			VisionAngle:           math.Pi,
			BodySize:              1.0,
			Herbivory:             0.90,
			Carrion:               0.05,
			Carnivory:             0.05,
			Connections: []genetics.GeneConnection{
				{From: InputEnergy, To: NumInputs + OutputThrust, Weight: weight},
			},
		}
		o := New(1, 0, 1, 0, 50, 50, 0, 200, 200, 1.0, g)
		var inputs [NumInputs]float64
		inputs[InputEnergy] = 1.0
		// Warm up velocity smoothing so speed settles near targetSpeed.
		for i := 0; i < 15; i++ {
			o.Energy = 200
			o.BioAge = 0
			o.Step(inputs, 2.0, 1.0, ambientCold, coverFactor, 0.0)
		}
		return 200 - o.Energy, o.BioAge
	}

	// Inside full cover: progressively stronger braking smoothly lowers both burn and aging.
	bFast, aFast := makeAtSpeed(0.0, 1.0, 0.65)    // speedRatio ~ 0.50 (ramp start)
	bMed, aMed := makeAtSpeed(-0.5, 1.0, 0.65)     // speedRatio ~ 0.27 (mid ramp)
	bSlow, aSlow := makeAtSpeed(-1.0, 1.0, 0.65)   // speedRatio ~ 0.12 (deep ramp)
	bStill, aStill := makeAtSpeed(-4.0, 1.0, 0.65) // speedRatio ~ 0.00 (full torpor)
	if !(bFast > bMed && bMed > bSlow && bSlow > bStill) {
		t.Fatalf("expected strictly decreasing energy burn along torpor ramp: fast=%v med=%v slow=%v still=%v",
			bFast, bMed, bSlow, bStill)
	}
	if !(aFast > aMed && aMed > aSlow && aSlow > aStill) {
		t.Fatalf("expected strictly decreasing BioAge delta along torpor ramp: fast=%v med=%v slow=%v still=%v",
			aFast, aMed, aSlow, aStill)
	}

	// Entering cover rim smoothly reduces burn from cover=0.0 -> 0.5 -> 1.0.
	bOut, _ := makeAtSpeed(-4.0, 0.0, 0.65)
	bRim, _ := makeAtSpeed(-4.0, 0.5, 0.65)
	if !(bOut > bRim && bRim > bStill) {
		t.Fatalf("expected smooth shelter ramp across cover rim: out=%v rim=%v deep=%v", bOut, bRim, bStill)
	}

	// Exposed during freezing Winter noon (daylight=1.0, ambientCold=0.65) must pay more than Summer noon (ambientCold=0.0).
	bSummerDay, _ := makeAtSpeed(0.0, 0.0, 0.0)
	bWinterDay, _ := makeAtSpeed(0.0, 0.0, 0.65)
	if bWinterDay <= bSummerDay+0.05 {
		t.Fatalf("expected exposed Winter daytime burn (%v) to significantly exceed Summer daytime burn (%v)",
			bWinterDay, bSummerDay)
	}

	// Smooth sprint effort: 0.0 -> 0.4 -> 1.0 sprint output increases speed smoothly without a binary jump.
	sprintSpeed := func(sprintWeight float64) float64 {
		g := testGenome()
		g.Connections = []genetics.GeneConnection{
			{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 3.0},          // Forward thrust
			{From: InputEnergy, To: NumInputs + OutputSprint, Weight: sprintWeight}, // Sprint output
		}
		o := New(1, 0, 1, 0, 50, 50, 0, 200, 200, 1.0, g)
		var inputs [NumInputs]float64
		inputs[InputEnergy] = 1.0
		var dx, dy float64
		for i := 0; i < 10; i++ {
			o.Stamina = MaxStamina
			dx, dy = o.Step(inputs, 2.0, 1.0, 0.0, 0.0, 0.0)
		}
		return math.Hypot(dx, dy)
	}
	s0, sMid, sFull := sprintSpeed(0.0), sprintSpeed(0.5), sprintSpeed(3.0)
	if !(s0 < sMid && sMid < sFull) {
		t.Fatalf("expected smooth sprint speed progression: none=%v mid=%v full=%v", s0, sMid, sFull)
	}

	// Smooth diet & bite damage curves: zero at <= DietZeroFloor, tiny just above (no jump cliff).
	gLow := testGenome()
	gLow.Herbivory, gLow.Carrion, gLow.Carnivory = 0.90, 0.05, 0.05
	oLow := New(1, 0, 1, 0, 0, 0, 0, 100, 200, 1.0, gLow)
	if oLow.BiteDamage() != 0 || oLow.CorpseEfficiency() != 0 {
		t.Fatalf("expected 0 bite/corpse at DietZeroFloor, got bite=%v corpse=%v", oLow.BiteDamage(), oLow.CorpseEfficiency())
	}
	gEdge := gLow
	gEdge.Herbivory, gEdge.Carrion, gEdge.Carnivory = 0.88, 0.06, 0.06
	oEdge := New(2, 0, 2, 0, 0, 0, 0, 100, 200, 1.0, gEdge)
	if oEdge.BiteDamage() <= 0 || oEdge.BiteDamage() > 1.0 {
		t.Fatalf("expected gentle continuous bite damage just above floor, got %v", oEdge.BiteDamage())
	}
}

// Verifies an organism that forages calmly by day and rests in cover at night can live ~1 full year (32,000 ticks),
// while always-active and always-sprinting exposed organisms wear out proportionally sooner.
func TestEnergyWiseLifespanReachesOneYear(t *testing.T) {
	// Wise organism: cruises moderately during daytime (input 22 = daylight), rests still in cover at night.
	wiseGenome := genetics.Genome{
		ID:                    3,
		NeuronCount:           NumInputs + NumOutputs,
		Metabolism:            DefaultMetabolism,
		ReproductionThreshold: 130,
		VisionAngle:           math.Pi,
		BodySize:              1.0,
		Herbivory:             0.90,
		Carrion:               0.05,
		Carnivory:             0.05,
		Connections: []genetics.GeneConnection{
			{From: InputDaylight, To: NumInputs + OutputThrust, Weight: 0.4},  // Moderate thrust in daylight
			{From: InputZoneFeel, To: NumInputs + OutputThrust, Weight: -4.0}, // Brake to rest inside cover
		},
	}
	wise := New(1, 0, 1, 0, 50, 50, 0, 200, 200, 1.0, wiseGenome)

	// Active organism: cruises moderately day and night without resting in cover.
	activeGenome := wiseGenome.Clone(4)
	activeGenome.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 0.4}, // Steady moderate thrust
	}
	active := New(2, 0, 2, 0, 50, 50, 0, 200, 200, 1.0, activeGenome)

	// Reckless organism: sprints continuously outdoors day and night.
	recklessGenome := wiseGenome.Clone(5)
	recklessGenome.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 4.0}, // Full thrust
		{From: InputEnergy, To: NumInputs + OutputSprint, Weight: 4.0}, // Always sprint
	}
	reckless := New(3, 0, 3, 0, 50, 50, 0, 200, 200, 1.0, recklessGenome)

	runLife := func(o *Organism, restAtNight bool) uint64 {
		var inputs [NumInputs]float64
		for tick := uint64(0); tick < 50000; tick++ {
			dayPhase := float64(tick%400) / 400.0
			daylight := clamp(0.5+0.72*math.Sin(dayPhase*2*math.Pi), 0, 1)
			ambientCold := clamp(0.65*0.5+0.35*(1.0-daylight), 0, 1) // Equinox average
			cover := 0.0
			if restAtNight && dayPhase >= 0.5 {
				cover = 1.0
			}
			inputs[InputEnergy] = 1.0
			inputs[InputDaylight] = daylight
			inputs[InputZoneFeel] = cover
			// Keep well-fed so we measure natural BioAge lifespan.
			o.Energy = o.MaxEnergy
			o.Step(inputs, 2.0, daylight, ambientCold, cover, 0.0)
			if !o.Alive {
				return o.Age
			}
		}
		return o.Age
	}

	wiseAge := runLife(wise, true)
	activeAge := runLife(active, false)
	recklessAge := runLife(reckless, false)
	t.Logf("wiseAge=%d ticks (%.1f days), activeAge=%d ticks (%.1f days), recklessAge=%d ticks (%.1f days)",
		wiseAge, float64(wiseAge)/400.0, activeAge, float64(activeAge)/400.0, recklessAge, float64(recklessAge)/400.0)

	if wiseAge < 30000 || wiseAge > 35000 {
		t.Fatalf("expected energy-wise lifespan near 1 year (~32000 ticks), got %d", wiseAge)
	}
	if activeAge >= wiseAge || recklessAge >= activeAge {
		t.Fatalf("expected wise (%d) > active (%d) > reckless (%d)", wiseAge, activeAge, recklessAge)
	}
}

// Verifies Bergmann's rule (smaller bodies lose heat faster when exposed) and nocturnal predator vision.
func TestBergmannColdLossAndNocturnalPredatorVision(t *testing.T) {
	makeHerb := func(size float64) *Organism {
		g := genetics.Genome{
			ID: 20, NeuronCount: NumInputs + NumOutputs,
			Metabolism: DefaultMetabolism, ReproductionThreshold: 130,
			VisionAngle: math.Pi, BodySize: size,
			Herbivory: 0.90, Carrion: 0.05, Carnivory: 0.05,
			Connections: []genetics.GeneConnection{{From: InputEnergy, To: NumInputs + OutputThrust, Weight: -5.0}},
		}
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, 1.0, g)
	}

	coldPenalty := func(size float64) float64 {
		oWarm := makeHerb(size)
		oCold := makeHerb(size)
		var inp [NumInputs]float64
		inp[InputEnergy] = 1.0
		oWarm.Step(inp, 2.0, 1.0, 0.0, 0.0, 0.0)
		oCold.Step(inp, 2.0, 0.0, 1.0, 0.0, 0.0)
		return (200 - oCold.Energy) - (200 - oWarm.Energy)
	}

	smallLoss := coldPenalty(0.75)
	largeLoss := coldPenalty(1.40)
	if smallLoss <= largeLoss*1.3 {
		t.Fatalf("expected small body cold loss (%v) to significantly exceed large body cold loss (%v)", smallLoss, largeLoss)
	}

	// Verify close social huddling smoothly reduces exposed cold burn.
	alone := makeHerb(1.0)
	huddled := makeHerb(1.0)
	var inp [NumInputs]float64
	inp[InputEnergy] = 1.0
	alone.Step(inp, 2.0, 0.0, 1.0, 0.0, 0.0)
	huddled.Step(inp, 2.0, 0.0, 1.0, 0.0, HuddleWarmth(4.0))
	if huddled.Energy <= alone.Energy+0.03 {
		t.Fatalf("expected huddled organism energy (%v) to significantly exceed lone exposed organism (%v)",
			huddled.Energy, alone.Energy)
	}

	herb := makeHerb(1.0)
	predG := herb.Genome.Clone(21)
	predG.Herbivory, predG.Carrion, predG.Carnivory = 0.05, 0.05, 0.90
	pred := New(2, 0, 2, 0, 50, 50, 0, 200, 280, 1.0, predG)
	if pred.VisionRange(30.0, 0.0) <= herb.VisionRange(30.0, 0.0)*2.5 {
		t.Fatalf("expected nocturnal predator vision (%v) >> herbivore night vision (%v)",
			pred.VisionRange(30.0, 0.0), herb.VisionRange(30.0, 0.0))
	}
}
