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

	// Primordial starter population diet weights and initial variation.
	primordialHerbivory  = 0.78
	primordialCarrion    = 0.12
	primordialCarnivory  = 0.10
	primordialHerbJitter = 0.06
	primordialCarrJitter = 0.05
	primordialCarnJitter = 0.04

	// Day/night and seasonal climate parameters.
	fallbackDayCycleTicks    = 400
	fallbackSeasonCycleTicks = 32000
	daylightSinOffset        = 0.50
	daylightSinAmplitude     = 0.72
	nightPhaseStart          = 0.50
	springEndPhase           = 0.25
	summerEndPhase           = 0.50
	autumnEndPhase           = 0.75
	summerGrowthBonus        = 0.50 // Peak Summer growth = 1.50x
	winterGrowthDrop         = 0.70 // Deep Winter growth = 0.30x
	seasonChillWeight        = 0.65 // Seasonal share of ambientCold (Winter noon ~0.65)
	nightChillWeight         = 0.35 // Diurnal share of ambientCold (Summer midnight ~0.35)

	// Scent deposit, predation, plasticity, and reproduction parameters.
	scentDepositBase         = 0.018
	scentDepositSpeedScale   = 0.055
	coverScentMuffleFrac     = 0.85 // Deep inside cover muffles emitted scent by 85%
	clusterWarmthRadius      = 6.0  // Close-proximity radius for social clustering warmth
	biteReachPadding         = 0.50
	killBonusPerBodySize     = 26.0
	biteDrainYieldFrac       = 0.80
	plasticityCoverOffset    = 0.15
	plasticityRewardDivisor  = 10.0
	offspringSpawnRadiusMult = 2.05

	// Palatability and kin-protection parameters.
	palatabilityCarrionPenalty   = 0.50
	palatabilityCarnivoryPenalty = 0.40
	palatabilityMinFloor         = 0.35
	kinProtectionMinCarnivory    = 0.45
	tieBreakEpsilon              = 1e-9

	// Body-separation collision solver parameters.
	collisionIterations    = 3
	maxDietRadiusMult      = 1.35
	maxBodySize            = 1.45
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
	VisionAngle float64 `json:"v"`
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
			1.0, // Initial founders start mature; all offspring begin as nymphs.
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
	cycle := e.cfg.World.DayCycleTicks
	if cycle == 0 {
		cycle = fallbackDayCycleTicks
	}
	dayNum = e.tick/cycle + 1
	dayPhase = float64(e.tick%cycle) / float64(cycle)
	daylight = clamp01(daylightSinOffset + daylightSinAmplitude*math.Sin(dayPhase*2*math.Pi))
	isNight = dayPhase >= nightPhaseStart

	seasonCycle := e.cfg.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycleTicks
	}
	seasonPhase = float64(e.tick%seasonCycle) / float64(seasonCycle)
	seasonWave := math.Sin(seasonPhase * 2 * math.Pi)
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

	// 1. Rebuild organism spatial index and count living population per derived niche.
	nichePop := e.rebuildOrganismGrid()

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
				o.DrainEnergy(organism.DangerDrainPerTick * intensity * o.Vulnerability())
			}
		}
		if !o.Alive {
			continue
		}

		e.handleForaging(o)
		e.handlePredation(i, o)
		e.applyLifetimePlasticity(o, coverFactor)
		e.handleReproduction(i, o, nichePop)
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

func (e *Engine) rebuildOrganismGrid() [numNiches]int {
	e.orgGrid.Clear()
	var nichePop [numNiches]int
	for i, o := range e.organisms {
		if o.Alive {
			e.orgGrid.Insert(i, o.X, o.Y)
			nichePop[int(o.Niche())]++
		}
	}
	return nichePop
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

func (e *Engine) handleForaging(o *organism.Organism) {
	if plantEff := o.PlantEfficiency(); plantEff > 0 {
		if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, false); eatIdx >= 0 {
			if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
				o.Feed(raw * plantEff)
			}
		}
	}
	if corpseEff := o.CorpseEfficiency(); corpseEff > 0 {
		if eatIdx, _, _, _ := e.world.NearestFoodByKind(o.X, o.Y, organism.EatRadius, true); eatIdx >= 0 {
			if raw := e.world.ConsumeFood(eatIdx); raw > 0 {
				o.Feed(raw * corpseEff)
			}
		}
	}
}

func (e *Engine) handlePredation(selfIdx int, o *organism.Organism) {
	if o.BiteEffort <= organism.BiteMinEffort || o.AttackCooldown != 0 || o.BiteDamage() <= 0 {
		return
	}
	biteRange := math.Max(o.Radius()+organism.BaseBodyRadius+biteReachPadding, organism.AttackRadius)
	targetIdx, found := e.nearestBiteTarget(selfIdx, o, biteRange)
	if !found {
		return
	}

	target := e.organisms[targetIdx]
	effort := o.BiteEffort
	damage := o.BiteDamage() * effort * target.Vulnerability()
	o.PayBiteCost(effort)
	killed, drained := target.TakeBiteDamage(damage)

	palatability := targetPalatability(target.Genome)
	killBonus := 0.0
	if killed {
		killBonus = killBonusPerBodySize * target.Genome.BodySize
	}
	gain := (drained*biteDrainYieldFrac + killBonus) * o.MeatEfficiency() * palatability
	o.Feed(gain)
}

func (e *Engine) applyLifetimePlasticity(o *organism.Organism, coverFactor float64) {
	if !o.Brain.PlasticityEnabled {
		return
	}
	delta := o.Energy - o.PrevEnergy
	if delta < 0 && coverFactor > 0 {
		// Calm resting/dormancy in cover should not negatively reinforce resting circuits;
		// heavy damage (combat or danger zones) still yields negative reward.
		delta = math.Min(0, delta+coverFactor*plasticityCoverOffset)
	}
	o.Brain.ApplyPlasticity(delta / plasticityRewardDivisor)
}

func (e *Engine) handleReproduction(selfIdx int, o *organism.Organism, nichePop [numNiches]int) {
	maxPop := e.cfg.Population.MaximumSize
	if (maxPop > 0 && len(e.organisms)+len(e.newborns) >= maxPop) || !o.CanInitiateMating() {
		return
	}

	if mateIdx, foundMate := e.findCompatibleMate(selfIdx, o, organism.MateRadius); foundMate {
		mate := e.organisms[mateIdx]
		child := e.spawnOffspring(o, mate)
		ni := int(child.Niche())
		e.nicheCounters[ni].TotalBirths++
		e.nicheCounters[ni].SexualBirths++
		return
	}

	if !o.CanReproduceAsexual() {
		return
	}
	pop := nichePop[int(o.Niche())]
	taperSpan := float64(organism.AsexualFallbackZeroPop - organism.AsexualFallbackFullPop)
	asexualChance := clamp01(float64(organism.AsexualFallbackZeroPop-pop) / taperSpan)
	if asexualChance > 0 && (asexualChance >= 1.0 || e.rng.Float64() < asexualChance) {
		child := e.spawnOffspring(o, nil)
		ni := int(child.Niche())
		e.nicheCounters[ni].TotalBirths++
	}
}

func (e *Engine) spawnOffspring(parentA, parentB *organism.Organism) *organism.Organism {
	childID := e.nextOrgID
	e.nextOrgID++

	offsetAngle := (e.rng.Float64()*2.0 - 1.0) * math.Pi
	spawnDist := parentA.Radius() * offspringSpawnRadiusMult
	cx, cy := e.world.Wrap(
		parentA.X+math.Cos(offsetAngle)*spawnDist,
		parentA.Y+math.Sin(offsetAngle)*spawnDist,
	)

	var child *organism.Organism
	if parentB != nil {
		child = parentA.ReproduceSexual(
			parentB,
			childID, childID,
			cx, cy,
			e.cfg.Population.MaxEnergy,
			e.cfg.Brain.MaxNeurons,
			e.cfg.Brain.RecurrentConnections,
			e.rng,
		)
	} else {
		child = parentA.Reproduce(
			childID, childID,
			cx, cy,
			e.cfg.Population.MaxEnergy,
			e.cfg.Brain.MaxNeurons,
			e.cfg.Brain.RecurrentConnections,
			e.rng,
		)
	}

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
		default:
			e.nicheCounters[ni].Deaths.Starvation++
		}
		e.world.AddFood(o.X, o.Y, o.CorpseEnergy(killedByPred), true)
	}
	e.organisms = append(alive, e.newborns...)
}

func targetPalatability(g genetics.Genome) float64 {
	p := 1.0 - palatabilityCarrionPenalty*g.Carrion - palatabilityCarnivoryPenalty*g.Carnivory
	return math.Max(palatabilityMinFloor, p)
}

func (e *Engine) nearestBiteTarget(selfIdx int, self *organism.Organism, maxRange float64) (bestIdx int, found bool) {
	bestIdx = -1
	bestPal := -1.0
	bestDistSq := maxRange * maxRange
	bestID := uint64(0)

	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		// Avoid attacking close kin carnivores if an easier target exists.
		if other.LineageID == self.LineageID && other.Genome.Carnivory >= kinProtectionMinCarnivory {
			return
		}
		odx, ody := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := odx*odx + ody*ody
		if d2 > maxRange*maxRange {
			return
		}
		pal := targetPalatability(other.Genome)
		betterPal := pal > bestPal+tieBreakEpsilon
		samePal := math.Abs(pal-bestPal) <= tieBreakEpsilon
		if !found || betterPal || (samePal && d2 < bestDistSq) || (samePal && d2 == bestDistSq && other.ID < bestID) {
			found = true
			bestIdx = otherIdx
			bestPal = pal
			bestDistSq = d2
			bestID = other.ID
		}
	})
	return bestIdx, found
}

// findCompatibleMate enables emergent speciation: two adults can mate when their combined
// ecological and morphological genome distance is within MateGenomeDistance.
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
		if self.Genome.GenomeDistance(other.Genome) > organism.MateGenomeDistance {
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

	const maxPairContact = organism.BaseBodyRadius * maxDietRadiusMult * maxBodySize * 2.0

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
		VisionAngle: g.VisionAngle,
	}
}

// maybeForkLineage assigns a newborn its own LineageID when it diverges substantially
// from its lineage founder's diet, body size, or vision optics.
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
		VisionAngle: f.VisionAngle,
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
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
