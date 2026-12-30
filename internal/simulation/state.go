package simulation

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strings"

	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

const (
	stateFormatVersion    = 23
	minSupportedFormatVer = 23
	loadTempPRNGSeed      = 1
	stateFileMode         = 0o644
)

type engineState struct {
	FormatVersion   int                                `json:"format_version"`
	Config          experiment.Config                  `json:"config"`
	Tick            uint64                             `json:"tick"`
	PRNGState       []byte                             `json:"prng_state"`
	NextOrgID       uint64                             `json:"next_org_id"`
	NicheCounters   [numNiches]evolution.NicheCounters `json:"niche_counters"`
	NextFoodID      uint64                             `json:"next_food_id"`
	RegrowthAccum   float64                            `json:"regrowth_accum"`
	FoodZones       []world.Zone                       `json:"food_zones"`
	SafeZones       []world.Zone                       `json:"safe_zones"`
	Obstacles       []world.Zone                       `json:"obstacles"`
	Chemicals       [world.NumChemicals][]float32      `json:"chemicals"`
	LineageFounders map[uint64]lineageFounder          `json:"lineage_founders"`
	RecentForks     []evolution.EstablishedFork        `json:"recent_forks,omitempty"`
	Foods           []world.Food                       `json:"foods"`
	Organisms       []savedOrganism                    `json:"organisms"`
}

type savedOrganism struct {
	ID                uint64                             `json:"id"`
	ParentID          uint64                             `json:"parent_id"`
	LineageID         uint64                             `json:"lineage_id"`
	Generation        uint32                             `json:"generation"`
	X                 float64                            `json:"x"`
	Y                 float64                            `json:"y"`
	Heading           float64                            `json:"heading"`
	Speed             float64                            `json:"speed"`
	Energy            float64                            `json:"energy"`
	MaxEnergy         float64                            `json:"max_energy"`
	PrevEnergy        float64                            `json:"prev_energy"`
	AvgEnergyDelta    float64                            `json:"avg_energy_delta,omitempty"`
	Pain              [organism.NumPainQuadrants]float64 `json:"pain,omitempty"`
	AcutePain         float64                            `json:"acute_pain,omitempty"`
	Age               uint64                             `json:"age"`
	BioAge            float64                            `json:"bio_age,omitempty"`
	MaxBioAge         float64                            `json:"max_bio_age,omitempty"`
	AttackCooldown    uint16                             `json:"attack_cooldown,omitempty"`
	FoodEaten         uint32                             `json:"food_eaten"`
	Offspring         uint32                             `json:"offspring"`
	Genome            genetics.Genome                    `json:"genome"`
	BrainState        []float64                          `json:"brain_state"`
	LearnedWeights    []float64                          `json:"learned_weights,omitempty"`
	EligibilityTraces []float64                          `json:"eligibility_traces,omitempty"`
}

// Save writes the complete deterministic simulation state to path as JSON (.json or .json.gz).
func (e *Engine) Save(path string) error {
	prngBytes, err := e.pcg.MarshalBinary()
	if err != nil {
		return fmt.Errorf("marshal prng state: %w", err)
	}

	activeFounders := make(map[uint64]lineageFounder, initialNewbornCap)
	savedOrgs := make([]savedOrganism, len(e.organisms))
	for i, o := range e.organisms {
		weightsCopy := make([]float64, len(o.Brain.Connections))
		for j, c := range o.Brain.Connections {
			weightsCopy[j] = c.Weight
		}
		if f, ok := e.lineageFounders[o.LineageID]; ok {
			activeFounders[o.LineageID] = f
		}
		savedOrgs[i] = savedOrganism{
			ID:                o.ID,
			ParentID:          o.ParentID,
			LineageID:         o.LineageID,
			Generation:        o.Generation,
			X:                 o.X,
			Y:                 o.Y,
			Heading:           o.Heading,
			Speed:             o.Speed,
			Energy:            o.Energy,
			MaxEnergy:         o.MaxEnergy,
			PrevEnergy:        o.PrevEnergy,
			AvgEnergyDelta:    o.AvgEnergyDelta,
			Pain:              o.Pain,
			AcutePain:         o.AcutePain,
			Age:               o.Age,
			BioAge:            o.BioAge,
			MaxBioAge:         o.MaxBioAge,
			AttackCooldown:    o.AttackCooldown,
			FoodEaten:         o.FoodEaten,
			Offspring:         o.Offspring,
			Genome:            o.Genome.Clone(o.Genome.ID),
			BrainState:        cloneSlice(o.Brain.State),
			LearnedWeights:    weightsCopy,
			EligibilityTraces: cloneSlice(o.Brain.Traces),
		}
	}

	var savedChems [world.NumChemicals][]float32
	for c := 0; c < world.NumChemicals; c++ {
		savedChems[c] = cloneSlice(e.world.Chemicals[c])
	}

	st := engineState{
		FormatVersion:   stateFormatVersion,
		Config:          e.cfg,
		Tick:            e.tick,
		PRNGState:       prngBytes,
		NextOrgID:       e.nextOrgID,
		NicheCounters:   e.nicheCounters,
		NextFoodID:      e.world.NextFoodID,
		RegrowthAccum:   e.world.RegrowthAccum,
		FoodZones:       cloneSlice(e.world.FoodZones),
		SafeZones:       cloneSlice(e.world.SafeZones),
		Obstacles:       cloneSlice(e.world.Obstacles),
		Chemicals:       savedChems,
		LineageFounders: activeFounders,
		RecentForks:     cloneSlice(e.recentForks),
		Foods:           cloneSlice(e.world.Foods),
		Organisms:       savedOrgs,
	}

	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("marshal simulation state: %w", err)
	}
	if strings.HasSuffix(path, ".gz") {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(data); err != nil {
			_ = gz.Close()
			return fmt.Errorf("compress simulation state: %w", err)
		}
		if err := gz.Close(); err != nil {
			return fmt.Errorf("finalize compressed state: %w", err)
		}
		data = buf.Bytes()
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, stateFileMode); err != nil {
		return fmt.Errorf("write temp state %q: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename state %q: %w", path, err)
	}
	return nil
}

// Load restores the complete deterministic simulation state from path (.json or .json.gz).
func (e *Engine) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read simulation state %q: %w", path, err)
	}
	if strings.HasSuffix(path, ".gz") {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("open gzipped state %q: %w", path, err)
		}
		data, err = io.ReadAll(gz)
		_ = gz.Close()
		if err != nil {
			return fmt.Errorf("decompress state %q: %w", path, err)
		}
	}
	var st engineState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("unmarshal simulation state %q: %w", path, err)
	}
	if st.FormatVersion < minSupportedFormatVer || st.FormatVersion > stateFormatVersion {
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
		rand.New(rand.NewPCG(loadTempPRNGSeed, loadTempPRNGSeed)),
	)
	w.FoodDensity = st.Config.World.FoodDensity
	maxFood := int((st.Config.World.Width / world.FoodTileSize) * (st.Config.World.Height / world.FoodTileSize) * st.Config.World.FoodDensity)
	if st.Config.World.FoodDensity > 0 && maxFood < 1 {
		maxFood = 1
	}
	w.MaxFood = maxFood
	w.ThermalGradient = st.Config.World.ThermalGradient
	w.CorpseFullRotTicks = st.Config.World.CorpseFullRotTicks
	w.CorpseDecayTicks = st.Config.World.CorpseDecayTicks
	w.FoodZones = st.FoodZones
	w.SafeZones = st.SafeZones
	w.Obstacles = st.Obstacles
	w.RebuildObstacleCache()
	nScent := world.ScentCols * world.ScentRows
	for c := 0; c < world.NumChemicals; c++ {
		if len(st.Chemicals[c]) == nScent {
			w.Chemicals[c] = st.Chemicals[c]
		} else {
			w.Chemicals[c] = make([]float32, nScent)
		}
	}
	w.Foods = st.Foods
	w.NextFoodID = st.NextFoodID
	w.RegrowthAccum = st.RegrowthAccum
	w.RebuildFoodIndex()

	orgs := make([]*organism.Organism, len(st.Organisms))
	for i, so := range st.Organisms {
		if st.FormatVersion < 21 && so.Genome.ColorR == 0 && so.Genome.ColorG == 0 && so.Genome.ColorB == 0 {
			// Migrate pre-v21 checkpoints that lacked heritable RGB genes from their legacy diet tint.
			h, c, p := so.Genome.Herbivory, so.Genome.Carrion, so.Genome.Carnivory
			so.Genome.ColorR = clamp01(0.15*h + 0.95*c + 0.95*p)
			so.Genome.ColorG = clamp01(0.85*h + 0.68*c + 0.22*p)
			so.Genome.ColorB = clamp01(0.65*h + 0.10*c + 0.58*p)
		}
		if st.FormatVersion < 22 {
			// Migrate pre-v22 checkpoints that lacked JawPower and SmellGain.
			if so.Genome.SmellGain == 0 {
				so.Genome.SmellGain = genetics.DefaultSmellGain
			}
			if so.Genome.JawPower == 0 && so.Genome.Carnivory > organism.DietZeroFloor {
				so.Genome.JawPower = clamp01(so.Genome.Carnivory)
			}
		}
		o := organism.New(
			so.ID,
			so.ParentID,
			so.LineageID,
			so.Generation,
			so.X, so.Y,
			so.Heading,
			so.Energy,
			st.Config.Population.MaxEnergy,
			so.Genome,
		)
		o.MaxEnergy = so.MaxEnergy
		o.BioAge = so.BioAge
		if so.MaxBioAge > 0 {
			o.MaxBioAge = so.MaxBioAge
		}
		o.PrevEnergy = so.PrevEnergy
		o.AvgEnergyDelta = so.AvgEnergyDelta
		o.Brain.PlasticityEnabled = st.Config.Brain.PlasticityEnabled
		o.Speed = so.Speed
		o.Pain = so.Pain
		o.AcutePain = so.AcutePain
		o.Age = so.Age
		o.AttackCooldown = so.AttackCooldown
		o.FoodEaten = so.FoodEaten
		o.Offspring = so.Offspring
		if len(so.BrainState) > 0 {
			if err := o.Brain.SetState(so.BrainState); err != nil {
				return fmt.Errorf("restore brain state for organism %d: %w", so.ID, err)
			}
		}
		if len(so.LearnedWeights) > 0 {
			if err := o.Brain.SetWeights(so.LearnedWeights); err != nil {
				return fmt.Errorf("restore learned weights for organism %d: %w", so.ID, err)
			}
		}
		if len(so.EligibilityTraces) > 0 {
			if err := o.Brain.SetTraces(so.EligibilityTraces); err != nil {
				return fmt.Errorf("restore eligibility traces for organism %d: %w", so.ID, err)
			}
		}
		orgs[i] = o
	}

	founders := st.LineageFounders
	if founders == nil {
		founders = make(map[uint64]lineageFounder)
	}
	for id, f := range founders {
		if f.Origin == "" {
			if f.ParentLineageID > 0 {
				f.Origin = "fork"
			} else {
				f.Origin = "seed"
				if f.Reason == "" {
					f.Reason = "Starter"
				}
				if f.Detail == "" {
					f.Detail = "Original primordial organism from simulation start"
				}
			}
			founders[id] = f
		}
	}

	e.cfg = st.Config
	e.pcg = pcg
	e.rng = rand.New(pcg)
	e.world = w
	e.orgGrid = world.NewSpatialGrid(st.Config.World.Width, st.Config.World.Height, orgSpatialCellSize)
	e.organisms = orgs
	e.newborns = e.newborns[:0]
	e.tick = st.Tick
	e.nextOrgID = st.NextOrgID
	e.nicheCounters = st.NicheCounters
	e.lineageFounders = founders
	e.recentForks = cloneSlice(st.RecentForks)
	return nil
}
