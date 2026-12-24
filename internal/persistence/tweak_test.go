package persistence

import (
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
)

func TestProposeNextConfigWinterStarvation(t *testing.T) {
	cfg := experiment.DefaultConfig()
	analysis := RunAnalysis{
		FinalTick:    25000,
		FinalSeason:  "Winter",
		YearsElapsed: 0.78,
		PeakPop:      900,
		Deaths:       DeathTotals{Starvation: 850, Predation: 50, Total: 900},
	}

	next, info := ProposeNextConfig(cfg, "exp-001-prev", TriggerExtinction, analysis, nil)
	if err := next.Validate(); err != nil {
		t.Fatalf("next config invalid: %v", err)
	}
	if info.Diagnosis != "winter_starvation" {
		t.Fatalf("expected diagnosis winter_starvation, got %q", info.Diagnosis)
	}
	if next.Seed != cfg.Seed+1 {
		t.Fatalf("expected seed %d, got %d", cfg.Seed+1, next.Seed)
	}
	if next.World.FoodRegrowthRate <= cfg.World.FoodRegrowthRate {
		t.Fatalf("expected food_regrowth_rate to increase from %v, got %v", cfg.World.FoodRegrowthRate, next.World.FoodRegrowthRate)
	}
	if next.Population.MaxEnergy <= cfg.Population.MaxEnergy {
		t.Fatalf("expected max_energy to increase from %v, got %v", cfg.Population.MaxEnergy, next.Population.MaxEnergy)
	}
}

func TestProposeNextConfigStagnantMonoculture(t *testing.T) {
	cfg := experiment.DefaultConfig()
	analysis := RunAnalysis{
		FinalTick:    128000,
		FinalSeason:  "Winter",
		YearsElapsed: 4.0,
		PeakPop:      1400,
	}

	next, info := ProposeNextConfig(cfg, "exp-001-stag", TriggerStagnant, analysis, nil)
	if err := next.Validate(); err != nil {
		t.Fatalf("next config invalid: %v", err)
	}
	if info.Diagnosis != "stagnant_monoculture" {
		t.Fatalf("expected stagnant_monoculture, got %q", info.Diagnosis)
	}
	if next.World.FoodDensity >= cfg.World.FoodDensity {
		t.Fatalf("expected food_density to decrease from %v, got %v", cfg.World.FoodDensity, next.World.FoodDensity)
	}
	if next.Evolution.MutationRate <= cfg.Evolution.MutationRate {
		t.Fatalf("expected mutation_rate to increase from %v, got %v", cfg.Evolution.MutationRate, next.Evolution.MutationRate)
	}
}

func TestProposeNextConfigBoomBustAndPredationAndAnchor(t *testing.T) {
	cfg := experiment.DefaultConfig()

	// Boom-bust overshoot in Summer
	boomNext, boomInfo := ProposeNextConfig(cfg, "run-boom", TriggerExtinction, RunAnalysis{
		FinalSeason:  "Summer",
		YearsElapsed: 0.6,
		PeakPop:      2200,
		Deaths:       DeathTotals{Starvation: 2100, Total: 2200},
	}, nil)
	if boomInfo.Diagnosis != "boom_bust_overshoot" {
		t.Fatalf("expected boom_bust_overshoot, got %q", boomInfo.Diagnosis)
	}
	if boomNext.Population.ReproThreshold <= cfg.Population.ReproThreshold {
		t.Fatalf("expected repro_threshold to increase on boom-bust, got %v", boomNext.Population.ReproThreshold)
	}

	// Predation collapse
	predNext, predInfo := ProposeNextConfig(cfg, "run-pred", TriggerExtinction, RunAnalysis{
		FinalSeason:  "Spring",
		YearsElapsed: 0.9,
		PeakPop:      800,
		Deaths:       DeathTotals{Starvation: 300, Predation: 450, Total: 750},
	}, nil)
	if predInfo.Diagnosis != "predation_or_hazard_collapse" {
		t.Fatalf("expected predation_or_hazard_collapse, got %q", predInfo.Diagnosis)
	}
	if predNext.Population.ReproThreshold >= cfg.Population.ReproThreshold {
		t.Fatalf("expected repro_threshold to decrease on predation collapse, got %v", predNext.Population.ReproThreshold)
	}

	// Early crash pulls back toward healthy anchor
	anchor := experiment.DefaultConfig()
	anchor.World.FoodDensity = 0.16
	stressed := experiment.DefaultConfig()
	stressed.World.FoodDensity = 0.06
	anchoredNext, anchoredInfo := ProposeNextConfig(stressed, "run-early", TriggerExtinction, RunAnalysis{
		FinalSeason:  "Spring",
		YearsElapsed: 0.15,
		PeakPop:      600,
		Deaths:       DeathTotals{Starvation: 600, Total: 600},
	}, &anchor)
	if !anchoredInfo.AnchoredToBest {
		t.Fatalf("expected AnchoredToBest=true on early crash with healthy anchor")
	}
	if anchoredNext.World.FoodDensity <= stressed.World.FoodDensity*earlyFoodDensityBoost {
		t.Fatalf("expected anchor blend to pull food_density higher than bare boost, got %v", anchoredNext.World.FoodDensity)
	}
}

func TestProposeNextConfigRespectsBounds(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.FoodDensity = 0.24
	cfg.World.FoodRegrowthRate = 0.028
	cfg.World.FoodEnergy = 20.0
	cfg.Population.MaxEnergy = 380.0
	cfg.Population.ReproThreshold = 190.0
	cfg.Evolution.MutationRate = 0.06

	next, _ := ProposeNextConfig(cfg, "run-max", TriggerExtinction, RunAnalysis{
		FinalSeason:  "Winter",
		YearsElapsed: 0.7,
		Deaths:       DeathTotals{Starvation: 500, Total: 500},
	}, nil)
	if err := next.Validate(); err != nil {
		t.Fatalf("clamped config invalid: %v", err)
	}
	if next.World.FoodRegrowthRate > maxTweakFoodRegrowthRate || next.Population.MaxEnergy > maxTweakMaxEnergy {
		t.Fatalf("expected bounds respected, got regrowth=%v maxEnergy=%v", next.World.FoodRegrowthRate, next.Population.MaxEnergy)
	}
}

func TestProposeNextConfigUsesCollapseWindowOverWholeRunTotals(t *testing.T) {
	cfg := experiment.DefaultConfig()
	// Reproduces a long run where cumulative deaths were mostly starvation and dormant predators
	// lingered until Autumn, even though the actual collapse was a Summer predation overshoot.
	analysis := RunAnalysis{
		FinalTick:      371491,
		FinalSeason:    "Autumn",
		CollapseSeason: "Summer",
		YearsElapsed:   11.6,
		PeakPop:        2640,
		Deaths:         DeathTotals{Starvation: 217000, Predation: 87000, Total: 309000},
		CollapseDeaths: DeathTotals{Starvation: 3600, Predation: 5470, Danger: 180, Total: 9250},
	}

	next, info := ProposeNextConfig(cfg, "exp-001-pred-overshoot", TriggerExtinction, analysis, nil)
	if info.Diagnosis != "predation_or_hazard_collapse" {
		t.Fatalf("expected predation_or_hazard_collapse from collapse window, got %q (%s)", info.Diagnosis, info.Reason)
	}
	if next.Population.ReproThreshold >= cfg.Population.ReproThreshold {
		t.Fatalf("expected repro_threshold to decrease on predation collapse, got %v", next.Population.ReproThreshold)
	}
}
