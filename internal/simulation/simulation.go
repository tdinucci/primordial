// Package simulation provides the core Simulation interface, engine loop,
// and deterministic tick/PRNG orchestration.
package simulation

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"

	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

// OrganismSnapshot captures an immutable view of one organism for observers and tests.
type OrganismSnapshot struct {
	ID          uint64  `json:"id"`
	ParentID    uint64  `json:"parent_id"`
	LineageID   uint64  `json:"lineage_id"`
	Generation  uint32  `json:"generation"`
	Role        string  `json:"role"`
	Predator    bool    `json:"predator,omitempty"`
	Scavenger   bool    `json:"scavenger,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Heading     float64 `json:"heading"`
	Speed       float64 `json:"speed"`
	Energy      float64 `json:"energy"`
	MaxEnergy   float64 `json:"max_energy"`
	Age         uint64  `json:"age"`
	FoodEaten   uint32  `json:"food_eaten"`
	Offspring   uint32  `json:"offspring"`
	Neurons     int     `json:"neurons"`
	Hidden      int     `json:"hidden"`
	Connections int     `json:"connections"`
	VisionAngle float64 `json:"vision_angle"`
	VisionRange float64 `json:"vision_range"`
}

// FoodSnapshot captures an immutable view of a food unit.
type FoodSnapshot struct {
	ID     uint64  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Energy float64 `json:"energy"`
	Corpse bool    `json:"corpse,omitempty"`
}

// WorldSnapshot captures an immutable view of the simulation state at a point in time.
type WorldSnapshot struct {
	ExperimentID string             `json:"experiment_id"`
	Seed         uint64             `json:"seed"`
	Tick         uint64             `json:"tick"`
	DayNumber    uint64             `json:"day_number"`
	DayPhase     float64            `json:"day_phase"` // [0, 0.5) = day, [0.5, 1) = night
	Daylight     float64            `json:"daylight"`  // [0, 1] smooth light level
	IsNight      bool               `json:"is_night"`
	Width        float64            `json:"width"`
	Height       float64            `json:"height"`
	Stats        evolution.Stats    `json:"stats"`
	FoodZones    []world.Zone       `json:"food_zones"`
	DangerZones  []world.Zone       `json:"danger_zones"`
	RefugeZones  []world.Zone       `json:"refuge_zones"`
	CaveZones    []world.Zone       `json:"cave_zones"`
	Organisms    []OrganismSnapshot `json:"organisms"`
	Foods        []FoodSnapshot     `json:"foods"`
}

// OrganismDetail provides full inspectable genome and live activation state for one organism.
type OrganismDetail struct {
	OrganismSnapshot
	NumInputs   int             `json:"num_inputs"`
	NumOutputs  int             `json:"num_outputs"`
	InputNames  []string        `json:"input_names"`
	OutputNames []string        `json:"output_names"`
	Genome      genetics.Genome `json:"genome"`
	BrainState  []float64       `json:"brain_state"`
}

// Simulation defines the core contract implemented by the Primordial engine.
type Simulation interface {
	Step()
	Snapshot() WorldSnapshot
	Save(path string) error
	Load(path string) error
}

// Engine is the deterministic artificial-life simulation engine.
type Engine struct {
	cfg       experiment.Config
	pcg       *rand.PCG
	rng       *rand.Rand
	world     *world.World
	orgGrid   *world.SpatialGrid
	organisms []*organism.Organism
	newborns  []*organism.Organism
	pushX     []float64
	pushY     []float64

	tick           uint64
	nextOrgID      uint64
	totalBirths    uint64
	totalDeaths    uint64
	deathsByCause  evolution.DeathBreakdown
	predatorDeaths evolution.DeathBreakdown
}

var _ Simulation = (*Engine)(nil)

// New creates a new deterministic Engine from an experiment Config.
func New(cfg experiment.Config) (*Engine, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	pcg := rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15)
	rng := rand.New(pcg)

	w := world.New(
		cfg.World.Width,
		cfg.World.Height,
		cfg.World.FoodDensity,
		cfg.World.FoodEnergy,
		cfg.World.FoodRegrowthRate,
		rng,
	)

	e := &Engine{
		cfg:       cfg,
		pcg:       pcg,
		rng:       rng,
		world:     w,
		orgGrid:   world.NewSpatialGrid(cfg.World.Width, cfg.World.Height, 14.0),
		organisms: make([]*organism.Organism, 0, cfg.Population.InitialSize),
		newborns:  make([]*organism.Organism, 0, 64),
		nextOrgID: 1,
	}

	predatorCount := int(math.Round(float64(cfg.Population.InitialSize) * cfg.Population.PredatorRatio))
	if cfg.Population.InitialSize >= 10 && predatorCount < 1 && cfg.Population.PredatorRatio > 0 {
		predatorCount = 1
	}
	scavengerCount := int(math.Round(float64(cfg.Population.InitialSize) * cfg.Population.ScavengerRatio))
	if cfg.Population.InitialSize >= 10 && scavengerCount < 1 && cfg.Population.ScavengerRatio > 0 {
		scavengerCount = 1
	}

	for i := 0; i < cfg.Population.InitialSize; i++ {
		id := e.nextOrgID
		e.nextOrgID++

		role := organism.RolePrey
		if i < predatorCount {
			role = organism.RolePredator
		} else if i < predatorCount+scavengerCount {
			role = organism.RoleScavenger
		}

		metabolism := organism.DefaultMetabolism
		initEnergy := cfg.Population.InitialEnergy
		maxEnergy := cfg.Population.MaxEnergy
		reproThreshold := cfg.Population.ReproThreshold
		switch role {
		case organism.RolePredator:
			metabolism = organism.PredatorMetabolism
			initEnergy *= organism.PredatorEnergyMultiplier
			maxEnergy *= organism.PredatorEnergyMultiplier
			reproThreshold *= organism.PredatorEnergyMultiplier
		case organism.RoleScavenger:
			metabolism = organism.ScavengerMetabolism
			initEnergy *= organism.ScavengerEnergyMultiplier
			maxEnergy *= organism.ScavengerEnergyMultiplier
			reproThreshold *= organism.ScavengerEnergyMultiplier
		}

		genome := genetics.NewInitial(
			id,
			organism.NumInputs,
			organism.NumOutputs,
			cfg.Brain.InitialNeurons,
			cfg.Brain.RecurrentConnections,
			cfg.Evolution.MutationRate,
			metabolism,
			reproThreshold,
			e.rng,
		)
		x := e.rng.Float64() * cfg.World.Width
		y := e.rng.Float64() * cfg.World.Height
		if role == organism.RolePredator {
			x, y = w.PushOutOfRefuges(x, y, organism.PredatorRadius)
		}
		heading := (e.rng.Float64()*2.0 - 1.0) * math.Pi

		org := organism.New(
			id,
			0,
			id, // founder lineage ID
			0,
			role,
			x, y,
			heading,
			initEnergy,
			maxEnergy,
			genome,
		)
		e.organisms = append(e.organisms, org)
	}

	// Ensure no initial organisms sit on top of one another.
	e.resolveCollisions()

	return e, nil
}

// Config returns the active experiment configuration.
func (e *Engine) Config() experiment.Config {
	return e.cfg
}

// Tick returns the current deterministic simulation tick counter.
func (e *Engine) Tick() uint64 {
	return e.tick
}

// dayCycle returns deterministic (dayNumber, phase [0,1), daylight [0,1], isNight).
// Uses a smooth clamped sine curve for clear full day, gradual dawn/dusk transitions, and clear full night.
func (e *Engine) dayCycle() (uint64, float64, float64, bool) {
	cycle := e.cfg.World.DayCycleTicks
	if cycle == 0 {
		cycle = 400
	}
	dayNum := e.tick/cycle + 1
	phase := float64(e.tick%cycle) / float64(cycle)
	daylight := clamp01(0.5 + 0.72*math.Sin(phase*2*math.Pi))
	isNight := phase >= 0.5
	return dayNum, phase, daylight, isNight
}

// Step advances the simulation by exactly one deterministic tick.
func (e *Engine) Step() {
	visionRange := e.cfg.Population.VisionRange
	maxSpeed := e.cfg.Population.MaxSpeed
	maxAge := e.cfg.Population.MaxAge
	maxPop := e.cfg.Population.MaximumSize
	maxNeurons := e.cfg.Brain.MaxNeurons
	allowRecurrent := e.cfg.Brain.RecurrentConnections
	_, _, daylight, isNight := e.dayCycle()

	// 1. Rebuild organism spatial index for neighbor sensing.
	e.orgGrid.Clear()
	for i, o := range e.organisms {
		if o.Alive {
			e.orgGrid.Insert(i, o.X, o.Y)
		}
	}

	// 2. Sense, think, move, eat, and reproduce in deterministic organism order.
	e.newborns = e.newborns[:0]
	var inputs [organism.NumInputs]float64

	for i, o := range e.organisms {
		if !o.Alive {
			continue
		}

		orgVision := o.VisionRange(visionRange, daylight)
		halfFOV := o.Genome.VisionAngle * 0.5

		// Target sensing (within eye cone):
		// - Prey: natural food only (never corpses)
		// - Scavengers: corpses only (never natural food)
		// - Predators: living exposed non-predators
		var targetDX, targetDY, targetDist float64
		var hasTarget bool
		switch o.Role {
		case organism.RolePredator:
			_, targetDX, targetDY, targetDist, hasTarget = e.nearestOrganism(i, o, orgVision, halfFOV, false, true)
		case organism.RoleScavenger:
			foodIdx, fdx, fdy, fdist := e.world.NearestFoodInCone(o.X, o.Y, o.Heading, halfFOV, orgVision, true)
			if foodIdx >= 0 {
				hasTarget = true
				targetDX, targetDY, targetDist = fdx, fdy, fdist
			}
		default:
			foodIdx, fdx, fdy, fdist := e.world.NearestFoodInCone(o.X, o.Y, o.Heading, halfFOV, orgVision, false)
			if foodIdx >= 0 {
				hasTarget = true
				targetDX, targetDY, targetDist = fdx, fdy, fdist
			}
		}

		// Threat sensing (within eye cone): nearest predator (hunter for prey/scavengers, rival for predators).
		_, threatDX, threatDY, threatDist, hasThreat := e.nearestOrganism(i, o, orgVision, halfFOV, true, false)

		// Danger zone and local shelter sensing (within eye cone, or felt immediately when inside).
		ddx, ddy, ddist, hasDanger := e.world.NearestDangerInCone(o.X, o.Y, o.Heading, halfFOV, orgVision)
		var sdx, sdy, sdist float64
		var hasShelter bool
		if o.IsPredator() {
			sdx, sdy, sdist, hasShelter = e.world.NearestCaveInCone(o.X, o.Y, o.Heading, halfFOV, orgVision)
		} else {
			sdx, sdy, sdist, hasShelter = e.world.NearestRefugeInCone(o.X, o.Y, o.Heading, halfFOV, orgVision)
		}

		inputs[0] = clamp01(o.Energy / o.MaxEnergy)
		if hasTarget {
			inputs[1] = clamp01(1.0 - targetDist/orgVision)
			relAngle := wrapAngle(math.Atan2(targetDY, targetDX) - o.Heading)
			inputs[2] = math.Sin(relAngle)
			inputs[3] = math.Cos(relAngle)
		} else {
			inputs[1] = 0
			inputs[2] = 0
			inputs[3] = 0
		}

		if hasThreat {
			inputs[4] = clamp01(1.0 - threatDist/orgVision)
			relAngle := wrapAngle(math.Atan2(threatDY, threatDX) - o.Heading)
			inputs[5] = math.Sin(relAngle)
		} else {
			inputs[4] = 0
			inputs[5] = 0
		}

		if hasDanger {
			inputs[6] = clamp01(1.0 - ddist/orgVision)
			relAngle := wrapAngle(math.Atan2(ddy, ddx) - o.Heading)
			inputs[7] = math.Sin(relAngle)
		} else {
			inputs[6] = 0
			inputs[7] = 0
		}

		if hasShelter {
			inputs[8] = clamp01(1.0 - sdist/orgVision)
			relAngle := wrapAngle(math.Atan2(sdy, sdx) - o.Heading)
			inputs[9] = math.Sin(relAngle)
		} else {
			inputs[8] = 0
			inputs[9] = 0
		}
		inputs[10] = daylight

		inCave := o.IsPredator() && e.world.InCaveZone(o.X, o.Y)
		dx, dy := o.Step(inputs, maxSpeed, maxAge, daylight, inCave)
		o.X, o.Y = e.world.Wrap(o.X+dx, o.Y+dy)
		if o.IsPredator() {
			o.X, o.Y = e.world.PushOutOfRefuges(o.X, o.Y, organism.PredatorRadius)
		}

		if o.Alive && e.world.InDangerZone(o.X, o.Y) {
			o.DrainEnergy(organism.DangerDrainPerTick)
		}

		if !o.Alive {
			continue
		}

		switch o.Role {
		case organism.RolePredator:
			if o.AttackCooldown == 0 {
				if preyIdx, _, _, _, foundPrey := e.nearestOrganism(i, o, organism.AttackRadius, math.Pi, false, true); foundPrey {
					prey := e.organisms[preyIdx]
					prey.KillByPredation()
					o.Feed(organism.PredationEnergy)
					o.AttackCooldown = organism.PredationCooldownTicks
				}
			}
		case organism.RoleScavenger:
			// Scavengers can only eat dead organisms (corpses).
			if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, true); eatIdx >= 0 {
				if energy := e.world.ConsumeFood(eatIdx); energy > 0 {
					o.Feed(energy)
				}
			}
		default:
			// Prey can only eat natural food (never corpses).
			if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, false); eatIdx >= 0 {
				if energy := e.world.ConsumeFood(eatIdx); energy > 0 {
					o.Feed(energy)
				}
			}
		}

		if o.CanReproduce() && len(e.organisms)+len(e.newborns) < maxPop {
			childID := e.nextOrgID
			e.nextOrgID++

			offsetAngle := (e.rng.Float64()*2.0 - 1.0) * math.Pi
			spawnDist := o.Radius() * 2.05
			cx, cy := e.world.Wrap(
				o.X+math.Cos(offsetAngle)*spawnDist,
				o.Y+math.Sin(offsetAngle)*spawnDist,
			)
			if o.IsPredator() {
				cx, cy = e.world.PushOutOfRefuges(cx, cy, organism.PredatorRadius)
			}

			child := o.Reproduce(childID, childID, cx, cy, maxNeurons, allowRecurrent, e.rng)
			e.newborns = append(e.newborns, child)
			e.totalBirths++
		}
	}

	// 3. Remove dead organisms (leaving corpses for scavengers), then append newborns.
	alive := e.organisms[:0]
	for _, o := range e.organisms {
		if o.Alive {
			alive = append(alive, o)
		} else {
			e.totalDeaths++
			corpseEnergy := organism.PreyCorpseEnergy
			if o.IsPredator() {
				corpseEnergy = organism.PredCorpseEnergy
			}
			switch o.DeathCause {
			case organism.DeathDanger:
				e.deathsByCause.Danger++
				if o.IsPredator() {
					e.predatorDeaths.Danger++
				}
				e.world.AddFood(o.X, o.Y, corpseEnergy, true)
			case organism.DeathOldAge:
				e.deathsByCause.OldAge++
				if o.IsPredator() {
					e.predatorDeaths.OldAge++
				}
				e.world.AddFood(o.X, o.Y, corpseEnergy, true)
			case organism.DeathPredation:
				e.deathsByCause.Predation++
				// Leave carcass scraps from the kill for scavengers.
				e.world.AddFood(o.X, o.Y, organism.KillScrapEnergy, true)
			default:
				e.deathsByCause.Starvation++
				if o.IsPredator() {
					e.predatorDeaths.Starvation++
				}
				e.world.AddFood(o.X, o.Y, corpseEnergy, true)
			}
		}
	}
	e.organisms = append(alive, e.newborns...)

	// 4. Separate any overlapping organisms across the entire map (naturally capping hiding spot capacity).
	e.resolveCollisions()

	// 5. Compact eaten food, regrow during daytime only, and rebuild spatial index.
	e.world.CompactAndRegrow(e.rng, daylight, isNight)
	e.world.RebuildFoodIndex()

	e.tick++
}

// resolveCollisions enforces non-overlapping body separation across all organisms
// and keeps predators outside hiding spots.
func (e *Engine) resolveCollisions() {
	n := len(e.organisms)
	if n < 2 {
		return
	}
	if cap(e.pushX) < n {
		e.pushX = make([]float64, n)
		e.pushY = make([]float64, n)
	} else {
		e.pushX = e.pushX[:n]
		e.pushY = e.pushY[:n]
	}

	const (
		iterations     = 3
		maxPairContact = organism.PredatorRadius * 2.0
	)

	for iter := 0; iter < iterations; iter++ {
		e.orgGrid.Clear()
		for i, o := range e.organisms {
			e.orgGrid.Insert(i, o.X, o.Y)
		}
		clear(e.pushX)
		clear(e.pushY)

		anyOverlap := false
		for i := 0; i < n; i++ {
			a := e.organisms[i]
			ra := a.Radius()
			e.orgGrid.VisitRange(a.X, a.Y, maxPairContact, func(j int) {
				if j <= i {
					return
				}
				b := e.organisms[j]
				minDist := ra + b.Radius()
				dx, dy := e.world.Delta(a.X, a.Y, b.X, b.Y)
				d2 := dx*dx + dy*dy
				if d2 >= minDist*minDist {
					return
				}
				anyOverlap = true
				var nx, ny, overlap float64
				if d2 < 1e-12 {
					// Deterministic tie-break angle if two organisms share the exact same coordinate.
					angle := float64((i+j)%16) * (math.Pi / 8.0)
					nx, ny = math.Cos(angle), math.Sin(angle)
					overlap = minDist
				} else {
					dist := math.Sqrt(d2)
					nx, ny = dx/dist, dy/dist
					overlap = minDist - dist
				}
				half := overlap * 0.52
				e.pushX[i] -= nx * half
				e.pushY[i] -= ny * half
				e.pushX[j] += nx * half
				e.pushY[j] += ny * half
			})
		}

		if !anyOverlap {
			break
		}
		for i, o := range e.organisms {
			if e.pushX[i] != 0 || e.pushY[i] != 0 {
				o.X, o.Y = e.world.Wrap(o.X+e.pushX[i], o.Y+e.pushY[i])
			}
			if o.IsPredator() {
				o.X, o.Y = e.world.PushOutOfRefuges(o.X, o.Y, organism.PredatorRadius)
			}
		}
	}
}

func (e *Engine) nearestOrganism(selfIdx int, self *organism.Organism, maxRange, halfFOV float64, wantPredator, excludeHidden bool) (bestIdx int, dx, dy, dist float64, found bool) {
	bestIdx = -1
	bestDistSq := maxRange * maxRange
	bestID := uint64(0)

	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive || other.IsPredator() != wantPredator {
			return
		}
		if excludeHidden && e.world.InRefugeZone(other.X, other.Y) {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		if d2 > bestDistSq {
			return
		}
		if halfFOV < math.Pi && d2 > 1e-12 {
			if math.Abs(wrapAngle(math.Atan2(ody, odx)-self.Heading)) > halfFOV {
				return
			}
		}
		if !found || d2 < bestDistSq || (d2 == bestDistSq && other.ID < bestID) {
			found = true
			bestIdx = otherIdx
			bestDistSq = d2
			bestID = other.ID
			dx = odx
			dy = ody
		}
	})

	if found {
		dist = math.Sqrt(bestDistSq)
	}
	return bestIdx, dx, dy, dist, found
}

// Snapshot builds an immutable view of the current world state.
func (e *Engine) Snapshot() WorldSnapshot {
	dayNum, dayPhase, daylight, isNight := e.dayCycle()
	orgs := make([]OrganismSnapshot, len(e.organisms))
	predsInCaves := 0
	for i, o := range e.organisms {
		orgs[i] = e.organismToSnapshot(o, daylight)
		if o.IsPredator() && e.world.InCaveZone(o.X, o.Y) {
			predsInCaves++
		}
	}
	foods := make([]FoodSnapshot, len(e.world.Foods))
	naturalFoodCount := 0
	corpseCount := 0
	for i, f := range e.world.Foods {
		foods[i] = FoodSnapshot{
			ID:     f.ID,
			X:      f.X,
			Y:      f.Y,
			Energy: f.Energy,
			Corpse: f.Corpse,
		}
		if f.Corpse {
			corpseCount++
		} else {
			naturalFoodCount++
		}
	}
	foodZones := make([]world.Zone, len(e.world.FoodZones))
	copy(foodZones, e.world.FoodZones)
	dangerZones := make([]world.Zone, len(e.world.DangerZones))
	copy(dangerZones, e.world.DangerZones)
	refugeZones := make([]world.Zone, len(e.world.RefugeZones))
	copy(refugeZones, e.world.RefugeZones)
	caveZones := make([]world.Zone, len(e.world.CaveZones))
	copy(caveZones, e.world.CaveZones)

	return WorldSnapshot{
		ExperimentID: e.cfg.ExperimentID,
		Seed:         e.cfg.Seed,
		Tick:         e.tick,
		DayNumber:    dayNum,
		DayPhase:     dayPhase,
		Daylight:     daylight,
		IsNight:      isNight,
		Width:        e.world.Width,
		Height:       e.world.Height,
		Stats:        evolution.ComputeStats(e.organisms, naturalFoodCount, corpseCount, predsInCaves, e.totalBirths, e.totalDeaths, e.deathsByCause, e.predatorDeaths),
		FoodZones:    foodZones,
		DangerZones:  dangerZones,
		RefugeZones:  refugeZones,
		CaveZones:    caveZones,
		Organisms:    orgs,
		Foods:        foods,
	}
}

// InspectOrganism returns detailed genome and live neural state for a single organism ID.
func (e *Engine) InspectOrganism(id uint64) (OrganismDetail, bool) {
	_, _, daylight, _ := e.dayCycle()
	for _, o := range e.organisms {
		if o.ID == id {
			stateCopy := make([]float64, len(o.Brain.State))
			copy(stateCopy, o.Brain.State)
			return OrganismDetail{
				OrganismSnapshot: e.organismToSnapshot(o, daylight),
				NumInputs:        organism.NumInputs,
				NumOutputs:       organism.NumOutputs,
				InputNames:       organism.InputNames[:],
				OutputNames:      organism.OutputNames[:],
				Genome:           o.Genome.Clone(o.Genome.ID),
				BrainState:       stateCopy,
			}, true
		}
	}
	return OrganismDetail{}, false
}

func (e *Engine) organismToSnapshot(o *organism.Organism, daylight float64) OrganismSnapshot {
	return OrganismSnapshot{
		ID:          o.ID,
		ParentID:    o.ParentID,
		LineageID:   o.LineageID,
		Generation:  o.Generation,
		Role:        o.Role.String(),
		Predator:    o.IsPredator(),
		Scavenger:   o.IsScavenger(),
		X:           o.X,
		Y:           o.Y,
		Heading:     o.Heading,
		Speed:       o.Speed,
		Energy:      o.Energy,
		MaxEnergy:   o.MaxEnergy,
		Age:         o.Age,
		FoodEaten:   o.FoodEaten,
		Offspring:   o.Offspring,
		Neurons:     len(o.Brain.Neurons),
		Hidden:      o.Brain.NumHidden(),
		Connections: len(o.Brain.Connections),
		VisionAngle: o.Genome.VisionAngle,
		VisionRange: o.VisionRange(e.cfg.Population.VisionRange, daylight),
	}
}

type engineState struct {
	FormatVersion int               `json:"format_version"`
	Config        experiment.Config `json:"config"`
	Tick          uint64            `json:"tick"`
	PRNGState     []byte            `json:"prng_state"`
	NextOrgID     uint64                   `json:"next_org_id"`
	TotalBirths   uint64                   `json:"total_births"`
	TotalDeaths    uint64                   `json:"total_deaths"`
	DeathsByCause  evolution.DeathBreakdown `json:"deaths_by_cause"`
	PredatorDeaths evolution.DeathBreakdown `json:"predator_deaths"`
	NextFoodID    uint64          `json:"next_food_id"`
	RegrowthAccum float64         `json:"regrowth_accum"`
	FoodZones     []world.Zone    `json:"food_zones"`
	DangerZones   []world.Zone    `json:"danger_zones"`
	RefugeZones   []world.Zone    `json:"refuge_zones"`
	CaveZones     []world.Zone    `json:"cave_zones"`
	Foods         []world.Food    `json:"foods"`
	Organisms     []savedOrganism `json:"organisms"`
}

type savedOrganism struct {
	ID             uint64          `json:"id"`
	ParentID       uint64          `json:"parent_id"`
	LineageID      uint64          `json:"lineage_id"`
	Generation     uint32          `json:"generation"`
	Role           organism.Role   `json:"role"`
	X              float64         `json:"x"`
	Y              float64         `json:"y"`
	Heading        float64         `json:"heading"`
	Speed          float64         `json:"speed"`
	Energy         float64         `json:"energy"`
	MaxEnergy      float64         `json:"max_energy"`
	Age            uint64          `json:"age"`
	AttackCooldown uint16          `json:"attack_cooldown,omitempty"`
	FoodEaten      uint32          `json:"food_eaten"`
	Offspring      uint32          `json:"offspring"`
	Genome         genetics.Genome `json:"genome"`
	BrainState     []float64       `json:"brain_state"`
}

// Save writes the complete deterministic simulation state to path as JSON.
func (e *Engine) Save(path string) error {
	prngBytes, err := e.pcg.MarshalBinary()
	if err != nil {
		return fmt.Errorf("marshal prng state: %w", err)
	}

	savedOrgs := make([]savedOrganism, len(e.organisms))
	for i, o := range e.organisms {
		stateCopy := make([]float64, len(o.Brain.State))
		copy(stateCopy, o.Brain.State)
		savedOrgs[i] = savedOrganism{
			ID:             o.ID,
			ParentID:       o.ParentID,
			LineageID:      o.LineageID,
			Generation:     o.Generation,
			Role:           o.Role,
			X:              o.X,
			Y:              o.Y,
			Heading:        o.Heading,
			Speed:          o.Speed,
			Energy:         o.Energy,
			MaxEnergy:      o.MaxEnergy,
			Age:            o.Age,
			AttackCooldown: o.AttackCooldown,
			FoodEaten:      o.FoodEaten,
			Offspring:      o.Offspring,
			Genome:         o.Genome.Clone(o.Genome.ID),
			BrainState:     stateCopy,
		}
	}

	foods := make([]world.Food, len(e.world.Foods))
	copy(foods, e.world.Foods)
	foodZones := make([]world.Zone, len(e.world.FoodZones))
	copy(foodZones, e.world.FoodZones)
	dangerZones := make([]world.Zone, len(e.world.DangerZones))
	copy(dangerZones, e.world.DangerZones)
	refugeZones := make([]world.Zone, len(e.world.RefugeZones))
	copy(refugeZones, e.world.RefugeZones)
	caveZones := make([]world.Zone, len(e.world.CaveZones))
	copy(caveZones, e.world.CaveZones)

	st := engineState{
		FormatVersion:  1,
		Config:         e.cfg,
		Tick:           e.tick,
		PRNGState:      prngBytes,
		NextOrgID:      e.nextOrgID,
		TotalBirths:    e.totalBirths,
		TotalDeaths:    e.totalDeaths,
		DeathsByCause:  e.deathsByCause,
		PredatorDeaths: e.predatorDeaths,
		NextFoodID:     e.world.NextFoodID,
		RegrowthAccum:  e.world.RegrowthAccum,
		FoodZones:      foodZones,
		DangerZones:    dangerZones,
		RefugeZones:    refugeZones,
		CaveZones:      caveZones,
		Foods:          foods,
		Organisms:      savedOrgs,
	}

	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("marshal simulation state: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp state %q: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename state %q: %w", path, err)
	}
	return nil
}

// Load restores the complete deterministic simulation state from path.
func (e *Engine) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read simulation state %q: %w", path, err)
	}
	var st engineState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("unmarshal simulation state %q: %w", path, err)
	}
	if st.FormatVersion != 1 {
		return fmt.Errorf("unsupported format version %d", st.FormatVersion)
	}
	st.Config.ApplyDefaults()
	if err := st.Config.Validate(); err != nil {
		return fmt.Errorf("invalid saved config: %w", err)
	}

	pcg := new(rand.PCG)
	if err := pcg.UnmarshalBinary(st.PRNGState); err != nil {
		return fmt.Errorf("unmarshal prng state: %w", err)
	}

	w := world.New(
		st.Config.World.Width,
		st.Config.World.Height,
		0,
		st.Config.World.FoodEnergy,
		st.Config.World.FoodRegrowthRate,
		rand.New(rand.NewPCG(1, 1)),
	)
	w.FoodDensity = st.Config.World.FoodDensity
	maxFood := int((st.Config.World.Width / world.FoodTileSize) * (st.Config.World.Height / world.FoodTileSize) * st.Config.World.FoodDensity)
	if st.Config.World.FoodDensity > 0 && maxFood < 1 {
		maxFood = 1
	}
	w.MaxFood = maxFood
	w.FoodZones = st.FoodZones
	w.DangerZones = st.DangerZones
	w.RefugeZones = st.RefugeZones
	w.CaveZones = st.CaveZones
	w.Foods = st.Foods
	w.NextFoodID = st.NextFoodID
	w.RegrowthAccum = st.RegrowthAccum
	w.RebuildFoodIndex()

	orgs := make([]*organism.Organism, len(st.Organisms))
	for i, so := range st.Organisms {
		o := organism.New(
			so.ID,
			so.ParentID,
			so.LineageID,
			so.Generation,
			so.Role,
			so.X, so.Y,
			so.Heading,
			so.Energy,
			so.MaxEnergy,
			so.Genome,
		)
		o.Speed = so.Speed
		o.Age = so.Age
		o.AttackCooldown = so.AttackCooldown
		o.FoodEaten = so.FoodEaten
		o.Offspring = so.Offspring
		if len(so.BrainState) > 0 {
			if err := o.Brain.SetState(so.BrainState); err != nil {
				return fmt.Errorf("restore brain state for organism %d: %w", so.ID, err)
			}
		}
		orgs[i] = o
	}

	e.cfg = st.Config
	e.pcg = pcg
	e.rng = rand.New(pcg)
	e.world = w
	e.orgGrid = world.NewSpatialGrid(st.Config.World.Width, st.Config.World.Height, 14.0)
	e.organisms = orgs
	e.newborns = e.newborns[:0]
	e.tick = st.Tick
	e.nextOrgID = st.NextOrgID
	e.totalBirths = st.TotalBirths
	e.totalDeaths = st.TotalDeaths
	e.deathsByCause = st.DeathsByCause
	e.predatorDeaths = st.PredatorDeaths
	return nil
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

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
