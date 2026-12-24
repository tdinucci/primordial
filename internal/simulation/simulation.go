// Package simulation provides the core Simulation interface, engine loop,
// and deterministic tick/PRNG orchestration.
package simulation

import (
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

const (
	prngStreamSalt     = 0x9e3779b97f4a7c15
	orgSpatialCellSize = 14.0
	initialNewbornCap  = 64
	numNiches          = 4

	// Primordial starter population diet weights and initial standing variation.
	primordialHerbivory  = 0.72
	primordialCarrion    = 0.15
	primordialCarnivory  = 0.13
	primordialHerbJitter = 0.12
	primordialCarrJitter = 0.09
	primordialCarnJitter = 0.08

	// Day/night and seasonal climate parameters.
	fallbackDayCycleTicks    = 400
	fallbackSeasonCycleTicks = 32000
	daylightSinOffset        = 0.50
	daylightSinAmplitude     = 0.72
	nightPhaseStart          = 0.50
	springEndPhase           = 0.25
	summerEndPhase           = 0.50
	autumnEndPhase           = 0.75
	seasonWavePhaseShift     = 0.125 // Aligns peak warmth/growth to mid-Summer (0.375) and deepest cold to mid-Winter (0.875)
	summerGrowthBonus        = 0.50  // Peak Summer growth = 1.50x
	winterGrowthDrop         = 0.52  // Deep Winter growth = 0.48x
	seasonChillWeight        = 0.65 // Seasonal share of ambientCold (Winter noon ~0.65)
	nightChillWeight         = 0.35 // Diurnal share of ambientCold (Summer midnight ~0.35)

	// Scent deposit, predation, plasticity, and reproduction parameters.
	scentDepositBase         = 0.018
	scentDepositSpeedScale   = 0.055
	coverScentMuffleFrac     = 0.85 // Deep inside cover muffles emitted scent by 85%
	clusterWarmthRadius      = 8.0  // Close-proximity radius for social clustering warmth
	biteReachPadding           = 0.65          // Mandible reach beyond physical body contact
	biteHalfConeRad            = math.Pi / 3.0 // ±60° (120° total) physical forward jaw cone
	biteDrainYieldFrac         = 0.85          // Strictly < 1.0 with MeatEfficiency <= 1.0 (trophic energy loss)
	biteRetaliationFrac        = 0.90          // Head-on defensive injury share of an armed target's BiteDamage
	biteRetaliationVitalityRef = 0.50          // Defender energy fraction for full defensive strength
	plasticityCoverOffset    = 0.15
	plasticityRewardDivisor  = 10.0
	offspringSpawnRadiusMult = 2.05
	offspringSpawnRearJitter = 0.60 // ±~34° behind parent's tail so newborn never spawns in front of jaws

	// Body-separation collision solver parameters.
	collisionIterations    = 3
	collisionOverlapEpsSq  = 1e-12
	collisionHalfPushScale = 0.52
	overlapFallbackAngles  = 16

	// Lineage divergence forking thresholds.
	lineageForkDietDist   = 0.40
	lineageForkGenomeDist = 0.58
)

// Simulation defines the core contract implemented by the Primordial engine.
type Simulation interface {
	Step()
	Snapshot() WorldSnapshot
	Save(path string) error
	Load(path string) error
}

// lineageFounder captures the reference traits of a lineage's founder for divergence forking.
type lineageFounder struct {
	Herbivory   float64 `json:"h"`
	Carrion     float64 `json:"c"`
	Carnivory   float64 `json:"p"`
	BodySize    float64 `json:"s"`
	Armor       float64 `json:"a,omitempty"`
	VisionAngle float64 `json:"v"`
	EyeAngle    float64 `json:"e,omitempty"`
}

// Engine is the deterministic artificial-life simulation engine.
type Engine struct {
	cfg       experiment.Config
	pcg       *rand.PCG
	rng       *rand.Rand
	world     *world.World
	orgGrid   *world.SpatialGrid
	organisms    []*organism.Organism
	newborns     []*organism.Organism
	pushX        []float64
	pushY        []float64
	maxOrgRadius float64

	tick            uint64
	nextOrgID       uint64
	nicheCounters   [numNiches]evolution.NicheCounters
	lineageFounders map[uint64]lineageFounder
}

var _ Simulation = (*Engine)(nil)

// New creates a new deterministic Engine from an experiment Config.
func New(cfg experiment.Config) (*Engine, error) {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	pcg := rand.NewPCG(cfg.Seed, cfg.Seed^prngStreamSalt)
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
		cfg:             cfg,
		pcg:             pcg,
		rng:             rng,
		world:           w,
		orgGrid:         world.NewSpatialGrid(cfg.World.Width, cfg.World.Height, orgSpatialCellSize),
		organisms:       make([]*organism.Organism, 0, cfg.Population.InitialSize),
		newborns:        make([]*organism.Organism, 0, initialNewbornCap),
		nextOrgID:       1,
		lineageFounders: make(map[uint64]lineageFounder, cfg.Population.InitialSize),
	}

	e.seedPrimordialPopulation()
	e.resolveCollisions()
	return e, nil
}

func (e *Engine) seedPrimordialPopulation() {
	cfg := e.cfg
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

		// Primordial ancestors: proto-herbivores with small natural variation so
		// lineages can gradually radiate into scavenging, omnivory, and predation.
		genome.Herbivory = primordialHerbivory + jitter(primordialHerbJitter)
		genome.Carrion = primordialCarrion + jitter(primordialCarrJitter)
		genome.Carnivory = primordialCarnivory + jitter(primordialCarnJitter)
		genome.NormalizeDiet()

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
			cfg.Population.InitialEnergy,
			cfg.Population.MaxEnergy,
			genome,
		)
		org.Brain.PlasticityEnabled = cfg.Brain.PlasticityEnabled
		org.X, org.Y = e.world.ResolveObstacles(org.X, org.Y, org.Radius())
		e.lineageFounders[id] = founderFromGenome(genome)
		e.organisms = append(e.organisms, org)
	}
}

// Config returns the active experiment configuration.
func (e *Engine) Config() experiment.Config {
	return e.cfg
}

// Tick returns the current deterministic simulation tick counter.
func (e *Engine) Tick() uint64 {
	return e.tick
}

// dayAndSeason returns deterministic day/night and seasonal climate values.
// ambientCold is in [0, 1]: 0.0 at Summer noon, ~0.35 at Summer midnight,
// ~0.65 at Winter noon (freezing all day), and 1.0 at Winter midnight.
func (e *Engine) dayAndSeason() (dayNum uint64, dayPhase, daylight float64, isNight bool, seasonName string, seasonPhase, seasonGrowth, ambientCold float64) {
	return ClimateAtTick(e.tick, e.cfg.World.DayCycleTicks, e.cfg.World.SeasonCycleTicks)
}

// ClimateAtTick computes deterministic day/night and seasonal climate metrics for any tick and cycle config.
func ClimateAtTick(tick, dayCycle, seasonCycle uint64) (dayNum uint64, dayPhase, daylight float64, isNight bool, seasonName string, seasonPhase, seasonGrowth, ambientCold float64) {
	cycle := dayCycle
	if cycle == 0 {
		cycle = fallbackDayCycleTicks
	}
	dayNum = tick/cycle + 1
	dayPhase = float64(tick%cycle) / float64(cycle)
	daylight = clamp01(daylightSinOffset + daylightSinAmplitude*math.Sin(dayPhase*2*math.Pi))
	isNight = dayPhase >= nightPhaseStart

	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycleTicks
	}
	seasonPhase = float64(tick%seasonCycle) / float64(seasonCycle)
	seasonWave := math.Sin((seasonPhase - seasonWavePhaseShift) * 2 * math.Pi)
	if seasonWave >= 0 {
		seasonGrowth = 1.0 + summerGrowthBonus*seasonWave
	} else {
		seasonGrowth = 1.0 + winterGrowthDrop*seasonWave
	}
	seasonChill := (1.0 - seasonWave) * 0.5
	nightChill := clamp01(1.0 - daylight)
	ambientCold = clamp01(seasonChillWeight*seasonChill + nightChillWeight*nightChill)

	switch {
	case seasonPhase < springEndPhase:
		seasonName = "Spring"
	case seasonPhase < summerEndPhase:
		seasonName = "Summer"
	case seasonPhase < autumnEndPhase:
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
	_, _, daylight, isNight, _, seasonPhase, seasonGrowth, ambientCold := e.dayAndSeason()

	// 1. Rebuild organism spatial index.
	e.rebuildOrganismGrid()

	// 2. Sense, think, move, forage/hunt, learn, and reproduce.
	e.newborns = e.newborns[:0]
	for i, o := range e.organisms {
		if !o.Alive {
			continue
		}

		coverFactor := e.world.CoverFactor(o.X, o.Y)
		clusterWarmth := e.clusterWarmthAt(i, o.X, o.Y)
		inputs := e.buildInputs(i, o, visionRange, daylight, ambientCold, coverFactor, clusterWarmth)

		o.PrevEnergy = o.Energy
		dx, dy := o.Step(inputs, organism.Environment{
			MaxSpeed:      maxSpeed,
			Daylight:      daylight,
			AmbientCold:   ambientCold,
			CoverFactor:   coverFactor,
			ClusterWarmth: clusterWarmth,
		})
		o.X, o.Y = e.world.Wrap(o.X+dx, o.Y+dy)
		o.X, o.Y = e.world.ResolveObstacles(o.X, o.Y, o.Radius())

		if o.Alive {
			postCover := e.world.CoverFactor(o.X, o.Y)
			e.depositOrganismScent(o, maxSpeed, postCover)
			if intensity := e.world.DangerIntensity(o.X, o.Y); intensity > 0 {
				o.DrainEnergy(organism.DangerDrainPerTick * intensity)
			}
		}
		if !o.Alive {
			continue
		}

		e.handleForaging(o, ambientCold)
		e.handleCorpseExposure(o, ambientCold)
		e.handlePredation(i, o)
		e.applyLifetimePlasticity(o, coverFactor)
		e.handleReproduction(o)
	}

	// 3. Remove dead organisms (dropping corpses), record death causes, and add newborns.
	e.reapDeadOrganisms()

	// 4. Separate any overlapping organisms across the entire map.
	e.resolveCollisions()

	// 5. Compact food, decompose aged corpses, update fertile zones, and grow daytime plants.
	e.world.CompactAndRegrow(e.rng, daylight, isNight, seasonGrowth, ambientCold, seasonPhase)
	e.world.RebuildFoodIndex()

	e.tick++
}

func (e *Engine) rebuildOrganismGrid() {
	e.orgGrid.Clear()
	e.maxOrgRadius = 0
	for i, o := range e.organisms {
		if o.Alive {
			e.orgGrid.Insert(i, o.X, o.Y)
			if r := o.Radius(); r > e.maxOrgRadius {
				e.maxOrgRadius = r
			}
		}
	}
}

// clusterWarmthAt computes smooth social warmth [0, ClusterWarmthMax) from nearby living neighbors.
// Requires e.orgGrid to be populated for the current tick.
func (e *Engine) clusterWarmthAt(selfIdx int, x, y float64) float64 {
	rSq := clusterWarmthRadius * clusterWarmthRadius
	neighborMass := 0.0
	e.orgGrid.VisitRange(x, y, clusterWarmthRadius, func(j int) {
		if j == selfIdx {
			return
		}
		other := e.organisms[j]
		if !other.Alive {
			return
		}
		dx, dy := e.world.Delta(x, y, other.X, other.Y)
		d2 := dx*dx + dy*dy
		if d2 >= rSq {
			return
		}
		proximity := 1.0 - math.Sqrt(d2)/clusterWarmthRadius
		size := other.Genome.BodySize
		if size <= 0 {
			size = 1.0
		}
		neighborMass += proximity * size
	})
	return organism.ClusterWarmth(neighborMass)
}

func (e *Engine) depositOrganismScent(o *organism.Organism, maxSpeed, coverFactor float64) {
	if maxSpeed <= 0 {
		return
	}
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	muffle := 1.0 - clamp01(coverFactor)*coverScentMuffleFrac
	amount := (scentDepositBase + scentDepositSpeedScale*(o.Speed/maxSpeed)) * size * muffle
	p := clamp01(o.Genome.ScentProfile)
	e.world.DepositChemical(world.ChemCuticle1, o.X, o.Y, amount*(1.0-p))
	e.world.DepositChemical(world.ChemCuticle2, o.X, o.Y, amount*p)
}

func (e *Engine) handleForaging(o *organism.Organism, ambientCold float64) {
	eatRange := math.Max(organism.EatRadius, o.Radius()+1.6)
	if plantEff := o.PlantEfficiency(); plantEff > 0 {
		if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, eatRange, false); eatIdx >= 0 {
			if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
				o.Feed(raw * plantEff)
			}
		}
	}
	corpseEff := o.CorpseEfficiency()
	freshMeatEff := o.MeatEfficiency() * biteDrainYieldFrac
	if corpseEff > 0 || freshMeatEff > 0 {
		freshOnly := corpseEff <= 0
		if eatIdx, _, _, _ := e.world.NearestCorpse(o.X, o.Y, eatRange, freshOnly); eatIdx >= 0 {
			corpseAge := e.world.Foods[eatIdx].Age
			spoilage := world.CorpseSpoilage(corpseAge, ambientCold)
			eff := corpseEff
			if spoilage == 0 && freshMeatEff > eff {
				eff = freshMeatEff
			}
			if eff > 0 {
				if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
					o.Feed(raw * eff)
					if spoilage > 0 {
						o.ApplyIllnessExposure(organism.CorpseEatLoad * spoilage)
					}
				}
			}
		}
	}
}

func (e *Engine) handleCorpseExposure(o *organism.Organism, ambientCold float64) {
	radius := organism.CorpseExposureRadius
	invRadius := 1.0 / radius
	rawLoad := 0.0
	e.world.VisitFoodInRange(o.X, o.Y, radius, func(f world.Food) {
		if !f.Corpse || f.Age <= world.CorpseSpoilStartAge {
			return
		}
		spoilage := world.CorpseSpoilage(f.Age, ambientCold)
		if spoilage <= 0 {
			return
		}
		dx, dy := e.world.Delta(o.X, o.Y, f.X, f.Y)
		dist := math.Hypot(dx, dy)
		if dist >= radius {
			return
		}
		prox := 1.0 - dist*invRadius
		rawLoad += organism.CorpseProximityLoad * spoilage * prox
	})
	if rawLoad > 0 {
		o.ApplyIllnessExposure(rawLoad)
	}
}

func (e *Engine) handlePredation(selfIdx int, o *organism.Organism) {
	if o.BiteEffort <= organism.BiteMinEffort || o.AttackCooldown != 0 || o.BiteDamage() <= 0 {
		return
	}
	effort := o.BiteEffort
	targetIdx, found := e.nearestBiteTarget(selfIdx, o)
	if !found {
		// Air snaps spend lighter muscular effort and a short recovery cooldown.
		o.PayBiteWhiffCost(effort)
		return
	}
	// Contact strikes expend full mandible effort and full recovery cooldown.
	o.PayBiteCost(effort)
	if !o.Alive {
		return
	}

	target := e.organisms[targetIdx]
	// Armed victims physically resist close-quarters bites (mandible clash / defensive counter-injury).
	// Scales with defender's physical BiteDamage, vitality, and whether attacker is in front of defender's jaws
	// (full head-on, tapering smoothly to 0 on a pure rear ambush).
	var counterDamage float64
	if defDamage := target.BiteDamage(); defDamage > 0 && target.MaxEnergy > 0 {
		vitality := clamp01(target.Energy / (target.MaxEnergy * biteRetaliationVitalityRef))
		facing := 1.0
		ddx, ddy := e.world.Delta(target.X, target.Y, o.X, o.Y)
		if ddx*ddx+ddy*ddy > collisionOverlapEpsSq {
			relDef := math.Abs(wrapAngle(math.Atan2(ddy, ddx) - target.Heading))
			facing = 0.5 * (1.0 + math.Cos(relDef))
		}
		counterDamage = defDamage * biteRetaliationFrac * facing * vitality
	}

	damage := o.BiteDamage() * effort
	killed, drained := target.TakeBiteDamage(damage)

	consumed := drained
	if killed {
		consumed += target.PredationKillBiomass()
	}
	gain := consumed * biteDrainYieldFrac * o.MeatEfficiency()
	o.Feed(gain)
	if counterDamage > 0 {
		o.TakeBiteDamage(counterDamage)
	}
}

func (e *Engine) applyLifetimePlasticity(o *organism.Organism, coverFactor float64) {
	if !o.Brain.PlasticityEnabled {
		return
	}
	delta := o.Energy - o.PrevEnergy
	if delta < 0 && coverFactor > 0 {
		delta = math.Min(0, delta+coverFactor*plasticityCoverOffset)
	}
	o.Brain.ApplyPlasticity(delta / plasticityRewardDivisor)
}

func (e *Engine) handleReproduction(o *organism.Organism) {
	maxPop := e.cfg.Population.MaximumSize
	if (maxPop > 0 && len(e.organisms)+len(e.newborns) >= maxPop) || !o.CanReproduce() {
		return
	}
	child := e.spawnOffspring(o)
	e.nicheCounters[int(child.Niche())].TotalBirths++
}

func (e *Engine) spawnOffspring(parent *organism.Organism) *organism.Organism {
	childID := e.nextOrgID
	e.nextOrgID++

	offsetAngle := wrapAngle(parent.Heading + math.Pi + (e.rng.Float64()*2.0-1.0)*offspringSpawnRearJitter)
	spawnDist := parent.Radius() * offspringSpawnRadiusMult
	cx, cy := e.world.Wrap(
		parent.X+math.Cos(offsetAngle)*spawnDist,
		parent.Y+math.Sin(offsetAngle)*spawnDist,
	)

	child := parent.Reproduce(
		childID, childID,
		cx, cy,
		e.cfg.Population.MaxEnergy,
		e.cfg.Brain.RecurrentConnections,
		e.rng,
	)
	child.Brain.PlasticityEnabled = e.cfg.Brain.PlasticityEnabled
	child.X, child.Y = e.world.ResolveObstacles(child.X, child.Y, child.Radius())
	e.maybeForkLineage(child)
	e.newborns = append(e.newborns, child)
	return child
}

func (e *Engine) reapDeadOrganisms() {
	alive := e.organisms[:0]
	for _, o := range e.organisms {
		if o.Alive {
			alive = append(alive, o)
			continue
		}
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
		case organism.DeathIllness:
			e.nicheCounters[ni].Deaths.Illness++
		default:
			e.nicheCounters[ni].Deaths.Starvation++
		}
		e.world.AddFood(o.X, o.Y, o.CorpseEnergy(killedByPred), true)
	}
	e.organisms = append(alive, e.newborns...)
}

// nearestBiteTarget finds the closest living organism within edge-to-edge mandible reach
// and inside the organism's physical forward jaw cone (no hardcoded palatability or kin-protection
// rules — prey selection must emerge from evolution).
func (e *Engine) nearestBiteTarget(selfIdx int, self *organism.Organism) (bestIdx int, found bool) {
	maxOtherR := e.maxOrgRadius
	if maxOtherR <= 0 {
		maxOtherR = organism.BaseBodyRadius
	}
	searchRange := self.Radius() + maxOtherR + biteReachPadding
	bestIdx = -1
	bestDistSq := searchRange * searchRange
	bestID := uint64(0)

	e.orgGrid.VisitRange(self.X, self.Y, searchRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		maxReach := self.Radius() + other.Radius() + biteReachPadding
		if d2 > maxReach*maxReach || d2 > bestDistSq {
			return
		}
		if d2 > collisionOverlapEpsSq {
			rel := wrapAngle(math.Atan2(ody, odx) - self.Heading)
			if math.Abs(rel) > biteHalfConeRad {
				return
			}
		}
		if !found || d2 < bestDistSq || other.ID < bestID {
			found = true
			bestIdx = otherIdx
			bestDistSq = d2
			bestID = other.ID
		}
	})
	return bestIdx, found
}

// resolveCollisions enforces non-overlapping body separation across all organisms.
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

	maxRadius := 0.0
	for _, o := range e.organisms {
		if r := o.Radius(); r > maxRadius {
			maxRadius = r
		}
	}
	if maxRadius <= 0 {
		return
	}

	for iter := 0; iter < collisionIterations; iter++ {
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
			searchR := ra + maxRadius
			e.orgGrid.VisitRange(a.X, a.Y, searchR, func(j int) {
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
				if d2 < collisionOverlapEpsSq {
					angle := float64((i+j)%overlapFallbackAngles) * (2.0 * math.Pi / float64(overlapFallbackAngles))
					nx, ny = math.Cos(angle), math.Sin(angle)
					overlap = minDist
				} else {
					dist := math.Sqrt(d2)
					nx, ny = dx/dist, dy/dist
					overlap = minDist - dist
				}
				half := overlap * collisionHalfPushScale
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
			o.X, o.Y = e.world.ResolveObstacles(o.X, o.Y, o.Radius())
		}
	}
}

func founderFromGenome(g genetics.Genome) lineageFounder {
	return lineageFounder{
		Herbivory:   g.Herbivory,
		Carrion:     g.Carrion,
		Carnivory:   g.Carnivory,
		BodySize:    g.BodySize,
		Armor:       g.Armor,
		VisionAngle: g.VisionAngle,
		EyeAngle:    g.EyeAngle,
	}
}

// maybeForkLineage assigns a newborn its own LineageID when it diverges substantially
// from its lineage founder's diet, body size, armor, or vision optics.
func (e *Engine) maybeForkLineage(child *organism.Organism) {
	f, ok := e.lineageFounders[child.LineageID]
	if !ok {
		e.lineageFounders[child.LineageID] = founderFromGenome(child.Genome)
		return
	}
	founderGenome := genetics.Genome{
		Herbivory:   f.Herbivory,
		Carrion:     f.Carrion,
		Carnivory:   f.Carnivory,
		BodySize:    f.BodySize,
		Armor:       f.Armor,
		VisionAngle: f.VisionAngle,
		EyeAngle:    f.EyeAngle,
	}
	dietDist := child.Genome.DietDistance(founderGenome)
	if dietDist >= lineageForkDietDist || child.Genome.GenomeDistance(founderGenome) >= lineageForkGenomeDist {
		child.LineageID = child.ID
		e.lineageFounders[child.ID] = founderFromGenome(child.Genome)
	}
}

func cloneSlice[T any](src []T) []T {
	dst := make([]T, len(src))
	copy(dst, src)
	return dst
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
	return max(0.0, min(1.0, v))
}
