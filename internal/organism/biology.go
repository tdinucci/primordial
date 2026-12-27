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
	bodySizeEnergyExponent   = 1.30
	bodySizeAgeExponent      = 0.55
	bodySizeMetabExponent    = 1.35
	bodySizeMoveCostExponent = 1.20 // Propelling heavier body mass costs more locomotion ATP
	bodySizeSpeedExponent    = 0.20 // Mild inertia/drag penalty on top speed for larger bodies
	bodySizeTurnExponent     = 0.35

	// Tight-burrow size drag inside cover: bodies <= 1.0x move freely; larger bodies are progressively
	// constricted inside burrows so caves serve as physical refuges for smaller prey.
	burrowDragSizeStart = 1.0
	burrowDragRate      = 0.35

	// Pace-of-life metabolic trade-off exponents (relative to DefaultMetabolism):
	// higher metabolism grants faster movement, bite power, and cold resistance —
	// paid for by higher energy burn and faster BioAge wear.
	metabSpeedExponent  = 0.55
	metabBiteExponent   = 0.25
	metabWarmthExponent = 0.70

	// Continuous carapace/armor trade-offs (Armor in [0, 1]):
	// concave bite mitigation (diminishing returns near 1.0) and minimal cold shielding,
	// paid for by convex structural birth biomass, continuous skeletal/weight basal upkeep,
	// slower speed/turning, and convex locomotion burn so heavy shells do not pin at 100%.
	armorDamageReductionMax = 0.55 // Full armor cuts incoming bite damage by 55%
	armorDamageExponent     = 0.70 // Concave mitigation: light/mid armor helps strongly; 0.8→1.0 has diminishing returns
	armorColdInsulationMax  = 0.05 // Chitin/shell conducts cold (minimal 5% shielding vs. fur/blubber)
	armorCostExponent       = 1.50 // Convex weight burden on biomass, basal maintenance, and locomotion
	armorBiomassWeight      = 0.55 // Full armor adds +55% structural biomass cost at birth
	armorMetabWeight        = 0.28 // Full armor adds +28% continuous basal weight/maintenance burn
	armorSpeedPenalty       = 0.30 // Full armor cuts top speed by 30%
	armorTurnPenalty        = 0.20 // Full armor cuts turn rate by 20%
	armorMoveCostWeight     = 0.55 // Full armor adds +55% locomotion energy burn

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
	corpseDigestionExponent = 0.75
	meatDigestionExponent   = 0.85
	plantEfficiencyMax      = 1.00
	corpseEfficiencyMax     = 0.95
	meatEfficiencyMax       = 1.00
	biteDamageMax           = 100.0
	biteDamageExponent      = 0.82
	bodyBiomassBase         = 140.0 // Structural tissue paid at birth (scales with BodySize^1.30 and Armor)
	predationBiomassFrac    = 0.35  // Share of victim structural tissue consumed on a lethal bite (remainder drops as carcass)
	naturalCorpseEnergyFrac = 0.50  // Share of remaining energy reserve preserved in a non-predated carcass
	minReproBiomassMult     = 2.0   // Physical floor: parent must hold >= 2x daughter biomass to divide

	// Locomotion, neural/eye upkeep, and exposed chill stress.
	speedSmoothingPrev       = 0.60
	speedSmoothingTarget     = 0.40
	movementCostFactor       = 0.035
	movementCostExponent     = 2.5
	hiddenNeuronCost         = 0.0002
	brainNeuronCostExponent  = 1.20    // Super-linear metabolic geometry for larger brains
	connectionCost           = 0.00008
	brainConnCostExponent    = 1.15    // Super-linear axonal/wiring volume cost
	firingCostPerNeuron      = 0.00007 // Activity-dependent ATP cost proportional to |activation|
	brainBodySizeExponent    = 0.75    // Haller's rule: smaller bodies pay higher relative neural cost
	eyeCostFactor            = 0.009
	coldSizeHeatLossExponent = 0.80 // Smaller bodies chill faster when exposed (surface-area-to-volume)

	// Asexual reproduction energy shares.
	reproChildEnergyFrac = 0.45
	reproOverheadFrac    = 0.05
	childHeadingJitter   = 0.60

	// Pain sensation scaling and decay.
	painDamageScale = 15.0
	painDecayFactor = 0.65
	painClearFloor  = 0.01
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

// MaxBioAgeForGenome returns the lifetime metabolic-wear budget scaled by BodySize.
func MaxBioAgeForGenome(g genetics.Genome) float64 {
	return BaseBioAge * math.Pow(effectiveBodySize(g), bodySizeAgeExponent)
}

// Niche returns this organism's derived ecological classification.
func (o *Organism) Niche() Niche {
	return ClassifyDiet(o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory)
}

// Radius returns physical collision radius scaled purely by BodySize.
func (o *Organism) Radius() float64 {
	return BaseBodyRadius * o.bodySize()
}

// BodyColor returns the organism's heritable physical RGB cuticle reflectance in [0, 1],
// evolving freely and independently of diet (enabling crypsis, mimicry, or signaling).
func (o *Organism) BodyColor() (r, g, b float64) {
	return clamp(o.Genome.ColorR, 0, 1), clamp(o.Genome.ColorG, 0, 1), clamp(o.Genome.ColorB, 0, 1)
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
// contracting smoothly down to NightLightFloor at midnight (single physical light-dimming).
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
	armorCost := math.Pow(armor, armorCostExponent)
	return bodyBiomassBase * math.Pow(effectiveBodySize(g), bodySizeEnergyExponent) * (1.0 + armorBiomassWeight*armorCost)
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
	cover := clamp(env.CoverFactor, 0, 1)
	metabSpeed := math.Pow(o.metabolicRatio(), metabSpeedExponent)
	sizeSpeedScale := math.Pow(size, -bodySizeSpeedExponent)
	burrowScale := 1.0 / (1.0 + burrowDragRate*math.Max(0, size-burrowDragSizeStart)*cover)
	chillScale := 1.0 - ColdSpeedPenalty*exposedColdStress(env)
	armorSpeedScale := 1.0 - armorSpeedPenalty*armor
	effectiveMaxSpeed := env.MaxSpeed * metabSpeed * sizeSpeedScale * burrowScale * chillScale * armorSpeedScale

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

func (o *Organism) tickEnergyCost(speedRatio float64, env Environment) float64 {
	size := o.bodySize()
	// Eye upkeep scales with total combined retinal arc across both eyes: (2 * VisionAngle) / (2 * pi) = VisionAngle / pi.
	fovFrac := clamp(clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)/math.Pi, 0, 1.0)
	brainCost := o.BrainEnergyCost()
	eyeCost := eyeCostFactor * fovFrac
	armor := clamp(o.Genome.Armor, 0, 1)
	armorCost := math.Pow(armor, armorCostExponent)
	metab := o.Genome.Metabolism * math.Pow(size, bodySizeMetabExponent) * (1.0 + armorMetabWeight*armorCost)

	// Cover calms baseline metabolism smoothly across the rim, deepening continuously
	// into burrow torpor (down to ShelterRestMetabolismFactor) when resting still.
	cover := clamp(env.CoverFactor, 0, 1)
	restFrac := clamp(1.0-speedRatio, 0, 1)
	shelterFactor := ShelterMetabolismFactor - restFrac*(ShelterMetabolismFactor-ShelterRestMetabolismFactor)
	metab *= 1.0 - cover*(1.0-shelterFactor)

	sizeHeatLoss := math.Pow(size, -coldSizeHeatLossExponent)
	metabColdScale := math.Pow(o.metabolicRatio(), -metabWarmthExponent)
	armorColdScale := 1.0 - armorColdInsulationMax*armor
	coldExposure := ColdExposureCostMax * sizeHeatLoss * metabColdScale * armorColdScale * exposedColdStress(env)

	moveCost := movementCostFactor * math.Pow(size, bodySizeMoveCostExponent) * math.Pow(speedRatio, movementCostExponent) * (1.0 + armorMoveCostWeight*armorCost)
	return metab + coldExposure + brainCost + eyeCost + moveCost
}

// --- Combat, Feeding & Reproduction ---

// TakeBiteDamage removes energy from an attacked organism (mitigated by physical Armor),
// registers pain, and returns (killed, actualDrained).
func (o *Organism) TakeBiteDamage(damage float64) (killed bool, drained float64) {
	if damage <= 0 || !o.Alive {
		return false, 0
	}
	armor := clamp(o.Genome.Armor, 0, 1)
	damageMitigation := armorDamageReductionMax * math.Pow(armor, armorDamageExponent)
	effectiveDamage := damage * (1.0 - damageMitigation)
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

// CanReproduce reports whether this organism is mature and has accumulated enough energy to divide.
func (o *Organism) CanReproduce() bool {
	return o.Alive && o.Age >= MinReproAge && o.Energy >= o.effectiveReproThreshold()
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
