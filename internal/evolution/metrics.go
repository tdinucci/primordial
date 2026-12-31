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
	Predation  uint64 `json:"predation"`
	OldAge     uint64 `json:"old_age"`
}

// NicheCounters stores cumulative birth and death statistics per derived ecological niche.
type NicheCounters struct {
	TotalBirths uint64         `json:"total_births"`
	TotalDeaths uint64         `json:"total_deaths"`
	Deaths      DeathBreakdown `json:"deaths"`
}

// SpeciesStats captures identical metrics for every ecological niche (no species privileged).
type SpeciesStats struct {
	Niche           string         `json:"niche"`
	Count           int            `json:"count"`
	Share           float64        `json:"share"`
	InSafe          int            `json:"in_safe"`
	Lineages        int            `json:"lineages"`
	MaxGeneration   uint32         `json:"max_generation"`
	AvgAge          float64        `json:"avg_age"`
	AvgEnergy       float64        `json:"avg_energy"`
	AvgFoodEaten    float64        `json:"avg_food_eaten"`
	AvgNeurons      float64        `json:"avg_neurons"`
	AvgConnections  float64        `json:"avg_connections"`
	AvgRecurrent    float64        `json:"avg_recurrent,omitempty"`
	AvgPlasticDelta float64        `json:"avg_plastic_delta,omitempty"`
	AvgLearningRate float64        `json:"avg_learning_rate,omitempty"`
	AvgVisionDeg    float64        `json:"avg_vision_deg"`
	AvgEyeAngleDeg  float64        `json:"avg_eye_angle_deg,omitempty"`
	AvgBodySize     float64        `json:"avg_body_size"`
	AvgArmor        float64        `json:"avg_armor,omitempty"`
	AvgColorR       float64        `json:"avg_color_r"`
	AvgColorG       float64        `json:"avg_color_g"`
	AvgColorB       float64        `json:"avg_color_b"`
	AvgHerbivory    float64        `json:"avg_herbivory"`
	AvgCarrion      float64        `json:"avg_carrion"`
	AvgCarnivory    float64        `json:"avg_carnivory"`
	TotalBirths     uint64         `json:"total_births"`
	TotalDeaths     uint64         `json:"total_deaths"`
	DeathsByCause   DeathBreakdown `json:"deaths_by_cause"`
}

// MigrationHop records one device/environment stop in a lineage's evolutionary journey.
type MigrationHop struct {
	Device       string `json:"device"`
	Environment  string `json:"environment"`
	ArrivedTick  uint64 `json:"arrived_tick"`
	DepartedTick uint64 `json:"departed_tick,omitempty"`
	Generation   uint32 `json:"generation,omitempty"`
}

// LineageOrigin captures how and why a lineage was founded, plus any cross-device migration history.
type LineageOrigin struct {
	Origin          string         `json:"origin,omitempty"`            // "seed" (tick 0 starter), "fork" (speciated branch), or "migrant" (arrived from peer)
	ParentLineageID uint64         `json:"parent_lineage_id,omitempty"` // Prior lineage ID before forking
	FoundedTick     uint64         `json:"founded_tick,omitempty"`      // Tick when this lineage started, forked, or arrived
	Trigger         string         `json:"trigger,omitempty"`           // "diet", "traits", or "migration"
	DietDistance    float64        `json:"diet_distance,omitempty"`     // L1 diet distance vs parent founder at fork
	GenomeDistance  float64        `json:"genome_distance,omitempty"`   // Combined genome distance vs parent founder at fork
	Reason          string         `json:"reason,omitempty"`            // Compact cause tag, e.g. "Diet +P" or "From node-a (twilight)"
	Detail          string         `json:"detail,omitempty"`            // Human-readable founder diff or migration trail
	MigrationPath   []MigrationHop `json:"migration_path,omitempty"`    // Ordered list of devices/environments this lineage evolved through
}

// EstablishedFork records a forked lineage once it has survived beyond a transient 1-off mutant.
type EstablishedFork struct {
	LineageID       uint64  `json:"lineage_id"`
	ParentLineageID uint64  `json:"parent_lineage_id"`
	FoundedTick     uint64  `json:"founded_tick"`
	EstablishedTick uint64  `json:"established_tick"`
	Niche           string  `json:"niche"`
	Pop             int     `json:"pop"`
	Trigger         string  `json:"trigger"`
	Reason          string  `json:"reason"`
	Detail          string  `json:"detail"`
	DietDistance    float64 `json:"diet_distance,omitempty"`
	GenomeDistance  float64 `json:"genome_distance,omitempty"`
}

// LineageStats summarizes how a surviving lineage is performing.
type LineageStats struct {
	LineageID       uint64  `json:"lineage_id"`
	Niche           string  `json:"niche"`
	Count           int     `json:"count"`
	Share           float64 `json:"share"`
	MaxGeneration   uint32  `json:"max_generation"`
	AvgEnergy       float64 `json:"avg_energy"`
	AvgFoodEaten    float64 `json:"avg_food_eaten"`
	AvgNeurons      float64 `json:"avg_neurons"`
	AvgConnections  float64 `json:"avg_connections"`
	AvgRecurrent    float64 `json:"avg_recurrent,omitempty"`
	AvgPlasticDelta float64 `json:"avg_plastic_delta,omitempty"`
	AvgLearningRate float64 `json:"avg_learning_rate,omitempty"`
	AvgMetabolism   float64 `json:"avg_metabolism"`
	AvgVisionDeg    float64 `json:"avg_vision_deg"`
	AvgEyeAngleDeg  float64 `json:"avg_eye_angle_deg,omitempty"`
	AvgBodySize     float64 `json:"avg_body_size"`
	AvgArmor        float64 `json:"avg_armor,omitempty"`
	AvgColorR       float64 `json:"avg_color_r"`
	AvgColorG       float64 `json:"avg_color_g"`
	AvgColorB       float64 `json:"avg_color_b"`
	AvgHerbivory    float64 `json:"avg_herbivory"`
	AvgCarrion      float64 `json:"avg_carrion"`
	AvgCarnivory    float64 `json:"avg_carnivory"`
	LineageOrigin
}

// Stats captures population-level and equal per-niche evolutionary metrics at a tick.
type Stats struct {
	Population       int            `json:"population"`
	FoodCount        int            `json:"food_count"`
	CorpseCount      int            `json:"corpse_count"`
	TotalBirths      uint64         `json:"total_births"`
	TotalDeaths      uint64         `json:"total_deaths"`
	DeathsByCause    DeathBreakdown `json:"deaths_by_cause"`
	MaxGeneration    uint32         `json:"max_generation"`
	AvgGeneration    float64        `json:"avg_generation"`
	AvgEnergy        float64        `json:"avg_energy"`
	AvgAge           float64        `json:"avg_age"`
	AvgNeurons       float64        `json:"avg_neurons"`
	AvgHiddenNeurons float64        `json:"avg_hidden_neurons"`
	AvgConnections   float64        `json:"avg_connections"`
	AvgRecurrent     float64        `json:"avg_recurrent,omitempty"`
	AvgHerbivory     float64        `json:"avg_herbivory"`
	AvgCarrion       float64        `json:"avg_carrion"`
	AvgCarnivory     float64        `json:"avg_carnivory"`
	DistinctLineages int            `json:"distinct_lineages"`
	SeedLineages     int            `json:"seed_lineages"`
	ForkedLineages   int            `json:"forked_lineages"`
	MigrantLineages  int            `json:"migrant_lineages,omitempty"`
	OldestAge        uint64         `json:"oldest_age"`
	Species          []SpeciesStats `json:"species"`
	TopLineages      []LineageStats `json:"top_lineages"`
	TopByNiche       []LineageStats `json:"top_by_niche"`
}

type groupAccum struct {
	id           uint64
	niche        organism.Niche
	count        int
	inSafe       int
	maxGen       uint32
	oldestAge    uint64
	lineages     map[uint64]struct{}
	sumGen       float64
	sumAge       float64
	sumEnergy    float64
	sumFood      float64
	sumNeurons   float64
	sumHidden    float64
	sumConns     float64
	sumRecurrent float64
	sumPlastic   float64
	sumLR        float64
	sumMetab     float64
	sumVision    float64
	sumEyeAngle  float64
	sumSize      float64
	sumArmor     float64
	sumColorR    float64
	sumColorG    float64
	sumColorB    float64
	sumHerb      float64
	sumCarr      float64
	sumCarn      float64
}

func (a *groupAccum) add(o *organism.Organism, inCover bool, visionDeg, eyeAngleDeg, bodySize float64) {
	a.count++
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
	a.sumNeurons += float64(o.Brain.NumNeurons())
	a.sumHidden += float64(o.Brain.NumHidden())
	a.sumConns += float64(len(o.Brain.Connections))
	a.sumRecurrent += float64(o.Brain.NumRecurrent())
	a.sumPlastic += o.Brain.MeanWeightDelta()
	a.sumLR += o.Genome.LearningRate
	a.sumMetab += o.Genome.Metabolism
	a.sumVision += visionDeg
	a.sumEyeAngle += eyeAngleDeg
	a.sumSize += bodySize
	a.sumArmor += o.Genome.Armor
	cr, cg, cb := o.BodyColor()
	a.sumColorR += cr
	a.sumColorG += cg
	a.sumColorB += cb
	a.sumHerb += o.Genome.Herbivory
	a.sumCarr += o.Genome.Carrion
	a.sumCarn += o.Genome.Carnivory
}

func (a *groupAccum) toLineageStats(totalPop float64, useExplicitNiche bool, origins map[uint64]LineageOrigin) LineageStats {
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
	origin := LineageOrigin{Origin: "seed", Reason: "Starter"}
	if origins != nil {
		if found, ok := origins[a.id]; ok && found.Origin != "" {
			origin = found
		}
	}
	return LineageStats{
		LineageID:       a.id,
		Niche:           niche.String(),
		Count:           a.count,
		Share:           share,
		MaxGeneration:   a.maxGen,
		AvgEnergy:       a.sumEnergy / c,
		AvgFoodEaten:    a.sumFood / c,
		AvgNeurons:      a.sumNeurons / c,
		AvgConnections:  a.sumConns / c,
		AvgRecurrent:    a.sumRecurrent / c,
		AvgPlasticDelta: a.sumPlastic / c,
		AvgLearningRate: a.sumLR / c,
		AvgMetabolism:   a.sumMetab / c,
		AvgVisionDeg:    a.sumVision / c,
		AvgEyeAngleDeg:  a.sumEyeAngle / c,
		AvgBodySize:     a.sumSize / c,
		AvgArmor:        a.sumArmor / c,
		AvgColorR:       a.sumColorR / c,
		AvgColorG:       a.sumColorG / c,
		AvgColorB:       a.sumColorB / c,
		AvgHerbivory:    ah,
		AvgCarrion:      ac,
		AvgCarnivory:    ap,
		LineageOrigin:   origin,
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
	origins map[uint64]LineageOrigin,
) Stats {
	var totalBirths, totalDeaths uint64
	var deaths DeathBreakdown
	for i := 0; i < numNiches; i++ {
		nc := nicheCounters[i]
		totalBirths += nc.TotalBirths
		totalDeaths += nc.TotalDeaths
		deaths.Starvation += nc.Deaths.Starvation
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
		eyeAngleDeg := o.Genome.EyeAngle * radToDeg
		bodySize := o.Genome.BodySize
		if bodySize <= 0 {
			bodySize = defaultBodySize
		}
		inCover := i < len(inSafe) && inSafe[i]
		niche := o.Niche()

		global.add(o, inCover, visionDeg, eyeAngleDeg, bodySize)
		perNiche[int(niche)].add(o, inCover, visionDeg, eyeAngleDeg, bodySize)

		acc := byLineage[o.LineageID]
		if acc == nil {
			acc = &groupAccum{id: o.LineageID, niche: niche}
			byLineage[o.LineageID] = acc
		}
		acc.add(o, inCover, visionDeg, eyeAngleDeg, bodySize)

		nk := lineageNicheKey{id: o.LineageID, niche: niche}
		nacc := byLineageNiche[nk]
		if nacc == nil {
			nacc = &groupAccum{id: o.LineageID, niche: niche}
			byLineageNiche[nk] = nacc
		}
		nacc.add(o, inCover, visionDeg, eyeAngleDeg, bodySize)
	}

	seedLineages := 0
	forkedLineages := 0
	migrantLineages := 0
	for id := range byLineage {
		origin := ""
		if origins != nil {
			origin = origins[id].Origin
		}
		switch origin {
		case "fork":
			forkedLineages++
		case "migrant":
			migrantLineages++
		default:
			seedLineages++
		}
	}

	popF := float64(len(orgs))
	s := Stats{
		Population:       len(orgs),
		FoodCount:        foodCount,
		CorpseCount:      corpseCount,
		TotalBirths:      totalBirths,
		TotalDeaths:      totalDeaths,
		DeathsByCause:    deaths,
		MaxGeneration:    global.maxGen,
		DistinctLineages: len(byLineage),
		SeedLineages:     seedLineages,
		ForkedLineages:   forkedLineages,
		MigrantLineages:  migrantLineages,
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
		s.AvgRecurrent = global.sumRecurrent / popF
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
			InSafe:        sa.inSafe,
			Lineages:      len(sa.lineages),
			MaxGeneration: sa.maxGen,
			TotalBirths:   nc.TotalBirths,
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
			ss.AvgRecurrent = sa.sumRecurrent / c
			ss.AvgPlasticDelta = sa.sumPlastic / c
			ss.AvgLearningRate = sa.sumLR / c
			ss.AvgVisionDeg = sa.sumVision / c
			ss.AvgEyeAngleDeg = sa.sumEyeAngle / c
			ss.AvgBodySize = sa.sumSize / c
			ss.AvgArmor = sa.sumArmor / c
			ss.AvgColorR = sa.sumColorR / c
			ss.AvgColorG = sa.sumColorG / c
			ss.AvgColorB = sa.sumColorB / c
			ss.AvgHerbivory = sa.sumHerb / c
			ss.AvgCarrion = sa.sumCarr / c
			ss.AvgCarnivory = sa.sumCarn / c
		}
		s.Species[i] = ss
	}

	s.TopLineages = rankLineages(byLineage, popF, maxTopLineages, false, origins)
	s.TopByNiche = rankLineagesByNiche(byLineageNiche, popF, maxTopLineagesPerNiche, origins)
	return s
}

func rankLineages(groups map[uint64]*groupAccum, totalPop float64, limit int, useExplicitNiche bool, origins map[uint64]LineageOrigin) []LineageStats {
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
		out[i] = ranked[i].toLineageStats(totalPop, useExplicitNiche, origins)
	}
	return out
}

func rankLineagesByNiche(groups map[lineageNicheKey]*groupAccum, totalPop float64, perNicheLimit int, origins map[uint64]LineageOrigin) []LineageStats {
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
		out = append(out, acc.toLineageStats(totalPop, true, origins))
	}
	return out
}
