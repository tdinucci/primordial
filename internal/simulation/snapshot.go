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

// NicheTraitStats records mean morphology, optics, colour, speed, cover, and brain/plasticity metrics for one active ecological niche.
type NicheTraitStats struct {
	AvgBodySize     float64 `json:"body_size"`
	AvgArmor        float64 `json:"armor,omitempty"`
	AvgJawPower     float64 `json:"jaw_power"`
	AvgInsulation   float64 `json:"insulation"`
	AvgSmellGain    float64 `json:"smell_gain"`
	AvgMetabolism   float64 `json:"metabolism"`
	AvgVisionDeg    float64 `json:"vision_deg"`
	AvgEyeAngleDeg  float64 `json:"eye_angle_deg"`
	AvgHidden       float64 `json:"hidden"`
	AvgConnections  float64 `json:"conns,omitempty"`
	AvgRecurrent    float64 `json:"recurrent"`
	AvgPlasticDelta float64 `json:"plastic_delta"`
	AvgLearningRate float64 `json:"learning_rate"`
	AvgAge          float64 `json:"age"`
	AvgSpeed        float64 `json:"speed,omitempty"`
	CoverShare      float64 `json:"cover_share,omitempty"`
	AvgColorR       float64 `json:"color_r"`
	AvgColorG       float64 `json:"color_g"`
	AvgColorB       float64 `json:"color_b"`
}

// TelemetrySample is a compact per-window summary used for long-run logging and analysis.
type TelemetrySample struct {
	Tick                uint64                     `json:"tick"`
	Day                 uint64                     `json:"day"`
	IsNight             bool                       `json:"is_night"`
	Season              string                     `json:"season"`
	SeasonGrowth        float64                    `json:"season_growth"`
	AmbientCold         float64                    `json:"ambient_cold"`
	Food                int                        `json:"food"`
	Corpses             int                        `json:"corpses"`
	AvgOasisFertility   float64                    `json:"avg_oasis_fertility"`
	Pop                 int                        `json:"pop"`
	InCover             int                        `json:"in_cover"`
	Herbivores          int                        `json:"herbivores"`
	Scavengers          int                        `json:"scavengers"`
	Predators           int                        `json:"predators"`
	Omnivores           int                        `json:"omnivores"`
	Lineages            int                        `json:"lineages"`
	SeedLineages        int                        `json:"seed_lineages,omitempty"`
	ForkedLineages      int                        `json:"forked_lineages,omitempty"`
	MigrantLineages     int                        `json:"migrant_lineages,omitempty"`
	MaxGen              uint32                     `json:"max_gen"`
	OldestAge           uint64                     `json:"oldest_age"`
	AvgAge              float64                    `json:"avg_age"`
	AvgEnergy           float64                    `json:"avg_energy"`
	AvgSpeed            float64                    `json:"avg_speed"`
	AvgMetabolism       float64                    `json:"avg_metabolism"`
	AvgBodySize         float64                    `json:"avg_body_size"`
	AvgArmor            float64                    `json:"avg_armor,omitempty"`
	AvgJawPower         float64                    `json:"avg_jaw_power,omitempty"`
	AvgInsulation       float64                    `json:"avg_insulation,omitempty"`
	AvgSmellGain        float64                    `json:"avg_smell_gain,omitempty"`
	AvgVisionDeg        float64                    `json:"avg_vision_deg"`
	AvgEyeAngleDeg      float64                    `json:"avg_eye_angle_deg,omitempty"`
	AvgBlindSpotDeg     float64                    `json:"avg_blind_spot_deg,omitempty"`
	AvgHidden           float64                    `json:"avg_hidden"`
	MaxHidden           int                        `json:"max_hidden"`
	AvgConnections      float64                    `json:"avg_conns"`
	AvgRecurrent        float64                    `json:"avg_recurrent"`
	RecurrentShare      float64                    `json:"recurrent_share"`
	AvgPlasticDelta     float64                    `json:"avg_plastic_delta"`
	AvgLearningRate     float64                    `json:"avg_learning_rate"`
	AvgForgetRate       float64                    `json:"avg_forget_rate"`
	ClusterIndex        float64                    `json:"cluster_index"`
	AvgHuddleWarmth     float64                    `json:"avg_huddle_warmth"`
	AvgHerbivory        float64                    `json:"diet_h"`
	AvgCarrion          float64                    `json:"diet_c"`
	AvgCarnivory        float64                    `json:"diet_p"`
	NicheTraits         map[string]NicheTraitStats `json:"niche_traits,omitempty"`
	TotalBirths         uint64                     `json:"-"`
	DeathsStarvation    uint64                     `json:"-"`
	DeathsOldAge        uint64                     `json:"-"`
	DeathsPredation     uint64                     `json:"-"`
	DeathsPredHerbivore uint64                     `json:"-"`
	DeathsPredScavenger uint64                     `json:"-"`
	DeathsPredPredator  uint64                     `json:"-"`
	DeathsPredOmnivore  uint64                     `json:"-"`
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
		SeasonGrowth:      seasonGrowth,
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
	}
	sample.DeathsPredHerbivore = e.nicheCounters[int(organism.NicheHerbivore)].Deaths.Predation
	sample.DeathsPredScavenger = e.nicheCounters[int(organism.NicheScavenger)].Deaths.Predation
	sample.DeathsPredPredator = e.nicheCounters[int(organism.NichePredator)].Deaths.Predation
	sample.DeathsPredOmnivore = e.nicheCounters[int(organism.NicheOmnivore)].Deaths.Predation

	if len(e.organisms) == 0 {
		return sample
	}

	lineages := make(map[uint64]struct{}, initialNewbornCap)
	var sumAge, sumEnergy, sumSpeed, sumMetab, sumSize, sumArmor, sumJaw, sumIns, sumSmell, sumVision, sumEyeAngle, sumBlindSpot float64
	var sumHidden, sumConns, sumRecurrent, sumPlastic, sumLR, sumFR float64
	var sumH, sumC, sumP float64
	var nicheCount [numNiches]int
	var nicheAccum [numNiches]NicheTraitStats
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
		niche := o.Niche()
		switch niche {
		case organism.NicheHerbivore:
			sample.Herbivores++
		case organism.NicheScavenger:
			sample.Scavengers++
		case organism.NichePredator:
			sample.Predators++
		default:
			sample.Omnivores++
		}

		inCov := e.world.CoverFactor(o.X, o.Y) > 0
		if inCov {
			sample.InCover++
		}

		ageF := float64(o.Age)
		sumAge += ageF
		sumEnergy += o.Energy
		sumSpeed += o.Speed
		sumMetab += o.Genome.Metabolism
		size := o.Genome.BodySize
		if size <= 0 {
			size = 1.0
		}
		sumSize += size
		sumArmor += o.Genome.Armor
		smellGain := o.SmellSensitivity()
		sumJaw += o.Genome.JawPower
		sumIns += o.Genome.Insulation
		sumSmell += smellGain
		visDeg := o.Genome.VisionAngle * radToDeg
		eyeDeg := o.Genome.EyeAngle * radToDeg
		sumVision += visDeg
		sumEyeAngle += eyeDeg
		sumBlindSpot += o.FrontalBlindSpotAngle() * radToDeg
		hidden := o.Brain.NumHidden()
		if hidden > sample.MaxHidden {
			sample.MaxHidden = hidden
		}
		hiddenF := float64(hidden)
		connsF := float64(len(o.Brain.Connections))
		sumHidden += hiddenF
		sumConns += connsF
		recConns := o.Brain.NumRecurrent()
		if recConns > 0 {
			recurrentOrgs++
		}
		recF := float64(recConns)
		plasticDelta := o.Brain.MeanWeightDelta()
		sumRecurrent += recF
		sumPlastic += plasticDelta
		sumLR += o.Genome.LearningRate
		sumFR += o.Genome.ForgetRate
		sumH += o.Genome.Herbivory
		sumC += o.Genome.Carrion
		sumP += o.Genome.Carnivory

		ni := int(niche)
		nicheCount[ni]++
		nicheAccum[ni].AvgBodySize += size
		nicheAccum[ni].AvgArmor += o.Genome.Armor
		nicheAccum[ni].AvgJawPower += o.Genome.JawPower
		nicheAccum[ni].AvgInsulation += o.Genome.Insulation
		nicheAccum[ni].AvgSmellGain += smellGain
		nicheAccum[ni].AvgMetabolism += o.Genome.Metabolism
		nicheAccum[ni].AvgVisionDeg += visDeg
		nicheAccum[ni].AvgEyeAngleDeg += eyeDeg
		nicheAccum[ni].AvgHidden += hiddenF
		nicheAccum[ni].AvgConnections += connsF
		nicheAccum[ni].AvgRecurrent += recF
		nicheAccum[ni].AvgPlasticDelta += plasticDelta
		nicheAccum[ni].AvgLearningRate += o.Genome.LearningRate
		nicheAccum[ni].AvgAge += ageF
		nicheAccum[ni].AvgSpeed += o.Speed
		if inCov {
			nicheAccum[ni].CoverShare += 1.0
		}
		cr, cg, cb := o.BodyColor()
		nicheAccum[ni].AvgColorR += cr
		nicheAccum[ni].AvgColorG += cg
		nicheAccum[ni].AvgColorB += cb
	}

	popF := float64(len(e.organisms))
	sample.Lineages = len(lineages)
	for id := range lineages {
		if f, ok := e.lineageFounders[id]; ok {
			switch f.Origin {
			case "fork":
				sample.ForkedLineages++
			case "migrant":
				sample.MigrantLineages++
			default:
				sample.SeedLineages++
			}
		} else {
			sample.SeedLineages++
		}
	}
	sample.AvgAge = sumAge / popF
	sample.AvgEnergy = sumEnergy / popF
	sample.AvgSpeed = sumSpeed / popF
	sample.AvgMetabolism = sumMetab / popF
	sample.AvgBodySize = sumSize / popF
	sample.AvgArmor = sumArmor / popF
	sample.AvgJawPower = sumJaw / popF
	sample.AvgInsulation = sumIns / popF
	sample.AvgSmellGain = sumSmell / popF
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
	nicheTraits := make(map[string]NicheTraitStats, numNiches)
	for _, n := range organism.AllNiches {
		ni := int(n)
		if nicheCount[ni] == 0 {
			continue
		}
		inv := 1.0 / float64(nicheCount[ni])
		acc := nicheAccum[ni]
		nicheTraits[n.String()] = NicheTraitStats{
			AvgBodySize:     acc.AvgBodySize * inv,
			AvgArmor:        acc.AvgArmor * inv,
			AvgJawPower:     acc.AvgJawPower * inv,
			AvgInsulation:   acc.AvgInsulation * inv,
			AvgSmellGain:    acc.AvgSmellGain * inv,
			AvgMetabolism:   acc.AvgMetabolism * inv,
			AvgVisionDeg:    acc.AvgVisionDeg * inv,
			AvgEyeAngleDeg:  acc.AvgEyeAngleDeg * inv,
			AvgHidden:       acc.AvgHidden * inv,
			AvgConnections:  acc.AvgConnections * inv,
			AvgRecurrent:    acc.AvgRecurrent * inv,
			AvgPlasticDelta: acc.AvgPlasticDelta * inv,
			AvgLearningRate: acc.AvgLearningRate * inv,
			AvgAge:          acc.AvgAge * inv,
			AvgSpeed:        acc.AvgSpeed * inv,
			CoverShare:      acc.CoverShare * inv,
			AvgColorR:       acc.AvgColorR * inv,
			AvgColorG:       acc.AvgColorG * inv,
			AvgColorB:       acc.AvgColorB * inv,
		}
	}
	if len(nicheTraits) > 0 {
		sample.NicheTraits = nicheTraits
	}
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
	ID             uint64  `json:"id"`
	ParentID       uint64  `json:"parent_id"`
	LineageID      uint64  `json:"lineage_id"`
	Generation     uint32  `json:"generation"`
	Niche          string  `json:"niche"`
	Herbivory      float64 `json:"herbivory"`
	Carrion        float64 `json:"carrion"`
	Carnivory      float64 `json:"carnivory"`
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	Heading        float64 `json:"heading"`
	Speed          float64 `json:"speed"`
	Energy         float64 `json:"energy"`
	MaxEnergy      float64 `json:"max_energy"`
	BodySize       float64 `json:"body_size"`
	Armor          float64 `json:"armor,omitempty"`
	JawPower       float64 `json:"jaw_power,omitempty"`
	Insulation     float64 `json:"insulation,omitempty"`
	SmellGain      float64 `json:"smell_gain,omitempty"`
	ColorR         float64 `json:"color_r"`
	ColorG         float64 `json:"color_g"`
	ColorB         float64 `json:"color_b"`
	Age            uint64  `json:"age"`
	BioAge         float64 `json:"bio_age"`
	MaxBioAge      float64 `json:"max_bio_age"`
	FoodEaten      uint32  `json:"food_eaten"`
	Offspring      uint32  `json:"offspring"`
	Neurons        int     `json:"neurons"`
	Hidden         int     `json:"hidden"`
	Connections    int     `json:"connections"`
	Recurrent      int     `json:"recurrent,omitempty"`
	VisionAngle    float64 `json:"vision_angle"`
	EyeAngle       float64 `json:"eye_angle"`
	VisionRange    float64 `json:"vision_range"`
	BinocularRange float64 `json:"binocular_range"`
	BiteDamage     float64 `json:"bite_damage"`
	PlasticDelta   float64 `json:"plastic_delta"`
}

// FoodSnapshot captures an immutable view of a food unit.
type FoodSnapshot struct {
	ID      uint64  `json:"id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Energy  float64 `json:"energy"`
	Corpse  bool    `json:"corpse,omitempty"`
	Rotting bool    `json:"rotting,omitempty"`
	Decay   float64 `json:"decay,omitempty"`
	ColorR  float64 `json:"color_r,omitempty"`
	ColorG  float64 `json:"color_g,omitempty"`
	ColorB  float64 `json:"color_b,omitempty"`
}

// WorldSnapshot captures an immutable view of the simulation state at a point in time.
type WorldSnapshot struct {
	ExperimentID        string                      `json:"experiment_id"`
	Seed                uint64                      `json:"seed"`
	StartMode           string                      `json:"start_mode"`
	Tick                uint64                      `json:"tick"`
	DayNumber           uint64                      `json:"day_number"`
	DayPhase            float64                     `json:"day_phase"`
	Daylight            float64                     `json:"daylight"`
	IsNight             bool                        `json:"is_night"`
	Season              string                      `json:"season"`
	SeasonPhase         float64                     `json:"season_phase"`
	SeasonGrowth        float64                     `json:"season_growth"`
	AmbientCold         float64                     `json:"ambient_cold"`
	GroundR             float64                     `json:"ground_r"`
	GroundG             float64                     `json:"ground_g"`
	GroundB             float64                     `json:"ground_b"`
	ThermalGradient     float64                     `json:"thermal_gradient,omitempty"`
	AmbientLightScale   float64                     `json:"ambient_light_scale,omitempty"`
	AvgOasisFertility   float64                     `json:"avg_oasis_fertility"`
	AvgHuddleWarmth     float64                     `json:"avg_huddle_warmth"`
	Width               float64                     `json:"width"`
	Height              float64                     `json:"height"`
	Stats               evolution.Stats             `json:"stats"`
	RecentForks         []evolution.EstablishedFork `json:"recent_forks,omitempty"`
	FoodZones           []world.Zone                `json:"food_zones"`
	SafeZones           []world.Zone                `json:"safe_zones"`
	Obstacles           []world.Zone                `json:"obstacles"`
	BurrowApertureRatio float64                     `json:"burrow_aperture_ratio"`
	ScentCols           int                         `json:"scent_cols"`
	ScentRows           int                         `json:"scent_rows"`
	ScentCuticle1       []float32                   `json:"scent_cuticle1"`
	ScentDecay          []float32                   `json:"scent_decay"`
	ScentCuticle2       []float32                   `json:"scent_cuticle2"`
	Organisms           []OrganismSnapshot          `json:"organisms"`
	Foods               []FoodSnapshot              `json:"foods"`
}

// LineageDrift measures how far an organism has diverged from its own lineage's founder
// relative to the speciation/forking thresholds.
type LineageDrift struct {
	DietDistance    float64 `json:"diet_distance"`
	DietThreshold   float64 `json:"diet_threshold"`
	GenomeDistance  float64 `json:"genome_distance"`
	GenomeThreshold float64 `json:"genome_threshold"`
	TopTrait        string  `json:"top_trait,omitempty"`
	TopDetail       string  `json:"top_detail,omitempty"`
	DietScore       float64 `json:"diet_score,omitempty"`
	SizeScore       float64 `json:"size_score,omitempty"`
	OpticsScore     float64 `json:"optics_score,omitempty"`
	ArmorScore      float64 `json:"armor_score,omitempty"`
}

// OrganismDetail provides full inspectable genome and live activation state for one organism.
type OrganismDetail struct {
	OrganismSnapshot
	LineageOrigin  evolution.LineageOrigin `json:"lineage_origin"`
	LineageDrift   LineageDrift            `json:"lineage_drift"`
	NumInputs      int                     `json:"num_inputs"`
	NumOutputs     int                     `json:"num_outputs"`
	CoverFactor    float64                 `json:"cover_factor"`
	HuddleWarmth   float64                 `json:"huddle_warmth"`
	InputNames     []string                `json:"input_names"`
	OutputNames    []string                `json:"output_names"`
	Genome         genetics.Genome         `json:"genome"`
	BrainState     []float64               `json:"brain_state"`
	LearnedWeights []float64               `json:"learned_weights,omitempty"`
}

// Snapshot builds an immutable view of the current world state.
func (e *Engine) Snapshot() WorldSnapshot {
	dayNum, dayPhase, daylight, isNight, seasonName, seasonPhase, seasonGrowth, ambientCold := e.dayAndSeason()
	visDaylight := e.visionDaylight(daylight)
	groundR, groundG, groundB := GroundColor(seasonPhase)
	orgs := make([]OrganismSnapshot, len(e.organisms))
	inSafe := make([]bool, len(e.organisms))
	for i, o := range e.organisms {
		orgs[i] = e.organismToSnapshot(o, visDaylight)
		inSafe[i] = e.world.InSafeZone(o.X, o.Y)
	}
	foods := make([]FoodSnapshot, len(e.world.Foods))
	naturalFoodCount := 0
	corpseCount := 0
	for i, f := range e.world.Foods {
		fs := FoodSnapshot{
			ID:     f.ID,
			X:      f.X,
			Y:      f.Y,
			Energy: f.Energy,
			Corpse: f.Corpse,
		}
		if f.Corpse {
			decay := f.DecayProgress()
			fs.Decay = decay
			fs.Rotting = decay >= 0.5
			fs.ColorR, fs.ColorG, fs.ColorB = CorpseColor(f)
			corpseCount++
		} else {
			naturalFoodCount++
		}
		foods[i] = fs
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
		ExperimentID:        e.cfg.ExperimentID,
		Seed:                e.cfg.Seed,
		StartMode:           primordialModeName,
		Tick:                e.tick,
		DayNumber:           dayNum,
		DayPhase:            dayPhase,
		Daylight:            daylight,
		IsNight:             isNight,
		Season:              seasonName,
		SeasonPhase:         seasonPhase,
		SeasonGrowth:        seasonGrowth,
		AmbientCold:         ambientCold,
		GroundR:             groundR,
		GroundG:             groundG,
		GroundB:             groundB,
		ThermalGradient:     e.world.ThermalGradient,
		AmbientLightScale:   e.cfg.World.AmbientLightScale,
		AvgOasisFertility:   avgFert,
		AvgHuddleWarmth:     avgHuddle,
		Width:               e.world.Width,
		Height:              e.world.Height,
		Stats:               evolution.ComputeStats(e.organisms, inSafe, naturalFoodCount, corpseCount, e.nicheCounters, e.founderOrigins()),
		RecentForks:         cloneSlice(e.recentForks),
		FoodZones:           cloneSlice(e.world.FoodZones),
		SafeZones:           cloneSlice(e.world.SafeZones),
		Obstacles:           cloneSlice(e.world.Obstacles),
		BurrowApertureRatio: world.BurrowApertureRatio,
		ScentCols:           world.ScentCols,
		ScentRows:           world.ScentRows,
		ScentCuticle1:       cloneSlice(e.world.Chemicals[world.ChemCuticle1]),
		ScentDecay:          cloneSlice(e.world.Chemicals[world.ChemDecay]),
		ScentCuticle2:       cloneSlice(e.world.Chemicals[world.ChemCuticle2]),
		Organisms:           orgs,
		Foods:               foods,
	}
}

// InspectOrganism returns detailed genome and live neural state for a single organism ID.
func (e *Engine) InspectOrganism(id uint64) (OrganismDetail, bool) {
	_, _, daylight, _, _, _, _, _ := e.dayAndSeason()
	visDaylight := e.visionDaylight(daylight)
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
			f, hasFounder := e.lineageFounders[o.LineageID]
			var origin evolution.LineageOrigin
			var drift LineageDrift
			if hasFounder {
				origin = f.toOrigin()
				drift = computeLineageDrift(o.Genome, f)
			} else {
				origin = evolution.LineageOrigin{
					Origin: "seed",
					Reason: "Starter",
					Detail: "Original primordial organism from simulation start",
				}
				drift = LineageDrift{
					DietThreshold:   LineageForkDietDist,
					GenomeThreshold: LineageForkGenomeDist,
				}
			}
			return OrganismDetail{
				OrganismSnapshot: e.organismToSnapshot(o, visDaylight),
				LineageOrigin:    origin,
				LineageDrift:     drift,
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

func computeLineageDrift(g genetics.Genome, f lineageFounder) LineageDrift {
	bd, comps := analyzeDivergence(g, f.toGenome())
	topTrait := ""
	topDetail := ""
	if len(comps) > 0 && comps[0].score >= 0.02 {
		topTrait = comps[0].tag
		topDetail = comps[0].note
	}
	return LineageDrift{
		DietDistance:    bd.Diet,
		DietThreshold:   LineageForkDietDist,
		GenomeDistance:  bd.Total,
		GenomeThreshold: LineageForkGenomeDist,
		TopTrait:        topTrait,
		TopDetail:       topDetail,
		DietScore:       bd.Diet,
		SizeScore:       bd.Size,
		OpticsScore:     bd.Vision + bd.Eye,
		ArmorScore:      bd.Armor,
	}
}

func (e *Engine) organismToSnapshot(o *organism.Organism, daylight float64) OrganismSnapshot {
	cr, cg, cb := o.BodyColor()
	return OrganismSnapshot{
		ID:             o.ID,
		ParentID:       o.ParentID,
		LineageID:      o.LineageID,
		Generation:     o.Generation,
		Niche:          o.Niche().String(),
		Herbivory:      o.Genome.Herbivory,
		Carrion:        o.Genome.Carrion,
		Carnivory:      o.Genome.Carnivory,
		X:              o.X,
		Y:              o.Y,
		Heading:        o.Heading,
		Speed:          o.Speed,
		Energy:         o.Energy,
		MaxEnergy:      o.MaxEnergy,
		BodySize:       o.Genome.BodySize,
		Armor:          o.Genome.Armor,
		JawPower:       o.Genome.JawPower,
		Insulation:     o.Genome.Insulation,
		SmellGain:      o.SmellSensitivity(),
		ColorR:         cr,
		ColorG:         cg,
		ColorB:         cb,
		Age:            o.Age,
		BioAge:         o.BioAge,
		MaxBioAge:      o.MaxBioAge,
		FoodEaten:      o.FoodEaten,
		Offspring:      o.Offspring,
		Neurons:        o.Brain.NumNeurons(),
		Hidden:         o.Brain.NumHidden(),
		Connections:    len(o.Brain.Connections),
		Recurrent:      o.Brain.NumRecurrent(),
		VisionAngle:    o.Genome.VisionAngle,
		EyeAngle:       o.Genome.EyeAngle,
		VisionRange:    o.VisionRange(e.cfg.Population.VisionRange, daylight),
		BinocularRange: o.BinocularVisionRange(e.cfg.Population.VisionRange, daylight),
		BiteDamage:     o.BiteDamage(),
		PlasticDelta:   o.Brain.MeanWeightDelta(),
	}
}
