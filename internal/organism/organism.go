package organism

import (
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/brain"
	"github.com/tdinucci/primordial/internal/genetics"
)

const (
	NumInputs  = 24
	NumOutputs = 4

	BaseBodyRadius   = 1.0
	EatRadius        = 2.6
	AttackRadius     = 2.7
	MateRadius       = 9.0
	MateDietDistance = 0.28
	MaxTurnRate      = 0.35

	DefaultMetabolism        = 0.24
	CaveRestMetabolismFactor = 0.22
	NightColdCostMax         = 0.55

	DietEatMinThreshold    = 0.10
	CarnivoryBiteThreshold = 0.12
	BiteCooldownTicks      = 22
	BiteEnergyCost         = 0.25
	BiteStaminaCost        = 5.0
	RefugeBulkLimit        = 1.24

	MaxStamina            = 100.0
	SprintSpeedMultiplier = 1.65
	SprintStaminaDrain    = 3.4
	SprintEnergyCost      = 0.32
	StaminaRecoveryRate   = 1.25
	ExhaustionRecoverMin  = 18.0

	InitialJuvenileMaturity = 0.45
	MaturityPerTick         = 0.0028
	MaturityPerMeal         = 0.14

	DangerDrainPerTick  = 3.0
	hiddenNeuronCost    = 0.004
	connectionCost      = 0.001
	eyeCostFactor       = 0.06
	movementCostFactor  = 0.22
	reproEnergyFraction = 0.45
	reproOverhead       = 0.05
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
	const specialist = 0.55
	if herbivory >= specialist && herbivory >= carrion && herbivory >= carnivory {
		return NicheHerbivore
	}
	if carrion >= specialist && carrion >= herbivory && carrion >= carnivory {
		return NicheScavenger
	}
	if carnivory >= specialist && carnivory >= herbivory && carnivory >= carrion {
		return NichePredator
	}
	return NicheOmnivore
}

// InputNames describes the 24 role-neutral sensory channels in order:
// 0..4: plant proximity across 5 eye sectors (L2, L1, C, R1, R2)
// 5..9: corpse / scent proximity across 5 eye sectors (night-proof scent scales with Carrion)
// 10..14: other organism signal across 5 eye sectors (+ edible/neutral, - dangerous carnivore)
// 15..19: shelter(+) / danger(-) zone across 5 eye sectors
// 20..23: energy, stamina, daylight, tactile zone feel
var InputNames = [NumInputs]string{
	"plt_L2", "plt_L1", "plt_C", "plt_R1", "plt_R2",
	"crp_L2", "crp_L1", "crp_C", "crp_R1", "crp_R2",
	"org_L2", "org_L1", "org_C", "org_R1", "org_R2",
	"env_L2", "env_L1", "env_C", "env_R1", "env_R2",
	"energy", "stamina", "daylight", "zone_feel",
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
	Stamina        float64
	Exhausted      bool
	Sprinting      bool
	WantBite       bool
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

// EnergyMultiplier smoothly scales energy storage capacity from continuous diet affinities.
func EnergyMultiplier(g genetics.Genome) float64 {
	return 1.0*g.Herbivory + 1.18*g.Carrion + 1.65*g.Carnivory
}

// MaxEnergyForGenome calculates adult energy capacity from baseMaxEnergy, BodySize, and diet.
func MaxEnergyForGenome(baseMaxEnergy float64, g genetics.Genome) float64 {
	size := g.BodySize
	if size <= 0 {
		size = 1.0
	}
	return baseMaxEnergy * math.Pow(size, 1.3) * EnergyMultiplier(g)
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
		Stamina:    MaxStamina,
		Maturity:   clamp(maturity, InitialJuvenileMaturity, 1.0),
		Alive:      energy > 0,
		Genome:     genome,
		Brain:      brain.NewFromGenome(genome, NumInputs, NumOutputs),
	}
}

// Niche returns this organism's derived ecological classification.
func (o *Organism) Niche() Niche {
	return ClassifyDiet(o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory)
}

// IsAdult reports whether the organism has completed juvenile growth.
func (o *Organism) IsAdult() bool { return o.Maturity >= 1.0 }

// Radius returns physical collision radius scaled smoothly by diet bulk, BodySize, and Maturity.
func (o *Organism) Radius() float64 {
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	dietScale := 1.0 + 0.10*o.Genome.Carrion + 0.35*o.Genome.Carnivory
	growth := 0.55 + 0.45*o.Maturity
	return BaseBodyRadius * dietScale * size * growth
}

// RefugeBulk returns effective bulk for fitting into small hiding spots.
// Heavy carnivores and large adults cannot squeeze in; small herbivores and juveniles can.
func (o *Organism) RefugeBulk() float64 {
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	growth := 0.68 + 0.32*o.Maturity
	return size * growth * (1.0 + 0.48*o.Genome.Carnivory)
}

// CanEnterRefuge reports whether the organism is small/light enough to shelter in hiding spots.
func (o *Organism) CanEnterRefuge() bool {
	return o.RefugeBulk() <= RefugeBulkLimit
}

// VisionRange computes effective visual distance using a fixed-budget optics trade-off
// (r ~ 1 / angle^0.58) scaled smoothly by ambient daylight and diet optics.
func (o *Organism) VisionRange(baseRange, daylight float64) float64 {
	angle := clamp(o.Genome.VisionAngle, 0.35, 2*math.Pi)
	scale := clamp(math.Pow(math.Pi/angle, 0.58), 0.60, 2.20)
	lightScale := 0.08 + 0.92*clamp(daylight, 0, 1)
	dietVision := 1.0*o.Genome.Herbivory + 1.15*o.Genome.Carrion + 1.14*o.Genome.Carnivory
	return baseRange * scale * lightScale * dietVision
}

// ScentRange returns night-proof carrion olfaction distance scaling super-linearly with Carrion.
func (o *Organism) ScentRange(baseRange float64) float64 {
	return baseRange * (0.12 + 1.55*math.Pow(o.Genome.Carrion, 1.15))
}

// PlantEfficiency returns the plant digestion multiplier (diminishing gains near 1.0 keep niches open).
func (o *Organism) PlantEfficiency() float64 {
	return math.Pow(o.Genome.Herbivory, 1.22) * 1.06
}

// CorpseEfficiency returns the corpse digestion multiplier (energy-dense meat rewards opportunistic scavenging).
func (o *Organism) CorpseEfficiency() float64 {
	return math.Pow(o.Genome.Carrion, 1.15) * 1.45
}

// MeatEfficiency returns the fresh-meat digestion multiplier.
func (o *Organism) MeatEfficiency() float64 {
	return math.Pow(o.Genome.Carnivory, 1.18) * 1.35
}

// BiteDamage returns attack damage scaled by Carnivory^1.45, BodySize, and juvenile growth.
func (o *Organism) BiteDamage() float64 {
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	growth := 0.65 + 0.35*o.Maturity
	return (16.0 + 100.0*math.Pow(o.Genome.Carnivory, 1.45)) * size * growth
}

// CorpseEnergy returns the carcass energy dropped when this organism dies.
func (o *Organism) CorpseEnergy(killedByPredation bool) float64 {
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	growth := 0.65 + 0.35*o.Maturity
	if killedByPredation {
		return (18.0 + 10.0*size) * growth
	}
	return (24.0 + 18.0*size) * growth
}

// Step evaluates the brain, updates heading/speed/stamina/maturity/bite intent, applies metabolic burn, and returns (dx, dy).
func (o *Organism) Step(inputs [NumInputs]float64, maxSpeed float64, maxAge uint64, daylight, seasonCold float64, inCave bool) (dx, dy float64) {
	if o.AttackCooldown > 0 {
		o.AttackCooldown--
	}

	speedMult := 1.0*o.Genome.Herbivory + 1.06*o.Genome.Carrion + 1.15*o.Genome.Carnivory
	maxSpeed *= speedMult

	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	maxSpeed *= 0.78 + 0.22*o.Maturity
	turnLimit := MaxTurnRate / math.Pow(size, 0.35)

	outputs := o.Brain.Step(inputs[:])

	thrust := clamp(outputs[0], -1, 1)
	turn := clamp(outputs[1], -1, 1)
	wantSprint := outputs[2] > 0.25 && thrust > 0.0
	o.WantBite = outputs[3] > 0.15

	if o.Exhausted && o.Stamina >= ExhaustionRecoverMin {
		o.Exhausted = false
	}

	sprintEnergy := 0.0
	if wantSprint && !o.Exhausted && o.Stamina > 0 {
		o.Sprinting = true
		o.Stamina -= SprintStaminaDrain
		if o.Stamina <= 0 {
			o.Stamina = 0
			o.Exhausted = true
			o.Sprinting = false
		} else {
			maxSpeed *= SprintSpeedMultiplier
			sprintEnergy = SprintEnergyCost
		}
	} else {
		o.Sprinting = false
		rec := StaminaRecoveryRate
		if thrust < 0.2 {
			rec *= 1.4
		}
		o.Stamina = math.Min(MaxStamina, o.Stamina+rec)
	}

	o.Heading = wrapAngle(o.Heading + turn*turnLimit)

	targetSpeed := (thrust + 1.0) * 0.5 * maxSpeed
	o.Speed = o.Speed*0.6 + targetSpeed*0.4

	dx = math.Cos(o.Heading) * o.Speed
	dy = math.Sin(o.Heading) * o.Speed

	speedRatio := 0.0
	if maxSpeed > 0 {
		speedRatio = o.Speed / maxSpeed
	}
	fovFrac := clamp(o.Genome.VisionAngle/(2*math.Pi), 0.05, 1.0)
	brainCost := float64(o.Brain.NumHidden())*hiddenNeuronCost + float64(len(o.Brain.Connections))*connectionCost

	// Anatomical upkeep: convex in Carnivory so proto-predators aren't crushed before jaws mature.
	dietUpkeep := 0.008*o.Genome.Carrion + 0.09*math.Pow(o.Genome.Carnivory, 1.85)

	sizeMetabScale := math.Pow(size, 1.35) * (0.65 + 0.35*o.Maturity)
	metab := (o.Genome.Metabolism + dietUpkeep) * sizeMetabScale
	nightExposure := 0.0
	if inCave {
		metab *= CaveRestMetabolismFactor
	} else {
		// Higher carnivory/muscle mass feels nocturnal cold more steeply, giving caves natural value.
		coldSens := 0.15 + 0.85*math.Pow(o.Genome.Carnivory, 1.65)
		nightExposure = NightColdCostMax * coldSens * seasonCold * clamp(1.0-daylight, 0, 1)
	}

	cost := metab + nightExposure + brainCost + eyeCostFactor*fovFrac + sprintEnergy + movementCostFactor*speedRatio*speedRatio

	o.Energy -= cost
	o.Age++
	if o.Maturity < 1.0 {
		o.Maturity = math.Min(1.0, o.Maturity+MaturityPerTick)
	}

	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathStarvation
	} else if o.Age >= maxAge {
		o.Alive = false
		o.DeathCause = DeathOldAge
	}
	return dx, dy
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

// PayBiteCost applies the metabolic and stamina cost of attempting a bite.
func (o *Organism) PayBiteCost() {
	o.Energy = math.Max(0, o.Energy-BiteEnergyCost)
	o.Stamina = math.Max(0, o.Stamina-BiteStaminaCost)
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

// effectiveReproThreshold scales base Genome.ReproductionThreshold smoothly with diet energy capacity.
func (o *Organism) effectiveReproThreshold() float64 {
	return o.Genome.ReproductionThreshold * EnergyMultiplier(o.Genome)
}

// CanReproduceAsexual reports whether an adult organism can divide solo.
func (o *Organism) CanReproduceAsexual() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()
}

// CanInitiateMating reports whether an adult has enough energy to mate sexually (cheaper than solo cloning).
func (o *Organism) CanInitiateMating() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()*0.85
}

// CanBeMate reports whether an adult organism is healthy enough to contribute to a sexual mating.
func (o *Organism) CanBeMate() bool {
	return o.Alive && o.IsAdult() && o.Energy >= o.effectiveReproThreshold()*0.55
}

// Reproduce performs asexual reproduction, producing a juvenile child with a freshly zeroed Brain.
func (o *Organism) Reproduce(childID, childGenomeID uint64, x, y, baseMaxEnergy float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := o.Genome.Clone(childGenomeID)
	childGenome.Mutate(rng, NumInputs, NumOutputs, maxNeurons, allowRecurrent)

	childEnergy := o.Energy * reproEnergyFraction
	o.Energy -= o.Energy * (reproEnergyFraction + reproOverhead)
	o.Offspring++

	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*0.6)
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

	eA := o.Energy * 0.28
	eB := mate.Energy * 0.22
	o.Energy -= eA + o.Energy*0.03
	mate.Energy -= eB + mate.Energy*0.02
	o.Offspring++
	mate.Offspring++

	gen := o.Generation
	if mate.Generation > gen {
		gen = mate.Generation
	}

	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*0.6)
	return New(
		childID,
		o.ID,
		o.LineageID,
		gen+1,
		x, y,
		childHeading,
		eA+eB,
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
