package evolution

import (
	"math"
	"sort"

	"github.com/tdinucci/primordial/internal/organism"
)

const (
	maxTopLineages         = 12
	maxTopLineagesPerNiche = 4
)

// DeathBreakdown counts cumulative deaths by cause.
type DeathBreakdown struct {
	Starvation uint64 `json:"starvation"`
	Danger     uint64 `json:"danger"`
	Predation  uint64 `json:"predation"`
	OldAge     uint64 `json:"old_age"`
}

// NicheCounters stores cumulative birth and death statistics per derived ecological niche.
type NicheCounters struct {
	TotalBirths  uint64         `json:"total_births"`
	SexualBirths uint64         `json:"sexual_births"`
	TotalDeaths  uint64         `json:"total_deaths"`
	Deaths       DeathBreakdown `json:"deaths"`
}

// SpeciesStats captures identical metrics for every ecological niche (no species privileged).
type SpeciesStats struct {
	Niche          string         `json:"niche"`
	Count          int            `json:"count"`
	Share          float64        `json:"share"`
	Juveniles      int            `json:"juveniles"`
	InCaves        int            `json:"in_caves"`
	InRefuges      int            `json:"in_refuges"`
	Lineages       int            `json:"lineages"`
	MaxGeneration  uint32         `json:"max_generation"`
	AvgAge         float64        `json:"avg_age"`
	AvgEnergy      float64        `json:"avg_energy"`
	AvgFoodEaten   float64        `json:"avg_food_eaten"`
	AvgNeurons     float64        `json:"avg_neurons"`
	AvgConnections float64        `json:"avg_connections"`
	AvgVisionDeg   float64        `json:"avg_vision_deg"`
	AvgBodySize    float64        `json:"avg_body_size"`
	AvgHerbivory   float64        `json:"avg_herbivory"`
	AvgCarrion     float64        `json:"avg_carrion"`
	AvgCarnivory   float64        `json:"avg_carnivory"`
	TotalBirths    uint64         `json:"total_births"`
	SexualBirths   uint64         `json:"sexual_births"`
	TotalDeaths    uint64         `json:"total_deaths"`
	DeathsByCause  DeathBreakdown `json:"deaths_by_cause"`
}

// LineageStats summarizes how a surviving lineage is performing.
type LineageStats struct {
	LineageID      uint64  `json:"lineage_id"`
	Niche          string  `json:"niche"`
	Count          int     `json:"count"`
	Share          float64 `json:"share"`
	MaxGeneration  uint32  `json:"max_generation"`
	AvgEnergy      float64 `json:"avg_energy"`
	AvgFoodEaten   float64 `json:"avg_food_eaten"`
	AvgNeurons     float64 `json:"avg_neurons"`
	AvgConnections float64 `json:"avg_connections"`
	AvgMetabolism  float64 `json:"avg_metabolism"`
	AvgVisionDeg   float64 `json:"avg_vision_deg"`
	AvgBodySize    float64 `json:"avg_body_size"`
	AvgHerbivory   float64 `json:"avg_herbivory"`
	AvgCarrion     float64 `json:"avg_carrion"`
	AvgCarnivory   float64 `json:"avg_carnivory"`
}

// Stats captures population-level and equal per-niche evolutionary metrics at a tick.
type Stats struct {
	Population       int            `json:"population"`
	JuvenileCount    int            `json:"juvenile_count"`
	FoodCount        int            `json:"food_count"`
	CorpseCount      int            `json:"corpse_count"`
	TotalBirths      uint64         `json:"total_births"`
	SexualBirths     uint64         `json:"sexual_births"`
	TotalDeaths      uint64         `json:"total_deaths"`
	DeathsByCause    DeathBreakdown `json:"deaths_by_cause"`
	MaxGeneration    uint32         `json:"max_generation"`
	AvgGeneration    float64        `json:"avg_generation"`
	AvgEnergy        float64        `json:"avg_energy"`
	AvgAge           float64        `json:"avg_age"`
	AvgNeurons       float64        `json:"avg_neurons"`
	AvgHiddenNeurons float64        `json:"avg_hidden_neurons"`
	AvgConnections   float64        `json:"avg_connections"`
	AvgHerbivory     float64        `json:"avg_herbivory"`
	AvgCarrion       float64        `json:"avg_carrion"`
	AvgCarnivory     float64        `json:"avg_carnivory"`
	DistinctLineages int            `json:"distinct_lineages"`
	OldestAge        uint64         `json:"oldest_age"`
	Species          []SpeciesStats `json:"species"`
	TopLineages      []LineageStats `json:"top_lineages"`
	TopByNiche       []LineageStats `json:"top_by_niche"`
}

type lineageAccum struct {
	id         uint64
	count      int
	maxGen     uint32
	sumEnergy  float64
	sumFood    float64
	sumNeurons float64
	sumConns   float64
	sumMetab   float64
	sumVision  float64
	sumSize    float64
	sumHerb    float64
	sumCarr    float64
	sumCarn    float64
}

type speciesAccum struct {
	niche      organism.Niche
	count      int
	juveniles  int
	inCaves    int
	inRefuges  int
	lineages   map[uint64]struct{}
	maxGen     uint32
	sumAge     float64
	sumEnergy  float64
	sumFood    float64
	sumNeurons float64
	sumConns   float64
	sumVision  float64
	sumSize    float64
	sumHerb    float64
	sumCarr    float64
	sumCarn    float64
}

// ComputeStats calculates aggregate and symmetric per-niche ecological and lineage metrics.
func ComputeStats(
	orgs []*organism.Organism,
	inCave, inRefuge []bool,
	foodCount, corpseCount int,
	nicheCounters [4]NicheCounters,
) Stats {
	var totalBirths, sexualBirths, totalDeaths uint64
	var deaths DeathBreakdown
	for i := 0; i < 4; i++ {
		nc := nicheCounters[i]
		totalBirths += nc.TotalBirths
		sexualBirths += nc.SexualBirths
		totalDeaths += nc.TotalDeaths
		deaths.Starvation += nc.Deaths.Starvation
		deaths.Danger += nc.Deaths.Danger
		deaths.Predation += nc.Deaths.Predation
		deaths.OldAge += nc.Deaths.OldAge
	}

	s := Stats{
		Population:    len(orgs),
		FoodCount:     foodCount,
		CorpseCount:   corpseCount,
		TotalBirths:   totalBirths,
		SexualBirths:  sexualBirths,
		TotalDeaths:   totalDeaths,
		DeathsByCause: deaths,
		Species:       make([]SpeciesStats, 4),
	}

	var spec [4]speciesAccum
	for i, n := range organism.AllNiches {
		spec[i] = speciesAccum{
			niche:    n,
			lineages: make(map[uint64]struct{}),
		}
	}

	const radToDeg = 180.0 / math.Pi
	byLineage := make(map[uint64]*lineageAccum, 64)
	var sumGen, sumEnergy, sumAge, sumNeurons, sumHidden, sumConns float64
	var sumHerb, sumCarr, sumCarn float64

	for i, o := range orgs {
		visionDeg := o.Genome.VisionAngle * radToDeg
		niche := o.Niche()
		ni := int(niche)
		sa := &spec[ni]
		sa.count++
		if !o.IsAdult() {
			s.JuvenileCount++
			sa.juveniles++
		}
		if i < len(inCave) && inCave[i] {
			sa.inCaves++
		}
		if i < len(inRefuge) && inRefuge[i] {
			sa.inRefuges++
		}
		sa.lineages[o.LineageID] = struct{}{}
		if o.Generation > sa.maxGen {
			sa.maxGen = o.Generation
		}
		if o.Generation > s.MaxGeneration {
			s.MaxGeneration = o.Generation
		}
		if o.Age > s.OldestAge {
			s.OldestAge = o.Age
		}

		neurons := float64(len(o.Brain.Neurons))
		conns := float64(len(o.Brain.Connections))
		bodySize := o.Genome.BodySize
		if bodySize <= 0 {
			bodySize = 1.0
		}

		sa.sumAge += float64(o.Age)
		sa.sumEnergy += o.Energy
		sa.sumFood += float64(o.FoodEaten)
		sa.sumNeurons += neurons
		sa.sumConns += conns
		sa.sumVision += visionDeg
		sa.sumSize += bodySize
		sa.sumHerb += o.Genome.Herbivory
		sa.sumCarr += o.Genome.Carrion
		sa.sumCarn += o.Genome.Carnivory

		sumGen += float64(o.Generation)
		sumEnergy += o.Energy
		sumAge += float64(o.Age)
		sumNeurons += neurons
		sumHidden += float64(o.Brain.NumHidden())
		sumConns += conns
		sumHerb += o.Genome.Herbivory
		sumCarr += o.Genome.Carrion
		sumCarn += o.Genome.Carnivory

		acc := byLineage[o.LineageID]
		if acc == nil {
			acc = &lineageAccum{id: o.LineageID}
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
		acc.sumSize += bodySize
		acc.sumHerb += o.Genome.Herbivory
		acc.sumCarr += o.Genome.Carrion
		acc.sumCarn += o.Genome.Carnivory
	}

	popF := float64(len(orgs))
	if len(orgs) > 0 {
		s.AvgGeneration = sumGen / popF
		s.AvgEnergy = sumEnergy / popF
		s.AvgAge = sumAge / popF
		s.AvgNeurons = sumNeurons / popF
		s.AvgHiddenNeurons = sumHidden / popF
		s.AvgConnections = sumConns / popF
		s.AvgHerbivory = sumHerb / popF
		s.AvgCarrion = sumCarr / popF
		s.AvgCarnivory = sumCarn / popF
	}
	s.DistinctLineages = len(byLineage)

	for i := 0; i < 4; i++ {
		sa := &spec[i]
		nc := nicheCounters[i]
		ss := SpeciesStats{
			Niche:         sa.niche.String(),
			Count:         sa.count,
			Juveniles:     sa.juveniles,
			InCaves:       sa.inCaves,
			InRefuges:     sa.inRefuges,
			Lineages:      len(sa.lineages),
			MaxGeneration: sa.maxGen,
			TotalBirths:   nc.TotalBirths,
			SexualBirths:  nc.SexualBirths,
			TotalDeaths:   nc.TotalDeaths,
			DeathsByCause: nc.Deaths,
		}
		if sa.count > 0 {
			c := float64(sa.count)
			if popF > 0 {
				ss.Share = c / popF
			}
			ss.AvgAge = sa.sumAge / c
			ss.AvgEnergy = sa.sumEnergy / c
			ss.AvgFoodEaten = sa.sumFood / c
			ss.AvgNeurons = sa.sumNeurons / c
			ss.AvgConnections = sa.sumConns / c
			ss.AvgVisionDeg = sa.sumVision / c
			ss.AvgBodySize = sa.sumSize / c
			ss.AvgHerbivory = sa.sumHerb / c
			ss.AvgCarrion = sa.sumCarr / c
			ss.AvgCarnivory = sa.sumCarn / c
		}
		s.Species[i] = ss
	}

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

	toLineageStats := func(acc *lineageAccum) LineageStats {
		c := float64(acc.count)
		ah := acc.sumHerb / c
		ac := acc.sumCarr / c
		ap := acc.sumCarn / c
		share := 0.0
		if popF > 0 {
			share = c / popF
		}
		return LineageStats{
			LineageID:      acc.id,
			Niche:          organism.ClassifyDiet(ah, ac, ap).String(),
			Count:          acc.count,
			Share:          share,
			MaxGeneration:  acc.maxGen,
			AvgEnergy:      acc.sumEnergy / c,
			AvgFoodEaten:   acc.sumFood / c,
			AvgNeurons:     acc.sumNeurons / c,
			AvgConnections: acc.sumConns / c,
			AvgMetabolism:  acc.sumMetab / c,
			AvgVisionDeg:   acc.sumVision / c,
			AvgBodySize:    acc.sumSize / c,
			AvgHerbivory:   ah,
			AvgCarrion:     ac,
			AvgCarnivory:   ap,
		}
	}

	allLimit := len(ranked)
	if allLimit > maxTopLineages {
		allLimit = maxTopLineages
	}
	s.TopLineages = make([]LineageStats, allLimit)
	for i := 0; i < allLimit; i++ {
		s.TopLineages[i] = toLineageStats(ranked[i])
	}

	var nicheCounts [4]int
	s.TopByNiche = make([]LineageStats, 0, 4*maxTopLineagesPerNiche)
	for _, acc := range ranked {
		c := float64(acc.count)
		n := organism.ClassifyDiet(acc.sumHerb/c, acc.sumCarr/c, acc.sumCarn/c)
		ni := int(n)
		if nicheCounts[ni] >= maxTopLineagesPerNiche {
			continue
		}
		nicheCounts[ni]++
		s.TopByNiche = append(s.TopByNiche, toLineageStats(acc))
	}

	return s
}
