package organism

import (
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/brain"
	"github.com/tdinucci/primordial/internal/genetics"
)

const (
	NumInputs  = 11
	NumOutputs = 2

	BodyRadius      = 1.0
	ScavengerRadius = 1.1
	PredatorRadius  = 1.35
	EatRadius       = 2.5
	AttackRadius    = 2.45
	MaxTurnRate     = 0.35

	DefaultMetabolism         = 0.28
	PredatorMetabolism        = 0.36
	PredatorSpeedMultiplier   = 1.12
	PredatorVisionMultiplier  = 1.15
	PredatorEnergyMultiplier  = 1.80
	PredationEnergy           = 62.0
	PredationCooldownTicks    = 26
	CaveRestMetabolismFactor  = 0.12
	PredatorNightColdCost     = 0.55

	ScavengerMetabolism       = 0.22
	ScavengerSpeedMultiplier  = 1.04
	ScavengerVisionMultiplier = 1.20
	ScavengerEnergyMultiplier = 1.20

	DangerDrainPerTick  = 3.0
	PreyCorpseEnergy    = 24.0
	PredCorpseEnergy    = 36.0
	KillScrapEnergy     = 16.0
	hiddenNeuronCost    = 0.004
	connectionCost      = 0.001
	eyeCostFactor       = 0.06
	movementCostFactor  = 0.24
	reproEnergyFraction = 0.45
	reproOverhead       = 0.05
)

// Role classifies an organism's trophic niche.
type Role uint8

const (
	RolePrey Role = iota
	RolePredator
	RoleScavenger
)

func (r Role) String() string {
	switch r {
	case RolePredator:
		return "predator"
	case RoleScavenger:
		return "scavenger"
	default:
		return "prey"
	}
}

// InputNames describes each sensory channel index in order.
// target = natural food (prey), corpses (scavenger), living non-predators (predator).
// shelter = hiding spots (prey/scavenger), caves (predator).
var InputNames = [NumInputs]string{
	"energy",
	"target_dist",
	"target_sin",
	"target_cos",
	"threat_dist",
	"threat_sin",
	"danger_dist",
	"danger_sin",
	"shelter_dist",
	"shelter_sin",
	"daylight",
}

// OutputNames describes each actuator channel index in order.
var OutputNames = [NumOutputs]string{
	"thrust",
	"turn",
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

// Organism represents an individual artificial-life agent (prey, predator, or scavenger).
type Organism struct {
	ID         uint64
	ParentID   uint64
	LineageID  uint64
	Generation uint32
	Role       Role

	X       float64
	Y       float64
	Heading float64
	Speed   float64

	Energy         float64
	MaxEnergy      float64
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
func New(id, parentID, lineageID uint64, generation uint32, role Role, x, y, heading, energy, maxEnergy float64, genome genetics.Genome) *Organism {
	return &Organism{
		ID:         id,
		ParentID:   parentID,
		LineageID:  lineageID,
		Generation: generation,
		Role:       role,
		X:          x,
		Y:          y,
		Heading:    wrapAngle(heading),
		Energy:     energy,
		MaxEnergy:  maxEnergy,
		Alive:      energy > 0,
		Genome:     genome,
		Brain:      brain.NewFromGenome(genome, NumInputs, NumOutputs),
	}
}

func (o *Organism) IsPredator() bool  { return o.Role == RolePredator }
func (o *Organism) IsScavenger() bool { return o.Role == RoleScavenger }
func (o *Organism) IsPrey() bool      { return o.Role == RolePrey }

// Radius returns the physical collision radius of the organism.
func (o *Organism) Radius() float64 {
	switch o.Role {
	case RolePredator:
		return PredatorRadius
	case RoleScavenger:
		return ScavengerRadius
	default:
		return BodyRadius
	}
}

// VisionRange computes effective visual distance using a fixed-budget optics trade-off
// (r ~ 1 / angle^0.58) scaled smoothly by ambient daylight (near-zero visibility in darkness).
func (o *Organism) VisionRange(baseRange, daylight float64) float64 {
	angle := clamp(o.Genome.VisionAngle, 0.35, 2*math.Pi)
	scale := clamp(math.Pow(math.Pi/angle, 0.58), 0.60, 2.20)
	lightScale := 0.08 + 0.92*clamp(daylight, 0, 1)
	r := baseRange * scale * lightScale
	switch o.Role {
	case RolePredator:
		r *= PredatorVisionMultiplier
	case RoleScavenger:
		r *= ScavengerVisionMultiplier
	}
	return r
}

// Step evaluates the brain, updates heading/speed, applies metabolic burn, and returns (dx, dy).
// Predators experience nocturnal cold exposure outside caves and low resting metabolism inside caves;
// prey and scavengers have no pre-ordained day/night physiology.
func (o *Organism) Step(inputs [NumInputs]float64, maxSpeed float64, maxAge uint64, daylight float64, inCave bool) (dx, dy float64) {
	if o.AttackCooldown > 0 {
		o.AttackCooldown--
	}

	switch o.Role {
	case RolePredator:
		maxSpeed *= PredatorSpeedMultiplier
	case RoleScavenger:
		maxSpeed *= ScavengerSpeedMultiplier
	}

	outputs := o.Brain.Step(inputs[:])

	thrust := clamp(outputs[0], -1, 1)
	turn := clamp(outputs[1], -1, 1)

	o.Heading = wrapAngle(o.Heading + turn*MaxTurnRate)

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

	metab := o.Genome.Metabolism
	nightExposure := 0.0
	if o.Role == RolePredator {
		if inCave {
			metab *= CaveRestMetabolismFactor
		} else {
			nightExposure = PredatorNightColdCost * clamp(1.0-daylight, 0, 1)
		}
	}

	cost := metab + nightExposure + brainCost + eyeCostFactor*fovFrac + movementCostFactor*speedRatio*speedRatio

	o.Energy -= cost
	o.Age++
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

// KillByPredation immediately marks a non-predator organism as killed by a predator.
func (o *Organism) KillByPredation() {
	if !o.Alive {
		return
	}
	o.Energy = 0
	o.Alive = false
	o.DeathCause = DeathPredation
}

// Feed adds energy from consumed food, carcass, or prey, capped at MaxEnergy.
func (o *Organism) Feed(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Energy += amount
	if o.Energy > o.MaxEnergy {
		o.Energy = o.MaxEnergy
	}
	o.FoodEaten++
}

// CanReproduce reports whether the organism meets its own genome's reproduction threshold.
func (o *Organism) CanReproduce() bool {
	return o.Alive && o.Energy >= o.Genome.ReproductionThreshold
}

// Reproduce clones and mutates the parent's genome, splits energy, and builds a child with fresh zeroed brain state.
func (o *Organism) Reproduce(childID, childGenomeID uint64, x, y float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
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
		o.Role,
		x, y,
		childHeading,
		childEnergy,
		o.MaxEnergy,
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
