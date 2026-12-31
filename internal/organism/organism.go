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

// Raw physical sensory input channel indices (28 total).
// Nothing is pre-classified as "food", "cover", or "predator" — the brain only receives
// raw compound-eye light (R/G/B across 4 sectors: 2 per eye, dimmed by night/shade),
// left/right antennae chemicals (A..E), energy, felt temperature, and 4-quadrant directional pain.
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
	InputChemELeft  = 20 // Left antenna: chemical E (damp subterranean earth/burrow volatiles)
	InputChemERight = 21 // Right antenna: chemical E

	InputEnergy         = 22 // Internal energy reserve [0..1]
	InputTemperature    = 23 // Felt ambient temperature [-1..+1] (warmer in cover/clusters)
	InputPainFrontLeft  = 24 // Acute nociception [0..1]: front-left body quadrant
	InputPainFrontRight = 25 // Acute nociception [0..1]: front-right body quadrant
	InputPainRearLeft   = 26 // Acute nociception [0..1]: rear-left body quadrant
	InputPainRearRight  = 27 // Acute nociception [0..1]: rear-right body quadrant
	NumInputs           = 28
)

// Body quadrant indices for directional nociception (matching InputPainFrontLeft..InputPainRearRight).
const (
	PainQuadFrontLeft  = 0
	PainQuadFrontRight = 1
	PainQuadRearLeft   = 2
	PainQuadRearRight  = 3
	NumPainQuadrants   = 4
)

// Motor output channel indices (3 total).
const (
	OutputMove = 0 // [-1..+1]: -1 = stop/rest, +1 = full speed (convex energy cost)
	OutputTurn = 1 // [-1..+1]: -1 = turn left (CCW), +1 = turn right (CW)
	OutputBite = 2 // [0..+1]: continuous mouth/mandible bite effort (grazing, scavenging, and predation)
	NumOutputs = 3
)

// InputNames gives plain-English labels for the 28 raw physical sensory channels.
var InputNames = [NumInputs]string{
	"Eye Red L-outer", "Eye Red L-inner", "Eye Red R-inner", "Eye Red R-outer",
	"Eye Green L-outer", "Eye Green L-inner", "Eye Green R-inner", "Eye Green R-outer",
	"Eye Blue L-outer", "Eye Blue L-inner", "Eye Blue R-inner", "Eye Blue R-outer",
	"Antenna L Chem A", "Antenna R Chem A",
	"Antenna L Chem B", "Antenna R Chem B",
	"Antenna L Chem C", "Antenna R Chem C",
	"Antenna L Chem D", "Antenna R Chem D",
	"Antenna L Chem E", "Antenna R Chem E",
	"Energy", "Temperature",
	"Pain Front-L", "Pain Front-R", "Pain Rear-L", "Pain Rear-R",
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

	// Metabolism, cover shelter, cold chill, and social clustering.
	DefaultMetabolism           = 0.030
	ShelterMetabolismFactor     = 0.55 // Moving inside cover calms baseline metabolism by 45%
	ShelterRestMetabolismFactor = 0.20 // Resting motionless deep inside a burrow calms baseline metabolism by 80% (torpor)
	CoverColdShieldMax          = 0.85 // Underground burrow shields 85% of ambient cold
	ColdExposureCostMax         = 0.060
	ColdSpeedPenalty            = 0.25 // Ectotherm chill: exposed freezing cold slows movement by up to 25%
	ColdStressStart             = 0.18 // Ambient cold in [0, 1] below which exposed chill stress is 0
	NightLightFloor             = 0.25 // Faint moonlight/starlight floor at midnight (25% visual range)
	ClusterWarmthMax            = 0.65 // Max cold reduction from close social clustering
	ClusterWarmthHalfSat        = 1.5  // Distance-weighted neighbor mass for half-max cluster warmth

	// Rate-of-living aging and maturation (no hard chronological age cap:
	// how long an organism lives depends directly on how wisely it spends energy).
	BaseBioAge  = 1900.0 // Lifetime metabolic-wear budget at BodySize=1.0 (scales with BodySize^0.55)
	MinReproAge = 1200   // Juvenile maturation period (~3 days) before an organism can divide

	// Digestion and mandible combat.
	DietZeroFloor          = 0.05 // Smooth zero-start floor for digestion & bite power
	BiteMinEffort          = 0.05
	BiteCooldownTicks      = 24
	BiteWhiffCooldownTicks = 0     // Empty-air grazing/chomping pays energy without locking out prey contact
	BiteEnergyCost         = 0.10
	BiteWhiffCostFrac      = 0.03  // Per-tick empty-air jaw burn (~same average drain as 0.25 every 10t)
	GrazeBiteEnergyCost    = 0.002 // Base mouth/jaw muscular cost per tick at effort=1.0, BodySize=1.0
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
	DeathPredation
)

// Environment holds the local physical conditions experienced by an organism on a single tick.
type Environment struct {
	MaxSpeed      float64 // World base speed limit
	Daylight      float64 // [0..1] 0 = midnight, 1 = noon
	AmbientCold   float64 // [0..1] 0 = hot Summer noon, ~0.65 = freezing Winter noon, 1 = Winter midnight
	CoverFactor   float64 // [0..1] 0 = exposed, ramping to 1 inside cover
	ClusterWarmth float64 // [0..ClusterWarmthMax] exposed-cold savings from close neighbors
	DecayScent    float64 // [0..1] local ChemDecay concentration from nearby rotting carcasses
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
	PrevEnergy     float64                   // Energy at end of previous turn (after reproduction), so delta captures meals, burn, AND incoming bites
	AvgEnergyDelta float64                   // Slow EMA baseline of per-tick energy delta; subtracted from delta to form dopamine-like reward prediction error (RPE)
	Pain           [NumPainQuadrants]float64 // [0..1] directional nociception (FL, FR, RL, RR; decays smoothly)
	AcutePain      float64                   // New nociceptive injury accumulated since last plasticity tick (cleared on read)
	BiteEffort     float64                   // Continuous mandible bite intensity in [0, 1] from motor output 2
	Age            uint64
	BioAge         float64 // Cumulative metabolic energy wear (rate-of-living aging)
	MaxBioAge      float64 // Lifetime metabolic wear budget scaled by BodySize
	AttackCooldown uint16

	FoodEaten        uint32
	Offspring        uint32
	Alive            bool
	DeathCause       DeathCause
	KillBiomassTaken float64 // Structural biomass already torn off on a lethal bite (deducted from dropped carcass)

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

	// Fade previous tick's directional pain sensations (~12-15 ticks so turns/escapes can finish).
	for q := range o.Pain {
		o.Pain[q] *= painDecayFactor
		if o.Pain[q] < painClearFloor {
			o.Pain[q] = 0
		}
	}

	// 2. Move smoothly with convex energy trade-off (no separate sprint/stamina state).
	dx, dy, speedRatio := o.move(move, turn, env)

	// 3. Apply metabolic energy cost (including local decay toxicity) and rate-of-living aging.
	cost := o.tickEnergyCost(speedRatio, env)
	if toxinPain := o.decayToxinPain(env.DecayScent); toxinPain > 0 {
		o.AddUniformPain(toxinPain)
	}
	o.Energy -= cost
	o.BioAge += cost
	o.Age++

	// 4. Check for starvation or old-age death.
	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathStarvation
	} else if o.MaxBioAge > 0 && o.BioAge >= o.MaxBioAge {
		o.Alive = false
		o.DeathCause = DeathOldAge
	}
	return dx, dy
}
