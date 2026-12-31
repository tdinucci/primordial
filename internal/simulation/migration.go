package simulation

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/tdinucci/primordial/internal/evolution"
	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
)

const (
	maxMigrationHops       = 16
	migrantLandingSpread   = 14.0
	migrantMinEnergyFrac   = 0.40
	migrantMaxEnergyFrac   = 0.90
	migrantMaxBioAgeFrac   = 0.70
	migrantMinMatureAgeDiv = 2
	migrantMinExportEnergy = 0.25
	defaultMigrateMinPop   = 30
	defaultMigrateMaxShare = 0.08
)

// HardshipMetrics summarizes current ecological stress on this world in [0, 1].
// Higher hardship increases the likelihood and size of emigration waves.
type HardshipMetrics struct {
	Hardship float64 `json:"hardship"`
	Hunger   float64 `json:"hunger"`
	Scarcity float64 `json:"scarcity"`
	Chill    float64 `json:"chill"`
	Pop      int     `json:"pop"`
	Food     int     `json:"food"`
	Corpses  int     `json:"corpses"`
	Tick     uint64  `json:"tick"`
}

// Migrant is the wire representation of one organism migrating between environments.
type Migrant struct {
	SourceOrgID     uint64                   `json:"source_org_id"`
	SourceLineageID uint64                   `json:"source_lineage_id"`
	Generation      uint32                   `json:"generation"`
	Niche           string                   `json:"niche"`
	EnergyFrac      float64                  `json:"energy_frac"`
	BioAgeFrac      float64                  `json:"bio_age_frac"`
	Genome          genetics.Genome          `json:"genome"`
	MigrationPath   []evolution.MigrationHop `json:"migration_path"`
}

// MigrationBatch carries one wave of migrating organisms from a source device to a peer.
type MigrationBatch struct {
	SourceDevice      string    `json:"source_device"`
	SourceEnvironment string    `json:"source_environment"`
	SourceTick        uint64    `json:"source_tick"`
	Hardship          float64   `json:"hardship"`
	Migrants          []Migrant `json:"migrants"`
}

// MigrationImportResult reports what the receiving engine actually admitted.
type MigrationImportResult struct {
	Imported       int      `json:"imported"`
	Skipped        int      `json:"skipped"`
	LineageIDs     []uint64 `json:"lineage_ids"`
	OrganismIDs    []uint64 `json:"organism_ids"`
	ReceiverDevice string   `json:"receiver_device"`
	ReceiverEnv    string   `json:"receiver_environment"`
	ReceiverTick   uint64   `json:"receiver_tick"`
}

// SetNodeName sets the human-readable device identity (e.g. "node-a", "node-b") used to tag
// native lineage origins and cross-device migration hops.
func (e *Engine) SetNodeName(name string) {
	e.nodeName = strings.TrimSpace(name)
	if e.nodeName == "" {
		return
	}
	for id, f := range e.lineageFounders {
		if len(f.MigrationPath) == 0 {
			f.MigrationPath = []evolution.MigrationHop{{
				Device:      e.nodeName,
				Environment: e.cfg.ExperimentID,
				ArrivedTick: f.FoundedTick,
				Generation:  f.FounderGen,
			}}
			e.lineageFounders[id] = f
		}
	}
}

// NodeName returns this engine's configured device name (or experiment ID fallback).
func (e *Engine) NodeName() string {
	if e.nodeName != "" {
		return e.nodeName
	}
	return e.cfg.ExperimentID
}

// Hardship computes live ecological stress in [0, 1] from hunger, food scarcity, and climate chill.
func (e *Engine) Hardship() HardshipMetrics {
	_, _, _, _, _, _, _, ambientCold := e.dayAndSeason()
	pop := len(e.organisms)
	foodCount := 0
	corpseCount := 0
	for _, f := range e.world.Foods {
		if f.Energy <= 0 {
			continue
		}
		if f.Corpse {
			corpseCount++
		} else {
			foodCount++
		}
	}

	avgEnergyFrac := 0.0
	if pop > 0 {
		sum := 0.0
		for _, o := range e.organisms {
			if o.MaxEnergy > 0 {
				sum += clamp01(o.Energy / o.MaxEnergy)
			}
		}
		avgEnergyFrac = sum / float64(pop)
	}

	// Hunger: 0 when average energy >= 65% of capacity, rising smoothly to 1 as reserves empty.
	hunger := clamp01(1.0 - avgEnergyFrac/0.65)
	// Scarcity: 0 when >= 2 plants exist per living organism, rising to 1 when stripped bare.
	scarcity := 0.0
	if pop > 0 {
		scarcity = clamp01(1.0 - float64(foodCount)/float64(pop*2))
	}
	chill := clamp01(ambientCold)
	hardship := clamp01(0.45*hunger + 0.35*scarcity + 0.20*chill)

	return HardshipMetrics{
		Hardship: hardship,
		Hunger:   hunger,
		Scarcity: scarcity,
		Chill:    chill,
		Pop:      pop,
		Food:     foodCount,
		Corpses:  corpseCount,
		Tick:     e.tick,
	}
}

// SelectMigrants picks up to count healthy organisms (stratified across active niches) without
// removing them yet. Call CommitEmigration with the returned organism IDs once the peer ACKs.
func (e *Engine) SelectMigrants(count, minPop int, maxShare float64) (MigrationBatch, []uint64) {
	if minPop <= 0 {
		minPop = defaultMigrateMinPop
	}
	if maxShare <= 0 || maxShare > 0.5 {
		maxShare = defaultMigrateMaxShare
	}
	pop := len(e.organisms)
	if count <= 0 || pop < minPop {
		return MigrationBatch{}, nil
	}
	maxAllowed := max(1, int(math.Floor(float64(pop)*maxShare)))
	if count > maxAllowed {
		count = maxAllowed
	}

	// Bucket healthy candidates by niche so rare niches (predators/scavengers/omnivores)
	// get fair representation alongside dominant herbivores.
	minAge := uint64(organism.MinReproAge / migrantMinMatureAgeDiv)
	var byNiche [numNiches][]*organism.Organism
	var fallback []*organism.Organism
	for _, o := range e.organisms {
		if !o.Alive {
			continue
		}
		if o.Age >= minAge && o.MaxEnergy > 0 && o.Energy >= o.MaxEnergy*migrantMinExportEnergy {
			ni := int(o.Niche())
			byNiche[ni] = append(byNiche[ni], o)
		} else {
			fallback = append(fallback, o)
		}
	}

	// Shuffle each niche bucket deterministically using e.rng.
	for ni := range byNiche {
		b := byNiche[ni]
		for i := len(b) - 1; i > 0; i-- {
			j := e.rng.IntN(i + 1)
			b[i], b[j] = b[j], b[i]
		}
	}

	selected := make([]*organism.Organism, 0, count)
	cursors := [numNiches]int{}
	for len(selected) < count {
		progressed := false
		for ni := 0; ni < numNiches && len(selected) < count; ni++ {
			if cursors[ni] < len(byNiche[ni]) {
				selected = append(selected, byNiche[ni][cursors[ni]])
				cursors[ni]++
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	if len(selected) < count && len(fallback) > 0 {
		sort.Slice(fallback, func(i, j int) bool { return fallback[i].Energy > fallback[j].Energy })
		for _, o := range fallback {
			if len(selected) >= count {
				break
			}
			selected = append(selected, o)
		}
	}
	if len(selected) == 0 {
		return MigrationBatch{}, nil
	}

	h := e.Hardship()
	device := e.NodeName()
	env := e.cfg.ExperimentID
	migrants := make([]Migrant, 0, len(selected))
	orgIDs := make([]uint64, 0, len(selected))

	for _, o := range selected {
		var trail []evolution.MigrationHop
		if f, ok := e.lineageFounders[o.LineageID]; ok && len(f.MigrationPath) > 0 {
			trail = append([]evolution.MigrationHop(nil), f.MigrationPath...)
		} else {
			founded := uint64(0)
			if f, ok := e.lineageFounders[o.LineageID]; ok {
				founded = f.FoundedTick
			}
			trail = []evolution.MigrationHop{{
				Device:      device,
				Environment: env,
				ArrivedTick: founded,
			}}
		}
		// Stamp departure tick and generation on the current stop.
		last := &trail[len(trail)-1]
		if last.Device != device || last.Environment != env {
			trail = append(trail, evolution.MigrationHop{
				Device:       device,
				Environment:  env,
				ArrivedTick:  0,
				DepartedTick: e.tick,
				Generation:   o.Generation,
			})
		} else {
			last.DepartedTick = e.tick
			last.Generation = o.Generation
		}

		eFrac := 0.5
		if o.MaxEnergy > 0 {
			eFrac = clamp01(o.Energy / o.MaxEnergy)
		}
		ageFrac := 0.0
		if o.MaxBioAge > 0 {
			ageFrac = clamp01(o.BioAge / o.MaxBioAge)
		}

		migrants = append(migrants, Migrant{
			SourceOrgID:     o.ID,
			SourceLineageID: o.LineageID,
			Generation:      o.Generation,
			Niche:           o.Niche().String(),
			EnergyFrac:      eFrac,
			BioAgeFrac:      ageFrac,
			Genome:          o.Genome.Clone(o.Genome.ID),
			MigrationPath:   trimMigrationHops(trail),
		})
		orgIDs = append(orgIDs, o.ID)
	}

	return MigrationBatch{
		SourceDevice:      device,
		SourceEnvironment: env,
		SourceTick:        e.tick,
		Hardship:          h.Hardship,
		Migrants:          migrants,
	}, orgIDs
}

// CommitEmigration removes previously selected emigrants from this world without dropping corpses.
// Should only be called after the receiving peer confirms successful import.
func (e *Engine) CommitEmigration(orgIDs []uint64) int {
	if len(orgIDs) == 0 {
		return 0
	}
	remove := make(map[uint64]struct{}, len(orgIDs))
	for _, id := range orgIDs {
		remove[id] = struct{}{}
	}
	removed := 0
	kept := e.organisms[:0]
	for _, o := range e.organisms {
		if _, drop := remove[o.ID]; drop {
			removed++
			continue
		}
		kept = append(kept, o)
	}
	e.organisms = kept
	return removed
}

// ImportMigrants spawns incoming organisms from another device into a safe non-obstacle landing
// area, minting fresh local lineage IDs that preserve their full cross-device MigrationPath.
func (e *Engine) ImportMigrants(batch MigrationBatch) MigrationImportResult {
	res := MigrationImportResult{
		ReceiverDevice: e.NodeName(),
		ReceiverEnv:    e.cfg.ExperimentID,
		ReceiverTick:   e.tick,
	}
	if len(batch.Migrants) == 0 {
		return res
	}

	srcDevice := strings.TrimSpace(batch.SourceDevice)
	if srcDevice == "" {
		srcDevice = "peer"
	}
	srcEnv := strings.TrimSpace(batch.SourceEnvironment)
	if srcEnv == "" {
		srcEnv = "unknown"
	}

	// Pick one safe non-obstacle entry region so the migrating band lands together.
	entryX := e.rng.Float64() * e.world.Width
	entryY := e.rng.Float64() * e.world.Height
	for attempt := 0; attempt < 24; attempt++ {
		cx := e.rng.Float64() * e.world.Width
		cy := e.rng.Float64() * e.world.Height
		if !e.world.InObstacle(cx, cy) {
			entryX, entryY = cx, cy
			break
		}
	}

	// Keep migrants from the same source lineage grouped under one local lineage ID.
	srcToLocalLineage := make(map[uint64]uint64, len(batch.Migrants))
	maxPop := e.cfg.Population.MaximumSize

	for _, m := range batch.Migrants {
		if maxPop > 0 && len(e.organisms) >= maxPop {
			res.Skipped++
			continue
		}
		if err := m.Genome.Validate(organism.NumInputs, organism.NumOutputs, e.cfg.Brain.RecurrentConnections); err != nil {
			res.Skipped++
			continue
		}

		orgID := e.nextOrgID
		e.nextOrgID++

		localLineageID, exists := srcToLocalLineage[m.SourceLineageID]
		if !exists || m.SourceLineageID == 0 {
			localLineageID = orgID
			if m.SourceLineageID != 0 {
				srcToLocalLineage[m.SourceLineageID] = localLineageID
			}
		}

		g := m.Genome.Clone(orgID)
		g.NormalizeDiet()

		angle := e.rng.Float64() * 2 * math.Pi
		dist := math.Sqrt(e.rng.Float64()) * migrantLandingSpread
		x, y := e.world.Wrap(entryX+math.Cos(angle)*dist, entryY+math.Sin(angle)*dist)
		heading := (e.rng.Float64()*2.0 - 1.0) * math.Pi

		maxE := organism.MaxEnergyForGenome(e.cfg.Population.MaxEnergy, g)
		eFrac := clamp01(m.EnergyFrac)
		if eFrac < migrantMinEnergyFrac {
			eFrac = migrantMinEnergyFrac
		}
		if eFrac > migrantMaxEnergyFrac {
			eFrac = migrantMaxEnergyFrac
		}
		startEnergy := maxE * eFrac

		o := organism.New(
			orgID,
			0,
			localLineageID,
			m.Generation,
			x, y,
			heading,
			startEnergy,
			e.cfg.Population.MaxEnergy,
			g,
		)
		o.Brain.PlasticityEnabled = e.cfg.Brain.PlasticityEnabled
		o.Brain.ResetState()
		bioFrac := clamp01(m.BioAgeFrac)
		if bioFrac > migrantMaxBioAgeFrac {
			bioFrac = migrantMaxBioAgeFrac
		}
		o.BioAge = o.MaxBioAge * bioFrac
		o.PrevEnergy = o.Energy
		o.X, o.Y = e.world.ResolveObstacles(o.X, o.Y, o.Radius())

		if !exists || m.SourceLineageID == 0 {
			trail := append([]evolution.MigrationHop(nil), m.MigrationPath...)
			if len(trail) == 0 {
				trail = []evolution.MigrationHop{{
					Device:       srcDevice,
					Environment:  srcEnv,
					DepartedTick: batch.SourceTick,
					Generation:   m.Generation,
				}}
			}
			trail = append(trail, evolution.MigrationHop{
				Device:      res.ReceiverDevice,
				Environment: res.ReceiverEnv,
				ArrivedTick: e.tick,
				Generation:  m.Generation,
			})
			trail = trimMigrationHops(trail)

			nf := founderFromGenome(g)
			nf.Origin = "migrant"
			nf.FoundedTick = e.tick
			nf.FounderGen = m.Generation
			nf.Trigger = "migration"
			nf.Reason = fmt.Sprintf("From %s (%s)", srcDevice, srcEnv)
			nf.Detail = FormatMigrationTrail(trail)
			nf.Established = true
			nf.MigrationPath = trail
			e.lineageFounders[localLineageID] = nf
			res.LineageIDs = append(res.LineageIDs, localLineageID)
		}

		e.organisms = append(e.organisms, o)
		res.OrganismIDs = append(res.OrganismIDs, orgID)
		res.Imported++
	}

	if res.Imported > 0 {
		e.resolveCollisions()
	}
	return res
}

func trimMigrationHops(hops []evolution.MigrationHop) []evolution.MigrationHop {
	if len(hops) <= maxMigrationHops {
		return hops
	}
	// Preserve the original birthplace hop + the most recent (maxMigrationHops-1) hops.
	out := make([]evolution.MigrationHop, 0, maxMigrationHops)
	out = append(out, hops[0])
	out = append(out, hops[len(hops)-(maxMigrationHops-1):]...)
	return out
}

// FormatMigrationTrail renders a compact human-readable breadcrumb of devices and environments.
func FormatMigrationTrail(hops []evolution.MigrationHop) string {
	if len(hops) == 0 {
		return ""
	}
	parts := make([]string, 0, len(hops))
	for _, h := range hops {
		if h.Environment != "" && h.Environment != h.Device {
			parts = append(parts, fmt.Sprintf("%s (%s)", h.Device, h.Environment))
		} else {
			parts = append(parts, h.Device)
		}
	}
	return strings.Join(parts, " → ")
}
