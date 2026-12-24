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
			{From: InputEyeGreenStart, To: NumInputs + OutputThrust, Weight: 2.0}, // Drive forward thrust
		},
	}
}

// Verifies nymphs and senescent elders move slower, bite softer, and take more damage than prime adults.
func TestNymphAndOldAgeWeakness(t *testing.T) {
	makeOrg := func(maturity, bioAgeFrac float64) *Organism {
		o := New(1, 0, 1, 0, 50, 50, 0, 100, 200, maturity, testGenome())
		o.BioAge = o.MaxBioAge * bioAgeFrac
		return o
	}

	nymph := makeOrg(InitialNymphMaturity, 0.0)
	adult := makeOrg(1.0, 0.2)
	elder := makeOrg(1.0, 1.0)

	if math.Abs(elder.Vitality()-0.40) > 1e-9 {
		t.Fatalf("expected elder vitality 0.40, got %v", elder.Vitality())
	}
	if nymph.Vulnerability() <= adult.Vulnerability() || elder.Vulnerability() <= adult.Vulnerability() {
		t.Fatalf("expected nymph (%v) and elder (%v) to be more vulnerable than adult (%v)",
			nymph.Vulnerability(), elder.Vulnerability(), adult.Vulnerability())
	}
	if nymph.BiteDamage() >= adult.BiteDamage() || elder.BiteDamage() >= adult.BiteDamage() {
		t.Fatalf("expected nymph (%v) and elder (%v) bite damage below adult (%v)",
			nymph.BiteDamage(), elder.BiteDamage(), adult.BiteDamage())
	}

	var inputs [NumInputs]float64
	inputs[InputEyeGreenStart] = 1.0
	env := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.25}
	ix, iy := nymph.Step(inputs, env)
	ax, ay := adult.Step(inputs, env)
	ex, ey := elder.Step(inputs, env)

	iSpd, aSpd, eSpd := math.Hypot(ix, iy), math.Hypot(ax, ay), math.Hypot(ex, ey)
	if iSpd >= aSpd || eSpd >= aSpd {
		t.Fatalf("expected nymph (%v) and elder (%v) slower than adult (%v)", iSpd, eSpd, aSpd)
	}
}

// Verifies a well-fed adult entering an 8,000-tick Winter (250/280 energy) survives unfed in deep diapause,
// while an under-fed adult (110/280) runs out mid-Winter (creating pressure to fatten up in Autumn).
func TestWinterDiapauseSurvivesFullWinter(t *testing.T) {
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
	winterCover := Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, CoverFactor: 1.0}

	wellFed := New(1, 0, 1, 0, 50, 50, 0, 250, 280, 1.0, g)
	for tick := 0; tick < 8000; tick++ {
		wellFed.Step(inputs, winterCover)
		if !wellFed.Alive {
			t.Fatalf("well-fed diapause insect died at tick %d (cause=%v, energy=%v, bioAge=%v/%v)",
				tick, wellFed.DeathCause, wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
		}
	}
	if wellFed.Energy <= 0 || wellFed.BioAge >= wellFed.MaxBioAge {
		t.Fatalf("expected positive energy and remaining lifespan after Winter, got energy=%v bioAge=%v/%v",
			wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
	}

	underFed := New(2, 0, 1, 0, 50, 50, 0, 110, 280, 1.0, g)
	for tick := 0; tick < 8000 && underFed.Alive; tick++ {
		underFed.Step(inputs, winterCover)
	}
	if underFed.Alive {
		t.Fatalf("expected under-fed insect (110/280) to require mid-Winter foraging, but it survived all 8000t with %v energy left", underFed.Energy)
	}
}

// Verifies slowing down inside cover, entering cover depth, sprint effort, and diet/bite curves are all smooth (no cliffs).
func TestSmoothGradientsAndWinterDayCold(t *testing.T) {
	makeAtSpeed := func(weight, coverFactor, ambientCold float64) (energyBurn, bioAgeDelta float64) {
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
		env := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: ambientCold, CoverFactor: coverFactor}
		// Warm up velocity smoothing and dormancy ramp so steady-state burn settles cleanly.
		for i := 0; i < 90; i++ {
			o.Energy = 200
			o.BioAge = 0
			o.Step(inputs, env)
		}
		return 200 - o.Energy, o.BioAge
	}

	// Inside full cover: progressively stronger braking smoothly lowers both burn and aging.
	bFast, aFast := makeAtSpeed(0.0, 1.0, 0.65)    // speedRatio ~ 0.50 (ramp start)
	bMed, aMed := makeAtSpeed(-0.5, 1.0, 0.65)     // speedRatio ~ 0.27 (mid ramp)
	bSlow, aSlow := makeAtSpeed(-1.0, 1.0, 0.65)   // speedRatio ~ 0.12 (deep ramp)
	bStill, aStill := makeAtSpeed(-4.0, 1.0, 0.65) // speedRatio ~ 0.00 (full dormancy for temp)
	if !(bFast > bMed && bMed > bSlow && bSlow > bStill) {
		t.Fatalf("expected strictly decreasing energy burn along dormancy ramp: fast=%v med=%v slow=%v still=%v",
			bFast, bMed, bSlow, bStill)
	}
	if !(aFast > aMed && aMed > aSlow && aSlow > aStill) {
		t.Fatalf("expected strictly decreasing BioAge delta along dormancy ramp: fast=%v med=%v slow=%v still=%v",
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
		openWarm := Environment{MaxSpeed: 2.0, Daylight: 1.0}
		var dx, dy float64
		for i := 0; i < 10; i++ {
			o.Stamina = MaxStamina
			dx, dy = o.Step(inputs, openWarm)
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

// Verifies an insect that forages calmly by day and rests in cover at night can live ~1 full year (32,000 ticks),
// while always-active and always-sprinting exposed insects wear out proportionally sooner.
func TestEnergyWiseLifespanReachesOneYear(t *testing.T) {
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
			{From: InputLight, To: NumInputs + OutputThrust, Weight: 0.4},  // Moderate thrust in daylight
			{From: InputTouch, To: NumInputs + OutputThrust, Weight: -4.0}, // Brake to rest inside cover
		},
	}
	wise := New(1, 0, 1, 0, 50, 50, 0, 200, 200, 1.0, wiseGenome)

	activeGenome := wiseGenome.Clone(4)
	activeGenome.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 0.4},
	}
	active := New(2, 0, 2, 0, 50, 50, 0, 200, 200, 1.0, activeGenome)

	recklessGenome := wiseGenome.Clone(5)
	recklessGenome.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 4.0},
		{From: InputEnergy, To: NumInputs + OutputSprint, Weight: 4.0},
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
			inputs[InputLight] = daylight * (1.0 - 0.65*cover)
			inputs[InputTouch] = cover
			o.Energy = o.MaxEnergy
			o.Step(inputs, Environment{
				MaxSpeed:    2.0,
				Daylight:    daylight,
				AmbientCold: ambientCold,
				CoverFactor: cover,
			})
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

// Verifies smaller insect bodies chill faster when exposed, social clustering reduces cold drain,
// and nocturnal predators retain stronger night vision than herbivores.
func TestColdLossClusteringAndNocturnalPredatorVision(t *testing.T) {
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
		oWarm.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0})
		oCold.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0})
		return (200 - oCold.Energy) - (200 - oWarm.Energy)
	}

	smallLoss := coldPenalty(0.75)
	largeLoss := coldPenalty(1.40)
	if smallLoss <= largeLoss*1.3 {
		t.Fatalf("expected small body cold loss (%v) to significantly exceed large body cold loss (%v)", smallLoss, largeLoss)
	}

	// Verify close social clustering smoothly reduces exposed cold burn.
	alone := makeHerb(1.0)
	clustered := makeHerb(1.0)
	var inp [NumInputs]float64
	inp[InputEnergy] = 1.0
	alone.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0})
	clustered.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, ClusterWarmth: ClusterWarmth(4.0)})
	if clustered.Energy <= alone.Energy+0.03 {
		t.Fatalf("expected clustered insect energy (%v) to significantly exceed lone exposed insect (%v)",
			clustered.Energy, alone.Energy)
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

// Verifies insect dormancy physics: shallow warm summer quiescence vs. deep winter diapause,
// gradual entry/arousal, reduced bite & reproduction while deeply dormant, and ectotherm chill slowdown.
func TestInsectDormancyAndChill(t *testing.T) {
	predG := testGenome()
	predG.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: -5.0}, // Brake still inside cover
	}

	var inp [NumInputs]float64
	inp[InputEnergy] = 1.0

	// Warm Summer stillness in cover caps at DormancyWarmCap (ambush rest), not full winter diapause.
	summer := New(1, 0, 1, 0, 50, 50, 0, 250, 280, 1.0, predG)
	winter := New(2, 0, 2, 0, 50, 50, 0, 250, 280, 1.0, predG)
	summerCover := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0, CoverFactor: 1.0}
	winterCover := Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, CoverFactor: 1.0}
	for i := 0; i < 100; i++ {
		summer.Energy = 250
		winter.Energy = 250
		summer.Step(inp, summerCover)
		winter.Step(inp, winterCover)
	}
	if math.Abs(summer.Dormancy-DormancyWarmCap) > 0.02 {
		t.Fatalf("expected warm summer cover dormancy near %.2f, got %.3f", DormancyWarmCap, summer.Dormancy)
	}
	if winter.Dormancy < 0.98 {
		t.Fatalf("expected winter midnight cover dormancy near 1.0, got %.3f", winter.Dormancy)
	}

	// Summer quiescence still permits mating and reasonable ambush bite; deep winter diapause dulls bite,
	// increases vulnerability, and pauses reproduction.
	awake := New(3, 0, 3, 0, 50, 50, 0, 250, 280, 1.0, predG)
	if !summer.CanInitiateMating() {
		t.Fatalf("expected summer-resting insect (dormancy=%.2f) to remain able to mate", summer.Dormancy)
	}
	if winter.CanInitiateMating() || winter.CanReproduceAsexual() {
		t.Fatalf("expected deeply dormant winter insect (dormancy=%.2f) to pause reproduction", winter.Dormancy)
	}
	if !(awake.BiteDamage() > summer.BiteDamage() && summer.BiteDamage() > winter.BiteDamage()*2.0) {
		t.Fatalf("expected bite damage awake (%v) > summer rest (%v) >> winter diapause (%v)",
			awake.BiteDamage(), summer.BiteDamage(), winter.BiteDamage())
	}
	if winter.Vulnerability() <= awake.Vulnerability()+0.25 {
		t.Fatalf("expected deeply dormant insect vulnerability (%v) > awake (%v)", winter.Vulnerability(), awake.Vulnerability())
	}

	// Gradual arousal: leaving cover wakes dormancy over multiple ticks rather than instantaneously.
	prevDorm := winter.Dormancy
	winter.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0})
	if !(winter.Dormancy < prevDorm && winter.Dormancy > 0.5) {
		t.Fatalf("expected gradual arousal after 1 tick outside cover: before=%v after=%v", prevDorm, winter.Dormancy)
	}

	// Ectotherm chill slowdown: exposed freezing cold slows movement compared to warm open air.
	runnerG := testGenome()
	runnerG.Connections = []genetics.GeneConnection{
		{From: InputEnergy, To: NumInputs + OutputThrust, Weight: 5.0},
	}
	warmRunner := New(4, 0, 4, 0, 50, 50, 0, 200, 280, 1.0, runnerG)
	coldRunner := New(5, 0, 5, 0, 50, 50, 0, 200, 280, 1.0, runnerG)
	for i := 0; i < 20; i++ {
		warmRunner.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0})
		coldRunner.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0})
	}
	if coldRunner.Speed >= warmRunner.Speed*0.80 {
		t.Fatalf("expected freezing exposed insect speed (%v) to be noticeably chilled below warm speed (%v)",
			coldRunner.Speed, warmRunner.Speed)
	}
}
