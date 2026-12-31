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

	// Continuous physical jaw/mandible investment (JawPower in [0, 1]) + carnivorous dentition:
	// unarmed grazing mouths inflict only a gentle nip (baseBiteDamage) so dense herds can graze
	// together without accidental slaughter; flesh-eating specialization (Carnivory) naturally
	// carries piercing dentition (carnivoryToothDamage) so carnivore mutants aren't trapped in a
	// toothless 2-locus valley, while independent JawPower unlocks heavy crushing mandibles for
	// apex predation or herbivore self-defense at the cost of extra biomass, upkeep, and strike energy.
	baseBiteDamage          = 2.0  // Gentle grazing mouth nip at JawPower=0, Carnivory<=DietZeroFloor, BodySize=1.0
	carnivoryToothDamage    = 85.0 // Piercing flesh-shearing dentition unlocked smoothly by Carnivory above DietZeroFloor
	carnivoryToothExponent  = 0.80 // Concave tooth-sharpness curve matching flesh digestion
	jawPowerBiteDamage      = 50.0 // Independent heavy mandible/crushing weapon damage at JawPower=1.0
	jawPowerDamageExponent  = 0.65 // Concave jaw power curve
	jawCostExponent         = 1.50 // Convex structural weight/upkeep burden for heavy mandibles
	jawBiomassWeight        = 0.25 // Full JawPower adds +25% birth structural biomass
	jawMetabWeight          = 0.12 // Full JawPower adds +12% continuous basal upkeep
	biteDamageCostReference = baseBiteDamage + carnivoryToothDamage + jawPowerBiteDamage

	// Continuous thermal insulation (Insulation in [0, 1] — fur/blubber/down, separate from Armor):
	// shields exposed cold drain and cold slowdown, paid for by structural biomass, basal upkeep,
	// and overheating stress in warm equatorial/Summer weather (especially while sprinting).
	insulationColdShieldMax  = 0.70  // Full insulation cuts exposed cold drain & chill slowdown by 70%
	insulationShieldExponent = 0.75  // Concave cold protection curve
	insulationCostExponent   = 1.50  // Convex coat biomass & upkeep burden
	insulationBiomassWeight  = 0.30  // Full insulation adds +30% birth structural biomass
	insulationMetabWeight    = 0.12  // Full insulation adds +12% continuous basal upkeep
	heatStressColdCutoff     = 0.30  // AmbientCold below 0.30 (warm daytime/Summer) stresses insulated bodies
	heatStressCostMax        = 0.028 // Max overheating burn at full insulation in peak Summer heat
	heatStressMoveAmp        = 1.0   // Running at full speed doubles heat dissipation burden

	// Evolvable chemoreception / antenna sensitivity (SmellGain in [0, MaxSmellGain]):
	// uniform across all 4 chemical channels with continuous metabolic upkeep (symmetric with eyes).
	smellCostFactor   = 0.002 // Per-tick upkeep at baseline SmellGain=1.0
	smellCostExponent = 1.35  // Super-linear cost for high-gain "moth antennae"

	// Physical two-eye compound-eye optics (uniform across all diets; no hard angle floor).
	eyeApertureRad        = 0.18
	eyeApertureExponent   = 1.35
	eyeAcuitySofteningRad = 0.14
	eyeAcuityExponent     = 0.72
	eyeFOVRefAngle        = math.Pi * 0.5 // 90° per eye = 1.0x monocular baseline range
	// BinocularRangeBonus grants extended range/depth acuity where left and right eye cones overlap.
	BinocularRangeBonus = 1.30

	// Physical digestion curves and conserved structural biomass:
	// fibrous plant cellulose requires mildly convex specialization, while dense animal
	// flesh and carrion share a mildly concave curve (all capped strictly below 1.0 so
	// trophic transfer is always thermodynamically net-negative).
	plantDigestionExponent   = 1.10
	fleshDigestionExponent   = 0.80
	dietEfficiencyMax        = 0.95
	bodyBiomassBase          = 140.0 // Structural tissue paid at birth (scales with BodySize^1.30, Armor, JawPower, Insulation)
	predationKillBiomassFrac = 0.35  // Share of victim structural biomass torn off on a lethal bite by a meat-eater (deducted from dropped carcass)
	naturalCorpseEnergyFrac  = 0.65  // Share of unspent energy reserve preserved in a dropped carcass
	minReproBiomassMult      = 2.0   // Physical floor: parent must hold >= 2x daughter biomass to divide

	// Locomotion, neural/eye upkeep, and exposed chill stress.
	speedSmoothingPrev      = 0.60
	speedSmoothingTarget    = 0.40
	biteSpeedPenalty        = 0.25 // Engaging mouth/jaws (BiteEffort=1.0) slows top speed by 25%
	movementCostFactor      = 0.035
	movementCostExponent    = 2.5
	hiddenNeuronCost        = 0.0002
	brainNeuronCostExponent = 1.20 // Super-linear metabolic geometry for larger brains
	connectionCost          = 0.00008
	brainConnCostExponent   = 1.15    // Super-linear axonal/wiring volume cost
	firingCostPerNeuron     = 0.00007 // Activity-dependent ATP cost proportional to |activation|
	// Mild Haller's-rule body-size scaling: combined with basal metabolism (BodySize^1.35),
	// relative neural burden still scales steeply as BodySize^-1.70 (smaller bodies pay more
	// proportionally), without making moderate hidden layers prohibitive for 0.7-0.9x prey.
	brainBodySizeExponent    = 0.35
	eyeCostFactor            = 0.009
	coldSizeHeatLossExponent = 0.80 // Smaller bodies chill faster when exposed (surface-area-to-volume)

	// Asexual reproduction energy shares.
	reproChildEnergyFrac = 0.45
	reproOverheadFrac    = 0.05
	childHeadingJitter   = 0.60

	// Pain sensation scaling, stateless rotting-carcass toxicity, and solid rock impact physics.
	painDamageScale          = 15.0
	painDecayFactor          = 0.85 // ~12-15 tick persistence so avoidance turns and escapes have time to complete
	painClearFloor           = 0.01
	decayToxinStart          = 0.45  // Distant rot odor is harmless; only dense rot plumes right over carcasses are mildly toxic
	decayToxinCostMax        = 0.045 // Max per-tick toxin energy drain at ChemDecay=1.0 for a non-scavenger
	decayToxinPainScale      = 0.035 // Mild systemic discomfort inside dense rot plumes (natural niche shield for scavengers)
	decayToxinResistExponent = 0.45  // Concave carrion resistance so proto-scavengers gain an evolutionary stepping stone
	decayToxinImmuneCarrion  = 0.55  // Specialist scavengers (Carrion >= 0.55) achieve full rot-toxin immunity
	uniformPainQuadShare     = 0.50  // Share of systemic ambient pain felt by each quadrant (keeps steady-state below saturation)
	rockImpactPainMax        = 0.40  // Total directional pain registered from ramming a solid rock at full speed
	rockImpactEnergyMax      = 0.20  // Kinetic bruise energy (scales with v^2 * BodySize)
	rockImpactSpeedKeep      = 0.35  // Inelastic speed retention after colliding with solid stone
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

// --- Diet, Digestion, Chemoreception & Physical Jaws ---

// SmellSensitivity returns the organism's evolvable antenna gain in [0, MaxSmellGain].
func (o *Organism) SmellSensitivity() float64 {
	return clamp(o.Genome.SmellGain, 0, genetics.MaxSmellGain)
}

func dietAboveFloor(weight float64) float64 {
	return clamp((weight-DietZeroFloor)/(1.0-DietZeroFloor), 0, 1)
}

func dietEfficiency(weight, exponent float64) float64 {
	above := dietAboveFloor(weight)
	if above <= 0 {
		return 0
	}
	return math.Pow(above, exponent) * dietEfficiencyMax
}

// PlantEfficiency returns the fibrous plant digestion multiplier (mildly convex cellulose specialization).
func (o *Organism) PlantEfficiency() float64 {
	return dietEfficiency(o.Genome.Herbivory, plantDigestionExponent)
}

// CorpseEfficiency returns the decayed-carrion digestion multiplier (shared concave animal-tissue curve).
func (o *Organism) CorpseEfficiency() float64 {
	return dietEfficiency(o.Genome.Carrion, fleshDigestionExponent)
}

// MeatEfficiency returns the fresh-flesh digestion multiplier (shared concave animal-tissue curve).
func (o *Organism) MeatEfficiency() float64 {
	return dietEfficiency(o.Genome.Carnivory, fleshDigestionExponent)
}

// BiteDamage returns physical bite damage from body size, metabolic pace, carnivorous piercing
// dentition (Carnivory), and independent heavy mandible investment (JawPower).
// Pure herbivores still have baseline defensive nip damage and can evolve heavy defensive jaws.
func (o *Organism) BiteDamage() float64 {
	jaw := clamp(o.Genome.JawPower, 0, 1)
	raw := baseBiteDamage + jawPowerBiteDamage*math.Pow(jaw, jawPowerDamageExponent)
	if carn := dietAboveFloor(o.Genome.Carnivory); carn > 0 {
		raw += carnivoryToothDamage * math.Pow(carn, carnivoryToothExponent)
	}
	metabPower := math.Pow(o.metabolicRatio(), metabBiteExponent)
	return raw * o.bodySize() * metabPower
}

// BodyBiomassForGenome returns the structural body tissue energy required to build an organism
// of this genome's BodySize, Armor, JawPower, and Insulation (paid up front at birth for strict conservation).
func BodyBiomassForGenome(g genetics.Genome) float64 {
	armorCost := math.Pow(clamp(g.Armor, 0, 1), armorCostExponent)
	jawCost := math.Pow(clamp(g.JawPower, 0, 1), jawCostExponent)
	insCost := math.Pow(clamp(g.Insulation, 0, 1), insulationCostExponent)
	structMult := 1.0 + armorBiomassWeight*armorCost + jawBiomassWeight*jawCost + insulationBiomassWeight*insCost
	return bodyBiomassBase * math.Pow(effectiveBodySize(g), bodySizeEnergyExponent) * structMult
}

// BodyBiomass returns this organism's structural tissue energy paid for at birth.
func (o *Organism) BodyBiomass() float64 {
	return BodyBiomassForGenome(o.Genome)
}

// PredationKillBiomass returns the structural tissue chunk torn off directly on a lethal bite.
func (o *Organism) PredationKillBiomass() float64 {
	return o.BodyBiomass() * predationKillBiomassFrac
}

// CorpseEnergy returns the conserved carcass energy dropped when this organism dies.
// Any structural biomass already consumed on a lethal kill bite (KillBiomassTaken) is subtracted
// so total extracted tissue + dropped carcass never exceeds BodyBiomass.
func (o *Organism) CorpseEnergy() float64 {
	remainingBiomass := math.Max(0, o.BodyBiomass()-o.KillBiomassTaken)
	return remainingBiomass + math.Max(0, o.Energy)*naturalCorpseEnergyFrac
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

func (o *Organism) insulationColdShield() float64 {
	ins := clamp(o.Genome.Insulation, 0, 1)
	if ins <= 0 {
		return 0
	}
	return insulationColdShieldMax * math.Pow(ins, insulationShieldExponent)
}

func (o *Organism) move(move, turn float64, env Environment) (dx, dy, speedRatio float64) {
	size := o.bodySize()
	armor := clamp(o.Genome.Armor, 0, 1)
	metabSpeed := math.Pow(o.metabolicRatio(), metabSpeedExponent)
	sizeSpeedScale := math.Pow(size, -bodySizeSpeedExponent)
	chillScale := 1.0 - ColdSpeedPenalty*exposedColdStress(env)*(1.0-o.insulationColdShield())
	armorSpeedScale := 1.0 - armorSpeedPenalty*armor
	biteSpeedScale := 1.0 - biteSpeedPenalty*clamp(o.BiteEffort, 0, 1)
	effectiveMaxSpeed := env.MaxSpeed * metabSpeed * sizeSpeedScale * chillScale * armorSpeedScale * biteSpeedScale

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

func (o *Organism) decayToxinExposure(decayScent float64) float64 {
	if decayScent <= decayToxinStart {
		return 0
	}
	excess := clamp((decayScent-decayToxinStart)/(1.0-decayToxinStart), 0, 1)
	immunity := 0.0
	if carrFrac := clamp(dietAboveFloor(o.Genome.Carrion)/dietAboveFloor(decayToxinImmuneCarrion), 0, 1); carrFrac > 0 {
		immunity = math.Pow(carrFrac, decayToxinResistExponent)
	}
	return excess * (1.0 - immunity)
}

func (o *Organism) decayToxinPain(decayScent float64) float64 {
	return decayToxinPainScale * o.decayToxinExposure(decayScent)
}

func (o *Organism) tickEnergyCost(speedRatio float64, env Environment) float64 {
	size := o.bodySize()
	// Sensory upkeep: eyes scale with combined retinal arc; antennae scale super-linearly with SmellGain.
	fovFrac := clamp(clamp(o.Genome.VisionAngle, 0, genetics.MaxVisionAngle)/math.Pi, 0, 1.0)
	brainCost := o.BrainEnergyCost()
	eyeCost := eyeCostFactor * fovFrac
	smellCost := smellCostFactor * math.Pow(o.SmellSensitivity(), smellCostExponent)

	armor := clamp(o.Genome.Armor, 0, 1)
	armorCost := math.Pow(armor, armorCostExponent)
	jawCost := math.Pow(clamp(o.Genome.JawPower, 0, 1), jawCostExponent)
	ins := clamp(o.Genome.Insulation, 0, 1)
	insCost := math.Pow(ins, insulationCostExponent)
	metabMult := 1.0 + armorMetabWeight*armorCost + jawMetabWeight*jawCost + insulationMetabWeight*insCost
	metab := o.Genome.Metabolism * math.Pow(size, bodySizeMetabExponent) * metabMult

	// Cover calms baseline metabolism and sensory/neural upkeep smoothly across the rim,
	// deepening continuously into burrow torpor (down to ShelterRestMetabolismFactor) when resting still.
	cover := clamp(env.CoverFactor, 0, 1)
	restFrac := clamp(1.0-speedRatio, 0, 1)
	shelterFactor := ShelterMetabolismFactor - restFrac*(ShelterMetabolismFactor-ShelterRestMetabolismFactor)
	shelterScale := 1.0 - cover*(1.0-shelterFactor)
	metab *= shelterScale
	brainCost *= shelterScale
	eyeCost *= shelterScale
	smellCost *= shelterScale

	sizeHeatLoss := math.Pow(size, -coldSizeHeatLossExponent)
	metabColdScale := math.Pow(o.metabolicRatio(), -metabWarmthExponent)
	armorColdScale := 1.0 - armorColdInsulationMax*armor
	insColdScale := 1.0 - o.insulationColdShield()
	coldExposure := ColdExposureCostMax * sizeHeatLoss * metabColdScale * armorColdScale * insColdScale * exposedColdStress(env)

	// Warm-weather overheating stress: heavy insulation traps heat when ambient air is hot
	// (especially when exposed outside shaded burrows and sprinting at high speed).
	heatStress := 0.0
	if ins > 0 && env.AmbientCold < heatStressColdCutoff {
		warmthExcess := (heatStressColdCutoff - env.AmbientCold) / heatStressColdCutoff
		exposure := 1.0 - cover*CoverColdShieldMax
		heatStress = heatStressCostMax * ins * warmthExcess * exposure * (1.0 + heatStressMoveAmp*speedRatio)
	}

	decayToxinCost := decayToxinCostMax * o.decayToxinExposure(env.DecayScent)
	moveCost := movementCostFactor * math.Pow(size, bodySizeMoveCostExponent) * math.Pow(speedRatio, movementCostExponent) * (1.0 + armorMoveCostWeight*armorCost)
	return metab + coldExposure + heatStress + decayToxinCost + brainCost + eyeCost + smellCost + moveCost
}

// TotalPain returns the combined pain intensity across all four body quadrants, clamped to [0, 1].
func (o *Organism) TotalPain() float64 {
	sum := 0.0
	for _, p := range o.Pain {
		sum += p
	}
	return clamp(sum, 0, 1)
}

// ConsumeAcutePain returns new nociceptive injury accumulated since the last plasticity update
// (clamped to [0, 1]) and resets the accumulator so decaying pain is not punished repeatedly.
func (o *Organism) ConsumeAcutePain() float64 {
	v := clamp(o.AcutePain, 0, 1)
	o.AcutePain = 0
	return v
}

// AddDirectionalPain distributes a localized injury across the four body quadrants using
// smooth bilinear weights from relAngle (contact angle relative to o.Heading:
// 0 = straight ahead, -pi/2 = left flank, +pi/2 = right flank, +-pi = straight behind).
func (o *Organism) AddDirectionalPain(amount, relAngle float64) {
	if amount <= 0 {
		return
	}
	front := 0.5 * (1.0 + math.Cos(relAngle))
	rear := 1.0 - front
	right := 0.5 * (1.0 + math.Sin(relAngle))
	left := 1.0 - right

	o.Pain[PainQuadFrontLeft] = clamp(o.Pain[PainQuadFrontLeft]+amount*front*left, 0, 1)
	o.Pain[PainQuadFrontRight] = clamp(o.Pain[PainQuadFrontRight]+amount*front*right, 0, 1)
	o.Pain[PainQuadRearLeft] = clamp(o.Pain[PainQuadRearLeft]+amount*rear*left, 0, 1)
	o.Pain[PainQuadRearRight] = clamp(o.Pain[PainQuadRearRight]+amount*rear*right, 0, 1)
	o.AcutePain = clamp(o.AcutePain+amount, 0, 1)
}

// AddUniformPain applies a non-directional systemic pain signal (such as toxic decay gas)
// evenly across all four body quadrants.
func (o *Organism) AddUniformPain(amount float64) {
	if amount <= 0 {
		return
	}
	perQuad := amount * uniformPainQuadShare
	for q := range o.Pain {
		o.Pain[q] = clamp(o.Pain[q]+perQuad, 0, 1)
	}
	o.AcutePain = clamp(o.AcutePain+amount, 0, 1)
}

// ApplyRockImpact registers a speed-scaled directional physical bruise (Pain + small kinetic
// energy loss + inelastic slowdown) when an organism runs into a solid rock obstacle at
// relative contact angle relAngle. Motionless organisms resting beside a rock incur zero impact.
func (o *Organism) ApplyRockImpact(speedFrac, relAngle float64) {
	v := clamp(speedFrac, 0, 1)
	if v <= 0 || !o.Alive {
		return
	}
	o.AddDirectionalPain(rockImpactPainMax*v, relAngle)
	o.Speed *= rockImpactSpeedKeep
	energyLoss := rockImpactEnergyMax * v * v * o.bodySize()
	o.Energy = math.Max(0, o.Energy-energyLoss)
	o.BioAge += energyLoss
	if o.Energy <= 0 {
		o.Alive = false
		o.DeathCause = DeathStarvation
	}
}

// --- Combat, Feeding & Reproduction ---

// TakeBiteDamage removes energy from an attacked organism (mitigated by physical Armor),
// registers directional pain from relAngle, and returns (killed, actualDrained).
func (o *Organism) TakeBiteDamage(damage, relAngle float64) (killed bool, drained float64) {
	if damage <= 0 || !o.Alive {
		return false, 0
	}
	armor := clamp(o.Genome.Armor, 0, 1)
	damageMitigation := armorDamageReductionMax * math.Pow(armor, armorDamageExponent)
	effectiveDamage := damage * (1.0 - damageMitigation)
	if effectiveDamage <= 0 {
		return false, 0
	}
	o.AddDirectionalPain(effectiveDamage/painDamageScale, relAngle)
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

// PayGrazeCost applies the light base muscular cost of opening/closing the mouth to graze plants,
// nibble carcasses, or snap at empty air so clamping Bite=1 permanently while cruising wastes energy.
func (o *Organism) PayGrazeCost(effort float64) {
	eff := clamp(effort, 0, 1)
	if eff <= 0 {
		return
	}
	energyCost := GrazeBiteEnergyCost * eff * o.bodySize()
	o.Energy = math.Max(0, o.Energy-energyCost)
	if o.Energy <= 0 {
		o.Alive = false
		o.DeathCause = DeathStarvation
	}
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
	jawScale := o.BiteDamage() / biteDamageCostReference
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
		// Parent cannot physically construct a heavier mutated body/coat/jaws than its own energy reserve.
		childGenome.BodySize = o.Genome.BodySize
		childGenome.Armor = o.Genome.Armor
		childGenome.JawPower = o.Genome.JawPower
		childGenome.Insulation = o.Genome.Insulation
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
