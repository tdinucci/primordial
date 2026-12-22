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
	Niche       string  `json:"niche"`
	Herbivory   float64 `json:"herbivory"`
	Carrion     float64 `json:"carrion"`
	Carnivory   float64 `json:"carnivory"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Heading     float64 `json:"heading"`
	Speed       float64 `json:"speed"`
	Energy      float64 `json:"energy"`
	MaxEnergy   float64 `json:"max_energy"`
	Stamina     float64 `json:"stamina"`
	Sprinting   bool    `json:"sprinting,omitempty"`
	Maturity    float64 `json:"maturity"`
	BodySize    float64 `json:"body_size"`
	CanHide     bool    `json:"can_hide,omitempty"`
	Age         uint64  `json:"age"`
	FoodEaten   uint32  `json:"food_eaten"`
	Offspring   uint32  `json:"offspring"`
	Neurons     int     `json:"neurons"`
	Hidden      int     `json:"hidden"`
	Connections int     `json:"connections"`
	VisionAngle float64 `json:"vision_angle"`
	VisionRange float64 `json:"vision_range"`
	ScentRange  float64 `json:"scent_range"`
	BiteDamage  float64 `json:"bite_damage"`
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
	StartMode    string             `json:"start_mode"`
	Tick         uint64             `json:"tick"`
	DayNumber    uint64             `json:"day_number"`
	DayPhase     float64            `json:"day_phase"`
	Daylight     float64            `json:"daylight"`
	IsNight      bool               `json:"is_night"`
	Season       string             `json:"season"`
	SeasonGrowth float64            `json:"season_growth"`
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

	tick          uint64
	nextOrgID     uint64
	nicheCounters [4]evolution.NicheCounters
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

	seeded := cfg.Population.StartMode == "seeded"
	predatorCount := 0
	scavengerCount := 0
	if seeded {
		predatorCount = int(math.Round(float64(cfg.Population.InitialSize) * cfg.Population.PredatorRatio))
		if cfg.Population.InitialSize >= 10 && predatorCount < 1 && cfg.Population.PredatorRatio > 0 {
			predatorCount = 1
		}
		scavengerCount = int(math.Round(float64(cfg.Population.InitialSize) * cfg.Population.ScavengerRatio))
		if cfg.Population.InitialSize >= 10 && scavengerCount < 1 && cfg.Population.ScavengerRatio > 0 {
			scavengerCount = 1
		}
		// Seed initial corpses so starting carrion specialists have food at tick 0.
		initCorpses := scavengerCount
		if initCorpses < 16 {
			initCorpses = 16
		}
		for i := 0; i < initCorpses; i++ {
			cx := e.rng.Float64() * cfg.World.Width
			cy := e.rng.Float64() * cfg.World.Height
			w.AddFood(cx, cy, 32.0, true)
		}
		w.RebuildFoodIndex()
	}

	jitter := func(amp float64) float64 {
		return (e.rng.Float64()*2.0 - 1.0) * amp
	}

	for i := 0; i < cfg.Population.InitialSize; i++ {
		id := e.nextOrgID
		e.nextOrgID++

		genome := genetics.NewInitial(
			id,
			organism.NumInputs,
			organism.NumOutputs,
			cfg.Brain.InitialNeurons,
			cfg.Brain.RecurrentConnections,
			cfg.Evolution.MutationRate,
			organism.DefaultMetabolism,
			cfg.Population.ReproThreshold,
			e.rng,
		)

		if seeded {
			switch {
			case i < predatorCount:
				genome.Herbivory = 0.04 + math.Max(0, jitter(0.03))
				genome.Carrion = 0.10 + math.Max(0, jitter(0.04))
				genome.Carnivory = 0.86 + jitter(0.05)
			case i < predatorCount+scavengerCount:
				genome.Herbivory = 0.08 + math.Max(0, jitter(0.04))
				genome.Carrion = 0.84 + jitter(0.05)
				genome.Carnivory = 0.08 + math.Max(0, jitter(0.04))
			default:
				genome.Herbivory = 0.84 + jitter(0.05)
				genome.Carrion = 0.10 + math.Max(0, jitter(0.04))
				genome.Carnivory = 0.06 + math.Max(0, jitter(0.03))
			}
		} else {
			// Pure primordial ancestors: proto-herbivores with small natural variation so
			// lineages can gradually drift into scavenging, omnivory, and predation.
			genome.Herbivory = 0.78 + jitter(0.06)
			genome.Carrion = 0.12 + jitter(0.05)
			genome.Carnivory = 0.10 + jitter(0.04)
		}
		genome.NormalizeDiet()

		initEnergy := cfg.Population.InitialEnergy * organism.EnergyMultiplier(genome)
		x := e.rng.Float64() * cfg.World.Width
		y := e.rng.Float64() * cfg.World.Height
		heading := (e.rng.Float64()*2.0 - 1.0) * math.Pi

		org := organism.New(
			id,
			0,
			id,
			0,
			x, y,
			heading,
			initEnergy,
			cfg.Population.MaxEnergy,
			1.0, // Initial founders start mature; all offspring begin as juveniles.
			genome,
		)
		if !org.CanEnterRefuge() {
			org.X, org.Y = w.PushOutOfRefuges(org.X, org.Y, org.Radius())
		}
		e.organisms = append(e.organisms, org)
	}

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

// dayAndSeason returns deterministic day/night and seasonal parameters.
func (e *Engine) dayAndSeason() (dayNum uint64, dayPhase, daylight float64, isNight bool, seasonName string, seasonGrowth, seasonCold float64) {
	cycle := e.cfg.World.DayCycleTicks
	if cycle == 0 {
		cycle = 400
	}
	dayNum = e.tick/cycle + 1
	dayPhase = float64(e.tick%cycle) / float64(cycle)
	daylight = clamp01(0.5 + 0.72*math.Sin(dayPhase*2*math.Pi))
	isNight = dayPhase >= 0.5

	seasonCycle := e.cfg.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = 16000
	}
	sp := float64(e.tick%seasonCycle) / float64(seasonCycle)
	seasonWave := math.Sin(sp * 2 * math.Pi)
	seasonGrowth = 0.90 + 0.55*seasonWave // ~1.45 in Summer, ~0.35 in Winter
	seasonCold = 1.0 - 0.45*seasonWave    // ~0.55 in Summer, ~1.45 in Winter

	switch {
	case sp < 0.25:
		seasonName = "Spring"
	case sp < 0.50:
		seasonName = "Summer"
	case sp < 0.75:
		seasonName = "Autumn"
	default:
		seasonName = "Winter"
	}
	return
}

// Step advances the simulation by exactly one deterministic tick.
func (e *Engine) Step() {
	visionRange := e.cfg.Population.VisionRange
	maxSpeed := e.cfg.Population.MaxSpeed
	maxAge := e.cfg.Population.MaxAge
	maxPop := e.cfg.Population.MaximumSize
	maxNeurons := e.cfg.Brain.MaxNeurons
	allowRecurrent := e.cfg.Brain.RecurrentConnections
	baseMaxEnergy := e.cfg.Population.MaxEnergy
	_, _, daylight, isNight, _, seasonGrowth, seasonCold := e.dayAndSeason()

	// 1. Rebuild organism spatial index.
	e.orgGrid.Clear()
	for i, o := range e.organisms {
		if o.Alive {
			e.orgGrid.Insert(i, o.X, o.Y)
		}
	}

	// 2. Role-neutral sense, think, move/sprint, forage/hunt, and reproduce.
	e.newborns = e.newborns[:0]
	var inputs [organism.NumInputs]float64

	for i, o := range e.organisms {
		if !o.Alive {
			continue
		}

		orgVision := o.VisionRange(visionRange, daylight)
		halfFOV := o.Genome.VisionAngle * 0.5

		// Night-proof carrion scent range scales smoothly with Genome.Carrion.
		scentRange := o.ScentRange(visionRange)
		corpseRange := math.Max(orgVision, scentRange)
		corpseHalfFOV := halfFOV
		if o.Genome.Carrion >= 0.22 {
			corpseHalfFOV = math.Min(math.Pi, halfFOV*1.25+(o.Genome.Carrion-0.22)*0.95)
		}

		plantSectors := e.world.SenseFoodSectors(o.X, o.Y, o.Heading, halfFOV, orgVision, false)
		corpseSectors := e.world.SenseFoodSectors(o.X, o.Y, o.Heading, corpseHalfFOV, corpseRange, true)
		orgSectors := e.senseOrganismSectors(i, o, orgVision, halfFOV)

		shelters := e.world.CaveZones
		if o.CanEnterRefuge() {
			shelters = e.world.RefugeZones
		}
		envSectors := e.world.SenseEnvironmentSectors(o.X, o.Y, o.Heading, halfFOV, orgVision, shelters)

		for s := 0; s < world.NumVisionSectors; s++ {
			inputs[s] = plantSectors[s]
			inputs[5+s] = corpseSectors[s]
			inputs[10+s] = orgSectors[s]
			inputs[15+s] = envSectors[s]
		}

		inDanger := e.world.InDangerZone(o.X, o.Y)
		inCave := e.world.InCaveZone(o.X, o.Y)
		inRefuge := o.CanEnterRefuge() && e.world.InRefugeZone(o.X, o.Y)
		zoneFeel := 0.0
		if inDanger {
			zoneFeel = -1.0
		} else if inCave || inRefuge {
			zoneFeel = 1.0
		}

		inputs[20] = clamp01(o.Energy / o.MaxEnergy)
		inputs[21] = clamp01(o.Stamina / organism.MaxStamina)
		inputs[22] = daylight
		inputs[23] = zoneFeel

		dx, dy := o.Step(inputs, maxSpeed, maxAge, daylight, seasonCold, inCave)
		o.X, o.Y = e.world.Wrap(o.X+dx, o.Y+dy)
		if !o.CanEnterRefuge() {
			o.X, o.Y = e.world.PushOutOfRefuges(o.X, o.Y, o.Radius())
		}

		if o.Alive && e.world.InDangerZone(o.X, o.Y) {
			o.DrainEnergy(organism.DangerDrainPerTick)
		}

		if !o.Alive {
			continue
		}

		// Continuous diet foraging: organisms can eat any food type above their digestion threshold,
		// with super-linear efficiency rewarding specialization.
		if o.Genome.Herbivory >= organism.DietEatMinThreshold {
			if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, false); eatIdx >= 0 {
				if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
					o.Feed(raw * o.PlantEfficiency())
				}
			}
		}
		if o.Genome.Carrion >= organism.DietEatMinThreshold {
			if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, true); eatIdx >= 0 {
				if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
					o.Feed(raw * o.CorpseEfficiency())
				}
			}
		}

		// Live predation: gated continuously by Carnivory threshold and the brain's bite actuator.
		if o.WantBite && o.AttackCooldown == 0 && o.Genome.Carnivory >= organism.CarnivoryBiteThreshold {
			biteRange := o.Radius() + organism.BaseBodyRadius + 0.5
			if biteRange < organism.AttackRadius {
				biteRange = organism.AttackRadius
			}
			if targetIdx, found := e.nearestBiteTarget(i, o, biteRange); found {
				target := e.organisms[targetIdx]
				damage := o.BiteDamage()
				o.PayBiteCost()
				killed, drained := target.TakeBiteDamage(damage)
				// Carrion-adapted organisms are naturally tougher/less palatable to predators.
				palatability := 1.0 - 0.50*target.Genome.Carrion
				killBonus := 0.0
				if killed {
					killBonus = 26.0 * target.Genome.BodySize
				}
				gain := (drained*0.55 + killBonus) * o.MeatEfficiency() * palatability
				o.Feed(gain)
			}
		}

		// Reproduction: prefer sexual crossover with a genetically compatible adult mate; fallback to asexual cloning.
		if len(e.organisms)+len(e.newborns) < maxPop && o.CanInitiateMating() {
			if mateIdx, foundMate := e.findCompatibleMate(i, o, organism.MateRadius); foundMate {
				mate := e.organisms[mateIdx]
				childID := e.nextOrgID
				e.nextOrgID++

				offsetAngle := (e.rng.Float64()*2.0 - 1.0) * math.Pi
				spawnDist := o.Radius() * 2.05
				cx, cy := e.world.Wrap(
					o.X+math.Cos(offsetAngle)*spawnDist,
					o.Y+math.Sin(offsetAngle)*spawnDist,
				)
				child := o.ReproduceSexual(mate, childID, childID, cx, cy, baseMaxEnergy, maxNeurons, allowRecurrent, e.rng)
				if !child.CanEnterRefuge() {
					child.X, child.Y = e.world.PushOutOfRefuges(child.X, child.Y, child.Radius())
				}
				e.newborns = append(e.newborns, child)
				ni := int(child.Niche())
				e.nicheCounters[ni].TotalBirths++
				e.nicheCounters[ni].SexualBirths++
			} else if o.CanReproduceAsexual() {
				childID := e.nextOrgID
				e.nextOrgID++

				offsetAngle := (e.rng.Float64()*2.0 - 1.0) * math.Pi
				spawnDist := o.Radius() * 2.05
				cx, cy := e.world.Wrap(
					o.X+math.Cos(offsetAngle)*spawnDist,
					o.Y+math.Sin(offsetAngle)*spawnDist,
				)
				child := o.Reproduce(childID, childID, cx, cy, baseMaxEnergy, maxNeurons, allowRecurrent, e.rng)
				if !child.CanEnterRefuge() {
					child.X, child.Y = e.world.PushOutOfRefuges(child.X, child.Y, child.Radius())
				}
				e.newborns = append(e.newborns, child)
				ni := int(child.Niche())
				e.nicheCounters[ni].TotalBirths++
			}
		}
	}

	// 3. Remove dead organisms (leaving corpses scaled by body size), record per-niche death causes, append newborns.
	alive := e.organisms[:0]
	for _, o := range e.organisms {
		if o.Alive {
			alive = append(alive, o)
		} else {
			ni := int(o.Niche())
			e.nicheCounters[ni].TotalDeaths++
			killedByPred := o.DeathCause == organism.DeathPredation
			switch o.DeathCause {
			case organism.DeathDanger:
				e.nicheCounters[ni].Deaths.Danger++
			case organism.DeathOldAge:
				e.nicheCounters[ni].Deaths.OldAge++
			case organism.DeathPredation:
				e.nicheCounters[ni].Deaths.Predation++
			default:
				e.nicheCounters[ni].Deaths.Starvation++
			}
			e.world.AddFood(o.X, o.Y, o.CorpseEnergy(killedByPred), true)
		}
	}
	e.organisms = append(alive, e.newborns...)

	// 4. Separate any overlapping organisms across the entire map.
	e.resolveCollisions()

	// 5. Compact food, decompose aged corpses into soil nutrients, update fertile zones, and grow daytime plants.
	e.world.CompactAndRegrow(e.rng, daylight, isNight, seasonGrowth)
	e.world.RebuildFoodIndex()

	e.tick++
}

// senseOrganismSectors scans nearby living organisms once and projects them onto 5 angular sectors.
// Signal is role-neutral: positive = lower-carnivory / non-threatening organism; negative = dangerous carnivore.
func (e *Engine) senseOrganismSectors(selfIdx int, self *organism.Organism, maxRange, halfFOV float64) [world.NumVisionSectors]float64 {
	var sectors [world.NumVisionSectors]float64
	if maxRange <= 0 || halfFOV <= 0 {
		return sectors
	}
	rangeSq := maxRange * maxRange
	invRange := 1.0 / maxRange
	invFOV := 1.0 / (2.0 * halfFOV)
	selfCanHide := self.CanEnterRefuge()

	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		// Organisms hidden inside refuges cannot be spotted by organisms too big to enter refuges.
		if !selfCanHide && other.CanEnterRefuge() && e.world.InRefugeZone(other.X, other.Y) {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		if d2 > rangeSq {
			return
		}
		rel := wrapAngle(math.Atan2(ody, odx) - self.Heading)
		if math.Abs(rel) > halfFOV {
			return
		}
		sec := int((rel + halfFOV) * invFOV * float64(world.NumVisionSectors))
		if sec >= world.NumVisionSectors {
			sec = world.NumVisionSectors - 1
		}
		if sec < 0 {
			sec = 0
		}
		prox := 1.0 - math.Sqrt(d2)*invRange
		val := prox
		if other.Genome.Carnivory >= 0.35 && other.BiteDamage() >= self.BiteDamage()*0.80 {
			val = -prox
		}
		if math.Abs(val) > math.Abs(sectors[sec]) {
			sectors[sec] = val
		}
	})
	return sectors
}

func (e *Engine) nearestBiteTarget(selfIdx int, self *organism.Organism, maxRange float64) (bestIdx int, found bool) {
	bestIdx = -1
	bestDistSq := maxRange * maxRange
	bestID := uint64(0)
	selfCanHide := self.CanEnterRefuge()

	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		// Avoid attacking mates/identical close kin with same high carnivory if an easier target exists.
		if other.LineageID == self.LineageID && other.Genome.Carnivory >= 0.45 {
			return
		}
		if !selfCanHide && other.CanEnterRefuge() && e.world.InRefugeZone(other.X, other.Y) {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		if d2 <= bestDistSq {
			if !found || d2 < bestDistSq || (d2 == bestDistSq && other.ID < bestID) {
				found = true
				bestIdx = otherIdx
				bestDistSq = d2
				bestID = other.ID
			}
		}
	})
	return bestIdx, found
}

// findCompatibleMate enables emergent speciation: two adults can mate if their diet simplex
// vectors are within MateDietDistance.
func (e *Engine) findCompatibleMate(selfIdx int, self *organism.Organism, maxRange float64) (bestIdx int, found bool) {
	bestIdx = -1
	bestDistSq := maxRange * maxRange
	bestID := uint64(0)

	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.CanBeMate() {
			return
		}
		if self.Genome.DietDistance(other.Genome) > organism.MateDietDistance {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		if d2 <= bestDistSq {
			if !found || d2 < bestDistSq || (d2 == bestDistSq && other.ID < bestID) {
				found = true
				bestIdx = otherIdx
				bestDistSq = d2
				bestID = other.ID
			}
		}
	})
	return bestIdx, found
}

// resolveCollisions enforces non-overlapping body separation across all organisms
// and keeps organisms too bulky for hiding spots outside refuges.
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
		maxPairContact = organism.BaseBodyRadius * 1.35 * 1.45 * 2.0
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
			if !o.CanEnterRefuge() {
				o.X, o.Y = e.world.PushOutOfRefuges(o.X, o.Y, o.Radius())
			}
		}
	}
}

// Snapshot builds an immutable view of the current world state.
func (e *Engine) Snapshot() WorldSnapshot {
	dayNum, dayPhase, daylight, isNight, seasonName, seasonGrowth, _ := e.dayAndSeason()
	orgs := make([]OrganismSnapshot, len(e.organisms))
	inCave := make([]bool, len(e.organisms))
	inRefuge := make([]bool, len(e.organisms))
	for i, o := range e.organisms {
		orgs[i] = e.organismToSnapshot(o, daylight)
		inCave[i] = e.world.InCaveZone(o.X, o.Y)
		inRefuge[i] = o.CanEnterRefuge() && e.world.InRefugeZone(o.X, o.Y)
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
		StartMode:    e.cfg.Population.StartMode,
		Tick:         e.tick,
		DayNumber:    dayNum,
		DayPhase:     dayPhase,
		Daylight:     daylight,
		IsNight:      isNight,
		Season:       seasonName,
		SeasonGrowth: seasonGrowth,
		Width:        e.world.Width,
		Height:       e.world.Height,
		Stats:        evolution.ComputeStats(e.organisms, inCave, inRefuge, naturalFoodCount, corpseCount, e.nicheCounters),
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
	_, _, daylight, _, _, _, _ := e.dayAndSeason()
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
		Niche:       o.Niche().String(),
		Herbivory:   o.Genome.Herbivory,
		Carrion:     o.Genome.Carrion,
		Carnivory:   o.Genome.Carnivory,
		X:           o.X,
		Y:           o.Y,
		Heading:     o.Heading,
		Speed:       o.Speed,
		Energy:      o.Energy,
		MaxEnergy:   o.MaxEnergy,
		Stamina:     o.Stamina,
		Sprinting:   o.Sprinting,
		Maturity:    o.Maturity,
		BodySize:    o.Genome.BodySize,
		CanHide:     o.CanEnterRefuge(),
		Age:         o.Age,
		FoodEaten:   o.FoodEaten,
		Offspring:   o.Offspring,
		Neurons:     len(o.Brain.Neurons),
		Hidden:      o.Brain.NumHidden(),
		Connections: len(o.Brain.Connections),
		VisionAngle: o.Genome.VisionAngle,
		VisionRange: o.VisionRange(e.cfg.Population.VisionRange, daylight),
		ScentRange:  o.ScentRange(e.cfg.Population.VisionRange),
		BiteDamage:  o.BiteDamage(),
	}
}

type engineState struct {
	FormatVersion int                        `json:"format_version"`
	Config        experiment.Config          `json:"config"`
	Tick          uint64                     `json:"tick"`
	PRNGState     []byte                     `json:"prng_state"`
	NextOrgID     uint64                     `json:"next_org_id"`
	NicheCounters [4]evolution.NicheCounters `json:"niche_counters"`
	NextFoodID    uint64                     `json:"next_food_id"`
	RegrowthAccum float64                    `json:"regrowth_accum"`
	FoodZones     []world.Zone               `json:"food_zones"`
	DangerZones   []world.Zone               `json:"danger_zones"`
	RefugeZones   []world.Zone               `json:"refuge_zones"`
	CaveZones     []world.Zone               `json:"cave_zones"`
	Foods         []world.Food               `json:"foods"`
	Organisms     []savedOrganism            `json:"organisms"`
}

type savedOrganism struct {
	ID             uint64          `json:"id"`
	ParentID       uint64          `json:"parent_id"`
	LineageID      uint64          `json:"lineage_id"`
	Generation     uint32          `json:"generation"`
	X              float64         `json:"x"`
	Y              float64         `json:"y"`
	Heading        float64         `json:"heading"`
	Speed          float64         `json:"speed"`
	Energy         float64         `json:"energy"`
	MaxEnergy      float64         `json:"max_energy"`
	Stamina        float64         `json:"stamina"`
	Exhausted      bool            `json:"exhausted,omitempty"`
	WantBite       bool            `json:"want_bite,omitempty"`
	Maturity       float64         `json:"maturity"`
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
			X:              o.X,
			Y:              o.Y,
			Heading:        o.Heading,
			Speed:          o.Speed,
			Energy:         o.Energy,
			MaxEnergy:      o.MaxEnergy,
			Stamina:        o.Stamina,
			Exhausted:      o.Exhausted,
			WantBite:       o.WantBite,
			Maturity:       o.Maturity,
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
		FormatVersion: 2,
		Config:        e.cfg,
		Tick:          e.tick,
		PRNGState:     prngBytes,
		NextOrgID:     e.nextOrgID,
		NicheCounters: e.nicheCounters,
		NextFoodID:    e.world.NextFoodID,
		RegrowthAccum: e.world.RegrowthAccum,
		FoodZones:     foodZones,
		DangerZones:   dangerZones,
		RefugeZones:   refugeZones,
		CaveZones:     caveZones,
		Foods:         foods,
		Organisms:     savedOrgs,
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
	if st.FormatVersion != 2 {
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
			so.X, so.Y,
			so.Heading,
			so.Energy,
			st.Config.Population.MaxEnergy,
			so.Maturity,
			so.Genome,
		)
		o.MaxEnergy = so.MaxEnergy
		o.Speed = so.Speed
		o.Stamina = so.Stamina
		o.Exhausted = so.Exhausted
		o.WantBite = so.WantBite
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
	e.nicheCounters = st.NicheCounters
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
