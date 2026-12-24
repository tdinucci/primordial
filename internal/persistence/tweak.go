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

	// BestAnchorYears is the minimum run duration (in years) needed for a config
	// to become the healthy anchor that guards against bad consecutive tweaks.
	BestAnchorYears = 2.0

	// earlyCrashAnchorYears is the cutoff below which an extinction triggers
	// pulling parameters halfway back toward the last healthy anchor.
	earlyCrashAnchorYears = 0.50

	// Diagnosis thresholds.
	nonStarveCollapseMinShare = 0.35
	boomBustPeakPopMin        = 1500

	// Explicit parameter clamp bounds so unattended runs never drift into unphysical regimes.
	minTweakFoodDensity      = 0.06
	maxTweakFoodDensity      = 0.24
	minTweakFoodRegrowthRate = 0.006
	maxTweakFoodRegrowthRate = 0.028
	minTweakFoodEnergy       = 8.0
	maxTweakFoodEnergy       = 20.0
	minTweakMaxEnergy        = 200.0
	maxTweakMaxEnergy        = 380.0
	minTweakReproThreshold   = 100.0
	maxTweakReproThreshold   = 190.0
	minTweakMutationRate     = 0.01
	maxTweakMutationRate     = 0.06

	// Explicit small percentage nudge multipliers per diagnosis.
	winterRegrowthBoost     = 1.12
	winterMaxEnergyBoost    = 1.10
	boomBustReproBoost      = 1.08
	boomBustFoodBoost       = 1.08
	earlyFoodEnergyBoost    = 1.10
	earlyFoodDensityBoost   = 1.10
	predationFoodBoost      = 1.10
	predationReproEase      = 0.94
	stagnantFoodTighten     = 0.90
	stagnantMutationBoost   = 1.25
	anchorBlendFraction     = 0.50
	reproToMaxEnergyMaxFrac = 0.85

	// Rounding precisions for clean human-readable config.json files.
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

// AutoTweakInfo is persisted in meta.json whenever a run was automatically started
// after a previous run collapsed or stagnated.
type AutoTweakInfo struct {
	ParentRunID    string        `json:"parent_run_id"`
	Trigger        string        `json:"trigger"`
	Diagnosis      string        `json:"diagnosis"`
	Reason         string        `json:"reason"`
	AnchoredToBest bool          `json:"anchored_to_best,omitempty"`
	Changes        []ParamChange `json:"changes"`
}

// AnalyzeRunDir loads telemetry and events for a completed run directory and computes its full-resolution analysis.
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

// ProposeNextConfig computes the next deterministic config and a plain-English tweak summary
// after a run ends due to total extinction or 4-year single-niche stagnation.
func ProposeNextConfig(
	prevCfg experiment.Config,
	prevRunID string,
	trigger string,
	analysis RunAnalysis,
	bestAnchor *experiment.Config,
) (experiment.Config, AutoTweakInfo) {
	prevCfg.ApplyDefaults()
	next := prevCfg
	next.Seed = prevCfg.Seed + 1

	info := AutoTweakInfo{
		ParentRunID: prevRunID,
		Trigger:     trigger,
	}

	// Guardrail: if a recent tweak caused a fast crash (< 0.5 years) and we have a healthy
	// anchor config, blend halfway back toward the anchor before nudging.
	if trigger == TriggerExtinction && bestAnchor != nil && analysis.YearsElapsed < earlyCrashAnchorYears {
		anchor := *bestAnchor
		anchor.ApplyDefaults()
		next.World.FoodDensity = blend(next.World.FoodDensity, anchor.World.FoodDensity, anchorBlendFraction)
		next.World.FoodRegrowthRate = blend(next.World.FoodRegrowthRate, anchor.World.FoodRegrowthRate, anchorBlendFraction)
		next.World.FoodEnergy = blend(next.World.FoodEnergy, anchor.World.FoodEnergy, anchorBlendFraction)
		next.Population.MaxEnergy = blend(next.Population.MaxEnergy, anchor.Population.MaxEnergy, anchorBlendFraction)
		next.Population.ReproThreshold = blend(next.Population.ReproThreshold, anchor.Population.ReproThreshold, anchorBlendFraction)
		next.Evolution.MutationRate = blend(next.Evolution.MutationRate, anchor.Evolution.MutationRate, anchorBlendFraction)
		info.AnchoredToBest = true
	}

	if trigger == TriggerStagnant {
		info.Diagnosis = "stagnant_monoculture"
		info.Reason = "4 consecutive single-niche years with flat traits and behaviour; tightened free grazing slightly and increased mutation rate to encourage niche divergence."
		next.World.FoodDensity *= stagnantFoodTighten
		next.Evolution.MutationRate *= stagnantMutationBoost
	} else {
		// Prefer the recent collapse window over whole-run totals so long runs aren't
		// misdiagnosed by ancient deaths or a trailing tail of dormant survivors.
		deaths := analysis.CollapseDeaths
		if deaths.Total == 0 {
			deaths = analysis.Deaths
		}
		collapseSeason := analysis.CollapseSeason
		if collapseSeason == "" {
			collapseSeason = analysis.FinalSeason
		}

		nonStarveDeaths := deaths.Predation + deaths.Danger
		nonStarveShare := 0.0
		if deaths.Total > 0 {
			nonStarveShare = float64(nonStarveDeaths) / float64(deaths.Total)
		}

		switch {
		case deaths.Total > 0 && nonStarveShare >= nonStarveCollapseMinShare:
			info.Diagnosis = "predation_or_hazard_collapse"
			info.Reason = fmt.Sprintf("Collapse in %s driven heavily by predation/hazards (%.0f%% of collapse deaths); boosted food density and lowered reproduction threshold so prey can recover faster.", collapseSeason, nonStarveShare*100)
			next.World.FoodDensity *= predationFoodBoost
			next.Population.ReproThreshold *= predationReproEase

		case collapseSeason == "Winter" || collapseSeason == "Autumn":
			info.Diagnosis = "winter_starvation"
			info.Reason = fmt.Sprintf("Starvation collapse in %s (tick %d); nudged plant regrowth and max energy reserves upward so insects can survive lean seasons and evolve winter diapause.", collapseSeason, analysis.FinalTick)
			next.World.FoodRegrowthRate *= winterRegrowthBoost
			next.Population.MaxEnergy *= winterMaxEnergyBoost

		case analysis.PeakPop >= boomBustPeakPopMin:
			info.Diagnosis = "boom_bust_overshoot"
			info.Reason = fmt.Sprintf("Boom-bust collapse after peaking at %d organisms; raised reproduction threshold to dampen overshoot and nudged food density up.", analysis.PeakPop)
			next.Population.ReproThreshold *= boomBustReproBoost
			next.World.FoodDensity *= boomBustFoodBoost

		default:
			info.Diagnosis = "early_starvation"
			info.Reason = fmt.Sprintf("Early starvation collapse (peak pop %d, %s); nudged plant energy and food density upward to help initial lineages establish.", analysis.PeakPop, analysis.FinalSeason)
			next.World.FoodEnergy *= earlyFoodEnergyBoost
			next.World.FoodDensity *= earlyFoodDensityBoost
		}
	}

	// Clamp all tunable knobs into explicit safe bounds and round cleanly.
	next.World.FoodDensity = roundTo(clampFloat(next.World.FoodDensity, minTweakFoodDensity, maxTweakFoodDensity), roundDecimals4)
	next.World.FoodRegrowthRate = roundTo(clampFloat(next.World.FoodRegrowthRate, minTweakFoodRegrowthRate, maxTweakFoodRegrowthRate), roundDecimals4)
	next.World.FoodEnergy = roundTo(clampFloat(next.World.FoodEnergy, minTweakFoodEnergy, maxTweakFoodEnergy), roundDecimals1)
	next.Population.MaxEnergy = roundTo(clampFloat(next.Population.MaxEnergy, minTweakMaxEnergy, maxTweakMaxEnergy), roundDecimals1)
	maxAllowedRepro := math.Min(maxTweakReproThreshold, next.Population.MaxEnergy*reproToMaxEnergyMaxFrac)
	next.Population.ReproThreshold = roundTo(clampFloat(next.Population.ReproThreshold, minTweakReproThreshold, maxAllowedRepro), roundDecimals1)
	next.Evolution.MutationRate = roundTo(clampFloat(next.Evolution.MutationRate, minTweakMutationRate, maxTweakMutationRate), roundDecimals4)

	info.Changes = diffConfigs(prevCfg, next)
	return next, info
}

func diffConfigs(before, after experiment.Config) []ParamChange {
	changes := make([]ParamChange, 0, 7)
	add := func(name string, a, b float64) {
		if math.Abs(a-b) > changeEpsilon {
			changes = append(changes, ParamChange{Param: name, From: a, To: b})
		}
	}
	add("seed", float64(before.Seed), float64(after.Seed))
	add("food_density", before.World.FoodDensity, after.World.FoodDensity)
	add("food_regrowth_rate", before.World.FoodRegrowthRate, after.World.FoodRegrowthRate)
	add("food_energy", before.World.FoodEnergy, after.World.FoodEnergy)
	add("max_energy", before.Population.MaxEnergy, after.Population.MaxEnergy)
	add("repro_threshold", before.Population.ReproThreshold, after.Population.ReproThreshold)
	add("mutation_rate", before.Evolution.MutationRate, after.Evolution.MutationRate)
	return changes
}

func blend(a, b, frac float64) float64 {
	return a + (b-a)*frac
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func roundTo(v, scale float64) float64 {
	return math.Round(v*scale) / scale
}
