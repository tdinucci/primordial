package simulation

import (
	"math"

	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

const (
	primordialModeName = "primordial"
	clusterSenseRadius = 12.0 // Neighbor radius used to measure swarming/clustering density
	radToDeg           = 180.0 / math.Pi
)

// TelemetrySample is a compact per-window summary used for long-run logging and analysis.
type TelemetrySample struct {
	Tick              uint64  `json:"tick"`
	Day               uint64  `json:"day"`
	IsNight           bool    `json:"is_night"`
	Season            string  `json:"season"`
	Weather           string  `json:"weather,omitempty"`
	WeatherFactor     float64 `json:"weather_factor,omitempty"`
	SeasonGrowth      float64 `json:"season_growth"`
	ClimateGrowth     float64 `json:"climate_growth,omitempty"`
	AmbientCold       float64 `json:"ambient_cold"`
	Food              int     `json:"food"`
	Corpses           int     `json:"corpses"`
	AvgOasisFertility float64 `json:"avg_oasis_fertility"`
	Pop               int     `json:"pop"`
	InCover           int     `json:"in_cover"`
	Sick              int     `json:"sick,omitempty"`
	Herbivores        int     `json:"herbivores"`
	Scavengers        int     `json:"scavengers"`
	Predators         int     `json:"predators"`
	Omnivores         int     `json:"omnivores"`
	Lineages          int     `json:"lineages"`
	MaxGen            uint32  `json:"max_gen"`
	OldestAge         uint64  `json:"oldest_age"`
	AvgAge            float64 `json:"avg_age"`
	AvgEnergy         float64 `json:"avg_energy"`
	AvgSpeed          float64 `json:"avg_speed"`
	AvgMetabolism     float64 `json:"avg_metabolism"`
	AvgBodySize       float64 `json:"avg_body_size"`
	AvgArmor          float64 `json:"avg_armor,omitempty"`
	AvgVisionDeg      float64 `json:"avg_vision_deg"`
	AvgEyeAngleDeg    float64 `json:"avg_eye_angle_deg,omitempty"`
	AvgBlindSpotDeg   float64 `json:"avg_blind_spot_deg,omitempty"`
	AvgHidden         float64 `json:"avg_hidden"`
	MaxHidden         int     `json:"max_hidden"`
	AvgConnections    float64 `json:"avg_conns"`
	AvgRecurrent      float64 `json:"avg_recurrent"`
	RecurrentShare    float64 `json:"recurrent_share"`
	AvgPlasticDelta   float64 `json:"avg_plastic_delta"`
	AvgLearningRate   float64 `json:"avg_learning_rate"`
	AvgForgetRate     float64 `json:"avg_forget_rate"`
	ClusterIndex      float64 `json:"cluster_index"`
	AvgHuddleWarmth   float64 `json:"avg_huddle_warmth"`
	AvgHerbivory      float64 `json:"diet_h"`
	AvgCarrion        float64 `json:"diet_c"`
	AvgCarnivory      float64 `json:"diet_p"`
	TotalBirths       uint64  `json:"-"`
	DeathsStarvation  uint64  `json:"-"`
	DeathsOldAge      uint64  `json:"-"`
	DeathsPredation   uint64  `json:"-"`
	DeathsDanger      uint64  `json:"-"`
	DeathsIllness     uint64  `json:"-"`
}

// Population returns the current count of living organisms in O(1) time.
func (e *Engine) Population() int {
	return len(e.organisms)
}

// TelemetrySample computes a lightweight telemetry summary without cloning world grids or food lists.
func (e *Engine) TelemetrySample() TelemetrySample {
	dayNum, _, _, isNight, seasonName, _, seasonGrowth, ambientCold := e.dayAndSeason()

	foodCount := 0
	corpseCount := 0
	for _, f := range e.world.Foods {
		if f.Corpse {
			corpseCount++
		} else {
			foodCount++
		}
	}

	avgFert := 0.0
	if len(e.world.FoodZones) > 0 {
		sumFert := 0.0
		for _, z := range e.world.FoodZones {
			sumFert += z.Fertility
		}
		avgFert = sumFert / float64(len(e.world.FoodZones))
	}

	sample := TelemetrySample{
		Tick:              e.tick,
		Day:               dayNum,
		IsNight:           isNight,
		Season:            seasonName,
		Weather:           e.world.Weather.String(),
		WeatherFactor:     e.world.Weather.GrowthFactor(),
		SeasonGrowth:      seasonGrowth,
		ClimateGrowth:     e.world.EffectiveClimateGrowth(seasonGrowth),
		AmbientCold:       ambientCold,
		Food:              foodCount,
		Corpses:           corpseCount,
		AvgOasisFertility: avgFert,
		Pop:               len(e.organisms),
	}

	for i := 0; i < numNiches; i++ {
		nc := e.nicheCounters[i]
		sample.TotalBirths += nc.TotalBirths
		sample.DeathsStarvation += nc.Deaths.Starvation
		sample.DeathsOldAge += nc.Deaths.OldAge
		sample.DeathsPredation += nc.Deaths.Predation
		sample.DeathsDanger += nc.Deaths.Danger
		sample.DeathsIllness += nc.Deaths.Illness
	}

	if len(e.organisms) == 0 {
		return sample
	}

	lineages := make(map[uint64]struct{}, initialNewbornCap)
	var sumAge, sumEnergy, sumSpeed, sumMetab, sumSize, sumArmor, sumVision, sumEyeAngle, sumBlindSpot float64
	var sumHidden, sumConns, sumRecurrent, sumPlastic, sumLR, sumFR float64
	var sumH, sumC, sumP float64
	recurrentOrgs := 0

	e.orgGrid.Clear()
	for i, o := range e.organisms {
		e.orgGrid.Insert(i, o.X, o.Y)
		lineages[o.LineageID] = struct{}{}
		if o.Generation > sample.MaxGen {
			sample.MaxGen = o.Generation
		}
		if o.Age > sample.OldestAge {
			sample.OldestAge = o.Age
		}
		switch o.Niche() {
		case organism.NicheHerbivore:
			sample.Herbivores++
		case organism.NicheScavenger:
			sample.Scavengers++
		case organism.NichePredator:
			sample.Predators++
		default:
			sample.Omnivores++
		}

		if e.world.CoverFactor(o.X, o.Y) > 0 {
			sample.InCover++
		}
		if o.Illness >= organism.IllnessSickThreshold {
			sample.Sick++
		}

		sumAge += float64(o.Age)
		sumEnergy += o.Energy
		sumSpeed += o.Speed
		sumMetab += o.Genome.Metabolism
		size := o.Genome.BodySize
		if size <= 0 {
			size = 1.0
		}
		sumSize += size
		sumArmor += o.Genome.Armor
		sumVision += o.Genome.VisionAngle * radToDeg
		sumEyeAngle += o.Genome.EyeAngle * radToDeg
		sumBlindSpot += o.FrontalBlindSpotAngle() * radToDeg
		hidden := o.Brain.NumHidden()
		if hidden > sample.MaxHidden {
			sample.MaxHidden = hidden
		}
		sumHidden += float64(hidden)
		sumConns += float64(len(o.Brain.Connections))
		recConns := o.Brain.NumRecurrent()
		if recConns > 0 {
			recurrentOrgs++
		}
		sumRecurrent += float64(recConns)
		sumPlastic += o.Brain.MeanWeightDelta()
		sumLR += o.Genome.LearningRate
		sumFR += o.Genome.ForgetRate
		sumH += o.Genome.Herbivory
		sumC += o.Genome.Carrion
		sumP += o.Genome.Carnivory
	}

	popF := float64(len(e.organisms))
	sample.Lineages = len(lineages)
	sample.AvgAge = sumAge / popF
	sample.AvgEnergy = sumEnergy / popF
	sample.AvgSpeed = sumSpeed / popF
	sample.AvgMetabolism = sumMetab / popF
	sample.AvgBodySize = sumSize / popF
	sample.AvgArmor = sumArmor / popF
	sample.AvgVisionDeg = sumVision / popF
	sample.AvgEyeAngleDeg = sumEyeAngle / popF
	sample.AvgBlindSpotDeg = sumBlindSpot / popF
	sample.AvgHidden = sumHidden / popF
	sample.AvgConnections = sumConns / popF
	sample.AvgRecurrent = sumRecurrent / popF
	sample.RecurrentShare = float64(recurrentOrgs) / popF
	sample.AvgPlasticDelta = sumPlastic / popF
	sample.AvgLearningRate = sumLR / popF
	sample.AvgForgetRate = sumFR / popF
	sample.AvgHerbivory = sumH / popF
	sample.AvgCarrion = sumC / popF
	sample.AvgCarnivory = sumP / popF
	sample.ClusterIndex = e.computeClusterIndex()
	sample.AvgHuddleWarmth = e.computeAvgClusterWarmth()
	return sample
}

func (e *Engine) computeAvgClusterWarmth() float64 {
	if len(e.organisms) < 2 {
		return 0
	}
	sum := 0.0
	for i, o := range e.organisms {
		sum += e.clusterWarmthAt(i, o.X, o.Y)
	}
	return sum / float64(len(e.organisms))
}

// computeClusterIndex measures spatial aggregation: ~1.0 means uniform spread,
// >2.5 indicates herding/oasis grouping, and >6.0 indicates tight swarming.
func (e *Engine) computeClusterIndex() float64 {
	n := len(e.organisms)
	if n < 2 {
		return 1.0
	}
	area := e.world.Width * e.world.Height
	if area <= 0 {
		return 1.0
	}
	expectedNeighbors := float64(n-1) * (math.Pi * clusterSenseRadius * clusterSenseRadius) / area
	if expectedNeighbors <= 0 {
		return 1.0
	}
	rSq := clusterSenseRadius * clusterSenseRadius
	totalNeighbors := 0
	for i, o := range e.organisms {
		e.orgGrid.VisitRange(o.X, o.Y, clusterSenseRadius, func(j int) {
			if j == i {
				return
			}
			other := e.organisms[j]
			dx, dy := e.world.Delta(o.X, o.Y, other.X, other.Y)
			if dx*dx+dy*dy <= rSq {
				totalNeighbors++
			}
		})
	}
	avgNeighbors := float64(totalNeighbors) / float64(n)
	return avgNeighbors / expectedNeighbors
}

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
	BodySize       float64 `json:"body_size"`
	Armor          float64 `json:"armor,omitempty"`
	Age            uint64  `json:"age"`
	FoodEaten    uint32  `json:"food_eaten"`
	Offspring    uint32  `json:"offspring"`
	Neurons      int     `json:"neurons"`
	Hidden       int     `json:"hidden"`
	Connections    int     `json:"connections"`
	VisionAngle    float64 `json:"vision_angle"`
	EyeAngle       float64 `json:"eye_angle"`
	VisionRange    float64 `json:"vision_range"`
	BinocularRange float64 `json:"binocular_range"`
	BiteDamage     float64 `json:"bite_damage"`
	Illness        float64 `json:"illness,omitempty"`
	PlasticDelta   float64 `json:"plastic_delta"`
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
	ExperimentID      string             `json:"experiment_id"`
	Seed              uint64             `json:"seed"`
	StartMode         string             `json:"start_mode"`
	Tick              uint64             `json:"tick"`
	DayNumber         uint64             `json:"day_number"`
	DayPhase          float64            `json:"day_phase"`
	Daylight          float64            `json:"daylight"`
	IsNight           bool               `json:"is_night"`
	Season            string             `json:"season"`
	SeasonGrowth      float64            `json:"season_growth"`
	AmbientCold       float64            `json:"ambient_cold"`
	AvgOasisFertility float64            `json:"avg_oasis_fertility"`
	AvgHuddleWarmth   float64            `json:"avg_huddle_warmth"`
	Weather           string             `json:"weather"`
	WeatherFactor     float64            `json:"weather_factor"`
	Width             float64            `json:"width"`
	Height            float64            `json:"height"`
	Stats             evolution.Stats    `json:"stats"`
	FoodZones         []world.Zone       `json:"food_zones"`
	DangerZones       []world.Zone       `json:"danger_zones"`
	SafeZones         []world.Zone       `json:"safe_zones"`
	Obstacles         []world.Zone       `json:"obstacles"`
	ScentCols     int       `json:"scent_cols"`
	ScentRows     int       `json:"scent_rows"`
	ScentCuticle1 []float32 `json:"scent_cuticle1"`
	ScentDecay    []float32 `json:"scent_decay"`
	ScentCuticle2 []float32 `json:"scent_cuticle2"`
	Organisms         []OrganismSnapshot `json:"organisms"`
	Foods             []FoodSnapshot     `json:"foods"`
}

// OrganismDetail provides full inspectable genome and live activation state for one organism.
type OrganismDetail struct {
	OrganismSnapshot
	NumInputs      int             `json:"num_inputs"`
	NumOutputs     int             `json:"num_outputs"`
	CoverFactor    float64         `json:"cover_factor"`
	HuddleWarmth   float64         `json:"huddle_warmth"`
	InputNames     []string        `json:"input_names"`
	OutputNames    []string        `json:"output_names"`
	Genome         genetics.Genome `json:"genome"`
	BrainState     []float64       `json:"brain_state"`
	LearnedWeights []float64       `json:"learned_weights,omitempty"`
}

// Snapshot builds an immutable view of the current world state.
func (e *Engine) Snapshot() WorldSnapshot {
	dayNum, dayPhase, daylight, isNight, seasonName, _, seasonGrowth, ambientCold := e.dayAndSeason()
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

	avgFert := 0.0
	if len(e.world.FoodZones) > 0 {
		sumFert := 0.0
		for _, z := range e.world.FoodZones {
			sumFert += z.Fertility
		}
		avgFert = sumFert / float64(len(e.world.FoodZones))
	}

	avgHuddle := 0.0
	if len(e.organisms) >= 2 {
		e.orgGrid.Clear()
		for i := range e.organisms {
			e.orgGrid.Insert(i, e.organisms[i].X, e.organisms[i].Y)
		}
		avgHuddle = e.computeAvgClusterWarmth()
	}

	return WorldSnapshot{
		ExperimentID:      e.cfg.ExperimentID,
		Seed:              e.cfg.Seed,
		StartMode:         primordialModeName,
		Tick:              e.tick,
		DayNumber:         dayNum,
		DayPhase:          dayPhase,
		Daylight:          daylight,
		IsNight:           isNight,
		Season:            seasonName,
		SeasonGrowth:      seasonGrowth,
		AmbientCold:       ambientCold,
		AvgOasisFertility: avgFert,
		AvgHuddleWarmth:   avgHuddle,
		Weather:           e.world.Weather.String(),
		WeatherFactor:     e.world.Weather.GrowthFactor(),
		Width:             e.world.Width,
		Height:            e.world.Height,
		Stats:             evolution.ComputeStats(e.organisms, inSafe, naturalFoodCount, corpseCount, e.nicheCounters),
		FoodZones:         cloneSlice(e.world.FoodZones),
		DangerZones:       cloneSlice(e.world.DangerZones),
		SafeZones:         cloneSlice(e.world.SafeZones),
		Obstacles:         cloneSlice(e.world.Obstacles),
		ScentCols:         world.ScentCols,
		ScentRows:         world.ScentRows,
		ScentCuticle1:     cloneSlice(e.world.Chemicals[world.ChemCuticle1]),
		ScentDecay:        cloneSlice(e.world.Chemicals[world.ChemDecay]),
		ScentCuticle2:     cloneSlice(e.world.Chemicals[world.ChemCuticle2]),
		Organisms:         orgs,
		Foods:             foods,
	}
}

// InspectOrganism returns detailed genome and live neural state for a single organism ID.
func (e *Engine) InspectOrganism(id uint64) (OrganismDetail, bool) {
	_, _, daylight, _, _, _, _, _ := e.dayAndSeason()
	for idx, o := range e.organisms {
		if o.ID == id {
			weightsCopy := make([]float64, len(o.Brain.Connections))
			for i, c := range o.Brain.Connections {
				weightsCopy[i] = c.Weight
			}
			e.orgGrid.Clear()
			for j := range e.organisms {
				e.orgGrid.Insert(j, e.organisms[j].X, e.organisms[j].Y)
			}
			return OrganismDetail{
				OrganismSnapshot: e.organismToSnapshot(o, daylight),
				NumInputs:        organism.NumInputs,
				NumOutputs:       organism.NumOutputs,
				CoverFactor:      e.world.CoverFactor(o.X, o.Y),
				HuddleWarmth:     e.clusterWarmthAt(idx, o.X, o.Y),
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
		BodySize:       o.Genome.BodySize,
		Armor:          o.Genome.Armor,
		Age:            o.Age,
		FoodEaten:    o.FoodEaten,
		Offspring:    o.Offspring,
		Neurons:      o.Brain.NumNeurons(),
		Hidden:       o.Brain.NumHidden(),
		Connections:    len(o.Brain.Connections),
		VisionAngle:    o.Genome.VisionAngle,
		EyeAngle:       o.Genome.EyeAngle,
		VisionRange:    o.VisionRange(e.cfg.Population.VisionRange, daylight),
		BinocularRange: o.BinocularVisionRange(e.cfg.Population.VisionRange, daylight),
		BiteDamage:     o.BiteDamage(),
		Illness:        o.Illness,
		PlasticDelta:   o.Brain.MeanWeightDelta(),
	}
}
