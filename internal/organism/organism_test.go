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

// Verifies rate-of-living BioAge scales with BodySize, rewards energy conservation,
// and kills organisms cleanly once their metabolic-wear budget is exhausted.
func TestRateOfLivingLifespanAndMaturity(t *testing.T) {
	smallG := testGenome()
	smallG.BodySize = 0.8
	largeG := testGenome()
	largeG.BodySize = 1.6
	small := New(1, 0, 1, 0, 50, 50, 0, 200, 280, smallG)
	large := New(2, 0, 2, 0, 50, 50, 0, 200, 280, largeG)
	if large.MaxBioAge <= small.MaxBioAge {
		t.Fatalf("expected larger body wear budget (%.1f) > smaller (%.1f)", large.MaxBioAge, small.MaxBioAge)
	}

	// Juvenile cannot reproduce before MinReproAge even with full energy.
	small.Energy = small.MaxEnergy
	if small.CanReproduce() {
		t.Fatalf("expected newborn (age=%d < %d) not to reproduce", small.Age, MinReproAge)
	}
	small.Age = MinReproAge
	if !small.CanReproduce() {
		t.Fatalf("expected mature well-fed organism (age=%d) to reproduce", small.Age)
	}

	// Sprinting in exposed winter accumulates BioAge noticeably faster than resting in cover.
	gFast := testGenome()
	gFast.Connections = []genetics.GeneConnection{{From: InputEnergy, To: NumInputs + OutputMove, Weight: 4.0}}
	gRest := testGenome()
	gRest.Connections = []genetics.GeneConnection{{From: InputEnergy, To: NumInputs + OutputMove, Weight: -4.0}}
	sprinter := New(3, 0, 3, 0, 50, 50, 0, 200, 280, gFast)
	rester := New(4, 0, 4, 0, 50, 50, 0, 200, 280, gRest)
	var inp [NumInputs]float64
	inp[InputEnergy] = 1.0
	for i := 0; i < 40; i++ {
		sprinter.Energy = 200
		rester.Energy = 200
		sprinter.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.7, CoverFactor: 0.0})
		rester.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.7, CoverFactor: 1.0})
	}
	if sprinter.BioAge <= rester.BioAge*1.8 {
		t.Fatalf("expected sprinting exposed (BioAge=%.2f) to age much faster than resting in cover (BioAge=%.2f)",
			sprinter.BioAge, rester.BioAge)
	}

	// Organism exhausting MaxBioAge with plenty of energy dies of DeathOldAge.
	small.Energy = small.MaxEnergy
	small.BioAge = small.MaxBioAge - 0.01
	small.Step(inp, Environment{MaxSpeed: 2.0, Daylight: 1.0})
	if small.Alive || small.DeathCause != DeathOldAge {
		t.Fatalf("expected organism at MaxBioAge to die of DeathOldAge, got alive=%v cause=%v", small.Alive, small.DeathCause)
	}
}

// Verifies cover shelter ramp, convex movement cost, and smooth diet curves.
func TestSmoothGradientsAndConvexSpeedCost(t *testing.T) {
	makeAtSpeed := func(weight, coverFactor, ambientCold float64) float64 {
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
			o.Step(inputs, env)
		}
		return 200 - o.Energy
	}

	bFast := makeAtSpeed(0.0, 1.0, 0.65)
	bSlow := makeAtSpeed(-1.0, 1.0, 0.65)
	bStill := makeAtSpeed(-4.0, 1.0, 0.65)
	if !(bFast > bSlow && bSlow > bStill) {
		t.Fatalf("expected strictly decreasing burn when slowing in cover: fast=%v slow=%v still=%v", bFast, bSlow, bStill)
	}

	bOut := makeAtSpeed(-4.0, 0.0, 0.65)
	bRim := makeAtSpeed(-4.0, 0.5, 0.65)
	if !(bOut > bRim && bRim > bStill) {
		t.Fatalf("expected smooth shelter ramp across cover rim: out=%v rim=%v deep=%v", bOut, bRim, bStill)
	}

	bSummerDay := makeAtSpeed(0.0, 0.0, 0.0)
	bWinterDay := makeAtSpeed(0.0, 0.0, 0.65)
	if bWinterDay <= bSummerDay+0.01 {
		t.Fatalf("expected exposed Winter burn (%v) > Summer burn (%v)", bWinterDay, bSummerDay)
	}

	// Convex movement energy: full speed burns significantly more than 50% cruise.
	bCruise := makeAtSpeed(0.0, 0.0, 0.0)
	bFull := makeAtSpeed(4.0, 0.0, 0.0)
	if bFull <= bCruise+0.02 {
		t.Fatalf("expected full speed burn (%v) >> mid-speed cruise burn (%v)", bFull, bCruise)
	}

	// Symmetric diet efficiency curves: zero at <= DietZeroFloor, identical across H/C/P, strictly < 1.0.
	gLow := testGenome()
	gLow.Herbivory, gLow.Carrion, gLow.Carnivory = 0.90, 0.05, 0.05
	oLow := New(1, 0, 1, 0, 0, 0, 0, 100, 200, gLow)
	if oLow.MeatEfficiency() != 0 || oLow.CorpseEfficiency() != 0 {
		t.Fatalf("expected 0 meat/corpse efficiency at DietZeroFloor, got meat=%v corpse=%v", oLow.MeatEfficiency(), oLow.CorpseEfficiency())
	}
	if oLow.PlantEfficiency() >= 1.0 {
		t.Fatalf("expected PlantEfficiency < 1.0, got %v", oLow.PlantEfficiency())
	}
	// BiteDamage is decoupled from Carnivory: even a pure herbivore has baseline defensive bite damage.
	if oLow.BiteDamage() <= 0 {
		t.Fatalf("expected physical BiteDamage > 0 even at Carnivory<=DietZeroFloor, got %v", oLow.BiteDamage())
	}
	// Animal-tissue digestion (Carrion/Meat) shares the concave flesh curve, while fibrous
	// plant cellulose requires mildly convex specialization (all strictly < 1.0).
	gSym := testGenome()
	gSym.Herbivory, gSym.Carrion, gSym.Carnivory = 1.0/3.0, 1.0/3.0, 1.0/3.0
	oSym := New(2, 0, 2, 0, 0, 0, 0, 100, 200, gSym)
	if math.Abs(oSym.CorpseEfficiency()-oSym.MeatEfficiency()) > 1e-12 {
		t.Fatalf("expected shared animal-tissue curve for C/P, got C=%v P=%v",
			oSym.CorpseEfficiency(), oSym.MeatEfficiency())
	}
	if oSym.PlantEfficiency() >= oSym.MeatEfficiency() {
		t.Fatalf("expected convex cellulose PlantEfficiency (%v) < concave MeatEfficiency (%v) at generalist 1/3 diet",
			oSym.PlantEfficiency(), oSym.MeatEfficiency())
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
	if clustered.Energy <= alone.Energy+0.01 {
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
	if inCoverHuddle.Energy <= inCoverAlone.Energy+0.001 {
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

	// Softened Haller's rule (BodySize^-0.35): 0.75x body pays ~1.24x absolute neural ATP
	// (~4.7x relative to basal metabolism) compared to a 1.40x body.
	tinyBody := makeWithBrain(10, 60, 0.75)
	largeBody := makeWithBrain(10, 60, 1.40)
	if tinyBody.BrainEnergyCost() <= largeBody.BrainEnergyCost()*1.2 {
		t.Fatalf("expected tiny-body brain cost (%v) > 1.2x large-body (%v)",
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
	var slowSpent, fastSpent float64
	for tick := 0; tick < 30; tick++ {
		slow.Energy, fast.Energy = 200, 200
		slow.Step(inp, env)
		fast.Step(inp, env)
		slowSpent += 200 - slow.Energy
		fastSpent += 200 - fast.Energy
	}
	if fast.Speed <= slow.Speed*1.5 {
		t.Fatalf("expected high-metabolism speed (%v) >> low-metabolism speed (%v)", fast.Speed, slow.Speed)
	}
	if fastSpent <= slowSpent*1.5 {
		t.Fatalf("expected high-metabolism burn (%v) >> low-metabolism burn (%v)", fastSpent, slowSpent)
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
	giant.Age = MinReproAge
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
			pred.Age = MinReproAge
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

			// 3. Lethal cannibalism (draining reserve + chewing the dropped 100% biomass carcass) still loses energy.
			child := New(2, 1, 1, 1, 51, 50, 0, childE, 280, predG)
			scavG := predG
			scavG.Carnivory, scavG.Carrion = 0.0, 1.0
			scav := New(3, 0, 3, 0, 52, 50, 0, 100, 280, scavG)

			predStrikeExtract := child.Energy * 0.85 * pred.MeatEfficiency()
			childAfterKill := *child
			childAfterKill.Energy = 0
			corpseExtract := childAfterKill.CorpseEnergy() * scav.CorpseEfficiency()
			if total := predStrikeExtract + corpseExtract; total >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: pred+scav extraction (%v) >= birth cost (%v)",
					sz, rth, total, energySpentToCreateChild)
			}
			// Pure predator finishing its own fresh kill carcass at 0.85x meat efficiency also loses energy.
			predFinishExtract := (child.Energy + childAfterKill.CorpseEnergy()) * 0.85 * pred.MeatEfficiency()
			if predFinishExtract >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: pred kill+finish fresh carcass (%v) >= birth cost (%v)",
					sz, rth, predFinishExtract, energySpentToCreateChild)
			}

			// 4. Starved baby corpse-farming by a pure scavenger loses energy.
			child.Energy = 0
			naturalExtract := child.CorpseEnergy() * scav.CorpseEfficiency()
			if naturalExtract >= energySpentToCreateChild {
				t.Fatalf("sz=%v rth=%v: starved corpse extraction (%v) >= birth cost (%v)",
					sz, rth, naturalExtract, energySpentToCreateChild)
			}
		}
	}
}

// Verifies continuous Armor trade-offs (concave bite mitigation, convex birth biomass,
// ongoing basal weight upkeep, speed & locomotion cost) and jaw-scaled bite energy cost.
func TestArmorTradeOffsAndScaledBiteCost(t *testing.T) {
	softG := testGenome()
	softG.Armor = 0.0
	midG := testGenome()
	midG.Armor = 0.5
	armG := testGenome()
	armG.Armor = 0.9
	fullG := testGenome()
	fullG.Armor = 1.0

	// 1. Structural birth biomass increases convexly with Armor.
	softBio := BodyBiomassForGenome(softG)
	midBio := BodyBiomassForGenome(midG)
	armBio := BodyBiomassForGenome(armG)
	fullBio := BodyBiomassForGenome(fullG)
	if armBio <= softBio*1.3 {
		t.Fatalf("expected armored biomass (%v) >> soft biomass (%v)", armBio, softBio)
	}
	if (fullBio - midBio) <= (midBio-softBio)*1.5 {
		t.Fatalf("expected convex armor biomass burden (upper half=%.2f <= 1.5x lower half=%.2f)",
			fullBio-midBio, midBio-softBio)
	}

	// 2. Incoming bite damage has concave mitigation (diminishing returns near 1.0).
	soft := New(1, 0, 1, 0, 50, 50, 0, 200, 280, softG)
	mid := New(7, 0, 7, 0, 50, 50, 0, 200, 280, midG)
	armored := New(2, 0, 2, 0, 50, 50, 0, 200, 280, armG)
	full := New(8, 0, 8, 0, 50, 50, 0, 200, 280, fullG)
	_, drainedSoft := soft.TakeBiteDamage(60, 0)
	_, drainedMid := mid.TakeBiteDamage(60, 0)
	_, drainedArm := armored.TakeBiteDamage(60, 0)
	_, drainedFull := full.TakeBiteDamage(60, 0)
	if drainedArm >= drainedSoft*0.55 {
		t.Fatalf("expected heavily armored damage (%.2f) << soft damage (%.2f)", drainedArm, drainedSoft)
	}
	lowerSaved := drainedSoft - drainedMid
	upperSaved := drainedMid - drainedFull
	if lowerSaved <= upperSaved*1.3 {
		t.Fatalf("expected concave armor mitigation (0->0.5 saved %.2f <= 1.3x 0.5->1.0 saved %.2f)",
			lowerSaved, upperSaved)
	}

	// 3. Armor slows top speed, increases active locomotion burn, and carries ongoing basal upkeep even at rest.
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
	softRestBurn := softMove.tickEnergyCost(0.0, warmEnv)
	armRestBurn := armMove.tickEnergyCost(0.0, warmEnv)
	if armRestBurn <= softRestBurn*1.08 {
		t.Fatalf("expected heavy armor resting basal burn (%.5f) > soft resting burn (%.5f)", armRestBurn, softRestBurn)
	}

	// 4. Bite energy cost scales with total physical bite power so light grazing mouths pay far less than heavy apex jaws.
	lightG := testGenome()
	lightG.Herbivory, lightG.Carrion, lightG.Carnivory = 1.0, 0.0, 0.0
	lightG.JawPower = 0.0
	apexG := testGenome()
	apexG.JawPower = 1.0
	light := New(5, 0, 5, 0, 50, 50, 0, 100, 280, lightG)
	apex := New(6, 0, 6, 0, 50, 50, 0, 100, 280, apexG)
	light.PayBiteCost(1.0)
	apex.PayBiteCost(1.0)
	lightCost := 100 - light.Energy
	apexCost := 100 - apex.Energy
	if !(lightCost > 0 && apexCost > lightCost*6.0) {
		t.Fatalf("expected light-mouth bite cost (%.5f) << heavy-jaw bite cost (%.5f)", lightCost, apexCost)
	}
}

// Verifies unified continuous traits: JawPower (biomass/damage decoupled from diet),
// Insulation (cold shield vs. Summer overheating stress), and SmellGain (continuous upkeep).
func TestUnifiedTraitsJawInsulationSmell(t *testing.T) {
	// 1. Insulation shields freezing cold drain but imposes overheating stress in hot Summer sun.
	bareG := testGenome()
	bareG.Insulation = 0.0
	bareG.Armor = 0.0
	furG := testGenome()
	furG.Insulation = 0.9
	furG.Armor = 0.0
	bare := New(1, 0, 1, 0, 50, 50, 0, 200, 280, bareG)
	fur := New(2, 0, 2, 0, 50, 50, 0, 200, 280, furG)

	coldEnv := Environment{MaxSpeed: 2.0, Daylight: 0.0, AmbientCold: 1.0}
	hotEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0}
	if fur.tickEnergyCost(0.5, coldEnv) >= bare.tickEnergyCost(0.5, coldEnv)*0.85 {
		t.Fatalf("expected insulated coat to significantly cut freezing burn: fur=%.5f bare=%.5f",
			fur.tickEnergyCost(0.5, coldEnv), bare.tickEnergyCost(0.5, coldEnv))
	}
	if fur.tickEnergyCost(0.8, hotEnv) <= bare.tickEnergyCost(0.8, hotEnv)*1.25 {
		t.Fatalf("expected heavy insulation to suffer overheating burn in hot sun: fur=%.5f bare=%.5f",
			fur.tickEnergyCost(0.8, hotEnv), bare.tickEnergyCost(0.8, hotEnv))
	}

	// 2. SmellGain pays continuous super-linear upkeep (symmetric with VisionAngle eye cost).
	noSmellG := testGenome()
	noSmellG.SmellGain = 0.0
	baseSmellG := testGenome()
	baseSmellG.SmellGain = 1.0
	highSmellG := testGenome()
	highSmellG.SmellGain = genetics.MaxSmellGain
	c0 := New(3, 0, 3, 0, 0, 0, 0, 200, 280, noSmellG).tickEnergyCost(0, hotEnv)
	c1 := New(4, 0, 4, 0, 0, 0, 0, 200, 280, baseSmellG).tickEnergyCost(0, hotEnv)
	c2 := New(5, 0, 5, 0, 0, 0, 0, 200, 280, highSmellG).tickEnergyCost(0, hotEnv)
	if !(c1 > c0 && (c2-c1) > (c1-c0)*1.3) {
		t.Fatalf("expected super-linear SmellGain upkeep: c0=%.5f c1=%.5f c2=%.5f", c0, c1, c2)
	}

	// 3. Active biting/grazing imposes smooth locomotion speed drag (penalizing running with mouth stuck open).
	idleJawG := testGenome()
	idleJawG.Armor = 0.0
	bitingG := idleJawG.Clone(7)
	bitingG.Biases = make([]float64, bitingG.NeuronCount)
	bitingG.Biases[NumInputs+OutputBite] = 4.0 // forces BiteEffort -> ~1.0
	idleOrg := New(6, 0, 6, 0, 50, 50, 0, 200, 280, idleJawG)
	bitingOrg := New(7, 0, 7, 0, 50, 50, 0, 200, 280, bitingG)
	var inp [NumInputs]float64
	inp[InputEyeGreenStart] = 1.0
	for i := 0; i < 30; i++ {
		idleOrg.Energy, bitingOrg.Energy = 200, 200
		idleOrg.Step(inp, hotEnv)
		bitingOrg.Step(inp, hotEnv)
	}
	if bitingOrg.Speed >= idleOrg.Speed*0.80 {
		t.Fatalf("expected full-effort biting speed (%.3f) significantly slower than closed-mouth speed (%.3f)",
			bitingOrg.Speed, idleOrg.Speed)
	}
}

// Verifies stateless ChemDecay toxicity (non-scavengers pay toxin burn + pain in dense rot plumes,
// scavengers are immune, faint distant odor is harmless) and speed-scaled rock collision impacts.
func TestDecayToxicityAndRockImpact(t *testing.T) {
	herbG := testGenome()
	herbG.Herbivory, herbG.Carrion, herbG.Carnivory = 1.0, 0.0, 0.0
	protoG := testGenome()
	protoG.Herbivory, protoG.Carrion, protoG.Carnivory = 0.75, 0.25, 0.0
	scavG := testGenome()
	scavG.Herbivory, scavG.Carrion, scavG.Carnivory = 0.0, 1.0, 0.0

	herbClean := New(1, 0, 1, 0, 50, 50, 0, 200, 280, herbG)
	herbFaint := New(2, 0, 2, 0, 50, 50, 0, 200, 280, herbG)
	herbToxic := New(3, 0, 3, 0, 50, 50, 0, 200, 280, herbG)
	protoToxic := New(8, 0, 8, 0, 50, 50, 0, 200, 280, protoG)
	scavToxic := New(4, 0, 4, 0, 50, 50, 0, 200, 280, scavG)

	var zeroInp [NumInputs]float64
	herbClean.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0, DecayScent: 0.0})
	herbFaint.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0, DecayScent: 0.20})
	herbToxic.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0, DecayScent: 0.90})
	protoToxic.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0, DecayScent: 0.90})
	scavToxic.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0, DecayScent: 0.90})

	// Faint distant rot smell (<= decayToxinStart) is harmless.
	if math.Abs(herbFaint.Energy-herbClean.Energy) > 1e-12 || herbFaint.TotalPain() != 0 {
		t.Fatalf("expected faint ChemDecay=0.20 to be harmless, got dE=%v pain=%v", herbClean.Energy-herbFaint.Energy, herbFaint.Pain)
	}
	// Dense rot plume hurts non-scavengers (energy drain + uniform 4-quadrant pain) while pure scavengers are immune
	// and proto-scavengers (Carrion=0.25) enjoy concave partial resistance (< half full toxin pain).
	if herbToxic.Energy >= herbClean.Energy-0.02 || herbToxic.TotalPain() <= 0 {
		t.Fatalf("expected dense ChemDecay=0.90 to drain herbivore energy & cause pain, dE=%.4f pain=%v",
			herbClean.Energy-herbToxic.Energy, herbToxic.Pain)
	}
	if protoToxic.TotalPain() >= herbToxic.TotalPain()*0.55 {
		t.Fatalf("expected concave proto-scavenger toxin resistance (<55%% of herbivore pain), got proto=%.4f herb=%.4f",
			protoToxic.TotalPain(), herbToxic.TotalPain())
	}
	for q := 1; q < NumPainQuadrants; q++ {
		if math.Abs(herbToxic.Pain[q]-herbToxic.Pain[0]) > 1e-12 {
			t.Fatalf("expected systemic carcass toxin pain to be uniform across all 4 quadrants, got %v", herbToxic.Pain)
		}
	}
	if math.Abs(scavToxic.Energy-herbClean.Energy) > 1e-12 || scavToxic.TotalPain() != 0 {
		t.Fatalf("expected pure scavenger to be immune to rot toxicity, dE=%.5f pain=%v",
			herbClean.Energy-scavToxic.Energy, scavToxic.Pain)
	}

	// Rock collision impact: motionless beside rock = zero pain; ramming at speed = directional pain + bruise + slowdown.
	resting := New(5, 0, 5, 0, 50, 50, 0, 200, 280, herbG)
	resting.ApplyRockImpact(0.0, 0.0)
	if resting.TotalPain() != 0 || resting.Energy != 200 {
		t.Fatalf("expected zero-speed rock contact to cause no pain/loss, got pain=%v E=%v", resting.Pain, resting.Energy)
	}
	ramming := New(6, 0, 6, 0, 50, 50, 0, 200, 280, herbG)
	ramming.Speed = 2.0
	ramming.ApplyRockImpact(1.0, math.Pi/4) // Front-right diagonal impact (+45 deg)
	if ramming.TotalPain() <= 0.30 || ramming.Energy >= 199.9 || ramming.Speed >= 1.0 {
		t.Fatalf("expected full-speed rock impact to register pain, energy bruise, and slowdown: pain=%v E=%.3f spd=%.3f",
			ramming.Pain, ramming.Energy, ramming.Speed)
	}
	if !(ramming.Pain[PainQuadFrontRight] > ramming.Pain[PainQuadFrontLeft] &&
		ramming.Pain[PainQuadFrontRight] > ramming.Pain[PainQuadRearRight] &&
		ramming.Pain[PainQuadFrontRight] > ramming.Pain[PainQuadRearLeft]) {
		t.Fatalf("expected +45 deg impact to peak in Front-Right quadrant, got %v", ramming.Pain)
	}
	if ramming.AcutePain <= 0.30 {
		t.Fatalf("expected rock impact to accumulate AcutePain for plasticity, got %.3f", ramming.AcutePain)
	}

	// Bite from dead behind (pi): rear quadrants fire equally, front quadrants remain 0.
	rearHit := New(7, 0, 7, 0, 50, 50, 0, 200, 280, herbG)
	rearHit.TakeBiteDamage(15.0, math.Pi)
	if rearHit.Pain[PainQuadFrontLeft] > 1e-9 || rearHit.Pain[PainQuadFrontRight] > 1e-9 ||
		rearHit.Pain[PainQuadRearLeft] < 0.45 || math.Abs(rearHit.Pain[PainQuadRearLeft]-rearHit.Pain[PainQuadRearRight]) > 1e-9 {
		t.Fatalf("expected rear bite to fire RL & RR equally with 0 front pain, got %v", rearHit.Pain)
	}

	// Slower pain decay (0.85/tick): after 10 ticks, pain is still felt (> 0.05) so turns can complete.
	for i := 0; i < 10; i++ {
		rearHit.Step(zeroInp, Environment{MaxSpeed: 2.0, Daylight: 1.0})
	}
	if rearHit.Pain[PainQuadRearLeft] <= 0.05 {
		t.Fatalf("expected slower pain decay (0.85) to persist >0.05 after 10 ticks, got %.4f", rearHit.Pain[PainQuadRearLeft])
	}
}

// Verifies BodySize locomotion allometry (mass-scaled move cost and mild inertia speed drag)
// without interior burrow speed drag (giant exclusion is handled at burrow entrances by aperture).
func TestBodySizeLocomotionAllometry(t *testing.T) {
	makeSized := func(size float64) *Organism {
		g := testGenome()
		g.Armor = 0.0
		g.BodySize = size
		return New(1, 0, 1, 0, 50, 50, 0, 400, 500, g)
	}

	var inp [NumInputs]float64
	inp[InputEyeGreenStart] = 1.0
	openEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0, CoverFactor: 0.0}
	coverEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.0, CoverFactor: 1.0}

	smallOpen := makeSized(0.8)
	giantOpen := makeSized(3.0)
	for i := 0; i < 40; i++ {
		smallOpen.Energy, giantOpen.Energy = 400, 400
		smallOpen.Step(inp, openEnv)
		giantOpen.Step(inp, openEnv)
	}
	if giantOpen.Speed >= smallOpen.Speed*0.85 {
		t.Fatalf("expected giant top speed (%.3f) < small top speed (%.3f)", giantOpen.Speed, smallOpen.Speed)
	}
	smallMoveDelta := smallOpen.tickEnergyCost(1.0, openEnv) - smallOpen.tickEnergyCost(0.0, openEnv)
	giantMoveDelta := giantOpen.tickEnergyCost(1.0, openEnv) - giantOpen.tickEnergyCost(0.0, openEnv)
	if giantMoveDelta <= smallMoveDelta*3.5 {
		t.Fatalf("expected mass-scaled move cost for 3.0x body (%.5f) >> 0.8x body (%.5f)", giantMoveDelta, smallMoveDelta)
	}

	// Any body that fits inside a burrow/cave moves at full open speed (no interior flypaper drag).
	smallCover := makeSized(0.8)
	giantCover := makeSized(3.0)
	for i := 0; i < 40; i++ {
		smallCover.Energy, giantCover.Energy = 400, 400
		smallCover.Step(inp, coverEnv)
		giantCover.Step(inp, coverEnv)
	}
	if math.Abs(smallCover.Speed-smallOpen.Speed) > 1e-6 {
		t.Fatalf("expected small body speed inside cover (%.4f) == open speed (%.4f)", smallCover.Speed, smallOpen.Speed)
	}
	if math.Abs(giantCover.Speed-giantOpen.Speed) > 1e-6 {
		t.Fatalf("expected giant speed inside cave (%.4f) == open speed (%.4f)", giantCover.Speed, giantOpen.Speed)
	}
}

// Verifies burrow torpor calms sensory (eye/smell) and neural upkeep alongside basal metabolism,
// so complex-brained, wide-eyed organisms are not penalized when hibernating inside cover.
func TestBurrowTorporDepressesSensoryAndNeuralUpkeep(t *testing.T) {
	makeOrg := func(vision, smell float64, hidden int) *Organism {
		g := testGenome()
		g.VisionAngle = vision
		g.SmellGain = smell
		g.NeuronCount = NumInputs + NumOutputs + hidden
		g.Biases = make([]float64, g.NeuronCount)
		g.Connections = nil
		for h := 0; h < hidden; h++ {
			hn := NumInputs + NumOutputs + h
			g.Connections = append(g.Connections,
				genetics.GeneConnection{From: InputEnergy, To: hn, Weight: 1.0},
				genetics.GeneConnection{From: hn, To: NumInputs + OutputTurn, Weight: 0.5},
			)
		}
		return New(1, 0, 1, 0, 50, 50, 0, 200, 280, g)
	}

	minimal := makeOrg(0.0, 0.0, 0)
	complexOrg := makeOrg(genetics.MaxVisionAngle, genetics.MaxSmellGain, 6)

	openEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.70, CoverFactor: 0.0}
	coverEnv := Environment{MaxSpeed: 2.0, Daylight: 1.0, AmbientCold: 0.70, CoverFactor: 1.0}

	openExtra := complexOrg.tickEnergyCost(0.0, openEnv) - minimal.tickEnergyCost(0.0, openEnv)
	torporExtra := complexOrg.tickEnergyCost(0.0, coverEnv) - minimal.tickEnergyCost(0.0, coverEnv)
	movingCoverExtra := complexOrg.tickEnergyCost(1.0, coverEnv) - minimal.tickEnergyCost(1.0, coverEnv)

	if openExtra <= 0.01 {
		t.Fatalf("expected substantial exposed sensory+neural upkeep delta, got %.5f", openExtra)
	}
	wantTorporRatio := ShelterRestMetabolismFactor
	gotRatio := torporExtra / openExtra
	if math.Abs(gotRatio-wantTorporRatio) > 1e-6 {
		t.Fatalf("expected resting burrow torpor to scale sensory+neural upkeep by %.2f, got %.4f (open=%.5f torpor=%.5f)",
			wantTorporRatio, gotRatio, openExtra, torporExtra)
	}
	if math.Abs(movingCoverExtra/openExtra-ShelterMetabolismFactor) > 1e-6 {
		t.Fatalf("expected moving in cover to scale sensory+neural upkeep by %.2f, got %.4f",
			ShelterMetabolismFactor, movingCoverExtra/openExtra)
	}
}
