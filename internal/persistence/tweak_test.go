package persistence

import (
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
)

func TestProposeNextConfigDiagnoses(t *testing.T) {
	cfg := experiment.DefaultConfig()

	// Stagnant monoculture gently boosts primary productivity to support higher trophic levels and bumps mutation rate.
	stagNext, stagInfo := ProposeNextConfig(cfg, "exp-001-stag", TriggerStagnant, RunAnalysis{
		FinalTick:    96000,
		FinalSeason:  "Winter",
		YearsElapsed: 3.0,
		PeakPop:      1400,
	})
	if err := stagNext.Validate(); err != nil {
		t.Fatalf("stagnant next config invalid: %v", err)
	}
	if stagInfo.Diagnosis != "stagnant_monoculture" {
		t.Fatalf("expected stagnant_monoculture, got %q", stagInfo.Diagnosis)
	}
	if stagNext.Seed != cfg.Seed+1 || stagNext.World.FoodDensity <= cfg.World.FoodDensity || stagNext.Evolution.MutationRate <= cfg.Evolution.MutationRate {
		t.Fatalf("unexpected stagnant tweaks: seed=%d density=%v regrowth=%v mut=%v",
			stagNext.Seed, stagNext.World.FoodDensity, stagNext.World.FoodRegrowthRate, stagNext.Evolution.MutationRate)
	}

	// Post-coexistence stagnation (after substantial prior predator/scavenger presence) advances seed without ratcheting config.
	postCoexNext, postCoexInfo := ProposeNextConfig(cfg, "exp-001-coex", TriggerStagnant, RunAnalysis{
		FinalTick:    1600000,
		FinalSeason:  "Spring",
		YearsElapsed: 50.0,
		Deaths:       DeathTotals{Predation: 40000, Starvation: 10000, Total: 50000},
		Niches: []NicheSummary{
			{Niche: "herbivore", PeakCount: 800, FinalCount: 250},
			{Niche: "predator", PeakCount: 250, FinalCount: 0},
		},
	})
	if postCoexInfo.Diagnosis != "post_coexistence_stagnation" {
		t.Fatalf("expected post_coexistence_stagnation, got %q", postCoexInfo.Diagnosis)
	}
	if postCoexNext.Seed != cfg.Seed+1 || postCoexNext.World.FoodDensity != cfg.World.FoodDensity || postCoexNext.Evolution.MutationRate != cfg.Evolution.MutationRate {
		t.Fatalf("expected only seed change on post_coexistence_stagnation, got seed=%d density=%v mut=%v",
			postCoexNext.Seed, postCoexNext.World.FoodDensity, postCoexNext.Evolution.MutationRate)
	}

	// Predation collapse boosts plant density and lowers reproduction threshold.
	predNext, predInfo := ProposeNextConfig(cfg, "run-pred", TriggerExtinction, RunAnalysis{
		FinalSeason:    "Autumn",
		CollapseSeason: "Summer",
		CollapseDeaths: DeathTotals{Starvation: 3600, Predation: 5470, Danger: 180, Total: 9250},
	})
	if predInfo.Diagnosis != "predation_collapse" {
		t.Fatalf("expected predation_collapse, got %q", predInfo.Diagnosis)
	}
	if predNext.World.FoodDensity <= cfg.World.FoodDensity || predNext.Population.ReproThreshold >= cfg.Population.ReproThreshold {
		t.Fatalf("unexpected predation tweaks: density=%v repro=%v",
			predNext.World.FoodDensity, predNext.Population.ReproThreshold)
	}

	// Starvation collapse boosts regrowth and max energy.
	starveNext, starveInfo := ProposeNextConfig(cfg, "run-starve", TriggerExtinction, RunAnalysis{
		FinalTick:   25000,
		FinalSeason: "Winter",
		Deaths:      DeathTotals{Starvation: 850, Predation: 50, Total: 900},
	})
	if starveInfo.Diagnosis != "starvation_collapse" {
		t.Fatalf("expected starvation_collapse, got %q", starveInfo.Diagnosis)
	}
	if starveNext.World.FoodRegrowthRate <= cfg.World.FoodRegrowthRate || starveNext.Population.MaxEnergy <= cfg.Population.MaxEnergy {
		t.Fatalf("unexpected starvation tweaks: regrowth=%v maxEnergy=%v",
			starveNext.World.FoodRegrowthRate, starveNext.Population.MaxEnergy)
	}
}

func TestProposeNextConfigRespectsBounds(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.FoodDensity = maxTweakFoodDensity
	cfg.World.FoodRegrowthRate = maxTweakFoodRegrowthRate
	cfg.Population.MaxEnergy = maxTweakMaxEnergy
	cfg.Population.ReproThreshold = maxTweakReproThreshold
	cfg.Evolution.MutationRate = maxTweakMutationRate

	next, _ := ProposeNextConfig(cfg, "run-max", TriggerExtinction, RunAnalysis{
		FinalSeason: "Winter",
		Deaths:      DeathTotals{Starvation: 500, Total: 500},
	})
	if err := next.Validate(); err != nil {
		t.Fatalf("clamped config invalid: %v", err)
	}
	if next.World.FoodRegrowthRate > maxTweakFoodRegrowthRate || next.Population.MaxEnergy > maxTweakMaxEnergy || next.Evolution.MutationRate > maxTweakMutationRate {
		t.Fatalf("expected bounds respected, got regrowth=%v maxEnergy=%v mut=%v",
			next.World.FoodRegrowthRate, next.Population.MaxEnergy, next.Evolution.MutationRate)
	}
}
