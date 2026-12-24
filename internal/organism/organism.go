// Package organism models an insect/arthropod agent's body, senses, dormancy,
// movement, combat, energy budget, and reproduction.
//
// All biological traits vary smoothly along continuous genes (no hard-coded species
// castes or abrupt thresholds). The main per-tick entry point is Organism.Step;
// detailed physiology helpers live in biology.go.
package organism

import (
	"math"

	"github.com/tdinucci/primordial/internal/brain"
	"github.com/tdinucci/primordial/internal/genetics"
)

// Raw physical sensory input channel indices (31 total).
// Nothing is pre-classified as "food", "cover", or "predator" — the brain only receives
// raw compound-eye light (R/G/B), left/right antennae chemicals (A..E), and body sensations.
const (
	InputEyeRedStart   = 0  // 5 sectors (far-left .. far-right): red light intensity
	InputEyeGreenStart = 5  // 5 sectors (far-left .. far-right): green light intensity
	InputEyeBlueStart  = 10 // 5 sectors (far-left .. far-right): blue light intensity

	InputChemALeft  = 15 // Left antenna: chemical A (foliage volatiles)
	InputChemARight = 16 // Right antenna: chemical A
	InputChemBLeft  = 17 // Left antenna: chemical B (decay volatiles)
	InputChemBRight = 18 // Right antenna: chemical B
	InputChemCLeft  = 19 // Left antenna: chemical C (hazard fumes)
	InputChemCRight = 20 // Right antenna: chemical C
	InputChemDLeft  = 21 // Left antenna: chemical D (cuticular odor 1)
	InputChemDRight = 22 // Right antenna: chemical D
	InputChemELeft  = 23 // Left antenna: chemical E (cuticular odor 2)
	InputChemERight = 24 // Right antenna: chemical E

	InputEnergy      = 25 // Internal energy reserve [0..1]
	InputStamina     = 26 // Muscle stamina [0..1]
	InputLight       = 27 // Local ambient brightness [0..1] (dims at night and inside shade)
	InputTemperature = 28 // Felt ambient temperature [-1..+1] (warmer in shade/clusters)
	InputTouch       = 29 // Neutral tactile contact [0..1] (leaf litter, bark, bumps)
	InputPain        = 30 // Recent tissue damage [0..1] (bites or hazards)
	NumInputs        = 31
)

// Motor output channel indices (4 total).
const (
	OutputThrust = 0
	OutputTurn   = 1
	OutputSprint = 2
	OutputBite   = 3
	NumOutputs   = 4
)

// InputNames gives plain-English labels for the 31 raw physical sensory channels.
var InputNames = [NumInputs]string{
	// 0–4: Compound eye red channel across 5 sectors (left to right)
	"Eye Red far-left", "Eye Red left", "Eye Red ahead", "Eye Red right", "Eye Red far-right",
	// 5–9: Compound eye green channel across 5 sectors
	"Eye Green far-left", "Eye Green left", "Eye Green ahead", "Eye Green right", "Eye Green far-right",
	// 10–14: Compound eye blue channel across 5 sectors
	"Eye Blue far-left", "Eye Blue left", "Eye Blue ahead", "Eye Blue right", "Eye Blue far-right",
	// 15–24: Left & right antennae chemical receptors (5 unnamed volatiles)
	"Antenna L Chem A", "Antenna R Chem A",
	"Antenna L Chem B", "Antenna R Chem B",
	"Antenna L Chem C", "Antenna R Chem C",
	"Antenna L Chem D", "Antenna R Chem D",
	"Antenna L Chem E", "Antenna R Chem E",
	// 25–30: Internal and body sensations
	"Energy", "Stamina", "Light", "Temperature", "Touch", "Pain",
}

// OutputNames gives plain-English labels for the 4 motor/action channels in order.
var OutputNames = [NumOutputs]string{
	"Thrust",
	"Turn",
	"Sprint",
	"Bite",
}

// Core insect-biology tuning constants.
const (
	// Physical radii and interaction ranges.
	BaseBodyRadius = 1.0
	EatRadius      = 2.6
	AttackRadius   = 2.7
	MateRadius     = 9.0

	// Reproduction and emergent speciation bounds.
	MateGenomeDistance     = 0.36
	AsexualFallbackFullPop = 60  // Full asexual fallback at or below this niche population
	AsexualFallbackZeroPop = 140 // Smoothly tapers to 0% asexual cloning by this niche population

	// Locomotion.
	MaxTurnRate = 0.35

	// Metabolism, shelter, dormancy (summer quiescence -> winter diapause), and cold chill.
	DefaultMetabolism       = 0.24
	ShelterMetabolismFactor = 0.60  // Cover calms baseline metabolism by 40% even while awake
	DormancyStartSpeed      = 0.50  // Slowing below 50% speed inside cover initiates dormancy
	DormancyFullSpeed       = 0.05  // At or below 5% speed inside cover reaches max dormancy for current temp
	DormancyWarmCap         = 0.35  // Warm summer stillness in cover caps at shallow quiescence (ambush rest)
	DormancyEnterRate       = 0.015 // ~67 ticks to sink from awake (0) into deep winter diapause (1)
	DormancyWakeRate        = 0.04  // ~25 ticks to warm up and arouse back to fully awake (0)
	DormancyMetabFactor     = 0.12  // Full winter diapause basal metabolism multiplier (0.60 * 0.12 = 0.072x)
	DormancyNeuralFactor    = 0.25  // Full winter diapause brain & eye upkeep multiplier
	DormancyAgingFactor     = 0.15  // Slows chronological BioAge drip during deep diapause
	DormancySpeedPenalty    = 0.60  // Deep diapause reduces max speed by up to 60% until aroused
	DormancyBitePenalty     = 0.75  // Deep diapause cuts mandible bite power by up to 75%
	DormancyDeepThreshold   = 0.50  // Dormancy >= 0.50 counts as deep diapause and pauses reproduction
	ColdExposureCostMax     = 0.65
	ColdStressStart         = 0.18 // Ambient cold in [0, 1] below which exposed chill stress is 0
	ColdSpeedPenalty        = 0.30 // Ectotherm chill: exposed freezing cold slows movement by up to 30%
	ClusterWarmthMax        = 0.45 // Max exposed cold reduction from close social clustering
	ClusterWarmthHalfSat    = 3.0  // Distance-weighted neighbor mass for half-max cluster warmth

	// Rate-of-living aging and senescence.
	BaseBioAgeBudget    = 9500.0 // Calm daytime forager + nightly shelter rester lives ~32,000 ticks (~1 year)
	BioAgeTimeDrip      = 0.08
	SenescenceStartFrac = 0.70

	// Digestion and mandible combat.
	DietZeroFloor     = 0.05 // Smooth zero-start floor for digestion & bite power
	BiteMinEffort     = 0.05
	BiteCooldownTicks = 22
	BiteEnergyCost    = 0.25
	BiteStaminaCost   = 5.0

	// Stamina and sprinting.
	MaxStamina            = 100.0
	SprintSpeedMultiplier = 1.65
	SprintStaminaDrain    = 3.4
	SprintEnergyCost      = 0.32
	StaminaRecoveryRate   = 1.25
	ExhaustionRecoverMin  = 18.0

	// Nymph maturation (0.45 -> 1.0 adult).
	InitialNymphMaturity = 0.45
	MaturityPerTick      = 0.0028
	MaturityPerMeal      = 0.14

	// Hazard drain.
	DangerDrainPerTick = 3.0
)

// Niche is a derived ecological label computed purely from an organism's continuous diet genes.
// It is used only for metrics, logging, and UI display — never as a biological caste.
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

// DeathCause records why an organism died.
type DeathCause uint8

const (
	DeathNone DeathCause = iota
	DeathStarvation
	DeathOldAge
	DeathDanger
	DeathPredation
)

// Environment holds the local physical conditions experienced by an insect on a single tick.
type Environment struct {
	MaxSpeed      float64 // World base speed limit
	Daylight      float64 // [0..1] 0 = midnight, 1 = noon
	AmbientCold   float64 // [0..1] 0 = hot Summer noon, ~0.65 = freezing Winter noon, 1 = Winter midnight
	CoverFactor   float64 // [0..1] 0 = exposed, ramping to 1 deep inside leaf litter/bark/burrows
	ClusterWarmth float64 // [0..ClusterWarmthMax] exposed-cold savings from close neighbors
}

// Organism represents an evolving insect/arthropod agent with continuous diet and morphology genes.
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
	Dormancy       float64 // [0..1] 0 = awake, ~0.35 = warm summer quiescence, 1.0 = deep winter diapause
	Pain           float64 // [0..1] recent tissue damage signal (decays over a few ticks)
	BiteEffort     float64 // Continuous mandible bite intensity in [0, 1] from motor output 3
	Maturity       float64 // [0.45..1.0]; nymph -> adult (must reach 1.0 to reproduce)
	Age            uint64
	AttackCooldown uint16

	FoodEaten  uint32
	Offspring  uint32
	Alive      bool
	DeathCause DeathCause

	Genome genetics.Genome
	Brain  *brain.Brain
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
		Maturity:   clamp(maturity, InitialNymphMaturity, 1.0),
		Alive:      energy > 0,
		Genome:     genome,
		Brain:      brain.NewFromGenome(genome, NumInputs, NumOutputs),
	}
}

// Step runs one tick of brain evaluation, movement, dormancy, energy burn, and aging,
// returning the displacement (dx, dy) to apply in the world.
func (o *Organism) Step(inputs [NumInputs]float64, env Environment) (dx, dy float64) {
	if o.AttackCooldown > 0 {
		o.AttackCooldown--
	}

	// 1. Evaluate neural brain into 4 continuous motor outputs.
	outputs := o.Brain.Step(inputs[:])
	thrust := clamp(outputs[OutputThrust], -1, 1)
	turn := clamp(outputs[OutputTurn], -1, 1)
	sprintOutput := clamp(outputs[OutputSprint], 0, 1)
	o.BiteEffort = clamp(outputs[OutputBite], 0, 1)

	// Fade previous tick's pain sensation so the brain feels acute damage for a few ticks.
	o.Pain *= painDecayFactor
	if o.Pain < painClearFloor {
		o.Pain = 0
	}

	// 2. Move, update stamina, and gradually shift dormancy depth.
	dx, dy, speedRatio, sprintEnergy := o.moveAndUpdateStamina(thrust, turn, sprintOutput, env)
	o.updateDormancy(speedRatio, env.CoverFactor, env.AmbientCold)

	// 3. Apply metabolic energy cost, rate-of-living aging, and nymph maturation.
	cost, ageDrip := o.tickEnergyAndAging(speedRatio, sprintEnergy, env)
	o.Energy -= cost
	o.EnergySpent += cost
	o.BioAge += cost + ageDrip
	o.Age++
	if o.Maturity < 1.0 {
		o.Maturity = math.Min(1.0, o.Maturity+MaturityPerTick)
	}

	// 4. Check for starvation or old-age death.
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
