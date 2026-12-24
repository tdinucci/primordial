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
		VisionAngle:           math.Pi * 0.5,
		EyeAngle:              math.Pi * 0.25,
		BodySize:              1.0,
		Herbivory:             0.2,
		Carrion:               0.1,
		Carnivory:             0.7,
		Connections: []genetics.GeneConnection{
			{From: InputEyeGreenStart, To: NumInputs + OutputMove, Weight: 2.0},
		},
	}
}

// Verifies a well-fed organism resting still inside cover survives an 8,000-tick Winter unfed,
// while an under-fed organism runs out mid-Winter (stateless energy conservation).
func TestCoverRestSurvivesFullWinter(t *testing.T) {
	g := genetics.Genome{
		ID:                    2,
		NeuronCount:           NumInputs + NumOutputs,
		Metabolism:            DefaultMetabolism,
		ReproductionThreshold: 130,
		VisionAngle:           math.Pi * 0.5,
		EyeAngle:              math.Pi * 0.25,
		BodySize:              1.0,
		Herbivory:             0.90,
		Carrion:               0.05,
		Carnivory:             0.05,
		Connections: []genetics.GeneConnection{
			{From: InputEnergy, To: NumInputs + OutputMove, Weight: -5.0},
		},
	}
	var inputs [NumInputs]float64
	inputs[InputEnergy] = 1.0
	winterCover := Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, CoverFactor: 1.0}

	wellFed := New(1, 0, 1, 0, 50, 50, 0, 250, 280, g)
	for tick := 0; tick < 8000; tick++ {
		wellFed.Step(inputs, winterCover)
		if !wellFed.Alive {
			t.Fatalf("well-fed resting organism died at tick %d (cause=%v, energy=%v, bioAge=%v/%v)",
				tick, wellFed.DeathCause, wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
		}
	}
	if wellFed.Energy <= 0 || wellFed.BioAge >= wellFed.MaxBioAge {
		t.Fatalf("expected positive energy and remaining lifespan after Winter, got energy=%v bioAge=%v/%v",
			wellFed.Energy, wellFed.BioAge, wellFed.MaxBioAge)
	}

	underFed := New(2, 0, 1, 0, 50, 50, 0, 110, 280, g)
	for tick := 0; tick < 8000 && underFed.Alive; tick++ {
		underFed.Step(inputs, winterCover)
	}
	if underFed.Alive {
		t.Fatalf("expected under-fed organism (110/280) to require mid-Winter foraging, got %v energy left", underFed.Energy)
	}
}

// Verifies slowing down inside cover, entering cover depth, convex movement cost, and diet curves are smooth.
func TestSmoothGradientsAndConvexSpeedCost(t *testing.T) {
	makeAtSpeed := func(weight, coverFactor, ambientCold float64) (energyBurn, bioAgeDelta float64) {
		g := genetics.Genome{
			ID:                    10,
			NeuronCount:           NumInputs + NumOutputs,
			Metabolism:            DefaultMetabolism,
			ReproductionThreshold: 130,
			VisionAngle:           math.Pi * 0.5,
		EyeAngle:              math.Pi * 0.25,
			BodySize:              1.0,
			Herbivory:             0.90,
			Carrion:               0.05,
			Carnivory:             0.05,
			Connections: []genetics.GeneConnection{
				{From: InputEnergy, To: NumInputs + OutputMove, Weight: weight},
			},
		}
		o := New(1, 0, 1, 0, 50, 50, 0, 200, 200, g)
		var inputs [NumInputs]float64
		inputs[InputEnergy] = 1.0
		env := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: ambientCold, CoverFactor: coverFactor}
		for i := 0; i < 30; i++ {
			o.Energy = 200
			o.BioAge = 0
			o.Step(inputs, env)
		}
		return 200 - o.Energy, o.BioAge
	}

	bFast, aFast := makeAtSpeed(0.0, 1.0, 0.65)
	bSlow, aSlow := makeAtSpeed(-1.0, 1.0, 0.65)
	bStill, aStill := makeAtSpeed(-4.0, 1.0, 0.65)
	if !(bFast > bSlow && bSlow > bStill) {
		t.Fatalf("expected strictly decreasing burn when slowing in cover: fast=%v slow=%v still=%v", bFast, bSlow, bStill)
	}
	if !(aFast > aSlow && aSlow > aStill) {
		t.Fatalf("expected strictly decreasing BioAge delta when slowing in cover: fast=%v slow=%v still=%v", aFast, aSlow, aStill)
	}

	bOut, _ := makeAtSpeed(-4.0, 0.0, 0.65)
	bRim, _ := makeAtSpeed(-4.0, 0.5, 0.65)
	if !(bOut > bRim && bRim > bStill) {
		t.Fatalf("expected smooth shelter ramp across cover rim: out=%v rim=%v deep=%v", bOut, bRim, bStill)
	}

	bSummerDay, _ := makeAtSpeed(0.0, 0.0, 0.0)
	bWinterDay, _ := makeAtSpeed(0.0, 0.0, 0.65)
	if bWinterDay <= bSummerDay+0.05 {
		t.Fatalf("expected exposed Winter burn (%v) > Summer burn (%v)", bWinterDay, bSummerDay)
	}

	// Convex movement energy: full speed burns significantly more than 50% cruise.
	bCruise, _ := makeAtSpeed(0.0, 0.0, 0.0)
	bFull, _ := makeAtSpeed(4.0, 0.0, 0.0)
	if bFull <= bCruise+0.15 {
		t.Fatalf("expected full speed burn (%v) >> mid-speed cruise burn (%v)", bFull, bCruise)
	}

	// Smooth diet & bite damage curves: zero at <= DietZeroFloor, tiny just above.
	gLow := testGenome()
	gLow.Herbivory, gLow.Carrion, gLow.Carnivory = 0.90, 0.05, 0.05
	oLow := New(1, 0, 1, 0, 0, 0, 0, 100, 200, gLow)
	if oLow.BiteDamage() != 0 || oLow.CorpseEfficiency() != 0 {
		t.Fatalf("expected 0 bite/corpse at DietZeroFloor, got bite=%v corpse=%v", oLow.BiteDamage(), oLow.CorpseEfficiency())
	}
	gEdge := gLow
	gEdge.Herbivory, gEdge.Carrion, gEdge.Carnivory = 0.88, 0.06, 0.06
	oEdge := New(2, 0, 2, 0, 0, 0, 0, 100, 200, gEdge)
	if oEdge.BiteDamage() <= 0 || oEdge.BiteDamage() > 5.0 {
		t.Fatalf("expected gentle continuous bite damage just above floor, got %v", oEdge.BiteDamage())
	}
}

// Verifies diet genes are decoupled from morphology/optics: herbivores and carnivores
// with identical BodySize, Metabolism, and VisionAngle share identical radius, energy,
// speed, and vision range.
func TestDietDecoupledFromMorphologyAndOptics(t *testing.T) {
	herbG := testGenome()
	herbG.Herbivory, herbG.Carrion, herbG.Carnivory = 0.90, 0.05, 0.05
	predG := herbG.Clone(2)
	predG.Herbivory, predG.Carrion, predG.Carnivory = 0.05, 0.05, 0.90

	herb := New(1, 0, 1, 0, 50, 50, 0, 200, 280, herbG)
	pred := New(2, 0, 2, 0, 50, 50, 0, 200, 280, predG)

	if herb.Radius() != pred.Radius() {
		t.Fatalf("expected diet-independent radius: herb=%v pred=%v", herb.Radius(), pred.Radius())
	}
	if herb.MaxEnergy != pred.MaxEnergy {
		t.Fatalf("expected diet-independent MaxEnergy: herb=%v pred=%v", herb.MaxEnergy, pred.MaxEnergy)
	}
	if herb.VisionRange(28, 0.0) != pred.VisionRange(28, 0.0) || herb.VisionRange(28, 1.0) != pred.VisionRange(28, 1.0) {
		t.Fatalf("expected diet-independent vision range")
	}
}

// Verifies smaller bodies chill faster when exposed and social clustering reduces cold drain.
func TestColdLossAndClustering(t *testing.T) {
	makeHerb := func(size float64) *Organism {
		g := genetics.Genome{
			ID: 20, NeuronCount: NumInputs + NumOutputs,
			Metabolism: DefaultMetabolism, ReproductionThreshold: 130,
			VisionAngle: math.Pi, BodySize: size,
			Herbivory: 0.90, Carrion: 0.05, Carnivory: 0.05,
			Connections: []genetics.GeneConnection{{From: InputEnergy, To: NumInputs + OutputMove, Weight: -5.0}},
		}
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, g)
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
		t.Fatalf("expected small body cold loss (%v) >> large body cold loss (%v)", smallLoss, largeLoss)
	}

	alone := makeHerb(1.0)
	clustered := makeHerb(1.0)
	var inp [NumInputs]float64
	inp[InputEnergy] = 1.0
	alone.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0})
	clustered.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, ClusterWarmth: ClusterWarmth(4.0)})
	if clustered.Energy <= alone.Energy+0.05 {
		t.Fatalf("expected clustered energy (%v) > lone exposed energy (%v)", clustered.Energy, alone.Energy)
	}

	// Active organisms inside cover still feel residual chill, so huddling stacks with cover.
	makeActive := func() *Organism {
		g := genetics.Genome{
			ID: 21, NeuronCount: NumInputs + NumOutputs,
			Metabolism: DefaultMetabolism, ReproductionThreshold: 130,
			VisionAngle: math.Pi * 0.5, EyeAngle: math.Pi * 0.25, BodySize: 1.0,
			Herbivory: 0.90, Carrion: 0.05, Carnivory: 0.05,
			Connections: []genetics.GeneConnection{{From: InputEnergy, To: NumInputs + OutputMove, Weight: 4.0}},
		}
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, g)
	}
	inCoverAlone := makeActive()
	inCoverHuddle := makeActive()
	for i := 0; i < 10; i++ {
		inCoverAlone.Energy, inCoverHuddle.Energy = 200, 200
		inCoverAlone.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, CoverFactor: 1.0})
		inCoverHuddle.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0, CoverFactor: 1.0, ClusterWarmth: ClusterWarmth(3.0)})
	}
	if inCoverHuddle.Energy <= inCoverAlone.Energy+0.02 {
		t.Fatalf("expected huddling inside cover (%v) to reduce residual chill vs alone in cover (%v)", inCoverHuddle.Energy, inCoverAlone.Energy)
	}
}

// Verifies natural biological brain bounds: super-linear upkeep, body-size allometry, and firing cost.
func TestNaturalBrainScalingCosts(t *testing.T) {
	makeWithBrain := func(hidden, conns int, bodySize float64) *Organism {
		g := genetics.Genome{
			ID:                    50,
			NeuronCount:           NumInputs + NumOutputs + hidden,
			Biases:                make([]float64, NumInputs+NumOutputs+hidden),
			Metabolism:            DefaultMetabolism,
			ReproductionThreshold: 130,
			VisionAngle:           math.Pi * 0.5,
		EyeAngle:              math.Pi * 0.25,
			BodySize:              bodySize,
			Herbivory:             0.90,
			Carrion:               0.05,
			Carnivory:             0.05,
			Connections:           make([]genetics.GeneConnection, 0, conns),
		}
		for i := 0; i < conns; i++ {
			from := i % NumInputs
			to := NumInputs + (i % (NumOutputs + hidden))
			g.Connections = append(g.Connections, genetics.GeneConnection{From: from, To: to, Weight: 0.5})
		}
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, g)
	}

	smallBrain := makeWithBrain(5, 30, 1.0)
	doubleBrain := makeWithBrain(10, 60, 1.0)
	if doubleBrain.BrainEnergyCost() <= smallBrain.BrainEnergyCost()*2.0 {
		t.Fatalf("expected super-linear brain upkeep: 2x=%v <= 2 * 1x=%v",
			doubleBrain.BrainEnergyCost(), smallBrain.BrainEnergyCost()*2.0)
	}

	tinyBody := makeWithBrain(10, 60, 0.75)
	largeBody := makeWithBrain(10, 60, 1.40)
	if tinyBody.BrainEnergyCost() <= largeBody.BrainEnergyCost()*1.4 {
		t.Fatalf("expected tiny-body brain cost (%v) >> large-body (%v)",
			tinyBody.BrainEnergyCost(), largeBody.BrainEnergyCost())
	}

	idleCost := doubleBrain.BrainEnergyCost()
	var inp [NumInputs]float64
	for i := range inp {
		inp[i] = 1.0
	}
	doubleBrain.Brain.Step(inp[:])
	if activeCost := doubleBrain.BrainEnergyCost(); activeCost <= idleCost {
		t.Fatalf("expected active firing cost (%v) > idle cost (%v)", activeCost, idleCost)
	}
}

// Verifies natural pace-of-life metabolism trade-offs, diffraction-limited 0°..360° optics,
// and size-scaled asexual reproduction threshold.
func TestMetabolismOpticsAndReproduction(t *testing.T) {
	makeMetab := func(metab float64) *Organism {
		g := testGenome()
		g.Metabolism = metab
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, g)
	}

	slow := makeMetab(0.10)
	fast := makeMetab(0.60)
	if fast.BiteDamage() <= slow.BiteDamage()*1.3 {
		t.Fatalf("expected high-metabolism bite (%v) >> low-metabolism bite (%v)", fast.BiteDamage(), slow.BiteDamage())
	}

	var inp [NumInputs]float64
	inp[InputEyeGreenStart] = 1.0
	env := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0}
	for tick := 0; tick < 30; tick++ {
		slow.Energy, fast.Energy = 200, 200
		slow.Step(inp, env)
		fast.Step(inp, env)
	}
	if fast.Speed <= slow.Speed*1.5 {
		t.Fatalf("expected high-metabolism speed (%v) >> low-metabolism speed (%v)", fast.Speed, slow.Speed)
	}
	if fast.BioAge <= slow.BioAge*1.4 || fast.EnergySpent <= slow.EnergySpent*1.5 {
		t.Fatalf("expected high-metabolism wear (bioAge=%v energy=%v) >> low-metabolism (bioAge=%v energy=%v)",
			fast.BioAge, fast.EnergySpent, slow.BioAge, slow.EnergySpent)
	}

	eyeAt := func(rad float64) (visRange, eyeBurn float64) {
		g := testGenome()
		g.Herbivory, g.Carrion, g.Carnivory = 1.0, 0, 0
		g.VisionAngle = rad
		g.Connections = nil
		o := New(1, 0, 1, 0, 0, 0, 0, 200, 280, g)
		visRange = o.VisionRange(28.0, 1.0)
		var zeroInp [NumInputs]float64
		o.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0})
		return visRange, 200 - o.Energy
	}
	rBlind, costBlind := eyeAt(0)
	rNarrow, _ := eyeAt(0.35)
	rMid, costMid := eyeAt(math.Pi * 0.5)
	rWide, costWide := eyeAt(genetics.MaxVisionAngle)
	if rBlind != 0 {
		t.Fatalf("expected 0° vision range = 0, got %v", rBlind)
	}
	if math.Abs(rMid-28.0) > 1e-6 {
		t.Fatalf("expected 90°/eye daylight range = 28.0, got %v", rMid)
	}
	if !(rNarrow > rMid && rMid > rWide && costBlind < costMid && costMid < costWide) {
		t.Fatalf("unexpected optics progression: range(narrow=%v mid=%v wide=%v) cost(blind=%v mid=%v wide=%v)",
			rNarrow, rMid, rWide, costBlind, costMid, costWide)
	}

	// Verify binocular overlap vs. frontal blind spot geometry.
	binoG := testGenome()
	binoG.VisionAngle = 100.0 * math.Pi / 180.0
	binoG.EyeAngle = 20.0 * math.Pi / 180.0
	binoOrg := New(3, 0, 3, 0, 0, 0, 0, 200, 280, binoG)
	if binoOrg.BinocularOverlapAngle() <= 0 || binoOrg.FrontalBlindSpotAngle() != 0 {
		t.Fatalf("expected converged eyes to have binocular overlap and 0 blind spot: overlap=%v blind=%v",
			binoOrg.BinocularOverlapAngle(), binoOrg.FrontalBlindSpotAngle())
	}
	wideG := testGenome()
	wideG.VisionAngle = 100.0 * math.Pi / 180.0
	wideG.EyeAngle = 80.0 * math.Pi / 180.0
	wideOrg := New(4, 0, 4, 0, 0, 0, 0, 200, 280, wideG)
	if wideOrg.BinocularOverlapAngle() != 0 || wideOrg.FrontalBlindSpotAngle() <= 0 {
		t.Fatalf("expected wide-set eyes to have frontal blind spot and 0 overlap: overlap=%v blind=%v",
			wideOrg.BinocularOverlapAngle(), wideOrg.FrontalBlindSpotAngle())
	}

	giantG := testGenome()
	giantG.BodySize = 2.0
	giantG.ReproductionThreshold = 130
	giant := New(2, 0, 2, 0, 0, 0, 0, 100, 280, giantG)
	giant.Energy = giant.effectiveReproThreshold() * 0.95
	if giant.CanReproduce() {
		t.Fatalf("expected organism below size-scaled threshold not to reproduce")
	}
	giant.Energy = giant.effectiveReproThreshold() * 1.05
	if !giant.CanReproduce() {
		t.Fatalf("expected organism above size-scaled threshold to reproduce")
	}
}

// Verifies strict conservation of energy across reproduction, predation, and scavenging:
// neither cannibalism nor corpse-farming can ever produce net free energy at any body size
// or reproduction threshold.
func TestTrophicEnergyConservation(t *testing.T) {
	sizes := []float64{0.5, 1.0, 1.5, 2.5}
	thresholds := []float64{0.01, 50.0, 175.0}

	for _, sz := range sizes {
		for _, rth := range thresholds {
			// Pure predator reproducing at its effective threshold and immediately killing its newborn.
			predG := genetics.Genome{
				ID:                    100,
				NeuronCount:           NumInputs + NumOutputs,
				Metabolism:            DefaultMetabolism,
				ReproductionThreshold: rth,
				VisionAngle:           math.Pi * 0.5,
		EyeAngle:              math.Pi * 0.25,
				BodySize:              sz,
				Herbivory:             0.0,
				Carrion:               0.0,
				Carnivory:             1.0,
			}
			pred := New(1, 0, 1, 0, 50, 50, 0, 1.0, 280, predG)
			startE := pred.effectiveReproThreshold()
			pred.Energy = startE
			if !pred.CanReproduce() {
				t.Fatalf("sz=%v rth=%v: expected CanReproduce at effective threshold %v", sz, rth, startE)
			}

			// Simulate zero-mutation clone division to test worst-case identical-size cannibalism.
			childBiomass := BodyBiomassForGenome(predG)
			remaining := math.Max(0, pred.Energy-childBiomass)
			childE := remaining * reproChildEnergyFrac
			parentAfter := remaining * (1.0 - reproChildEnergyFrac - reproOverheadFrac)
			energySpentToCreateChild := startE - parentAfter

			// 1. Exact energy accounting at division.
			if got := parentAfter + childE + childBiomass; got >= startE {
				t.Fatalf("sz=%v rth=%v: division created energy: after=%v >= start=%v", sz, rth, got, startE)
			}

			// 2. Non-lethal bite drain cannot exceed drained energy.
			if mult := pred.MeatEfficiency(); mult > 1.0 {
				t.Fatalf("expected MeatEfficiency <= 1.0, got %v", mult)
			}

			// 3. Lethal cannibalism + scavenging/finishing the leftover corpse still loses energy.
			child := New(2, 1, 1, 1, 51, 50, 0, childE, 280, predG)
			scavG := predG
			scavG.Carnivory, scavG.Carrion = 0.0, 1.0
			scav := New(3, 0, 3, 0, 52, 50, 0, 100, 280, scavG)

			predExtract := (child.Energy + child.PredationKillBiomass()) * pred.MeatEfficiency()
			corpseExtract := child.CorpseEnergy(true) * scav.CorpseEfficiency()
			if total := predExtract + corpseExtract; total >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: pred+scav extraction (%v) >= birth cost (%v)",
					sz, rth, total, energySpentToCreateChild)
			}
			// Pure predator finishing its own fresh kill carcass at 0.85x meat efficiency also loses energy.
			predFinishExtract := (child.Energy + child.PredationKillBiomass() + child.CorpseEnergy(true)) * 0.85 * pred.MeatEfficiency()
			if predFinishExtract >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: pred kill+finish fresh carcass (%v) >= birth cost (%v)",
					sz, rth, predFinishExtract, energySpentToCreateChild)
			}

			// 4. Starved baby corpse-farming by a pure scavenger loses energy.
			child.Energy = 0
			naturalExtract := child.CorpseEnergy(false) * scav.CorpseEfficiency()
			if naturalExtract >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: starved corpse extraction (%v) >= birth cost (%v)",
					sz, rth, naturalExtract, energySpentToCreateChild)
			}
		}
	}
}

// Verifies continuous Armor trade-offs (bite mitigation, cold insulation, extra birth biomass,
// speed & locomotion cost) and jaw-scaled bite energy cost.
func TestArmorTradeOffsAndScaledBiteCost(t *testing.T) {
	softG := testGenome()
	softG.Armor = 0.0
	armG := testGenome()
	armG.Armor = 0.9

	// 1. Structural birth biomass increases with Armor.
	if BodyBiomassForGenome(armG) <= BodyBiomassForGenome(softG)*1.3 {
		t.Fatalf("expected armored biomass (%v) >> soft biomass (%v)", BodyBiomassForGenome(armG), BodyBiomassForGenome(softG))
	}

	// 2. Incoming bite damage is strongly mitigated by Armor.
	soft := New(1, 0, 1, 0, 50, 50, 0, 200, 280, softG)
	armored := New(2, 0, 2, 0, 50, 50, 0, 200, 280, armG)
	_, drainedSoft := soft.TakeBiteDamage(60)
	_, drainedArm := armored.TakeBiteDamage(60)
	if drainedArm >= drainedSoft*0.55 {
		t.Fatalf("expected heavily armored damage (%.2f) << soft damage (%.2f)", drainedArm, drainedSoft)
	}

	// 3. Armor slows top speed and increases active locomotion cost while insulating slightly against cold.
	var inp [NumInputs]float64
	inp[InputEyeGreenStart] = 1.0
	warmEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0}
	softMove := New(3, 0, 3, 0, 50, 50, 0, 200, 280, softG)
	armMove := New(4, 0, 4, 0, 50, 50, 0, 200, 280, armG)
	for i := 0; i < 30; i++ {
		softMove.Energy, armMove.Energy = 200, 200
		softMove.Step(inp, warmEnv)
		armMove.Step(inp, warmEnv)
	}
	if armMove.Speed >= softMove.Speed*0.80 {
		t.Fatalf("expected armored top speed (%.3f) significantly slower than soft (%.3f)", armMove.Speed, softMove.Speed)
	}
	if (200 - armMove.Energy) <= (200 - softMove.Energy) {
		t.Fatalf("expected armored full-speed burn (%.4f) > soft burn (%.4f)", 200-armMove.Energy, 200-softMove.Energy)
	}

	// 4. Bite energy cost scales with jaw power so tiny proto-jaws don't pay full apex-predator cost.
	protoG := testGenome()
	protoG.Herbivory, protoG.Carrion, protoG.Carnivory = 0.85, 0.05, 0.10
	apexG := testGenome()
	apexG.Herbivory, apexG.Carrion, apexG.Carnivory = 0.0, 0.0, 1.0
	proto := New(5, 0, 5, 0, 50, 50, 0, 100, 280, protoG)
	apex := New(6, 0, 6, 0, 50, 50, 0, 100, 280, apexG)
	proto.PayBiteCost(1.0)
	apex.PayBiteCost(1.0)
	protoCost := 100 - proto.Energy
	apexCost := 100 - apex.Energy
	if !(protoCost > 0 && apexCost > protoCost*10.0) {
		t.Fatalf("expected proto-jaw bite cost (%.5f) << apex bite cost (%.5f)", protoCost, apexCost)
	}
}
