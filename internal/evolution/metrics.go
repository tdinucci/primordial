package evolution

import (
	"math"
	"sort"

	"github.com/tdinucci/primordial/internal/organism"
)

const (
	numNiches              = len(organism.AllNiches)
	maxTopLineages         = 12
	maxTopLineagesPerNiche = 12
	initialLineageMapCap   = 64
	defaultBodySize        = 1.0
	radToDeg               = 180.0 / math.Pi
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
	InSafe         int            `json:"in_safe"`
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

// groupAccum aggregates shared organism metrics for global, per-niche, and per-lineage summaries.
type groupAccum struct {
	id         uint64
	niche      organism.Niche
	count      int
	juveniles  int
	inSafe     int
	maxGen     uint32
	oldestAge  uint64
	lineages   map[uint64]struct{}
	sumGen     float64
	sumAge     float64
	sumEnergy  float64
	sumFood    float64
	sumNeurons float64
	sumHidden  float64
	sumConns   float64
	sumMetab   float64
	sumVision  float64
	sumSize    float64
	sumHerb    float64
	sumCarr    float64
	sumCarn    float64
}

func (a *groupAccum) add(o *organism.Organism, inCover bool, visionDeg, bodySize float64) {
	a.count++
	if !o.IsAdult() {
		a.juveniles++
	}
	if inCover {
		a.inSafe++
	}
	if a.lineages != nil {
		a.lineages[o.LineageID] = struct{}{}
	}
	if o.Generation > a.maxGen {
		a.maxGen = o.Generation
	}
	if o.Age > a.oldestAge {
		a.oldestAge = o.Age
	}
	a.sumGen += float64(o.Generation)
	a.sumAge += float64(o.Age)
	a.sumEnergy += o.Energy
	a.sumFood += float64(o.FoodEaten)
	a.sumNeurons += float64(len(o.Brain.Neurons))
	a.sumHidden += float64(o.Brain.NumHidden())
	a.sumConns += float64(len(o.Brain.Connections))
	a.sumMetab += o.Genome.Metabolism
	a.sumVision += visionDeg
	a.sumSize += bodySize
	a.sumHerb += o.Genome.Herbivory
	a.sumCarr += o.Genome.Carrion
	a.sumCarn += o.Genome.Carnivory
}

func (a *groupAccum) toLineageStats(totalPop float64, useExplicitNiche bool) LineageStats {
	c := float64(a.count)
	ah := a.sumHerb / c
	ac := a.sumCarr / c
	ap := a.sumCarn / c
	niche := organism.ClassifyDiet(ah, ac, ap)
	if useExplicitNiche {
		niche = a.niche
	}
	share := 0.0
	if totalPop > 0 {
		share = c / totalPop
	}
	return LineageStats{
		LineageID:      a.id,
		Niche:          niche.String(),
		Count:          a.count,
		Share:          share,
		MaxGeneration:  a.maxGen,
		AvgEnergy:      a.sumEnergy / c,
		AvgFoodEaten:   a.sumFood / c,
		AvgNeurons:     a.sumNeurons / c,
		AvgConnections: a.sumConns / c,
		AvgMetabolism:  a.sumMetab / c,
		AvgVisionDeg:   a.sumVision / c,
		AvgBodySize:    a.sumSize / c,
		AvgHerbivory:   ah,
		AvgCarrion:     ac,
		AvgCarnivory:   ap,
	}
}

type lineageNicheKey struct {
	id    uint64
	niche organism.Niche
}

// ComputeStats calculates aggregate and symmetric per-niche ecological and lineage metrics.
func ComputeStats(
	orgs []*organism.Organism,
	inSafe []bool,
	foodCount, corpseCount int,
	nicheCounters [numNiches]NicheCounters,
) Stats {
	var totalBirths, sexualBirths, totalDeaths uint64
	var deaths DeathBreakdown
	for i := 0; i < numNiches; i++ {
		nc := nicheCounters[i]
		totalBirths += nc.TotalBirths
		sexualBirths += nc.SexualBirths
		totalDeaths += nc.TotalDeaths
		deaths.Starvation += nc.Deaths.Starvation
		deaths.Danger += nc.Deaths.Danger
		deaths.Predation += nc.Deaths.Predation
		deaths.OldAge += nc.Deaths.OldAge
	}

	var global groupAccum
	var perNiche [numNiches]groupAccum
	for i, n := range organism.AllNiches {
		perNiche[i] = groupAccum{niche: n, lineages: make(map[uint64]struct{})}
	}
	byLineage := make(map[uint64]*groupAccum, initialLineageMapCap)
	byLineageNiche := make(map[lineageNicheKey]*groupAccum, initialLineageMapCap)

	for i, o := range orgs {
		visionDeg := o.Genome.VisionAngle * radToDeg
		bodySize := o.Genome.BodySize
		if bodySize <= 0 {
			bodySize = defaultBodySize
		}
		inCover := i < len(inSafe) && inSafe[i]
		niche := o.Niche()

		global.add(o, inCover, visionDeg, bodySize)
		perNiche[int(niche)].add(o, inCover, visionDeg, bodySize)

		acc := byLineage[o.LineageID]
		if acc == nil {
			acc = &groupAccum{id: o.LineageID, niche: niche}
			byLineage[o.LineageID] = acc
		}
		acc.add(o, inCover, visionDeg, bodySize)

		nk := lineageNicheKey{id: o.LineageID, niche: niche}
		nacc := byLineageNiche[nk]
		if nacc == nil {
			nacc = &groupAccum{id: o.LineageID, niche: niche}
			byLineageNiche[nk] = nacc
		}
		nacc.add(o, inCover, visionDeg, bodySize)
	}

	popF := float64(len(orgs))
	s := Stats{
		Population:       len(orgs),
		JuvenileCount:    global.juveniles,
		FoodCount:        foodCount,
		CorpseCount:      corpseCount,
		TotalBirths:      totalBirths,
		SexualBirths:     sexualBirths,
		TotalDeaths:      totalDeaths,
		DeathsByCause:    deaths,
		MaxGeneration:    global.maxGen,
		DistinctLineages: len(byLineage),
		OldestAge:        global.oldestAge,
		Species:          make([]SpeciesStats, numNiches),
	}
	if global.count > 0 {
		s.AvgGeneration = global.sumGen / popF
		s.AvgEnergy = global.sumEnergy / popF
		s.AvgAge = global.sumAge / popF
		s.AvgNeurons = global.sumNeurons / popF
		s.AvgHiddenNeurons = global.sumHidden / popF
		s.AvgConnections = global.sumConns / popF
		s.AvgHerbivory = global.sumHerb / popF
		s.AvgCarrion = global.sumCarr / popF
		s.AvgCarnivory = global.sumCarn / popF
	}

	for i := 0; i < numNiches; i++ {
		sa := &perNiche[i]
		nc := nicheCounters[i]
		ss := SpeciesStats{
			Niche:         sa.niche.String(),
			Count:         sa.count,
			Juveniles:     sa.juveniles,
			InSafe:        sa.inSafe,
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

	s.TopLineages = rankLineages(byLineage, popF, maxTopLineages, false)
	s.TopByNiche = rankLineagesByNiche(byLineageNiche, popF, maxTopLineagesPerNiche)
	return s
}

func rankLineages(groups map[uint64]*groupAccum, totalPop float64, limit int, useExplicitNiche bool) []LineageStats {
	ranked := make([]*groupAccum, 0, len(groups))
	for _, acc := range groups {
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
	n := min(len(ranked), limit)
	out := make([]LineageStats, n)
	for i := 0; i < n; i++ {
		out[i] = ranked[i].toLineageStats(totalPop, useExplicitNiche)
	}
	return out
}

func rankLineagesByNiche(groups map[lineageNicheKey]*groupAccum, totalPop float64, perNicheLimit int) []LineageStats {
	ranked := make([]*groupAccum, 0, len(groups))
	for _, acc := range groups {
		ranked = append(ranked, acc)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count != ranked[j].count {
			return ranked[i].count > ranked[j].count
		}
		if ranked[i].maxGen != ranked[j].maxGen {
			return ranked[i].maxGen > ranked[j].maxGen
		}
		if ranked[i].niche != ranked[j].niche {
			return ranked[i].niche < ranked[j].niche
		}
		return ranked[i].id < ranked[j].id
	})
	var nicheCounts [numNiches]int
	out := make([]LineageStats, 0, numNiches*perNicheLimit)
	for _, acc := range ranked {
		ni := int(acc.niche)
		if nicheCounts[ni] >= perNicheLimit {
			continue
		}
		nicheCounts[ni]++
		out = append(out, acc.toLineageStats(totalPop, true))
	}
	return out
}
