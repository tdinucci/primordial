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
	stateFormatVersion = 11
	loadTempPRNGSeed   = 1
	stateFileMode      = 0o644
)

type engineState struct {
	FormatVersion    int                                `json:"format_version"`
	Config           experiment.Config                  `json:"config"`
	Tick             uint64                             `json:"tick"`
	PRNGState        []byte                             `json:"prng_state"`
	NextOrgID        uint64                             `json:"next_org_id"`
	NicheCounters    [numNiches]evolution.NicheCounters `json:"niche_counters"`
	NextFoodID       uint64                             `json:"next_food_id"`
	RegrowthAccum    float64                            `json:"regrowth_accum"`
	Weather          world.WeatherKind                  `json:"weather"`
	WeatherTicks     uint64                             `json:"weather_ticks"`
	DangerSpawnTicks uint64                             `json:"danger_spawn_ticks"`
	FoodZones        []world.Zone                       `json:"food_zones"`
	DangerZones      []world.Zone                       `json:"danger_zones"`
	SafeZones        []world.Zone                       `json:"safe_zones"`
	Obstacles        []world.Zone                       `json:"obstacles"`
	ScentHerb        []float32                          `json:"scent_herb"`
	ScentCarr        []float32                          `json:"scent_carr"`
	ScentCarn        []float32                          `json:"scent_carn"`
	LineageFounders  map[uint64]lineageFounder          `json:"lineage_founders"`
	Foods            []world.Food                       `json:"foods"`
	Organisms        []savedOrganism                    `json:"organisms"`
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
	EnergySpent    float64         `json:"energy_spent"`
	BioAge         float64         `json:"bio_age"`
	MaxBioAge      float64         `json:"max_bio_age"`
	PrevEnergy     float64         `json:"prev_energy"`
	Stamina        float64         `json:"stamina"`
	Maturity       float64         `json:"maturity"`
	Age            uint64          `json:"age"`
	AttackCooldown uint16          `json:"attack_cooldown,omitempty"`
	FoodEaten      uint32          `json:"food_eaten"`
	Offspring      uint32          `json:"offspring"`
	Genome         genetics.Genome `json:"genome"`
	BrainState     []float64       `json:"brain_state"`
	LearnedWeights []float64       `json:"learned_weights,omitempty"`
}

// Save writes the complete deterministic simulation state to path as JSON.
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
			EnergySpent:    o.EnergySpent,
			BioAge:         o.BioAge,
			MaxBioAge:      o.MaxBioAge,
			PrevEnergy:     o.PrevEnergy,
			Stamina:        o.Stamina,
			Maturity:       o.Maturity,
			Age:            o.Age,
			AttackCooldown: o.AttackCooldown,
			FoodEaten:      o.FoodEaten,
			Offspring:      o.Offspring,
			Genome:         o.Genome.Clone(o.Genome.ID),
			BrainState:     cloneSlice(o.Brain.State),
			LearnedWeights: weightsCopy,
		}
	}

	st := engineState{
		FormatVersion:    stateFormatVersion,
		Config:           e.cfg,
		Tick:             e.tick,
		PRNGState:        prngBytes,
		NextOrgID:        e.nextOrgID,
		NicheCounters:    e.nicheCounters,
		NextFoodID:       e.world.NextFoodID,
		RegrowthAccum:    e.world.RegrowthAccum,
		Weather:          e.world.Weather,
		WeatherTicks:     e.world.WeatherTicks,
		DangerSpawnTicks: e.world.DangerSpawnTicks,
		FoodZones:        cloneSlice(e.world.FoodZones),
		DangerZones:      cloneSlice(e.world.DangerZones),
		SafeZones:        cloneSlice(e.world.SafeZones),
		Obstacles:        cloneSlice(e.world.Obstacles),
		ScentHerb:        cloneSlice(e.world.ScentHerb),
		ScentCarr:        cloneSlice(e.world.ScentCarr),
		ScentCarn:        cloneSlice(e.world.ScentCarn),
		LineageFounders:  activeFounders,
		Foods:            cloneSlice(e.world.Foods),
		Organisms:        savedOrgs,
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
	if st.FormatVersion != stateFormatVersion {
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
	w.FoodZones = st.FoodZones
	w.DangerZones = st.DangerZones
	w.SafeZones = st.SafeZones
	w.Obstacles = st.Obstacles
	nScent := world.ScentCols * world.ScentRows
	if len(st.ScentHerb) == nScent && len(st.ScentCarr) == nScent && len(st.ScentCarn) == nScent {
		w.ScentHerb = st.ScentHerb
		w.ScentCarr = st.ScentCarr
		w.ScentCarn = st.ScentCarn
	} else {
		w.ScentHerb = make([]float32, nScent)
		w.ScentCarr = make([]float32, nScent)
		w.ScentCarn = make([]float32, nScent)
	}
	w.Foods = st.Foods
	w.NextFoodID = st.NextFoodID
	w.RegrowthAccum = st.RegrowthAccum
	w.Weather = st.Weather
	w.WeatherTicks = st.WeatherTicks
	w.DangerSpawnTicks = st.DangerSpawnTicks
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
		o.EnergySpent = so.EnergySpent
		o.BioAge = so.BioAge
		if so.MaxBioAge > 0 {
			o.MaxBioAge = so.MaxBioAge
		}
		o.PrevEnergy = so.PrevEnergy
		o.Brain.PlasticityEnabled = st.Config.Brain.PlasticityEnabled
		o.Speed = so.Speed
		o.Stamina = so.Stamina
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
		orgs[i] = o
	}

	founders := st.LineageFounders
	if founders == nil {
		founders = make(map[uint64]lineageFounder)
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
	return nil
}
