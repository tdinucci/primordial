package organism

import (
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/brain"
	"github.com/tdinucci/primordial/internal/genetics"
)

// Sensory input channel indices (31 total).
const (
	InputPlantStart    = 0
	InputCorpseStart   = 5
	InputOrganismStart = 10
	InputEnvStart      = 15
	InputEnergy        = 20
	InputStamina       = 21
	InputDaylight      = 22
	InputZoneFeel      = 23
	InputScentHerbLR   = 24
	InputScentHerbFwd  = 25
	InputScentCarrLR   = 26
	InputScentCarrFwd  = 27
	InputScentCarnLR   = 28
	InputScentCarnFwd  = 29
	InputTemp          = 30
	NumInputs          = 31
)

// Motor output channel indices (4 total).
const (
	OutputThrust = 0
	OutputTurn   = 1
	OutputSprint = 2
	OutputBite   = 3
	NumOutputs   = 4
)

const (
	// Physical radii and interaction ranges.
	BaseBodyRadius = 1.0
	EatRadius      = 2.6
	AttackRadius   = 2.7
	MateRadius     = 9.0

	// Reproduction & speciation bounds.
	MateGenomeDistance     = 0.36
	AsexualFallbackFullPop = 60  // Full asexual fallback at or below this niche population
	AsexualFallbackZeroPop = 140 // Smoothly tapers to 0% asexual cloning by this niche population

	// Turning & locomotion.
	MaxTurnRate = 0.35

	// Metabolism, shelter, torpor, and ambient cold.
	DefaultMetabolism        = 0.24
	SafeRestMetabolismFactor = 0.22
	TorporRampStartSpeed     = 0.50 // Slowing below 50% speed inside cover smoothly deepens torpor
	TorporFullSpeed          = 0.05 // At or below 5% speed inside cover reaches full deep hibernation
	TorporCostFactor         = 0.30 // Full torpor cost multiplier (well-fed adult survives an 8,000-tick Winter unfed; half-fed must forage)
	TorporAgingFactor        = 0.15 // Slows chronological BioAge drip during full torpor
	ColdExposureCostMax      = 0.65
	ColdStressStart          = 0.18 // Ambient cold in [0, 1] below which exposed cold drain is 0
	HuddleWarmthMax          = 0.45 // Max exposed cold reduction from close social huddling
	HuddleWarmthHalfSat      = 3.0  // Distance-weighted neighbor mass for half-max huddle warmth

	// Rate-of-living aging and senescence.
	BaseBioAgeBudget    = 8500.0 // Wise day-forager / night-cover-rester reaches ~32,000 ticks (~1 full year)
	BioAgeTimeDrip      = 0.08
	SenescenceStartFrac = 0.70

	// Digestion & combat.
	DietZeroFloor     = 0.05 // Smooth zero-start floor for digestion & bite power
	BiteMinEffort     = 0.05
	BiteCooldownTicks = 22
	BiteEnergyCost    = 0.25
	BiteStaminaCost   = 5.0

	// Stamina & sprinting.
	MaxStamina            = 100.0
	SprintSpeedMultiplier = 1.65
	SprintStaminaDrain    = 3.4
	SprintEnergyCost      = 0.32
	StaminaRecoveryRate   = 1.25
	ExhaustionRecoverMin  = 18.0

	// Juvenile maturation.
	InitialJuvenileMaturity = 0.45
	MaturityPerTick         = 0.0028
	MaturityPerMeal         = 0.14

	// Hazard drain and metabolic cost coefficients.
	DangerDrainPerTick = 3.0
	hiddenNeuronCost   = 0.0006
	connectionCost     = 0.0005
	eyeCostFactor      = 0.06
	movementCostFactor = 0.22
)

const (
	// Ecological niche classification threshold (purely for metrics & UI).
	nicheSpecialistThreshold = 0.55

	// Unified lifecycle scaling: juveniles start smaller/weaker; elders taper down after 70% wear.
	defaultBodySize        = 1.0
	juvenileMinScale       = 0.55 // growthScale = 0.55 + 0.45*Maturity
	elderMinVitality       = 0.40 // Vitality tapers 1.0 -> 0.40 over final 30% of MaxBioAge
	elderMinPerfScale      = 0.40 // vitalityScale = 0.40 + 0.60*Vitality
	fragilityPenalty       = 0.35 // Extra damage vulnerability for juveniles and elders
	senescenceMetabPenalty = 0.35

	// Body-size allometry exponents.
	bodySizeEnergyExponent = 1.30
	bodySizeBioAgeExponent = 0.55
	bodySizeMetabExponent  = 1.35
	bodySizeTurnExponent   = 0.35

	// Diet morphology & trait weights.
	carrionEnergyWeight   = 1.08
	carnivoreEnergyWeight = 1.25
	carrionRadiusBonus    = 0.10
	carnivoreRadiusBonus  = 0.35
	carrionSpeedWeight    = 1.06
	carnivoreSpeedWeight  = 1.15
	carrionVisionWeight   = 1.15
	carnivoreVisionWeight = 1.14

	// Vision & olfaction curves.
	minVisionAngleRad        = 0.35
	visionFOVExponent        = 0.58
	visionRangeScaleMin      = 0.60
	visionRangeScaleMax      = 2.20
	nightVisionFloor         = 0.08
	carrionNightVisionBonus  = 0.14
	predatorNightVisionBonus = 0.22
	baseScentFraction        = 0.12
	carrionScentScale        = 1.55
	carrionScentExponent     = 1.15
	minEyeFOVFraction        = 0.05

	// Digestion, bite damage, and carcass drop curves.
	dietDigestionExponent = 1.38
	plantEfficiencyMax    = 1.06
	corpseEfficiencyMax   = 1.45
	meatEfficiencyMax     = 1.35
	biteDamageMax         = 116.0
	biteDamageExponent    = 1.35
	predatedCorpseBase    = 24.0
	predatedCorpsePerSize = 14.0
	naturalCorpseBase     = 30.0
	naturalCorpsePerSize  = 24.0

	// Locomotion, stamina, and metabolic upkeep details.
	sprintingDisplayThreshold = 0.15
	speedSmoothingPrev        = 0.60
	speedSmoothingTarget      = 0.40
	staminaRestSpeedCutoff    = 0.50
	staminaRestRecoveryBonus  = 0.40
	carrionUpkeepRate         = 0.006
	carnivoreUpkeepRate       = 0.04
	carnivoreUpkeepExponent   = 1.85
	coldSensBase              = 0.28
	coldSensCarnivoryScale    = 0.32
	coldSensCarnivoryExponent = 1.40
	coldSizeHeatLossExponent  = 0.80 // Bergmann's rule: smaller bodies lose heat faster when exposed

	// Reproduction energy shares and thresholds.
	asexualChildEnergyFrac       = 0.45
	asexualOverheadFrac          = 0.05
	sexualInitiatorThresholdFrac = 0.85
	sexualPartnerThresholdFrac   = 0.55
	sexualInitiatorChildFrac     = 0.28
	sexualPartnerChildFrac       = 0.22
	sexualInitiatorOverheadFrac  = 0.03
	sexualPartnerOverheadFrac    = 0.02
	childHeadingJitterRad        = 0.60
)

// Niche is a derived ecological label computed purely from an organism's continuous diet genes.
// It is used for metrics, logging, and UI display — never as a hard-coded biological caste.
type Niche uint8

const (
	NicheHerbivore Niche = iota
	NicheScavenger
	NichePredator
	NicheOmnivore
)

// AllNiches lists every ecological niche in canonical display order.
var AllNiches = [4]Niche{NicheHerbivore, NicheScavenger, NichePredator, NicheOmnivore}

func (n Niche) String() string {
	switch n {
	case NicheScavenger:
		return "scavenger"
	case NichePredator:
		return "predator"
	case NicheOmnivore:
		return "omnivore"
	default:
		return "herbivore"
	}
}

// ClassifyDiet derives a human-readable niche label from continuous (H, C, P) diet weights.
func ClassifyDiet(herbivory, carrion, carnivory float64) Niche {
	if herbivory >= nicheSpecialistThreshold && herbivory >= carrion && herbivory >= carnivory {
		return NicheHerbivore
	}
	if carrion >= nicheSpecialistThreshold && carrion >= herbivory && carrion >= carnivory {
		return NicheScavenger
	}
	if carnivory >= nicheSpecialistThreshold && carnivory >= herbivory && carnivory >= carrion {
		return NichePredator
	}
	return NicheOmnivore
}

// InputNames describes the 31 role-neutral sensory channels in order.
var InputNames = [NumInputs]string{
	"plt_L2", "plt_L1", "plt_C", "plt_R1", "plt_R2",
	"crp_L2", "crp_L1", "crp_C", "crp_R1", "crp_R2",
	"org_L2", "org_L1", "org_C", "org_R1", "org_R2",
	"env_L2", "env_L1", "env_C", "env_R1", "env_R2",
	"energy", "stamina", "daylight", "zone_feel",
	"sc_h_lr", "sc_h_fw", "sc_c_lr", "sc_c_fw", "sc_p_lr", "sc_p_fw",
	"temp",
}

// OutputNames describes the 4 motor/action actuator channels in order.
var OutputNames = [NumOutputs]string{
	"thrust",
	"turn",
	"sprint",
	"bite",
}

// DeathCause records why an organism died.
type DeathCause uint8

const (
	DeathNone DeathCause = iota
	DeathStarvation
	DeathOldAge
	DeathDanger
	DeathPredation
)

// Organism represents an evolving artificial-life agent with continuous diet and morphology genes.
type Organism struct {
	ID         uint64
	ParentID   uint64
	LineageID  uint64
	Generation uint32

	X       float64
	Y       float64
	Heading float64
	Speed   float64

	Energy         float64
	MaxEnergy      float64
	EnergySpent    float64 // Cumulative lifetime metabolic/action energy expended
	BioAge         float64 // Metabolic wear + small chronological drip (rate-of-living aging)
	MaxBioAge      float64 // Biological lifespan budget scaled by BodySize
	PrevEnergy     float64 // Previous tick's energy (for reward-modulated lifetime learning)
	Stamina        float64
	Sprinting      bool
	BiteEffort     float64 // Continuous bite intensity in [0, 1] from motor output 3
	Maturity       float64 // [0.45..1.0]; must reach 1.0 to reproduce
	Age            uint64
	AttackCooldown uint16

	FoodEaten  uint32
	Offspring  uint32
	Alive      bool
	DeathCause DeathCause

	Genome genetics.Genome
	Brain  *brain.Brain
}

func effectiveBodySize(g genetics.Genome) float64 {
	if g.BodySize <= 0 {
		return defaultBodySize
	}
	return g.BodySize
}

func (o *Organism) growthScale() float64 {
	return juvenileMinScale + (1.0-juvenileMinScale)*clamp(o.Maturity, 0, 1)
}

func (o *Organism) vitalityScale() float64 {
	return elderMinPerfScale + (1.0-elderMinPerfScale)*o.Vitality()
}

// EnergyMultiplier smoothly scales energy storage capacity from continuous diet affinities.
func EnergyMultiplier(g genetics.Genome) float64 {
	return g.Herbivory + carrionEnergyWeight*g.Carrion + carnivoreEnergyWeight*g.Carnivory
}

// MaxEnergyForGenome calculates adult energy capacity from baseMaxEnergy, BodySize, and diet.
func MaxEnergyForGenome(baseMaxEnergy float64, g genetics.Genome) float64 {
	size := effectiveBodySize(g)
	return baseMaxEnergy * math.Pow(size, bodySizeEnergyExponent) * EnergyMultiplier(g)
}

// MaxBioAgeForGenome returns the metabolic-wear lifespan budget scaled by BodySize.
func MaxBioAgeForGenome(g genetics.Genome) float64 {
	size := effectiveBodySize(g)
	return BaseBioAgeBudget * math.Pow(size, bodySizeBioAgeExponent)
}

// New constructs an Organism with a freshly built Brain (zeroed internal state).
func New(id, parentID, lineageID uint64, generation uint32, x, y, heading, energy, baseMaxEnergy, maturity float64, genome genetics.Genome) *Organism {
	genome.NormalizeDiet()
	maxEnergy := MaxEnergyForGenome(baseMaxEnergy, genome)
	if energy > maxEnergy {
		energy = maxEnergy
	}
	return &Organism{
		ID:         id,
		ParentID:   parentID,
		LineageID:  lineageID,
		Generation: generation,
		X:          x,
		Y:          y,
		Heading:    wrapAngle(heading),
		Energy:     energy,
		MaxEnergy:  maxEnergy,
		MaxBioAge:  MaxBioAgeForGenome(genome),
		PrevEnergy: energy,
		Stamina:    MaxStamina,
		Maturity:   clamp(maturity, InitialJuvenileMaturity, 1.0),
		Alive:      energy > 0,
		Genome:     genome,
		Brain:      brain.NewFromGenome(genome, NumInputs, NumOutputs),
	}
}

// LifeFraction returns BioAge / MaxBioAge in [0, 1+].
func (o *Organism) LifeFraction() float64 {
	if o.MaxBioAge <= 0 {
		return 0
	}
	return o.BioAge / o.MaxBioAge
}

// Vitality returns 1.0 before SenescenceStartFrac (70% of MaxBioAge), then tapers smoothly to elderMinVitality.
func (o *Organism) Vitality() float64 {
	frac := o.LifeFraction()
	if frac <= SenescenceStartFrac {
		return 1.0
	}
	t := clamp((frac-SenescenceStartFrac)/(1.0-SenescenceStartFrac), 0, 1)
	return 1.0 - (1.0-elderMinVitality)*t
}

// Vulnerability returns incoming damage scaling (>1.0 for fragile juveniles and frail elders).
func (o *Organism) Vulnerability() float64 {
	return 1.0 + fragilityPenalty*(1.0-clamp(o.Maturity, 0, 1)) + fragilityPenalty*(1.0-o.Vitality())
}

// Niche returns this organism's derived ecological classification.
func (o *Organism) Niche() Niche {
	return ClassifyDiet(o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory)
}

// IsAdult reports whether the organism has completed juvenile growth.
func (o *Organism) IsAdult() bool { return o.Maturity >= 1.0 }

// Radius returns physical collision radius scaled smoothly by diet bulk, BodySize, and growth.
func (o *Organism) Radius() float64 {
	size := effectiveBodySize(o.Genome)
	dietScale := 1.0 + carrionRadiusBonus*o.Genome.Carrion + carnivoreRadiusBonus*o.Genome.Carnivory
	return BaseBodyRadius * dietScale * size * o.growthScale()
}

// NightVisionFloor returns this organism's minimum visual range fraction in full darkness.
// Predators and scavengers retain significantly stronger night vision than herbivores.
func (o *Organism) NightVisionFloor() float64 {
	return clamp(
		nightVisionFloor+carrionNightVisionBonus*o.Genome.Carrion+predatorNightVisionBonus*o.Genome.Carnivory,
		nightVisionFloor,
		1.0,
	)
}

// VisionRange computes effective visual distance using a fixed-budget optics trade-off
// scaled smoothly by ambient daylight and diet optics.
func (o *Organism) VisionRange(baseRange, daylight float64) float64 {
	angle := clamp(o.Genome.VisionAngle, minVisionAngleRad, 2*math.Pi)
	fovScale := clamp(math.Pow(math.Pi/angle, visionFOVExponent), visionRangeScaleMin, visionRangeScaleMax)
	nightFloor := o.NightVisionFloor()
	lightScale := nightFloor + (1.0-nightFloor)*clamp(daylight, 0, 1)
	dietVision := o.Genome.Herbivory + carrionVisionWeight*o.Genome.Carrion + carnivoreVisionWeight*o.Genome.Carnivory
	return baseRange * fovScale * lightScale * dietVision
}

// ScentRange returns night-proof carrion olfaction distance scaling super-linearly with Carrion.
func (o *Organism) ScentRange(baseRange float64) float64 {
	return baseRange * (baseScentFraction + carrionScentScale*math.Pow(o.Genome.Carrion, carrionScentExponent))
}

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
	return math.Pow(c, dietDigestionExponent) * corpseEfficiencyMax
}

// MeatEfficiency returns the fresh-meat digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) MeatEfficiency() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	return math.Pow(p, dietDigestionExponent) * meatEfficiencyMax
}

// BiteDamage returns peak attack damage ramping smoothly from 0 above DietZeroFloor, scaled by BodySize, growth, and vitality.
func (o *Organism) BiteDamage() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	return biteDamageMax * math.Pow(p, biteDamageExponent) * effectiveBodySize(o.Genome) * o.growthScale() * o.vitalityScale()
}

// CorpseEnergy returns the carcass energy dropped when this organism dies.
func (o *Organism) CorpseEnergy(killedByPredation bool) float64 {
	size := effectiveBodySize(o.Genome)
	if killedByPredation {
		return (predatedCorpseBase + predatedCorpsePerSize*size) * o.growthScale()
	}
	return (naturalCorpseBase + naturalCorpsePerSize*size) * o.growthScale()
}

// TorporDepth returns a smooth rest/hibernation depth in [0, 1] scaled by cover depth and stillness.
// Slowing below TorporRampStartSpeed smoothly deepens torpor until full depth at TorporFullSpeed.
func TorporDepth(speedRatio, coverFactor float64) float64 {
	cover := clamp(coverFactor, 0, 1)
	if cover <= 0 || speedRatio >= TorporRampStartSpeed {
		return 0
	}
	stillness := clamp((TorporRampStartSpeed-speedRatio)/(TorporRampStartSpeed-TorporFullSpeed), 0, 1)
	return cover * stillness
}

// HuddleWarmth maps distance-weighted nearby neighbor body mass to a smooth cold-reduction fraction in [0, HuddleWarmthMax).
func HuddleWarmth(huddleMass float64) float64 {
	if huddleMass <= 0 {
		return 0
	}
	return HuddleWarmthMax * (huddleMass / (huddleMass + HuddleWarmthHalfSat))
}

// Step evaluates the brain, updates locomotion/stamina/maturity/bite effort, applies metabolic wear, and returns (dx, dy).
// ambientCold is in [0, 1] (0 = hot summer noon, ~0.65 = freezing winter noon, 1 = freezing winter midnight).
// coverFactor is in [0, 1] (0 = exposed outside cover, ramping smoothly to 1 deeper inside cover).
// huddleWarmth is in [0, HuddleWarmthMax] (thermal savings from close social huddling).
func (o *Organism) Step(inputs [NumInputs]float64, maxSpeed float64, daylight, ambientCold, coverFactor, huddleWarmth float64) (dx, dy float64) {
	if o.AttackCooldown > 0 {
		o.AttackCooldown--
	}

	outputs := o.Brain.Step(inputs[:])
	thrust := clamp(outputs[OutputThrust], -1, 1)
	turn := clamp(outputs[OutputTurn], -1, 1)
	sprintOutput := clamp(outputs[OutputSprint], 0, 1)
	o.BiteEffort = clamp(outputs[OutputBite], 0, 1)

	size := effectiveBodySize(o.Genome)
	growth := o.growthScale()
	vitality := o.Vitality()
	perf := o.vitalityScale()

	dx, dy, speedRatio, sprintEnergy := o.stepLocomotionAndStamina(thrust, turn, sprintOutput, maxSpeed, size, growth, perf)
	cost, ageDrip := o.computeTickCostAndAging(size, growth, vitality, speedRatio, sprintEnergy, ambientCold, coverFactor, huddleWarmth)

	o.Energy -= cost
	o.EnergySpent += cost
	o.BioAge += cost + ageDrip
	o.Age++
	if o.Maturity < 1.0 {
		o.Maturity = math.Min(1.0, o.Maturity+MaturityPerTick)
	}

	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathStarvation
	} else if o.BioAge >= o.MaxBioAge {
		o.Alive = false
		o.DeathCause = DeathOldAge
	}
	return dx, dy
}

func (o *Organism) stepLocomotionAndStamina(thrust, turn, sprintOutput, baseMaxSpeed, size, growth, perf float64) (dx, dy, speedRatio, sprintEnergy float64) {
	dietSpeedMult := o.Genome.Herbivory + carrionSpeedWeight*o.Genome.Carrion + carnivoreSpeedWeight*o.Genome.Carnivory
	effectiveMaxSpeed := baseMaxSpeed * dietSpeedMult * growth * perf

	// Smooth continuous sprint effort scaled by forward thrust and available stamina.
	sprintIntent := sprintOutput * clamp(thrust, 0, 1)
	staminaAvail := clamp(o.Stamina/ExhaustionRecoverMin, 0, 1)
	sprintEffort := sprintIntent * staminaAvail
	o.Sprinting = sprintEffort > sprintingDisplayThreshold

	effectiveMaxSpeed *= 1.0 + (SprintSpeedMultiplier-1.0)*sprintEffort
	sprintEnergy = SprintEnergyCost * sprintEffort

	turnLimit := MaxTurnRate / math.Pow(size, bodySizeTurnExponent)
	o.Heading = wrapAngle(o.Heading + turn*turnLimit)

	targetSpeed := (thrust + 1.0) * 0.5 * effectiveMaxSpeed
	o.Speed = o.Speed*speedSmoothingPrev + targetSpeed*speedSmoothingTarget
	dx = math.Cos(o.Heading) * o.Speed
	dy = math.Sin(o.Heading) * o.Speed

	if effectiveMaxSpeed > 0 {
		speedRatio = o.Speed / effectiveMaxSpeed
	}

	restFrac := clamp((staminaRestSpeedCutoff-speedRatio)/staminaRestSpeedCutoff, 0, 1)
	restBoost := 1.0 + staminaRestRecoveryBonus*restFrac
	recovery := StaminaRecoveryRate * growth * perf * restBoost
	o.Stamina = clamp(o.Stamina+recovery*(1.0-sprintEffort)-SprintStaminaDrain*sprintEffort, 0, MaxStamina)

	return dx, dy, speedRatio, sprintEnergy
}

func (o *Organism) computeTickCostAndAging(size, growth, vitality, speedRatio, sprintEnergy, ambientCold, coverFactor, huddleWarmth float64) (cost, ageDrip float64) {
	fovFrac := clamp(o.Genome.VisionAngle/(2*math.Pi), minEyeFOVFraction, 1.0)
	brainCost := float64(o.Brain.NumHidden())*hiddenNeuronCost + float64(len(o.Brain.Connections))*connectionCost
	eyeCost := eyeCostFactor * fovFrac

	// Anatomical upkeep: convex in Carnivory so proto-predators aren't crushed before jaws mature.
	dietUpkeep := carrionUpkeepRate*o.Genome.Carrion +
		carnivoreUpkeepRate*math.Pow(o.Genome.Carnivory, carnivoreUpkeepExponent)
	sizeMetabScale := math.Pow(size, bodySizeMetabExponent) * growth
	senescenceWear := 1.0 + senescenceMetabPenalty*(1.0-vitality)
	metab := (o.Genome.Metabolism + dietUpkeep) * sizeMetabScale * senescenceWear

	// Smooth shelter discount and torpor ramp inside cover.
	cover := clamp(coverFactor, 0, 1)
	ageDrip = BioAgeTimeDrip
	metab *= 1.0 - cover*(1.0-SafeRestMetabolismFactor)
	if torpor := TorporDepth(speedRatio, cover); torpor > 0 {
		costScale := 1.0 - torpor*(1.0-TorporCostFactor)
		ageScale := 1.0 - torpor*(1.0-TorporAgingFactor)
		metab *= costScale
		brainCost *= costScale
		eyeCost *= costScale
		ageDrip *= ageScale
	}

	// Ambient cold drain scales smoothly with exposure (1 - cover) on cold nights and Winter days,
	// inversely with BodySize (Bergmann's rule), and is reduced by close social huddling warmth.
	coldStress := clamp((ambientCold-ColdStressStart)/(1.0-ColdStressStart), 0, 1)
	coldSens := coldSensBase + coldSensCarnivoryScale*math.Pow(o.Genome.Carnivory, coldSensCarnivoryExponent)
	sizeHeatLoss := math.Pow(size, -coldSizeHeatLossExponent)
	huddleShield := 1.0 - clamp(huddleWarmth, 0, HuddleWarmthMax)
	coldExposure := ColdExposureCostMax * coldSens * sizeHeatLoss * coldStress * (1.0 - cover) * huddleShield

	moveCost := movementCostFactor * speedRatio * speedRatio
	cost = metab + coldExposure + brainCost + eyeCost + sprintEnergy + moveCost
	return cost, ageDrip
}

// DrainEnergy saps energy (e.g. inside a danger zone) and kills the organism if energy runs out.
func (o *Organism) DrainEnergy(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Energy -= amount
	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathDanger
	}
}

// TakeBiteDamage removes energy from an attacked organism; returns (killed, actualDrained).
func (o *Organism) TakeBiteDamage(damage float64) (killed bool, drained float64) {
	if damage <= 0 || !o.Alive {
		return false, 0
	}
	if damage >= o.Energy {
		drained = o.Energy
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathPredation
		return true, drained
	}
	o.Energy -= damage
	return false, damage
}

// PayBiteCost applies the metabolic and stamina cost of attempting a bite scaled by effort in [0, 1].
func (o *Organism) PayBiteCost(effort float64) {
	eff := clamp(effort, 0, 1)
	energyCost := BiteEnergyCost * eff
	o.Energy = math.Max(0, o.Energy-energyCost)
	o.EnergySpent += energyCost
	o.BioAge += energyCost
	o.Stamina = math.Max(0, o.Stamina-BiteStaminaCost*eff)
	o.AttackCooldown = BiteCooldownTicks
	if o.Energy <= 0 {
		o.Alive = false
		o.DeathCause = DeathStarvation
	}
}

// Feed adds energy from consumed food, carcass, or prey, capped at MaxEnergy, and accelerates juvenile growth.
func (o *Organism) Feed(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Energy += amount
	if o.Energy > o.MaxEnergy {
		o.Energy = o.MaxEnergy
	}
	if o.Maturity < 1.0 {
		o.Maturity = math.Min(1.0, o.Maturity+MaturityPerMeal)
	}
	o.FoodEaten++
}

func (o *Organism) effectiveReproThreshold() float64 {
	return o.Genome.ReproductionThreshold * EnergyMultiplier(o.Genome)
}

// CanReproduceAsexual reports whether an adult organism can divide solo.
func (o *Organism) CanReproduceAsexual() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()
}

// CanInitiateMating reports whether an adult has enough energy to mate sexually (cheaper than solo cloning).
func (o *Organism) CanInitiateMating() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()*sexualInitiatorThresholdFrac
}

// CanBeMate reports whether an adult organism is healthy enough to contribute to a sexual mating.
func (o *Organism) CanBeMate() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()*sexualPartnerThresholdFrac
}

// Reproduce performs asexual reproduction, producing a juvenile child with a freshly zeroed Brain.
func (o *Organism) Reproduce(childID, childGenomeID uint64, x, y, baseMaxEnergy float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := o.Genome.Clone(childGenomeID)
	childGenome.Mutate(rng, NumInputs, NumOutputs, maxNeurons, allowRecurrent)

	childEnergy := o.Energy * asexualChildEnergyFrac
	o.Energy -= o.Energy * (asexualChildEnergyFrac + asexualOverheadFrac)
	o.Offspring++

	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*childHeadingJitterRad)
	return New(
		childID,
		o.ID,
		o.LineageID,
		o.Generation+1,
		x, y,
		childHeading,
		childEnergy,
		baseMaxEnergy,
		InitialJuvenileMaturity,
		childGenome,
	)
}

// ReproduceSexual recombines two compatible parents' genomes via Crossover + Mutate and spawns a juvenile child.
func (o *Organism) ReproduceSexual(mate *Organism, childID, childGenomeID uint64, x, y, baseMaxEnergy float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := genetics.Crossover(o.Genome, mate.Genome, childGenomeID, NumInputs, NumOutputs, allowRecurrent, rng)
	childGenome.Mutate(rng, NumInputs, NumOutputs, maxNeurons, allowRecurrent)

	energyFromA := o.Energy * sexualInitiatorChildFrac
	energyFromB := mate.Energy * sexualPartnerChildFrac
	o.Energy -= energyFromA + o.Energy*sexualInitiatorOverheadFrac
	mate.Energy -= energyFromB + mate.Energy*sexualPartnerOverheadFrac
	o.Offspring++
	mate.Offspring++

	gen := max(o.Generation, mate.Generation)
	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*childHeadingJitterRad)
	return New(
		childID,
		o.ID,
		o.LineageID,
		gen+1,
		x, y,
		childHeading,
		energyFromA+energyFromB,
		baseMaxEnergy,
		InitialJuvenileMaturity,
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
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
