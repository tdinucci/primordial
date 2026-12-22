package evolution

import (
	"math"
	"sort"

	"github.com/tdinucci/primordial/internal/organism"
)

const maxTopLineages = 8

// DeathBreakdown counts cumulative deaths by cause.
type DeathBreakdown struct {
	Starvation uint64 `json:"starvation"`
	Danger     uint64 `json:"danger"`
	Predation  uint64 `json:"predation"`
	OldAge     uint64 `json:"old_age"`
}

// LineageStats summarizes how a surviving lineage is performing.
type LineageStats struct {
	LineageID      uint64  `json:"lineage_id"`
	Role           string  `json:"role"`
	Predator       bool    `json:"predator,omitempty"`
	Scavenger      bool    `json:"scavenger,omitempty"`
	Count          int     `json:"count"`
	Share          float64 `json:"share"`
	MaxGeneration  uint32  `json:"max_generation"`
	AvgEnergy      float64 `json:"avg_energy"`
	AvgFoodEaten   float64 `json:"avg_food_eaten"`
	AvgNeurons     float64 `json:"avg_neurons"`
	AvgConnections float64 `json:"avg_connections"`
	AvgMetabolism  float64 `json:"avg_metabolism"`
	AvgVisionDeg   float64 `json:"avg_vision_deg"`
}

// Stats captures population-level evolutionary and ecological metrics at a tick.
type Stats struct {
	Population       int            `json:"population"`
	PreyCount        int            `json:"prey_count"`
	PredatorCount    int            `json:"predator_count"`
	ScavengerCount   int            `json:"scavenger_count"`
	PredatorsInCaves int            `json:"predators_in_caves"`
	FoodCount        int            `json:"food_count"`
	CorpseCount      int            `json:"corpse_count"`
	TotalBirths      uint64         `json:"total_births"`
	TotalDeaths      uint64         `json:"total_deaths"`
	DeathsByCause    DeathBreakdown `json:"deaths_by_cause"`
	PredatorDeaths   DeathBreakdown `json:"predator_deaths"`
	MaxGeneration    uint32         `json:"max_generation"`
	AvgGeneration    float64        `json:"avg_generation"`
	AvgEnergy        float64        `json:"avg_energy"`
	AvgAge           float64        `json:"avg_age"`
	AvgNeurons       float64        `json:"avg_neurons"`
	AvgHiddenNeurons float64        `json:"avg_hidden_neurons"`
	AvgConnections   float64        `json:"avg_connections"`
	AvgPreyVisionDeg float64        `json:"avg_prey_vision_deg"`
	AvgPredVisionDeg float64        `json:"avg_pred_vision_deg"`
	AvgScavVisionDeg float64        `json:"avg_scav_vision_deg"`
	DistinctLineages int            `json:"distinct_lineages"`
	OldestAge        uint64         `json:"oldest_age"`
	TopLineages      []LineageStats `json:"top_lineages"`
}

type lineageAccum struct {
	id         uint64
	role       organism.Role
	count      int
	maxGen     uint32
	sumEnergy  float64
	sumFood    float64
	sumNeurons float64
	sumConns   float64
	sumMetab   float64
	sumVision  float64
}

// ComputeStats calculates aggregate ecological, mortality, and lineage success statistics.
func ComputeStats(orgs []*organism.Organism, foodCount, corpseCount, predatorsInCaves int, totalBirths, totalDeaths uint64, deaths, predDeaths DeathBreakdown) Stats {
	s := Stats{
		Population:       len(orgs),
		PredatorsInCaves: predatorsInCaves,
		FoodCount:        foodCount,
		CorpseCount:      corpseCount,
		TotalBirths:      totalBirths,
		TotalDeaths:      totalDeaths,
		DeathsByCause:    deaths,
		PredatorDeaths:   predDeaths,
	}
	if len(orgs) == 0 {
		return s
	}

	byLineage := make(map[uint64]*lineageAccum, 64)
	var sumGen, sumEnergy, sumAge, sumNeurons, sumHidden, sumConns float64
	var sumPreyVision, sumPredVision, sumScavVision float64
	const radToDeg = 180.0 / math.Pi

	for _, o := range orgs {
		visionDeg := o.Genome.VisionAngle * radToDeg
		switch o.Role {
		case organism.RolePredator:
			s.PredatorCount++
			sumPredVision += visionDeg
		case organism.RoleScavenger:
			s.ScavengerCount++
			sumScavVision += visionDeg
		default:
			s.PreyCount++
			sumPreyVision += visionDeg
		}
		if o.Generation > s.MaxGeneration {
			s.MaxGeneration = o.Generation
		}
		if o.Age > s.OldestAge {
			s.OldestAge = o.Age
		}
		neurons := float64(len(o.Brain.Neurons))
		conns := float64(len(o.Brain.Connections))

		sumGen += float64(o.Generation)
		sumEnergy += o.Energy
		sumAge += float64(o.Age)
		sumNeurons += neurons
		sumHidden += float64(o.Brain.NumHidden())
		sumConns += conns

		acc := byLineage[o.LineageID]
		if acc == nil {
			acc = &lineageAccum{id: o.LineageID, role: o.Role}
			byLineage[o.LineageID] = acc
		}
		acc.count++
		if o.Generation > acc.maxGen {
			acc.maxGen = o.Generation
		}
		acc.sumEnergy += o.Energy
		acc.sumFood += float64(o.FoodEaten)
		acc.sumNeurons += neurons
		acc.sumConns += conns
		acc.sumMetab += o.Genome.Metabolism
		acc.sumVision += visionDeg
	}

	n := float64(len(orgs))
	s.AvgGeneration = sumGen / n
	s.AvgEnergy = sumEnergy / n
	s.AvgAge = sumAge / n
	s.AvgNeurons = sumNeurons / n
	s.AvgHiddenNeurons = sumHidden / n
	s.AvgConnections = sumConns / n
	if s.PreyCount > 0 {
		s.AvgPreyVisionDeg = sumPreyVision / float64(s.PreyCount)
	}
	if s.PredatorCount > 0 {
		s.AvgPredVisionDeg = sumPredVision / float64(s.PredatorCount)
	}
	if s.ScavengerCount > 0 {
		s.AvgScavVisionDeg = sumScavVision / float64(s.ScavengerCount)
	}
	s.DistinctLineages = len(byLineage)

	ranked := make([]*lineageAccum, 0, len(byLineage))
	for _, acc := range byLineage {
		ranked = append(ranked, acc)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count != ranked[j].count {
			return ranked[i].count > ranked[j].count
		}
		if ranked[i].maxGen != ranked[j].maxGen {
			return ranked[i].maxGen > ranked[j].maxGen
		}
		return ranked[i].id < ranked[j].id
	})

	limit := len(ranked)
	if limit > maxTopLineages {
		limit = maxTopLineages
	}
	s.TopLineages = make([]LineageStats, limit)
	for i := 0; i < limit; i++ {
		acc := ranked[i]
		c := float64(acc.count)
		s.TopLineages[i] = LineageStats{
			LineageID:      acc.id,
			Role:           acc.role.String(),
			Predator:       acc.role == organism.RolePredator,
			Scavenger:      acc.role == organism.RoleScavenger,
			Count:          acc.count,
			Share:          c / n,
			MaxGeneration:  acc.maxGen,
			AvgEnergy:      acc.sumEnergy / c,
			AvgFoodEaten:   acc.sumFood / c,
			AvgNeurons:     acc.sumNeurons / c,
			AvgConnections: acc.sumConns / c,
			AvgMetabolism:  acc.sumMetab / c,
			AvgVisionDeg:   acc.sumVision / c,
		}
	}

	return s
}
