// Package organism models a minimal evolving agent's body, senses, movement,
// combat, energy budget, rate-of-living aging, and asexual reproduction.
//
// All biological traits vary smoothly along continuous genes (no hard-coded species
// castes, stamina/sprint splits, or stateful dormancy machines).
package organism

import (
	"github.com/tdinucci/primordial/internal/brain"
	"github.com/tdinucci/primordial/internal/genetics"
)

// Raw physical sensory input channel indices (23 total).
// Nothing is pre-classified as "food", "cover", or "predator" — the brain only receives
// raw compound-eye light (R/G/B across 4 sectors: 2 per eye, dimmed by night/shade),
// left/right antennae chemicals (A..D), and 3 body sensations.
const (
	InputEyeRedStart   = 0 // 4 sectors (L-outer, L-inner, R-inner, R-outer): red light intensity
	InputEyeGreenStart = 4 // 4 sectors (L-outer, L-inner, R-inner, R-outer): green light intensity
	InputEyeBlueStart  = 8 // 4 sectors (L-outer, L-inner, R-inner, R-outer): blue light intensity

	InputChemALeft  = 12 // Left antenna: chemical A (foliage volatiles)
	InputChemARight = 13 // Right antenna: chemical A
	InputChemBLeft  = 14 // Left antenna: chemical B (decay volatiles)
	InputChemBRight = 15 // Right antenna: chemical B
	InputChemCLeft  = 16 // Left antenna: chemical C (passive body odor 1)
	InputChemCRight = 17 // Right antenna: chemical C
	InputChemDLeft  = 18 // Left antenna: chemical D (passive body odor 2)
	InputChemDRight = 19 // Right antenna: chemical D

	InputEnergy      = 20 // Internal energy reserve [0..1]
	InputTemperature = 21 // Felt ambient temperature [-1..+1] (warmer in cover/clusters)
	InputPain        = 22 // Recent tissue damage [0..1] (bites or hazards)
	NumInputs        = 23
)

// Motor output channel indices (3 total).
const (
	OutputMove = 0 // [-1..+1]: -1 = stop/rest, +1 = full speed (convex energy cost)
	OutputTurn = 1 // [-1..+1]: -1 = turn left (CCW), +1 = turn right (CW)
	OutputBite = 2 // [0..+1]: continuous mandible bite effort
	NumOutputs = 3
)

// InputNames gives plain-English labels for the 23 raw physical sensory channels.
var InputNames = [NumInputs]string{
	"Eye Red L-outer", "Eye Red L-inner", "Eye Red R-inner", "Eye Red R-outer",
	"Eye Green L-outer", "Eye Green L-inner", "Eye Green R-inner", "Eye Green R-outer",
	"Eye Blue L-outer", "Eye Blue L-inner", "Eye Blue R-inner", "Eye Blue R-outer",
	"Antenna L Chem A", "Antenna R Chem A",
	"Antenna L Chem B", "Antenna R Chem B",
	"Antenna L Chem C", "Antenna R Chem C",
	"Antenna L Chem D", "Antenna R Chem D",
	"Energy", "Temperature", "Pain",
}

// OutputNames gives plain-English labels for the 3 motor/action channels in order.
var OutputNames = [NumOutputs]string{
	"Move",
	"Turn",
	"Bite",
}

// Core organism biology tuning constants.
const (
	// Physical radii and interaction ranges.
	BaseBodyRadius = 1.0
	EatRadius      = 2.6
	AttackRadius   = 2.7

	// Locomotion.
	MaxTurnRate = 0.35

	// Metabolism, shelter, stateless rest conservation, and cold chill.
	DefaultMetabolism       = 0.24
	ShelterMetabolismFactor = 0.60 // Cover calms baseline metabolism by 40%
	CoverColdShieldMax      = 0.70 // Cover shields 70% of ambient cold (residual chill rewards huddling even inside cover)
	RestSpeedCutoff         = 0.40 // Slowing below 40% speed inside cover smoothly conserves energy
	RestMetabFactor         = 0.12 // Full stillness in cover reduces basal metabolism (0.60 * 0.12 = 0.072x)
	RestNeuralFactor        = 0.25 // Full stillness in cover reduces brain & eye upkeep
	RestAgingFactor         = 0.15 // Full stillness in cover slows chronological BioAge drip
	RestColdFactor          = 0.05 // Full stillness/tucking deep inside cover sheds 95% of residual cold
	ColdExposureCostMax     = 0.26
	ColdSpeedPenalty        = 0.30 // Ectotherm chill: exposed freezing cold slows movement by up to 30%
	ColdStressStart         = 0.18 // Ambient cold in [0, 1] below which exposed chill stress is 0
	NightLightFloor         = 0.12 // Faint moonlight/starlight floor at midnight (88% dimmer than noon)
	ClusterWarmthMax        = 0.65 // Max cold reduction from close social clustering
	ClusterWarmthHalfSat    = 1.5  // Distance-weighted neighbor mass for half-max cluster warmth

	// Rate-of-living aging.
	BaseBioAgeBudget = 9500.0
	BioAgeTimeDrip   = 0.08

	// Digestion and mandible combat.
	DietZeroFloor          = 0.05 // Smooth zero-start floor for digestion & bite power
	BiteMinEffort          = 0.05
	BiteCooldownTicks      = 22
	BiteWhiffCooldownTicks = 7
	BiteEnergyCost         = 0.35
	BiteWhiffCostFrac      = 0.25

	// Hazard drain and carcass-exposure illness.
	DangerDrainPerTick    = 3.0
	CorpseExposureRadius  = 4.5
	CorpseProximityLoad   = 0.008
	CorpseEatLoad         = 0.18
	IllnessSickThreshold  = 0.15
	IllnessEnergyDrainMax = 0.28
	IllnessSpeedPenalty   = 0.35
	IllnessPainScale      = 0.40
	IllnessRecoveryRate   = 0.0028
	IllnessClearFloor     = 0.005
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
	DeathIllness
)

// Environment holds the local physical conditions experienced by an organism on a single tick.
type Environment struct {
	MaxSpeed      float64 // World base speed limit
	Daylight      float64 // [0..1] 0 = midnight, 1 = noon
	AmbientCold   float64 // [0..1] 0 = hot Summer noon, ~0.65 = freezing Winter noon, 1 = Winter midnight
	CoverFactor   float64 // [0..1] 0 = exposed, ramping to 1 inside cover
	ClusterWarmth float64 // [0..ClusterWarmthMax] exposed-cold savings from close neighbors
}

// Organism represents a minimal evolving agent with continuous genes and a recurrent neural brain.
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
	Pain           float64 // [0..1] recent tissue damage signal (decays over a few ticks)
	Illness        float64 // [0..1] continuous sickness intensity from rotting carcass exposure
	BiteEffort     float64 // Continuous mandible bite intensity in [0, 1] from motor output 2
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
func New(id, parentID, lineageID uint64, generation uint32, x, y, heading, energy, baseMaxEnergy float64, genome genetics.Genome) *Organism {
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
		Alive:      energy > 0,
		Genome:     genome,
		Brain:      brain.NewFromGenome(genome, NumInputs, NumOutputs),
	}
}

// Step runs one tick of brain evaluation, movement, energy burn, and aging,
// returning the displacement (dx, dy) to apply in the world.
func (o *Organism) Step(inputs [NumInputs]float64, env Environment) (dx, dy float64) {
	if o.AttackCooldown > 0 {
		o.AttackCooldown--
	}

	// 1. Evaluate neural brain into 3 continuous motor outputs.
	outputs := o.Brain.Step(inputs[:])
	move := clamp(outputs[OutputMove], -1, 1)
	turn := clamp(outputs[OutputTurn], -1, 1)
	o.BiteEffort = clamp(outputs[OutputBite], 0, 1)

	// Fade previous tick's pain sensation so the brain feels acute damage for a few ticks.
	o.Pain *= painDecayFactor
	if o.Pain < painClearFloor {
		o.Pain = 0
	}

	// 2. Move smoothly with convex energy trade-off (no separate sprint/stamina state).
	dx, dy, speedRatio := o.move(move, turn, env)

	// 3. Apply metabolic energy cost and rate-of-living aging.
	cost, ageDrip := o.tickEnergyAndAging(speedRatio, env)
	o.Energy -= cost
	o.EnergySpent += cost
	o.BioAge += cost + ageDrip
	o.Age++

	// 4. Check for starvation, illness, or old-age death.
	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		if o.Illness >= IllnessSickThreshold {
			o.DeathCause = DeathIllness
		} else {
			o.DeathCause = DeathStarvation
		}
	} else if o.BioAge >= o.MaxBioAge {
		o.Alive = false
		o.DeathCause = DeathOldAge
	}
	return dx, dy
}
