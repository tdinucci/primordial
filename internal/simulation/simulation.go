// Package simulation provides the core Simulation interface, engine loop,
// and deterministic tick/PRNG orchestration.
package simulation

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"sort"
	"strings"
	"sync"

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

	// Primordial starter population diet weights and broad natural standing variation
	// so early ecosystems contain proto-herbivores, generalists, scavengers, and hunters.
	primordialHerbivory    = 0.50
	primordialCarrion      = 0.28
	primordialCarnivory    = 0.22
	primordialHerbJitter   = 0.30
	primordialCarrJitter   = 0.32
	primordialCarnJitter   = 0.24
	primordialScavShare    = 0.08  // ~8% primordial carrion-foraging guild with basic ChemB stereo wiring
	primordialPredShare    = 0.025 // ~2.5% primordial hunter guild with basic ChemC/D stereo wiring
	initialDetritusMinPop  = 20
	initialDetritusEnergy  = 120.0
	initialDetritusDivisor = 6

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
	summerGrowthBonus        = 0.45  // Peak Summer growth = 1.45x
	winterGrowthDrop         = 0.85  // Deep Winter growth = 0.15x (true lean Winter rewarding burrow torpor, huddling & frozen-carcass scavenging)
	seasonChillWeight        = 0.65  // Seasonal share of ambientCold (Winter noon ~0.65)
	nightChillWeight         = 0.35  // Diurnal share of ambientCold (Summer midnight ~0.35)

	// Scent deposit, foraging, predation, plasticity, and reproduction parameters.
	// Low resting odor (scentDepositBase) vs. strong motion trail (scentDepositSpeedScale)
	// lets motionless prey behind obstacles fade from smell as well as sight ("freeze-stealth"),
	// rewarding recurrent tracking in predators and state-holding in prey.
	scentDepositBase         = 0.012
	scentDepositSpeedScale   = 0.055
	coverScentMuffleFrac     = 0.85          // Deep inside cover muffles emitted scent by 85%
	clusterWarmthRadius      = 8.0           // Close-proximity radius for social clustering warmth
	mouthVolumeBase          = 12.0          // Max raw tissue energy per bite at BodySize=1.0, BiteEffort=1.0
	plantEnergyDensityFrac   = 0.40          // Fibrous foliage bite energy relative to dense animal tissue (~4.8 raw/tick)
	forageEfficiencyRamp     = 0.25          // Shared digestion efficiency at which a full physical mouthful is taken
	foodReachPadding         = 1.6           // Extra mouth reach beyond physical body radius for plants/carcasses
	mouthOverlapRadiusFrac   = 0.75          // Food directly under body center (<= 0.75*Radius) is always inside the mouth
	biteReachPadding         = 0.65          // Mandible reach beyond physical body contact
	biteHalfConeRad          = math.Pi / 3.0 // ±60° (120° total) shared physical forward mouth/jaw cone
	biteDrainYieldFrac       = 0.85          // Strictly < 1.0 with dietEfficiencyMax=0.95 (trophic energy loss)
	plasticityRewardDivisor  = 10.0          // Scales RPE energy units into [-1, +1] neuromodulator range
	plasticityBaselineAlpha  = 0.02          // ~50-tick EMA smoothing window for expected per-tick energy change
	painPlasticityPenalty    = 0.60          // Nociceptive aversive reinforcement per unit of new AcutePain in [0, 1]
	offspringSpawnRadiusMult = 2.05
	offspringSpawnRearJitter = 0.60 // ±~34° behind parent's tail so newborn never spawns in front of jaws

	// Body-separation collision solver parameters.
	collisionIterations    = 3
	collisionOverlapEpsSq  = 1e-12
	collisionHalfPushScale = 0.52
	overlapFallbackAngles  = 16

	// Lineage divergence forking thresholds and establishment criteria.
	LineageForkDietDist    = 0.40
	LineageForkGenomeDist  = 0.58
	EstablishedForkMinPop  = 3
	EstablishedForkGenSpan = 2
	maxRecentForks         = 24
)

// Simulation defines the core contract implemented by the Primordial engine.
type Simulation interface {
	Step()
	Snapshot() WorldSnapshot
	Save(path string) error
	Load(path string) error
}

// lineageFounder captures the reference traits and origin metadata of a lineage's founder.
type lineageFounder struct {
	Herbivory       float64 `json:"h"`
	Carrion         float64 `json:"c"`
	Carnivory       float64 `json:"p"`
	BodySize        float64 `json:"s"`
	Armor           float64 `json:"a,omitempty"`
	JawPower        float64 `json:"j,omitempty"`
	Insulation      float64 `json:"i,omitempty"`
	SmellGain       float64 `json:"g,omitempty"`
	VisionAngle     float64 `json:"v"`
	EyeAngle        float64 `json:"e,omitempty"`
	Origin          string  `json:"origin,omitempty"`
	ParentLineageID uint64  `json:"parent_lineage_id,omitempty"`
	FoundedTick     uint64  `json:"founded_tick,omitempty"`
	FounderGen      uint32  `json:"founder_gen,omitempty"`
	Trigger         string  `json:"trigger,omitempty"`
	DietDistance    float64 `json:"diet_distance,omitempty"`
	GenomeDistance  float64 `json:"genome_distance,omitempty"`
	Reason          string                   `json:"reason,omitempty"`
	Detail          string                   `json:"detail,omitempty"`
	Established     bool                     `json:"established,omitempty"`
	MigrationPath   []evolution.MigrationHop `json:"migration_path,omitempty"`
}

type orgSense struct {
	inputs        [organism.NumInputs]float64
	coverFactor   float64
	clusterWarmth float64
	localCold     float64
	decayScent    float64
}

// Engine is the deterministic artificial-life simulation engine.
type Engine struct {
	cfg          experiment.Config
	pcg          *rand.PCG
	rng          *rand.Rand
	world        *world.World
	orgGrid      *world.SpatialGrid
	organisms    []*organism.Organism
	newborns     []*organism.Organism
	tickOrder    []int
	senseBuf     []orgSense
	pushX        []float64
	pushY        []float64
	maxOrgRadius float64

	tick            uint64
	nextOrgID       uint64
	nodeName        string
	nicheCounters   [numNiches]evolution.NicheCounters
	lineageFounders map[uint64]lineageFounder
	recentForks     []evolution.EstablishedFork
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

	w := world.NewWithOptions(
		cfg.World.Width,
		cfg.World.Height,
		cfg.World.FoodDensity,
		cfg.World.FoodEnergy,
		cfg.World.FoodRegrowthRate,
		world.WorldOptions{
			FoodZoneCount:      cfg.World.FoodZoneCount,
			SafeZoneCount:      cfg.World.SafeZoneCount,
			ObstacleCount:      cfg.World.ObstacleCount,
			RidgeShare:         cfg.World.RidgeShare,
			ThermalGradient:    cfg.World.ThermalGradient,
			CorpseFullRotTicks: cfg.World.CorpseFullRotTicks,
			CorpseDecayTicks:   cfg.World.CorpseDecayTicks,
		},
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

	scavCount := 0
	predCount := 0
	if cfg.Population.InitialSize >= initialDetritusMinPop {
		scavCount = max(1, int(math.Round(float64(cfg.Population.InitialSize)*primordialScavShare)))
		predCount = max(1, int(math.Round(float64(cfg.Population.InitialSize)*primordialPredShare)))
	}

	hasConn := func(conns []genetics.GeneConnection, from, to int) bool {
		for idx := range conns {
			if conns[idx].From == from && conns[idx].To == to {
				return true
			}
		}
		return false
	}

	upsertConn := func(g *genetics.Genome, from, to int, weight float64) {
		for idx := range g.Connections {
			if g.Connections[idx].From == from && g.Connections[idx].To == to {
				g.Connections[idx].Weight = weight
				return
			}
		}
		g.Connections = append(g.Connections, genetics.GeneConnection{
			From:   from,
			To:     to,
			Weight: weight,
		})
	}

	outMove := organism.NumInputs + organism.OutputMove
	outTurn := organism.NumInputs + organism.OutputTurn
	outBite := organism.NumInputs + organism.OutputBite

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

		switch {
		case i < scavCount:
			// Primordial carrion-foraging guild: clean ChemB stereo-homing reflex without
			// random eye-noise drowning out faint downwind carrion gradients, plus light
			// nociception evasion and small exploratory synapses for evolution to build on.
			genome.Herbivory = 0.14 + jitter(0.06)
			genome.Carrion = 0.80 + jitter(0.08)
			genome.Carnivory = 0.06 + jitter(0.04)
			genome.SmellGain = 1.35 + jitter(0.20)
			genome.Connections = genome.Connections[:0]
			if len(genome.Biases) > outBite {
				genome.Biases[outMove] = 0.25 + jitter(0.15)
				genome.Biases[outTurn] = jitter(0.05)
				genome.Biases[outBite] = 0.10 + jitter(0.10)
			}
			turnW := 6.0 + jitter(1.0)
			biteW := 2.5 + jitter(0.5)
			brakeW := -0.7 + jitter(0.2)
			upsertConn(&genome, organism.InputChemBLeft, outTurn, -turnW)
			upsertConn(&genome, organism.InputChemBRight, outTurn, turnW)
			upsertConn(&genome, organism.InputChemBLeft, outBite, biteW)
			upsertConn(&genome, organism.InputChemBRight, outBite, biteW)
			upsertConn(&genome, organism.InputChemBLeft, outMove, brakeW)
			upsertConn(&genome, organism.InputChemBRight, outMove, brakeW)
			upsertConn(&genome, organism.InputPainFrontLeft, outTurn, 1.5+jitter(0.3))
			upsertConn(&genome, organism.InputPainFrontRight, outTurn, -1.5+jitter(0.3))
			upsertConn(&genome, organism.InputPainRearLeft, outMove, 1.2+jitter(0.3))
			upsertConn(&genome, organism.InputPainRearRight, outMove, 1.2+jitter(0.3))
			for k := 0; k < 3; k++ {
				from := e.rng.IntN(organism.NumInputs)
				to := organism.NumInputs + e.rng.IntN(organism.NumOutputs)
				if !hasConn(genome.Connections, from, to) {
					upsertConn(&genome, from, to, jitter(0.20))
				}
			}
		case i < scavCount+predCount:
			// Primordial hunter guild: modest carnivory + basic body-odor (ChemC/D) stereo homing.
			genome.Herbivory = 0.22 + jitter(0.08)
			genome.Carrion = 0.10 + jitter(0.06)
			genome.Carnivory = 0.68 + jitter(0.10)
			if len(genome.Biases) > outMove {
				genome.Biases[outMove] = 0.5 + jitter(0.2)
			}
			turnW := 1.2 + jitter(0.3)
			biteW := 0.9 + jitter(0.25)
			upsertConn(&genome, organism.InputChemCLeft, outTurn, -turnW)
			upsertConn(&genome, organism.InputChemCRight, outTurn, turnW)
			upsertConn(&genome, organism.InputChemDLeft, outTurn, -turnW)
			upsertConn(&genome, organism.InputChemDRight, outTurn, turnW)
			upsertConn(&genome, organism.InputChemCLeft, outBite, biteW)
			upsertConn(&genome, organism.InputChemCRight, outBite, biteW)
			upsertConn(&genome, organism.InputChemDLeft, outBite, biteW)
			upsertConn(&genome, organism.InputChemDRight, outBite, biteW)
		default:
			// Primordial ancestors: proto-herbivores with broad natural standing variation so
			// lineages can also radiate organically into scavenging, omnivory, and predation.
			genome.Herbivory = primordialHerbivory + jitter(primordialHerbJitter)
			genome.Carrion = primordialCarrion + jitter(primordialCarrJitter)
			genome.Carnivory = primordialCarnivory + jitter(primordialCarnJitter)
		}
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
		e.lineageFounders[id] = seedFounderFromGenome(genome)
		e.organisms = append(e.organisms, org)
	}

	// Scatter modest initial organic detritus/carcasses so early scavenging traits and
	// ChemB wiring aren't purged on tick 1 before the first natural deaths occur.
	if cfg.World.FoodDensity > 0 && cfg.Population.InitialSize >= initialDetritusMinPop {
		detritusCount := cfg.Population.InitialSize / initialDetritusDivisor
		for i := 0; i < detritusCount; i++ {
			dx := e.rng.Float64() * cfg.World.Width
			dy := e.rng.Float64() * cfg.World.Height
			if e.world.InObstacle(dx, dy) {
				continue
			}
			e.world.AddFood(dx, dy, initialDetritusEnergy, true)
			if len(e.world.Foods) > 0 {
				f := &e.world.Foods[len(e.world.Foods)-1]
				fullRot := int(e.world.CorpseFullRotTicks)
				if fullRot <= 0 {
					fullRot = world.CorpseFullRotTicks
				}
				f.Age = uint16(e.rng.IntN(fullRot))
				f.Decay = float64(f.Age) / float64(fullRot)
			}
		}
		e.world.RebuildFoodIndex()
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
	return ClimateAtTickWithSeason(
		e.tick,
		e.cfg.World.DayCycleTicks,
		e.cfg.World.SeasonCycleTicks,
		e.cfg.World.SummerGrowthBonus,
		e.cfg.World.WinterGrowthDrop,
	)
}

// ClimateAtTick computes deterministic day/night and seasonal climate metrics using baseline seasonal swings.
func ClimateAtTick(tick, dayCycle, seasonCycle uint64) (dayNum uint64, dayPhase, daylight float64, isNight bool, seasonName string, seasonPhase, seasonGrowth, ambientCold float64) {
	return ClimateAtTickWithSeason(tick, dayCycle, seasonCycle, summerGrowthBonus, winterGrowthDrop)
}

// ClimateAtTickWithSeason computes deterministic day/night and seasonal climate metrics with configurable
// Summer growth bonus and Winter growth drop.
func ClimateAtTickWithSeason(tick, dayCycle, seasonCycle uint64, summerBonus, winterDrop float64) (dayNum uint64, dayPhase, daylight float64, isNight bool, seasonName string, seasonPhase, seasonGrowth, ambientCold float64) {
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
		seasonGrowth = 1.0 + summerBonus*seasonWave
	} else {
		seasonGrowth = 1.0 + winterDrop*seasonWave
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

// visionDaylight returns effective optical daylight after applying any world ambient_light_scale
// (1.0 on sunlit worlds; < 1.0 on twilight/subterranean worlds).
func (e *Engine) visionDaylight(daylight float64) float64 {
	scale := e.cfg.World.AmbientLightScale
	if scale <= 0 || scale >= 1.0 {
		return clamp01(daylight)
	}
	return clamp01(daylight * scale)
}

// Step advances the simulation by exactly one deterministic tick.
func (e *Engine) Step() {
	visionRange := e.cfg.Population.VisionRange
	maxSpeed := e.cfg.Population.MaxSpeed
	_, _, daylight, isNight, _, seasonPhase, seasonGrowth, ambientCold := e.dayAndSeason()
	visDaylight := e.visionDaylight(daylight)

	// 1. Ensure static zone spatial index and rebuild organism spatial index before parallel sensing.
	e.world.EnsureZoneIndex()
	e.rebuildOrganismGrid()

	// 2a. Parallel read-only sensing phase: every living organism perceives the start-of-tick
	//     world independently into its own senseBuf slot (deterministic and race-free).
	n := len(e.organisms)
	if cap(e.senseBuf) < n {
		e.senseBuf = make([]orgSense, n)
	} else {
		e.senseBuf = e.senseBuf[:n]
	}
	senseChunk := func(start, end int) {
		for i := start; i < end; i++ {
			o := e.organisms[i]
			if !o.Alive {
				continue
			}
			coverFactor := e.world.CoverFactor(o.X, o.Y)
			clusterWarmth := e.clusterWarmthAt(i, o.X, o.Y)
			localCold := e.world.LocalAmbientCold(ambientCold, o.Y)
			decayScent := e.world.ChemicalAt(world.ChemDecay, o.X, o.Y)
			e.senseBuf[i] = orgSense{
				inputs:        e.buildInputs(i, o, visionRange, visDaylight, seasonPhase, localCold, coverFactor, clusterWarmth),
				coverFactor:   coverFactor,
				clusterWarmth: clusterWarmth,
				localCold:     localCold,
				decayScent:    decayScent,
			}
		}
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > 1 && n >= 32 {
		if workers > n {
			workers = n
		}
		chunkSize := (n + workers - 1) / workers
		var wg sync.WaitGroup
		for w := 1; w < workers; w++ {
			start := w * chunkSize
			if start >= n {
				break
			}
			end := min(n, start+chunkSize)
			wg.Add(1)
			go func(s, en int) {
				defer wg.Done()
				senseChunk(s, en)
			}(start, end)
		}
		senseChunk(0, min(n, chunkSize))
		wg.Wait()
	} else {
		senseChunk(0, n)
	}

	// 2b. Think, move, forage/hunt, learn, and reproduce in a deterministically shuffled order
	//     so older organisms do not get permanent first-strike priority over younger ones.
	if cap(e.tickOrder) < n {
		e.tickOrder = make([]int, n)
	} else {
		e.tickOrder = e.tickOrder[:n]
	}
	for i := 0; i < n; i++ {
		e.tickOrder[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := e.rng.IntN(i + 1)
		e.tickOrder[i], e.tickOrder[j] = e.tickOrder[j], e.tickOrder[i]
	}

	e.newborns = e.newborns[:0]
	for _, i := range e.tickOrder {
		o := e.organisms[i]
		if !o.Alive {
			continue
		}
		sb := &e.senseBuf[i]

		dx, dy := o.Step(sb.inputs, organism.Environment{
			MaxSpeed:      maxSpeed,
			Daylight:      visDaylight,
			AmbientCold:   sb.localCold,
			CoverFactor:   sb.coverFactor,
			ClusterWarmth: sb.clusterWarmth,
			DecayScent:    sb.decayScent,
		})
		nx, ny := e.world.Wrap(o.X+dx, o.Y+dy)
		var hitRock bool
		var impactAngle float64
		o.X, o.Y, hitRock, impactAngle = e.world.ResolveObstaclesWithImpact(nx, ny, o.Radius())
		if hitRock && o.Alive && maxSpeed > 0 {
			relAngle := wrapAngle(impactAngle - o.Heading)
			o.ApplyRockImpact(o.Speed/maxSpeed, relAngle)
		}
		if !o.Alive {
			continue
		}

		postCover := e.world.CoverFactor(o.X, o.Y)
		e.depositOrganismScent(o, maxSpeed, postCover)
		e.handleBite(i, o)
		e.applyLifetimePlasticity(o)
		e.handleReproduction(o)
		// Snapshot PrevEnergy AFTER reproduction (not before Step) so:
		//   1. Spending energy to divide does not look like a negative surprise next tick.
		//   2. Any predator bite taken between this turn and next turn IS captured in delta!
		o.PrevEnergy = o.Energy
	}

	// 3. Remove dead organisms (dropping corpses), record death causes, add newborns,
	//    and check whether any forked lineages just reached established status.
	hadNewborns := len(e.newborns) > 0
	e.reapDeadOrganisms()
	if hadNewborns {
		e.checkEstablishedForks()
	}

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

// inForwardJawCone reports whether a target at offset (dx, dy) lies inside the organism's
// shared physical forward mouth/jaw cone (±biteHalfConeRad) or within body-overlap grace radius.
func inForwardJawCone(dx, dy, distSq, heading, overlapRadius float64) bool {
	if distSq <= overlapRadius*overlapRadius {
		return true
	}
	rel := wrapAngle(math.Atan2(dy, dx) - heading)
	return math.Abs(rel) <= biteHalfConeRad
}

// handleBite resolves all active mouth/mandible actions driven by motor output 2 (OutputBite):
// grazing plants, eating carcasses, striking living organisms (for predation or self-defense),
// or snapping at empty air. When BiteEffort <= BiteMinEffort, the mouth stays closed at zero cost.
func (e *Engine) handleBite(selfIdx int, o *organism.Organism) {
	if o.BiteEffort <= organism.BiteMinEffort {
		return
	}
	effort := o.BiteEffort

	// Compare the closest edible food item and closest living organism in the forward jaw cone
	// using pure surface-gap physics: whichever touches the mouth first gets bitten.
	foodIdx, foodEff, foodDensity, foodGap, hasFood := e.nearestEdibleFoodInCone(o)
	targetIdx, orgGap, hasOrg := -1, math.Inf(1), false
	if o.AttackCooldown == 0 && o.BiteDamage() > 0 {
		targetIdx, orgGap, hasOrg = e.nearestBiteTargetWithGap(selfIdx, o)
	}

	if hasFood && (!hasOrg || foodGap <= orgGap) {
		if e.consumeFoodBite(o, foodIdx, foodEff, foodDensity, effort) {
			o.PayGrazeCost(effort)
			return
		}
	}
	if hasOrg {
		e.strikePrey(o, targetIdx, effort)
		return
	}

	// Empty air snap (no food or organism in the jaw cone):
	// always pays the base jaw muscular cost, plus heavy mandible whiff cost & cooldown when off cooldown.
	o.PayGrazeCost(effort)
	if !o.Alive {
		return
	}
	if o.AttackCooldown == 0 && o.BiteDamage() > 0 {
		o.PayBiteWhiffCost(effort)
	}
}

func (e *Engine) nearestEdibleFoodInCone(o *organism.Organism) (bestIdx int, bestEff, bestDensity, bestGap float64, found bool) {
	if math.Max(0, o.MaxEnergy-o.Energy) <= 0 {
		return -1, 0, 0, math.Inf(1), false
	}
	eatRange := math.Max(organism.EatRadius, o.Radius()+foodReachPadding)
	overlapRadius := o.Radius() * mouthOverlapRadiusFrac
	plantEff := o.PlantEfficiency()
	corpseEff := o.CorpseEfficiency()
	freshMeatEff := o.MeatEfficiency() * biteDrainYieldFrac

	bestIdx = -1
	bestDistSq := eatRange*eatRange + 1.0
	bestID := uint64(0)

	e.world.VisitFoodIndexInRange(o.X, o.Y, eatRange, func(idx int, f world.Food, dx, dy, d2 float64) {
		if !inForwardJawCone(dx, dy, d2, o.Heading, overlapRadius) {
			return
		}
		var eff, density float64
		if f.Corpse {
			decay := f.DecayProgress()
			// Predators digest fresh kills well, while bacterial spoilage rapidly reduces fresh-meat yield.
			// Scavengers' acidic guts digest carcasses across all stages (0.60x fresh -> 1.00x ripened carrion).
			freshWeight := (1.0 - decay) * (1.0 - decay)
			carrionWeight := 0.60 + 0.40*decay
			eff = math.Min(0.95, freshMeatEff*freshWeight+corpseEff*carrionWeight)
			density = 1.0
		} else {
			eff = plantEff
			density = plantEnergyDensityFrac
		}
		if eff <= 0 {
			return
		}
		if bestIdx < 0 || d2 < bestDistSq || (d2 == bestDistSq && f.ID < bestID) {
			bestIdx = idx
			bestEff = eff
			bestDensity = density
			bestDistSq = d2
			bestID = f.ID
			found = true
		}
	})
	if !found {
		return -1, 0, 0, math.Inf(1), false
	}
	bestGap = math.Max(0, math.Sqrt(bestDistSq)-o.Radius())
	return bestIdx, bestEff, bestDensity, bestGap, true
}

func (e *Engine) consumeFoodBite(o *organism.Organism, idx int, eff, density, effort float64) bool {
	room := math.Max(0, o.MaxEnergy-o.Energy)
	if idx < 0 || eff <= 0 || room <= 0 {
		return false
	}
	size := o.Genome.BodySize
	if size <= 0 {
		size = 1.0
	}
	biteScale := math.Min(1.0, eff/forageEfficiencyRamp)
	// Concave grazing effort (sqrt) lets gentle nibbles gather soft foliage/carrion efficiently
	// without requiring full-force combat jaw effort.
	maxRaw := math.Min(mouthVolumeBase*density*size*biteScale*math.Sqrt(effort), room/eff)
	if raw := e.world.ConsumeFoodAmount(idx, maxRaw); raw > 0 {
		o.Feed(raw * eff)
		return true
	}
	return false
}

func (e *Engine) handleForaging(o *organism.Organism) bool {
	if o.BiteEffort <= organism.BiteMinEffort {
		return false
	}
	idx, eff, density, _, found := e.nearestEdibleFoodInCone(o)
	if !found {
		return false
	}
	return e.consumeFoodBite(o, idx, eff, density, o.BiteEffort)
}

func (e *Engine) handlePredation(selfIdx int, o *organism.Organism) {
	if o.BiteEffort <= organism.BiteMinEffort || o.AttackCooldown != 0 || o.BiteDamage() <= 0 {
		return
	}
	effort := o.BiteEffort
	targetIdx, _, found := e.nearestBiteTargetWithGap(selfIdx, o)
	if !found {
		o.PayBiteWhiffCost(effort)
		return
	}
	e.strikePrey(o, targetIdx, effort)
}

// strikePrey delivers a physical bite to a living organism. Any drained reserve is digested
// according to the attacker's MeatEfficiency (0 for pure herbivores, who still inflict real
// defensive damage and Pain). On a lethal bite by an organism with MeatEfficiency > 0, a
// conserved structural tissue chunk (PredationKillBiomass) is consumed immediately and
// deducted from the dropped carcass so total tissue energy stays strictly conserved.
func (e *Engine) strikePrey(o *organism.Organism, targetIdx int, effort float64) {
	o.PayBiteCost(effort)
	if !o.Alive {
		return
	}
	target := e.organisms[targetIdx]
	damage := o.BiteDamage() * effort
	dx, dy := e.world.Delta(target.X, target.Y, o.X, o.Y)
	relAngle := wrapAngle(math.Atan2(dy, dx) - target.Heading)
	killed, drained := target.TakeBiteDamage(damage, relAngle)

	meatEff := o.MeatEfficiency()
	rawIntake := drained
	if killed && meatEff > 0 {
		killChunk := target.PredationKillBiomass()
		target.KillBiomassTaken = killChunk
		rawIntake += killChunk
	}
	gain := rawIntake * biteDrainYieldFrac * meatEff
	o.Feed(gain)
}

// applyLifetimePlasticity drives three-factor Hebbian learning with a dopamine-like
// reward prediction error (RPE) plus phasic nociceptive punishment (AcutePain):
//
// Why baseline-centered RPE instead of raw (Energy - PrevEnergy)?
//   - Raw delta is negative on ~95% of ticks due to routine metabolic burn, which acts as
//     chronic anti-Hebbian punishment during normal foraging/pursuit and teaches evolution
//     to drive LearningRate -> 0.
//   - Subtracting AvgEnergyDelta keeps routine cruising near 0 surprise (leaving evolved
//     instincts intact), while meals/kills produce positive bursts (+RPE) and acute pain
//     (rock collisions, bites, rotting-carcass toxins) delivers immediate aversive feedback
//     (-reward) to preceding visual/scent eligibility traces even when calorie loss is small.
func (e *Engine) applyLifetimePlasticity(o *organism.Organism) {
	acutePain := o.ConsumeAcutePain()
	if !o.Brain.PlasticityEnabled {
		return
	}
	delta := o.Energy - o.PrevEnergy
	rpe := delta - o.AvgEnergyDelta
	o.AvgEnergyDelta += plasticityBaselineAlpha * rpe
	reward := rpe/plasticityRewardDivisor - acutePain*painPlasticityPenalty
	o.Brain.ApplyPlasticity(reward)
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
		switch o.DeathCause {
		case organism.DeathOldAge:
			e.nicheCounters[ni].Deaths.OldAge++
		case organism.DeathPredation:
			e.nicheCounters[ni].Deaths.Predation++
		default:
			e.nicheCounters[ni].Deaths.Starvation++
		}
		cr, cg, cb := o.BodyColor()
		e.world.AddCorpse(o.X, o.Y, o.CorpseEnergy(), cr, cg, cb)
	}
	e.organisms = append(alive, e.newborns...)
}

// nearestBiteTarget finds the closest living organism within edge-to-edge mandible reach
// and inside the organism's physical forward jaw cone (no hardcoded palatability or kin-protection
// rules — prey selection must emerge from evolution).
func (e *Engine) nearestBiteTarget(selfIdx int, self *organism.Organism) (bestIdx int, found bool) {
	bestIdx, _, found = e.nearestBiteTargetWithGap(selfIdx, self)
	return bestIdx, found
}

func (e *Engine) nearestBiteTargetWithGap(selfIdx int, self *organism.Organism) (bestIdx int, bestGap float64, found bool) {
	maxOtherR := e.maxOrgRadius
	if maxOtherR <= 0 {
		maxOtherR = organism.BaseBodyRadius
	}
	searchRange := self.Radius() + maxOtherR + biteReachPadding
	overlapRadius := math.Sqrt(collisionOverlapEpsSq)
	bestIdx = -1
	bestDistSq := searchRange * searchRange
	bestGap = math.Inf(1)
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
		if !inForwardJawCone(odx, ody, d2, self.Heading, overlapRadius) {
			return
		}
		if !found || d2 < bestDistSq || other.ID < bestID {
			found = true
			bestIdx = otherIdx
			bestDistSq = d2
			bestGap = math.Max(0, math.Sqrt(d2)-self.Radius()-other.Radius())
			bestID = other.ID
		}
	})
	return bestIdx, bestGap, found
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

func seedFounderFromGenome(g genetics.Genome) lineageFounder {
	f := founderFromGenome(g)
	f.Origin = "seed"
	f.FoundedTick = 0
	f.Reason = "Starter"
	f.Detail = "Original primordial organism from simulation start"
	return f
}

func founderFromGenome(g genetics.Genome) lineageFounder {
	return lineageFounder{
		Herbivory:   g.Herbivory,
		Carrion:     g.Carrion,
		Carnivory:   g.Carnivory,
		BodySize:    g.BodySize,
		Armor:       g.Armor,
		JawPower:    g.JawPower,
		Insulation:  g.Insulation,
		SmellGain:   g.SmellGain,
		VisionAngle: g.VisionAngle,
		EyeAngle:    g.EyeAngle,
	}
}

func (f lineageFounder) toGenome() genetics.Genome {
	size := f.BodySize
	if size <= 0 {
		size = 1.0
	}
	return genetics.Genome{
		Herbivory:   f.Herbivory,
		Carrion:     f.Carrion,
		Carnivory:   f.Carnivory,
		BodySize:    size,
		Armor:       f.Armor,
		JawPower:    f.JawPower,
		Insulation:  f.Insulation,
		SmellGain:   f.SmellGain,
		VisionAngle: f.VisionAngle,
		EyeAngle:    f.EyeAngle,
	}
}

func (f lineageFounder) toOrigin() evolution.LineageOrigin {
	origin := f.Origin
	if origin == "" {
		if f.ParentLineageID > 0 {
			origin = "fork"
		} else {
			origin = "seed"
		}
	}
	reason := f.Reason
	if reason == "" {
		if origin == "seed" {
			reason = "Starter"
		} else {
			reason = "Diverged"
		}
	}
	detail := f.Detail
	if detail == "" && origin == "seed" {
		detail = "Original primordial organism from simulation start"
	}
	var pathCopy []evolution.MigrationHop
	if len(f.MigrationPath) > 0 {
		pathCopy = make([]evolution.MigrationHop, len(f.MigrationPath))
		copy(pathCopy, f.MigrationPath)
	}
	return evolution.LineageOrigin{
		Origin:          origin,
		ParentLineageID: f.ParentLineageID,
		FoundedTick:     f.FoundedTick,
		Trigger:         f.Trigger,
		DietDistance:    f.DietDistance,
		GenomeDistance:  f.GenomeDistance,
		Reason:          reason,
		Detail:          detail,
		MigrationPath:   pathCopy,
	}
}

type divergenceComponent struct {
	order int
	score float64
	tag   string
	note  string
}

func analyzeDivergence(child, founder genetics.Genome) (bd genetics.DistanceBreakdown, comps []divergenceComponent) {
	bd = child.DistanceBreakdown(founder)

	// 1. Diet shift
	dH := child.Herbivory - founder.Herbivory
	dC := child.Carrion - founder.Carrion
	dP := child.Carnivory - founder.Carnivory
	dietTag := "Diet"
	switch {
	case dP >= dC && dP >= dH && dP > 0.01:
		dietTag = "Diet +P"
	case dC >= dH && dC >= dP && dC > 0.01:
		dietTag = "Diet +C"
	case dH > 0.01:
		dietTag = "Diet +H"
	}
	var dietParts []string
	if math.Abs(dH) >= 0.04 {
		dietParts = append(dietParts, fmt.Sprintf("H %d%%→%d%%", int(math.Round(founder.Herbivory*100)), int(math.Round(child.Herbivory*100))))
	}
	if math.Abs(dC) >= 0.04 {
		dietParts = append(dietParts, fmt.Sprintf("C %d%%→%d%%", int(math.Round(founder.Carrion*100)), int(math.Round(child.Carrion*100))))
	}
	if math.Abs(dP) >= 0.04 {
		dietParts = append(dietParts, fmt.Sprintf("P %d%%→%d%%", int(math.Round(founder.Carnivory*100)), int(math.Round(child.Carnivory*100))))
	}
	dietNote := ""
	if len(dietParts) > 0 {
		dietNote = "Diet " + strings.Join(dietParts, ", ")
	}

	// 2. Body size shift
	sa, sb := child.BodySize, founder.BodySize
	if sa <= 0 {
		sa = 1.0
	}
	if sb <= 0 {
		sb = 1.0
	}
	sizeTag := "Size +"
	if sa < sb {
		sizeTag = "Size −"
	}
	sizeNote := ""
	if bd.Size >= 0.025 {
		sizeNote = fmt.Sprintf("Size %.2f×→%.2f×", sb, sa)
	}

	// 3. Optics (Vision cone + Eye placement)
	opticsScore := bd.Vision + bd.Eye
	fCone := founder.VisionAngle * radToDeg
	cCone := child.VisionAngle * radToDeg
	fEye := founder.EyeAngle * radToDeg
	cEye := child.EyeAngle * radToDeg
	opticsTag := "Optics"
	if bd.Eye > bd.Vision {
		if cEye < fEye {
			opticsTag = "Stereo"
		} else {
			opticsTag = "Wide Eyes"
		}
	} else {
		if cCone < fCone {
			opticsTag = "Narrow FOV"
		} else {
			opticsTag = "Wide FOV"
		}
	}
	var opticParts []string
	if math.Abs(cCone-fCone) >= 5.0 {
		opticParts = append(opticParts, fmt.Sprintf("FOV %d°→%d°", int(math.Round(fCone)), int(math.Round(cCone))))
	}
	if math.Abs(cEye-fEye) >= 5.0 {
		opticParts = append(opticParts, fmt.Sprintf("Eyes ±%d°→±%d°", int(math.Round(fEye)), int(math.Round(cEye))))
	}
	opticsNote := strings.Join(opticParts, ", ")

	// 4. Armor shift
	armorTag := "Armor +"
	if child.Armor < founder.Armor {
		armorTag = "Armor −"
	}
	armorNote := ""
	if math.Abs(child.Armor-founder.Armor) >= 0.03 {
		armorNote = fmt.Sprintf("Armor %d%%→%d%%", int(math.Round(founder.Armor*100)), int(math.Round(child.Armor*100)))
	}

	comps = []divergenceComponent{
		{order: 0, score: bd.Diet, tag: dietTag, note: dietNote},
		{order: 1, score: bd.Size, tag: sizeTag, note: sizeNote},
		{order: 2, score: opticsScore, tag: opticsTag, note: opticsNote},
		{order: 3, score: bd.Armor, tag: armorTag, note: armorNote},
	}
	sort.Slice(comps, func(i, j int) bool {
		if math.Abs(comps[i].score-comps[j].score) > 1e-9 {
			return comps[i].score > comps[j].score
		}
		return comps[i].order < comps[j].order
	})
	return bd, comps
}

func describeForkDivergence(child, founder genetics.Genome) (trigger, reason, detail string, dietDist, genomeDist float64) {
	bd, comps := analyzeDivergence(child, founder)
	dietDist = bd.Diet
	genomeDist = bd.Total

	if dietDist >= LineageForkDietDist {
		trigger = "diet"
	} else {
		trigger = "traits"
	}

	// Build short badge label (1-2 dominant causes).
	var tags []string
	if trigger == "diet" {
		// Find the diet component first.
		for _, c := range comps {
			if c.order == 0 {
				tags = append(tags, c.tag)
				break
			}
		}
		for _, c := range comps {
			if c.order != 0 && c.score >= 0.12 {
				tags = append(tags, c.tag)
				break
			}
		}
	} else {
		for _, c := range comps {
			if c.score >= 0.07 {
				tags = append(tags, c.tag)
				if len(tags) == 2 {
					break
				}
			}
		}
	}
	if len(tags) == 0 && len(comps) > 0 {
		tags = append(tags, comps[0].tag)
	}
	reason = strings.Join(tags, " · ")

	var notes []string
	for _, c := range comps {
		if c.note != "" && c.score >= 0.03 {
			notes = append(notes, c.note)
			if len(notes) == 3 {
				break
			}
		}
	}
	var head string
	if trigger == "diet" {
		head = fmt.Sprintf("Diet dist %.2f ≥ %.2f", dietDist, LineageForkDietDist)
	} else {
		head = fmt.Sprintf("Trait dist %.2f ≥ %.2f", genomeDist, LineageForkGenomeDist)
	}
	if len(notes) > 0 {
		detail = head + ": " + strings.Join(notes, " · ")
	} else {
		detail = head
	}
	return trigger, reason, detail, dietDist, genomeDist
}

// maybeForkLineage assigns a newborn its own LineageID when it diverges substantially
// from its lineage founder's diet, body size, armor, or vision optics.
func (e *Engine) maybeForkLineage(child *organism.Organism) {
	parentLineageID := child.LineageID
	f, ok := e.lineageFounders[parentLineageID]
	if !ok {
		e.lineageFounders[parentLineageID] = seedFounderFromGenome(child.Genome)
		return
	}
	founderGenome := f.toGenome()
	dietDist := child.Genome.DietDistance(founderGenome)
	genomeDist := child.Genome.GenomeDistance(founderGenome)
	if dietDist >= LineageForkDietDist || genomeDist >= LineageForkGenomeDist {
		trigger, reason, detail, dDist, gDist := describeForkDivergence(child.Genome, founderGenome)
		child.LineageID = child.ID
		nf := founderFromGenome(child.Genome)
		nf.Origin = "fork"
		nf.ParentLineageID = parentLineageID
		nf.FoundedTick = e.tick
		nf.FounderGen = child.Generation
		nf.Trigger = trigger
		nf.DietDistance = dDist
		nf.GenomeDistance = gDist
		nf.Reason = reason
		nf.Detail = detail
		if len(f.MigrationPath) > 0 {
			nf.MigrationPath = append([]evolution.MigrationHop(nil), f.MigrationPath...)
		} else if e.nodeName != "" {
			nf.MigrationPath = []evolution.MigrationHop{{
				Device:      e.nodeName,
				Environment: e.cfg.ExperimentID,
				ArrivedTick: f.FoundedTick,
				Generation:  f.FounderGen,
			}}
		}
		e.lineageFounders[child.ID] = nf
	}
}

// checkEstablishedForks promotes newly forked lineages once they establish
// (reach EstablishedForkMinPop living members or advance EstablishedForkGenSpan generations),
// avoiding spam from 1-organism mutants that immediately starve.
func (e *Engine) checkEstablishedForks() {
	candidates := make(map[uint64]struct{})
	for _, nb := range e.newborns {
		if f, ok := e.lineageFounders[nb.LineageID]; ok && f.Origin == "fork" && !f.Established {
			candidates[nb.LineageID] = struct{}{}
		}
	}
	if len(candidates) == 0 {
		return
	}

	type tally struct {
		count  int
		maxGen uint32
		sumH   float64
		sumC   float64
		sumP   float64
	}
	counts := make(map[uint64]*tally, len(candidates))
	for _, o := range e.organisms {
		if _, ok := candidates[o.LineageID]; !ok {
			continue
		}
		t := counts[o.LineageID]
		if t == nil {
			t = &tally{}
			counts[o.LineageID] = t
		}
		t.count++
		if o.Generation > t.maxGen {
			t.maxGen = o.Generation
		}
		t.sumH += o.Genome.Herbivory
		t.sumC += o.Genome.Carrion
		t.sumP += o.Genome.Carnivory
	}

	// Iterate in deterministic LineageID order.
	ids := make([]uint64, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		t := counts[id]
		f := e.lineageFounders[id]
		if t.count < EstablishedForkMinPop && t.maxGen < f.FounderGen+EstablishedForkGenSpan {
			continue
		}
		f.Established = true
		e.lineageFounders[id] = f

		c := float64(t.count)
		niche := organism.ClassifyDiet(t.sumH/c, t.sumC/c, t.sumP/c).String()
		e.recentForks = append(e.recentForks, evolution.EstablishedFork{
			LineageID:       id,
			ParentLineageID: f.ParentLineageID,
			FoundedTick:     f.FoundedTick,
			EstablishedTick: e.tick,
			Niche:           niche,
			Pop:             t.count,
			Trigger:         f.Trigger,
			Reason:          f.Reason,
			Detail:          f.Detail,
			DietDistance:    f.DietDistance,
			GenomeDistance:  f.GenomeDistance,
		})
	}
	if len(e.recentForks) > maxRecentForks {
		e.recentForks = append([]evolution.EstablishedFork(nil), e.recentForks[len(e.recentForks)-maxRecentForks:]...)
	}
}

// EstablishedForks returns a copy of the most recently established forked lineages.
func (e *Engine) EstablishedForks() []evolution.EstablishedFork {
	return cloneSlice(e.recentForks)
}

func (e *Engine) founderOrigins() map[uint64]evolution.LineageOrigin {
	origins := make(map[uint64]evolution.LineageOrigin, len(e.lineageFounders))
	for id, f := range e.lineageFounders {
		origins[id] = f.toOrigin()
	}
	return origins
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
