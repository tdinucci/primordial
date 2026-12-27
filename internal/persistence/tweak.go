package persistence

import (
	"fmt"
	"math"

	"github.com/tdinucci/primordial/internal/experiment"
)

const (
	// Trigger names written into RunMeta.AutoTweak.
	TriggerExtinction = "extinction"
	TriggerStagnant   = "stagnant"

	predationCollapseMinShare   = 0.30
	coexistenceMinTrophicPeak   = 20
	coexistenceMinPredationKill = 500

	// Explicit parameter clamp bounds so unattended runs never drift into unphysical regimes.
	minTweakFoodDensity      = 0.06
	maxTweakFoodDensity      = 0.24
	minTweakFoodRegrowthRate = 0.0015
	maxTweakFoodRegrowthRate = 0.008
	minTweakMaxEnergy        = 350.0
	maxTweakMaxEnergy        = 700.0
	minTweakReproThreshold   = 220.0
	maxTweakReproThreshold   = 450.0
	minTweakMutationRate     = 0.01
	maxTweakMutationRate     = 0.045
	reproToMaxEnergyMaxFrac  = 0.85

	roundDecimals4 = 10000.0
	roundDecimals1 = 10.0
	changeEpsilon  = 1e-6
)

// ParamChange records one concrete parameter adjustment made by the auto-tweaker.
type ParamChange struct {
	Param string  `json:"param"`
	From  float64 `json:"from"`
	To    float64 `json:"to"`
}

// AutoTweakInfo is persisted in meta.json whenever a run was automatically restarted.
type AutoTweakInfo struct {
	ParentRunID string        `json:"parent_run_id"`
	Trigger     string        `json:"trigger"`
	Diagnosis   string        `json:"diagnosis"`
	Reason      string        `json:"reason"`
	Changes     []ParamChange `json:"changes"`
}

// AnalyzeRunDir loads telemetry and events for a completed run directory and computes its analysis.
func AnalyzeRunDir(runDir string) (RunAnalysis, error) {
	meta, err := readRunMeta(runDir)
	if err != nil {
		return RunAnalysis{}, err
	}
	rows, err := readTelemetryRows(runDir + "/" + telemetryFileName)
	if err != nil {
		return RunAnalysis{}, err
	}
	events, _ := readRunEvents(runDir + "/" + eventsFileName)
	return analyzeRun(meta, rows, events), nil
}

// ProposeNextConfig computes the next deterministic config after total extinction or
// multi-year single-niche stagnation by incrementing the seed and applying gentle bounded nudges.
func ProposeNextConfig(
	prevCfg experiment.Config,
	prevRunID string,
	trigger string,
	analysis RunAnalysis,
) (experiment.Config, AutoTweakInfo) {
	prevCfg.ApplyDefaults()
	next := prevCfg
	next.Seed = prevCfg.Seed + 1

	info := AutoTweakInfo{
		ParentRunID: prevRunID,
		Trigger:     trigger,
	}

	if trigger == TriggerStagnant {
		hadHigherTrophic := analysis.Deaths.Predation >= coexistenceMinPredationKill
		for _, ns := range analysis.Niches {
			if (ns.Niche == "predator" || ns.Niche == "scavenger") && ns.PeakCount >= coexistenceMinTrophicPeak {
				hadHigherTrophic = true
				break
			}
		}
		if hadHigherTrophic {
			info.Diagnosis = "post_coexistence_stagnation"
			info.Reason = "Single-niche stagnation following prior multi-trophic coexistence; advancing to a fresh seed without ratcheting productivity or mutation rate."
		} else {
			info.Diagnosis = "stagnant_monoculture"
			info.Reason = "Persistent single-niche monoculture; gently boosted primary productivity to support higher trophic levels and nudged mutation rate up."
			next.World.FoodDensity *= 1.06
			next.Evolution.MutationRate *= 1.15
		}
	} else {
		deaths := analysis.CollapseDeaths
		if deaths.Total == 0 {
			deaths = analysis.Deaths
		}
		collapseSeason := analysis.CollapseSeason
		if collapseSeason == "" {
			collapseSeason = analysis.FinalSeason
		}
		predShare := 0.0
		if deaths.Total > 0 {
			predShare = float64(deaths.Predation) / float64(deaths.Total)
		}

		if deaths.Total > 0 && predShare >= predationCollapseMinShare {
			info.Diagnosis = "predation_collapse"
			info.Reason = fmt.Sprintf(
				"Predation overshoot in %s (%.0f%% of collapse deaths); boosted plant density and lowered reproduction threshold.",
				collapseSeason, predShare*100,
			)
			next.World.FoodDensity *= 1.08
			next.Population.ReproThreshold *= 0.93
		} else if analysis.FinalTick > 0 && analysis.FinalTick < 6000 && prevCfg.World.FoodDensity > 0 {
			info.Diagnosis = "early_seed_retry"
			info.Reason = fmt.Sprintf(
				"Early extinction at tick %d (%s); retrying on a fresh seed without drifting config parameters.",
				analysis.FinalTick, collapseSeason,
			)
		} else {
			info.Diagnosis = "starvation_collapse"
			info.Reason = fmt.Sprintf(
				"Extinction in %s (tick %d); slightly boosted regrowth and energy capacity on a fresh seed.",
				collapseSeason, analysis.FinalTick,
			)
			next.World.FoodRegrowthRate *= 1.08
			next.Population.MaxEnergy *= 1.08
		}
	}

	next.World.FoodDensity = roundTo(max(minTweakFoodDensity, min(maxTweakFoodDensity, next.World.FoodDensity)), roundDecimals4)
	next.World.FoodRegrowthRate = roundTo(max(minTweakFoodRegrowthRate, min(maxTweakFoodRegrowthRate, next.World.FoodRegrowthRate)), roundDecimals4)
	next.Population.MaxEnergy = roundTo(max(minTweakMaxEnergy, min(maxTweakMaxEnergy, next.Population.MaxEnergy)), roundDecimals1)
	maxAllowedRepro := math.Min(maxTweakReproThreshold, next.Population.MaxEnergy*reproToMaxEnergyMaxFrac)
	next.Population.ReproThreshold = roundTo(max(minTweakReproThreshold, min(maxAllowedRepro, next.Population.ReproThreshold)), roundDecimals1)
	next.Evolution.MutationRate = roundTo(max(minTweakMutationRate, min(maxTweakMutationRate, next.Evolution.MutationRate)), roundDecimals4)

	info.Changes = diffConfigs(prevCfg, next)
	return next, info
}

func diffConfigs(before, after experiment.Config) []ParamChange {
	changes := make([]ParamChange, 0, 6)
	add := func(name string, a, b float64) {
		if math.Abs(a-b) > changeEpsilon {
			changes = append(changes, ParamChange{Param: name, From: a, To: b})
		}
	}
	add("seed", float64(before.Seed), float64(after.Seed))
	add("food_density", before.World.FoodDensity, after.World.FoodDensity)
	add("food_regrowth_rate", before.World.FoodRegrowthRate, after.World.FoodRegrowthRate)
	add("max_energy", before.Population.MaxEnergy, after.Population.MaxEnergy)
	add("repro_threshold", before.Population.ReproThreshold, after.Population.ReproThreshold)
	add("mutation_rate", before.Evolution.MutationRate, after.Evolution.MutationRate)
	return changes
}

func roundTo(v, scale float64) float64 {
	return math.Round(v*scale) / scale
}
