package simulation

import (
	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

const primordialModeName = "primordial"

// OrganismSnapshot captures an immutable view of one organism for observers and tests.
type OrganismSnapshot struct {
	ID           uint64  `json:"id"`
	ParentID     uint64  `json:"parent_id"`
	LineageID    uint64  `json:"lineage_id"`
	Generation   uint32  `json:"generation"`
	Niche        string  `json:"niche"`
	Herbivory    float64 `json:"herbivory"`
	Carrion      float64 `json:"carrion"`
	Carnivory    float64 `json:"carnivory"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	Heading      float64 `json:"heading"`
	Speed        float64 `json:"speed"`
	Energy       float64 `json:"energy"`
	MaxEnergy    float64 `json:"max_energy"`
	EnergySpent  float64 `json:"energy_spent"`
	BioAge       float64 `json:"bio_age"`
	MaxBioAge    float64 `json:"max_bio_age"`
	Vitality     float64 `json:"vitality"`
	Stamina      float64 `json:"stamina"`
	Sprinting    bool    `json:"sprinting,omitempty"`
	Maturity     float64 `json:"maturity"`
	BodySize     float64 `json:"body_size"`
	Age          uint64  `json:"age"`
	FoodEaten    uint32  `json:"food_eaten"`
	Offspring    uint32  `json:"offspring"`
	Neurons      int     `json:"neurons"`
	Hidden       int     `json:"hidden"`
	Connections  int     `json:"connections"`
	VisionAngle  float64 `json:"vision_angle"`
	VisionRange  float64 `json:"vision_range"`
	ScentRange   float64 `json:"scent_range"`
	BiteDamage   float64 `json:"bite_damage"`
	PlasticDelta float64 `json:"plastic_delta"`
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
	ExperimentID  string             `json:"experiment_id"`
	Seed          uint64             `json:"seed"`
	StartMode     string             `json:"start_mode"`
	Tick          uint64             `json:"tick"`
	DayNumber     uint64             `json:"day_number"`
	DayPhase      float64            `json:"day_phase"`
	Daylight      float64            `json:"daylight"`
	IsNight       bool               `json:"is_night"`
	Season        string             `json:"season"`
	SeasonGrowth  float64            `json:"season_growth"`
	Weather       string             `json:"weather"`
	WeatherFactor float64            `json:"weather_factor"`
	Width         float64            `json:"width"`
	Height        float64            `json:"height"`
	Stats         evolution.Stats    `json:"stats"`
	FoodZones     []world.Zone       `json:"food_zones"`
	DangerZones   []world.Zone       `json:"danger_zones"`
	SafeZones     []world.Zone       `json:"safe_zones"`
	Obstacles     []world.Zone       `json:"obstacles"`
	ScentCols     int                `json:"scent_cols"`
	ScentRows     int                `json:"scent_rows"`
	ScentHerb     []float32          `json:"scent_herb"`
	ScentCarr     []float32          `json:"scent_carr"`
	ScentCarn     []float32          `json:"scent_carn"`
	Organisms     []OrganismSnapshot `json:"organisms"`
	Foods         []FoodSnapshot     `json:"foods"`
}

// OrganismDetail provides full inspectable genome and live activation state for one organism.
type OrganismDetail struct {
	OrganismSnapshot
	NumInputs      int             `json:"num_inputs"`
	NumOutputs     int             `json:"num_outputs"`
	InputNames     []string        `json:"input_names"`
	OutputNames    []string        `json:"output_names"`
	Genome         genetics.Genome `json:"genome"`
	BrainState     []float64       `json:"brain_state"`
	LearnedWeights []float64       `json:"learned_weights,omitempty"`
}

// Snapshot builds an immutable view of the current world state.
func (e *Engine) Snapshot() WorldSnapshot {
	dayNum, dayPhase, daylight, isNight, seasonName, seasonGrowth, _ := e.dayAndSeason()
	orgs := make([]OrganismSnapshot, len(e.organisms))
	inSafe := make([]bool, len(e.organisms))
	for i, o := range e.organisms {
		orgs[i] = e.organismToSnapshot(o, daylight)
		inSafe[i] = e.world.InSafeZone(o.X, o.Y)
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

	return WorldSnapshot{
		ExperimentID:  e.cfg.ExperimentID,
		Seed:          e.cfg.Seed,
		StartMode:     primordialModeName,
		Tick:          e.tick,
		DayNumber:     dayNum,
		DayPhase:      dayPhase,
		Daylight:      daylight,
		IsNight:       isNight,
		Season:        seasonName,
		SeasonGrowth:  seasonGrowth,
		Weather:       e.world.Weather.String(),
		WeatherFactor: e.world.Weather.GrowthFactor(),
		Width:         e.world.Width,
		Height:        e.world.Height,
		Stats:         evolution.ComputeStats(e.organisms, inSafe, naturalFoodCount, corpseCount, e.nicheCounters),
		FoodZones:     cloneSlice(e.world.FoodZones),
		DangerZones:   cloneSlice(e.world.DangerZones),
		SafeZones:     cloneSlice(e.world.SafeZones),
		Obstacles:     cloneSlice(e.world.Obstacles),
		ScentCols:     world.ScentCols,
		ScentRows:     world.ScentRows,
		ScentHerb:     cloneSlice(e.world.ScentHerb),
		ScentCarr:     cloneSlice(e.world.ScentCarr),
		ScentCarn:     cloneSlice(e.world.ScentCarn),
		Organisms:     orgs,
		Foods:         foods,
	}
}

// InspectOrganism returns detailed genome and live neural state for a single organism ID.
func (e *Engine) InspectOrganism(id uint64) (OrganismDetail, bool) {
	_, _, daylight, _, _, _, _ := e.dayAndSeason()
	for _, o := range e.organisms {
		if o.ID == id {
			weightsCopy := make([]float64, len(o.Brain.Connections))
			for i, c := range o.Brain.Connections {
				weightsCopy[i] = c.Weight
			}
			return OrganismDetail{
				OrganismSnapshot: e.organismToSnapshot(o, daylight),
				NumInputs:        organism.NumInputs,
				NumOutputs:       organism.NumOutputs,
				InputNames:       organism.InputNames[:],
				OutputNames:      organism.OutputNames[:],
				Genome:           o.Genome.Clone(o.Genome.ID),
				BrainState:       cloneSlice(o.Brain.State),
				LearnedWeights:   weightsCopy,
			}, true
		}
	}
	return OrganismDetail{}, false
}

func (e *Engine) organismToSnapshot(o *organism.Organism, daylight float64) OrganismSnapshot {
	return OrganismSnapshot{
		ID:           o.ID,
		ParentID:     o.ParentID,
		LineageID:    o.LineageID,
		Generation:   o.Generation,
		Niche:        o.Niche().String(),
		Herbivory:    o.Genome.Herbivory,
		Carrion:      o.Genome.Carrion,
		Carnivory:    o.Genome.Carnivory,
		X:            o.X,
		Y:            o.Y,
		Heading:      o.Heading,
		Speed:        o.Speed,
		Energy:       o.Energy,
		MaxEnergy:    o.MaxEnergy,
		EnergySpent:  o.EnergySpent,
		BioAge:       o.BioAge,
		MaxBioAge:    o.MaxBioAge,
		Vitality:     o.Vitality(),
		Stamina:      o.Stamina,
		Sprinting:    o.Sprinting,
		Maturity:     o.Maturity,
		BodySize:     o.Genome.BodySize,
		Age:          o.Age,
		FoodEaten:    o.FoodEaten,
		Offspring:    o.Offspring,
		Neurons:      len(o.Brain.Neurons),
		Hidden:       o.Brain.NumHidden(),
		Connections:  len(o.Brain.Connections),
		VisionAngle:  o.Genome.VisionAngle,
		VisionRange:  o.VisionRange(e.cfg.Population.VisionRange, daylight),
		ScentRange:   o.ScentRange(e.cfg.Population.VisionRange),
		BiteDamage:   o.BiteDamage(),
		PlasticDelta: o.Brain.MeanWeightDelta(),
	}
}
