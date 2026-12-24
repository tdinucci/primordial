package organism

import (
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/genetics"
)

// Internal physiological curve coefficients.
const (
	// Ecological niche classification threshold (purely for metrics & UI).
	nicheSpecialistThreshold = 0.55

	defaultBodySize = 1.0

	// Body-size allometry exponents.
	bodySizeEnergyExponent = 1.30
	bodySizeBioAgeExponent = 0.55
	bodySizeMetabExponent  = 1.35
	bodySizeTurnExponent   = 0.35

	// Pace-of-life metabolic trade-off exponents (relative to DefaultMetabolism = 0.24):
	// higher metabolism grants faster movement, bite power, and cold resistance —
	// paid for by higher energy burn and faster BioAge wear.
	metabSpeedExponent  = 0.55
	metabBiteExponent   = 0.25
	metabWarmthExponent = 0.70

	// Continuous carapace/armor trade-offs (Armor in [0, 1]):
	// reduces bite damage and slightly insulates against cold, paid for by heavier
	// structural biomass at birth, slower speed/turning, and higher locomotion energy cost.
	armorDamageReductionMax = 0.65 // Full armor cuts incoming bite damage by 65%
	armorColdInsulationMax  = 0.25 // Full armor cuts exposed cold drain by 25%
	armorBiomassWeight      = 0.45 // Full armor adds +45% structural biomass cost at birth
	armorSpeedPenalty       = 0.30 // Full armor cuts top speed by 30%
	armorTurnPenalty        = 0.20 // Full armor cuts turn rate by 20%
	armorMoveCostWeight     = 0.45 // Full armor adds +45% locomotion energy burn

	// Physical two-eye compound-eye optics (uniform across all diets; no hard angle floor).
	eyeApertureRad        = 0.18
	eyeApertureExponent   = 1.35
	eyeAcuitySofteningRad = 0.14
	eyeAcuityExponent     = 0.72
	eyeFOVRefAngle        = math.Pi * 0.5 // 90° per eye = 1.0x monocular baseline range
	// BinocularRangeBonus grants extended range/depth acuity where left and right eye cones overlap.
	BinocularRangeBonus = 1.30

	// Digestion, mandible bite power, and conserved structural biomass curves.
	// Trophic transfer stays strictly < 1.0 so cannibalism and corpse-farming
	// are always thermodynamically net-negative. Plant digestion stays mildly convex
	// while carrion/meat/bite curves avoid an insurmountable double-exponent valley
	// so omnivore/scavenger/predator stepping stones remain viable.
	dietDigestionExponent   = 1.15
	corpseDigestionExponent = 1.00
	meatDigestionExponent   = 0.85
	plantEfficiencyMax      = 1.06
	corpseEfficiencyMax     = 0.95
	meatEfficiencyMax       = 1.00
	biteDamageMax           = 116.0
	biteDamageExponent      = 0.82
	bodyBiomassBase         = 50.0 // Structural tissue paid at birth (scales with BodySize^1.30 and Armor)
	predationBiomassFrac    = 0.50 // Share of victim structural tissue consumed on a lethal bite
	naturalCorpseEnergyFrac = 0.50 // Share of remaining energy reserve preserved in a non-predated carcass
	minReproBiomassMult     = 2.0  // Physical floor: parent must hold >= 2x daughter biomass to divide

	// Locomotion, neural/eye upkeep, and exposed chill stress.
	speedSmoothingPrev       = 0.60
	speedSmoothingTarget     = 0.40
	movementCostFactor       = 0.25
	movementCostExponent     = 2.5
	hiddenNeuronCost         = 0.0012
	brainNeuronCostExponent  = 1.20   // Super-linear metabolic geometry for larger brains
	connectionCost           = 0.0005
	brainConnCostExponent    = 1.15   // Super-linear axonal/wiring volume cost
	firingCostPerNeuron      = 0.0004 // Activity-dependent ATP cost proportional to |activation|
	brainBodySizeExponent    = 0.75   // Haller's rule: smaller bodies pay higher relative neural cost
	eyeCostFactor            = 0.06
	coldSizeHeatLossExponent = 0.80 // Smaller bodies chill faster when exposed (surface-area-to-volume)

	// Asexual reproduction energy shares.
	reproChildEnergyFrac = 0.45
	reproOverheadFrac    = 0.05
	childHeadingJitter   = 0.60

	// Pain sensation scaling and decay.
	painDamageScale = 15.0
	painDecayFactor = 0.65
	painClearFloor  = 0.01

	// Carcass-exposure susceptibility and recovery scaling.
	illnessMinSusceptibility  = 0.05
	illnessCarrionExponent    = 3.00
	illnessRestRecoveryBonus  = 1.50
	illnessMetabRecovExponent = 0.25
)

func effectiveBodySize(g genetics.Genome) float64 {
	if g.BodySize <= 0 {
		return defaultBodySize
	}
	return g.BodySize
}

func (o *Organism) bodySize() float64 {
	return effectiveBodySize(o.Genome)
}

func (o *Organism) metabolicRatio() float64 {
	m := o.Genome.Metabolism
	if m <= 0 {
		m = DefaultMetabolism
	}
	return m / DefaultMetabolism
}

// MaxEnergyForGenome calculates energy capacity purely from baseMaxEnergy and BodySize.
func MaxEnergyForGenome(baseMaxEnergy float64, g genetics.Genome) float64 {
	return baseMaxEnergy * math.Pow(effectiveBodySize(g), bodySizeEnergyExponent)
}

// MaxBioAgeForGenome returns the metabolic-wear lifespan budget scaled by BodySize.
func MaxBioAgeForGenome(g genetics.Genome) float64 {
	return BaseBioAgeBudget * math.Pow(effectiveBodySize(g), bodySizeBioAgeExponent)
}

// Niche returns this organism's derived ecological classification.
func (o *Organism) Niche() Niche {
	return ClassifyDiet(o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory)
}

// Radius returns physical collision radius scaled purely by BodySize.
func (o *Organism) Radius() float64 {
	return BaseBodyRadius * o.bodySize()
}

// BodyColor returns the organism's physical RGB reflectance in [0, 1], blending smoothly
// across diet weights (green-teal herbivores, amber scavengers, magenta-red predators).
func (o *Organism) BodyColor() (r, g, b float64) {
	h, c, p := o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory
	r = 0.15*h + 0.95*c + 0.95*p
	g = 0.85*h + 0.68*c + 0.22*p
	b = 0.65*h + 0.10*c + 0.58*p
	return r, g, b
}

// --- Optics ---

func rawEyeFOVScale(angle float64) float64 {
	if angle <= 0 {
		return 0
	}
	aperture := math.Pow(angle/(angle+eyeApertureRad), eyeApertureExponent)
	acuity := math.Pow(eyeFOVRefAngle/(angle+eyeAcuitySofteningRad), eyeAcuityExponent)
	return aperture * acuity
}

var eyeFOVNormAtRef = rawEyeFOVScale(eyeFOVRefAngle)

// VisionRange computes monocular visual distance per eye using diffraction-limited optics
// (0 at 0° blindness, peaking around narrow cones, 1.0x at 90°/eye, ~0.78x at 140°/eye),
// dimming smoothly down to NightLightFloor at midnight.
func (o *Organism) VisionRange(baseRange, daylight float64) float64 {
	angle := clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)
	if angle <= 0 {
		return 0
	}
	fovScale := rawEyeFOVScale(angle) / eyeFOVNormAtRef
	lightScale := NightLightFloor + (1.0-NightLightFloor)*clamp(daylight, 0, 1)
	return baseRange * fovScale * lightScale
}

// BinocularVisionRange returns effective visual range inside the forward binocular overlap zone.
func (o *Organism) BinocularVisionRange(baseRange, daylight float64) float64 {
	return o.VisionRange(baseRange, daylight) * BinocularRangeBonus
}

// BinocularOverlapAngle returns the angular width (radians) in front where both eyes overlap.
func (o *Organism) BinocularOverlapAngle() float64 {
	cone := clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)
	spread := clamp(o.Genome.EyeAngle, 0, genetics.MaxEyeAngle)
	return math.Max(0, cone-2.0*spread)
}

// FrontalBlindSpotAngle returns the angular width (radians) of the blind wedge directly ahead
// when wide-set eyes diverge past half their per-eye cone width (2*EyeAngle > VisionAngle).
func (o *Organism) FrontalBlindSpotAngle() float64 {
	cone := clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)
	spread := clamp(o.Genome.EyeAngle, 0, genetics.MaxEyeAngle)
	return math.Max(0, 2.0*spread-cone)
}

// --- Diet, Digestion & Mandibles ---

func dietAboveFloor(weight float64) float64 {
	return clamp((weight-DietZeroFloor)/(1.0-DietZeroFloor), 0, 1)
}

// PlantEfficiency returns the plant digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) PlantEfficiency() float64 {
	h := dietAboveFloor(o.Genome.Herbivory)
	if h <= 0 {
		return 0
	}
	return math.Pow(h, dietDigestionExponent) * plantEfficiencyMax
}

// CorpseEfficiency returns the corpse digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) CorpseEfficiency() float64 {
	c := dietAboveFloor(o.Genome.Carrion)
	if c <= 0 {
		return 0
	}
	return math.Pow(c, corpseDigestionExponent) * corpseEfficiencyMax
}

// MeatEfficiency returns the fresh-meat digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) MeatEfficiency() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	return math.Pow(p, meatDigestionExponent) * meatEfficiencyMax
}

// BiteDamage returns peak mandible attack damage ramping smoothly from 0 above DietZeroFloor,
// scaled by BodySize and metabolic power.
func (o *Organism) BiteDamage() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	metabPower := math.Pow(o.metabolicRatio(), metabBiteExponent)
	return biteDamageMax * math.Pow(p, biteDamageExponent) * o.bodySize() * metabPower
}

// BodyBiomassForGenome returns the structural body tissue energy required to build an organism
// of this genome's BodySize and Armor (paid up front at birth so energy stays conserved).
func BodyBiomassForGenome(g genetics.Genome) float64 {
	armor := clamp(g.Armor, 0, 1)
	return bodyBiomassBase * math.Pow(effectiveBodySize(g), bodySizeEnergyExponent) * (1.0 + armorBiomassWeight*armor)
}

// BodyBiomass returns this organism's structural tissue energy paid for at birth.
func (o *Organism) BodyBiomass() float64 {
	return BodyBiomassForGenome(o.Genome)
}

// PredationKillBiomass returns the portion of structural tissue consumed directly by a predator
// on a lethal bite; the remainder drops as a predated carcass.
func (o *Organism) PredationKillBiomass() float64 {
	return o.BodyBiomass() * predationBiomassFrac
}

// CorpseEnergy returns the conserved carcass energy dropped when this organism dies.
// Predated victims drop only the unconsumed share of their structural tissue; natural deaths
// drop their full structural tissue plus half of any unspent energy reserve.
func (o *Organism) CorpseEnergy(killedByPredation bool) float64 {
	if killedByPredation {
		return o.BodyBiomass() * (1.0 - predationBiomassFrac)
	}
	return o.BodyBiomass() + math.Max(0, o.Energy)*naturalCorpseEnergyFrac
}

// --- Social Clustering & Chill ---

// ClusterWarmth maps distance-weighted nearby neighbor body mass to a smooth
// cold-reduction fraction in [0, ClusterWarmthMax).
func ClusterWarmth(neighborMass float64) float64 {
	if neighborMass <= 0 {
		return 0
	}
	return ClusterWarmthMax * (neighborMass / (neighborMass + ClusterWarmthHalfSat))
}

func exposedColdStress(env Environment) float64 {
	coldStress := clamp((env.AmbientCold-ColdStressStart)/(1.0-ColdStressStart), 0, 1)
	exposure := 1.0 - CoverColdShieldMax*clamp(env.CoverFactor, 0, 1)
	clusterShield := 1.0 - clamp(env.ClusterWarmth, 0, ClusterWarmthMax)
	return coldStress * exposure * clusterShield
}

// --- Locomotion ---

func (o *Organism) move(move, turn float64, env Environment) (dx, dy, speedRatio float64) {
	size := o.bodySize()
	armor := clamp(o.Genome.Armor, 0, 1)
	metabSpeed := math.Pow(o.metabolicRatio(), metabSpeedExponent)
	chillScale := 1.0 - ColdSpeedPenalty*exposedColdStress(env)
	illnessScale := 1.0 - IllnessSpeedPenalty*clamp(o.Illness, 0, 1)
	armorSpeedScale := 1.0 - armorSpeedPenalty*armor
	effectiveMaxSpeed := env.MaxSpeed * metabSpeed * chillScale * illnessScale * armorSpeedScale

	turnLimit := (MaxTurnRate / math.Pow(size, bodySizeTurnExponent)) * (1.0 - armorTurnPenalty*armor)
	o.Heading = wrapAngle(o.Heading + turn*turnLimit)

	speedFrac := clamp((move+1.0)*0.5, 0, 1)
	targetSpeed := speedFrac * effectiveMaxSpeed
	o.Speed = o.Speed*speedSmoothingPrev + targetSpeed*speedSmoothingTarget
	dx = math.Cos(o.Heading) * o.Speed
	dy = math.Sin(o.Heading) * o.Speed

	if effectiveMaxSpeed > 0 {
		speedRatio = clamp(o.Speed/effectiveMaxSpeed, 0, 1)
	}
	return dx, dy, speedRatio
}

// --- Energy Burn & Rate-of-Living Aging ---

// BrainEnergyCost returns per-tick neural upkeep combining super-linear neuron/wiring geometry,
// activity-dependent firing cost, and Haller's-rule body-size allometry.
func (o *Organism) BrainEnergyCost() float64 {
	hidden := float64(o.Brain.NumHidden())
	conns := float64(len(o.Brain.Connections))
	base := 0.0
	if hidden > 0 {
		base += hiddenNeuronCost * math.Pow(hidden, brainNeuronCostExponent)
	}
	if conns > 0 {
		base += connectionCost * math.Pow(conns, brainConnCostExponent)
	}
	base += firingCostPerNeuron * o.Brain.ActiveNeuralLoad()
	return base * math.Pow(o.bodySize(), -brainBodySizeExponent)
}

func (o *Organism) tickEnergyAndAging(speedRatio float64, env Environment) (cost, ageDrip float64) {
	size := o.bodySize()
	// Eye upkeep scales with total combined retinal arc across both eyes: (2 * VisionAngle) / (2 * pi) = VisionAngle / pi.
	fovFrac := clamp(clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)/math.Pi, 0, 1.0)
	brainCost := o.BrainEnergyCost()
	eyeCost := eyeCostFactor * fovFrac
	metab := o.Genome.Metabolism * math.Pow(size, bodySizeMetabExponent)

	// Shelter calms baseline metabolism; slowing down inside cover smoothly conserves energy and slows aging.
	cover := clamp(env.CoverFactor, 0, 1)
	ageDrip = BioAgeTimeDrip
	metab *= 1.0 - cover*(1.0-ShelterMetabolismFactor)
	rest := cover * clamp((RestSpeedCutoff-speedRatio)/RestSpeedCutoff, 0, 1)
	if rest > 0 {
		metab *= 1.0 - rest*(1.0-RestMetabFactor)
		neuralScale := 1.0 - rest*(1.0-RestNeuralFactor)
		brainCost *= neuralScale
		eyeCost *= neuralScale
		ageDrip *= 1.0 - rest*(1.0-RestAgingFactor)
	}

	illnessCost := 0.0
	if o.Illness > 0 {
		illnessCost = IllnessEnergyDrainMax * clamp(o.Illness, 0, 1)
		if pain := o.Illness * IllnessPainScale; pain > o.Pain {
			o.Pain = clamp(pain, 0, 1)
		}
		metabRecov := math.Pow(o.metabolicRatio(), illnessMetabRecovExponent)
		carrionBoost := 1.0 + clamp(o.Genome.Carrion, 0, 1)
		recovery := IllnessRecoveryRate * (1.0 + illnessRestRecoveryBonus*rest) * metabRecov * carrionBoost
		o.Illness = math.Max(0, o.Illness-recovery)
		if o.Illness < IllnessClearFloor {
			o.Illness = 0
		}
	}

	armor := clamp(o.Genome.Armor, 0, 1)
	sizeHeatLoss := math.Pow(size, -coldSizeHeatLossExponent)
	metabColdScale := math.Pow(o.metabolicRatio(), -metabWarmthExponent)
	armorColdScale := 1.0 - armorColdInsulationMax*armor
	coldExposure := ColdExposureCostMax * sizeHeatLoss * metabColdScale * armorColdScale * exposedColdStress(env)
	if rest > 0 {
		coldExposure *= 1.0 - rest*(1.0-RestColdFactor)
	}

	moveCost := movementCostFactor * math.Pow(speedRatio, movementCostExponent) * (1.0 + armorMoveCostWeight*armor)
	cost = metab + coldExposure + brainCost + eyeCost + moveCost + illnessCost
	return cost, ageDrip
}

// IllnessSusceptibility returns continuous vulnerability [0.05, 1.0] to rotting carcass exposure.
// Specialized scavengers (high Carrion) evolve strong natural tolerance; low-Carrion organisms are vulnerable.
func (o *Organism) IllnessSusceptibility() float64 {
	c := clamp(o.Genome.Carrion, 0, 1)
	return illnessMinSusceptibility + (1.0-illnessMinSusceptibility)*math.Pow(1.0-c, illnessCarrionExponent)
}

// ApplyIllnessExposure adds carcass-spoilage illness load scaled by this organism's susceptibility.
func (o *Organism) ApplyIllnessExposure(rawLoad float64) {
	if rawLoad <= 0 || !o.Alive {
		return
	}
	delta := rawLoad * o.IllnessSusceptibility()
	if delta <= 0 {
		return
	}
	o.Illness = clamp(o.Illness+delta, 0, 1)
	if pain := o.Illness * IllnessPainScale; pain > o.Pain {
		o.Pain = clamp(pain, 0, 1)
	}
}

// --- Combat, Feeding & Reproduction ---

// DrainEnergy saps energy (e.g. inside a hazard zone), registers pain, and kills if energy runs out.
func (o *Organism) DrainEnergy(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Pain = clamp(o.Pain+amount/painDamageScale, 0, 1)
	o.Energy -= amount
	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathDanger
	}
}

// TakeBiteDamage removes energy from an attacked organism (mitigated by physical Armor),
// registers pain, and returns (killed, actualDrained).
func (o *Organism) TakeBiteDamage(damage float64) (killed bool, drained float64) {
	if damage <= 0 || !o.Alive {
		return false, 0
	}
	armor := clamp(o.Genome.Armor, 0, 1)
	effectiveDamage := damage * (1.0 - armorDamageReductionMax*armor)
	if effectiveDamage <= 0 {
		return false, 0
	}
	o.Pain = clamp(o.Pain+effectiveDamage/painDamageScale, 0, 1)
	if effectiveDamage >= o.Energy {
		drained = o.Energy
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathPredation
		return true, drained
	}
	o.Energy -= effectiveDamage
	return false, effectiveDamage
}

// PayBiteCost applies the full metabolic cost and recovery cooldown of a mandible strike
// scaled by effort in [0, 1] and physical jaw investment.
func (o *Organism) PayBiteCost(effort float64) {
	o.applyBiteCost(effort, 1.0, BiteCooldownTicks)
}

// PayBiteWhiffCost applies a lighter muscular cost and short recovery cooldown when snapping
// mandibles on empty air so early proto-predator mutations aren't purged before brains wire up biting.
func (o *Organism) PayBiteWhiffCost(effort float64) {
	o.applyBiteCost(effort, BiteWhiffCostFrac, BiteWhiffCooldownTicks)
}

func (o *Organism) applyBiteCost(effort, costMult float64, cooldown uint16) {
	eff := clamp(effort, 0, 1)
	jawScale := o.BiteDamage() / biteDamageMax
	if jawScale <= 0 {
		return
	}
	energyCost := BiteEnergyCost * costMult * eff * jawScale
	o.Energy = math.Max(0, o.Energy-energyCost)
	o.EnergySpent += energyCost
	o.BioAge += energyCost
	o.AttackCooldown = cooldown
	if o.Energy <= 0 {
		o.Alive = false
		o.DeathCause = DeathStarvation
	}
}

// Feed adds energy from consumed food, carcass, or prey, capped at MaxEnergy.
func (o *Organism) Feed(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Energy = math.Min(o.MaxEnergy, o.Energy+amount)
	o.FoodEaten++
}

func (o *Organism) effectiveReproThreshold() float64 {
	geneThresh := o.Genome.ReproductionThreshold * math.Pow(o.bodySize(), bodySizeEnergyExponent)
	return math.Max(geneThresh, o.BodyBiomass()*minReproBiomassMult)
}

// CanReproduce reports whether this organism has accumulated enough energy to divide.
func (o *Organism) CanReproduce() bool {
	return o.Alive && o.Energy >= o.effectiveReproThreshold()
}

// Reproduce performs asexual reproduction, paying the daughter's structural biomass up front
// and splitting the remaining energy reserve with metabolic overhead.
func (o *Organism) Reproduce(childID, childGenomeID uint64, x, y, baseMaxEnergy float64, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := o.Genome.Clone(childGenomeID)
	childGenome.Mutate(rng, NumInputs, NumOutputs, allowRecurrent)

	childBiomass := BodyBiomassForGenome(childGenome)
	if childBiomass >= o.Energy {
		// Parent cannot physically construct a heavier mutated body/carapace than its own energy reserve.
		childGenome.BodySize = o.Genome.BodySize
		childGenome.Armor = o.Genome.Armor
		childBiomass = BodyBiomassForGenome(childGenome)
	}
	remaining := math.Max(0, o.Energy-childBiomass)
	childEnergy := remaining * reproChildEnergyFrac
	o.Energy = math.Max(0, remaining*(1.0-reproChildEnergyFrac-reproOverheadFrac))
	o.Offspring++

	// Face daughter away from parent's tail so dividing bodies naturally separate.
	childHeading := wrapAngle(o.Heading + math.Pi + (rng.Float64()*2.0-1.0)*childHeadingJitter)
	return New(
		childID,
		o.ID,
		o.LineageID,
		o.Generation+1,
		x, y,
		childHeading,
		childEnergy,
		baseMaxEnergy,
		childGenome,
	)
}

func wrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func clamp(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}
