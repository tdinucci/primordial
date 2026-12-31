package persistence

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

func smallTestConfig() experiment.Config {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 100
	cfg.Population.InitialSize = 40
	cfg.Population.MaximumSize = 100
	return cfg
}

// Verifies config.json, telemetry JSONL, rolling gzipped checkpoint pruning, run listing/detail, and exact resume.
func TestRecorderTelemetryAndRollingGzipCheckpoints(t *testing.T) {
	cfg := smallTestConfig()
	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	baseDir := t.TempDir()
	rec, err := NewRecorder(baseDir, cfg, RecorderOptions{
		TelemetryInterval:  10,
		CheckpointInterval: 20,
		MaxCheckpoints:     2,
	})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	if err := rec.Observe(eng); err != nil {
		t.Fatalf("initial Observe failed: %v", err)
	}
	for i := 0; i < 60; i++ {
		eng.Step()
		if err := rec.Observe(eng); err != nil {
			t.Fatalf("Observe at tick %d failed: %v", eng.Tick(), err)
		}
	}

	// Verify standalone config.json and meta.json exist.
	cfgPath := filepath.Join(rec.Dir(), configFileName)
	loadedCfg, err := experiment.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("expected valid standalone config.json: %v", err)
	}
	if loadedCfg.Seed != cfg.Seed {
		t.Fatalf("config.json seed=%d, want %d", loadedCfg.Seed, cfg.Seed)
	}

	// Verify ListRuns and LoadRunDetail return coherent summaries, analysis, and checkpoints.
	runs, err := ListRuns(baseDir, rec.Dir())
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected 1 run from ListRuns, got len=%d err=%v", len(runs), err)
	}
	if runs[0].Status != "running" || runs[0].CheckpointCount != 2 {
		t.Fatalf("unexpected summary: %+v", runs[0])
	}

	detail, err := LoadRunDetail(baseDir, runs[0].ID, rec.Dir(), 100, 0, 0)
	if err != nil {
		t.Fatalf("LoadRunDetail failed: %v", err)
	}
	if detail.Analysis.TotalRows != 7 || len(detail.Telemetry) != 7 {
		t.Fatalf("expected 7 telemetry rows (ticks 0..60 every 10), got total=%d len=%d", detail.Analysis.TotalRows, len(detail.Telemetry))
	}
	if detail.Telemetry[0].ClimateGrowth <= 0 {
		t.Fatalf("expected climate growth populated, got row0=%+v", detail.Telemetry[0])
	}
	if len(detail.Telemetry[0].NicheTraits) == 0 {
		t.Fatalf("expected per-niche trait summaries populated on telemetry row, got %+v", detail.Telemetry[0].NicheTraits)
	}
	if len(detail.Analysis.Insights) == 0 {
		t.Fatal("expected at least one behavior/outcome insight in RunAnalysis")
	}

	// Verify latest gzipped checkpoint resumes deterministically.
	latestCkpt := detail.Checkpoints[0].Path
	resumed, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New(resumed) failed: %v", err)
	}
	if err := resumed.Load(latestCkpt); err != nil {
		t.Fatalf("Load gzipped checkpoint failed: %v", err)
	}
	for i := 0; i < 20; i++ {
		eng.Step()
		resumed.Step()
	}
	snapA, _ := json.Marshal(eng.Snapshot())
	snapB, _ := json.Marshal(resumed.Snapshot())
	if !bytes.Equal(snapA, snapB) {
		t.Fatal("resumed simulation diverged after loading gzipped checkpoint")
	}
}

// Verifies default 200-tick sampling on a 400-tick day aligns to exact Noon (100) and Midnight (300).
func TestRecorderNoonMidnightSamplingAlignment(t *testing.T) {
	cfg := smallTestConfig()
	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}
	rec, err := NewRecorder(t.TempDir(), cfg, RecorderOptions{DisableCheckpoints: true})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	_ = rec.Observe(eng)
	for i := 0; i < 310; i++ {
		eng.Step()
		_ = rec.Observe(eng)
	}

	rows, err := readTelemetryRows(filepath.Join(rec.Dir(), telemetryFileName))
	if err != nil {
		t.Fatalf("readTelemetryRows failed: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows (ticks 0, 100, 300), got %d", len(rows))
	}
	if rows[1].Tick != 100 || rows[1].IsNight {
		t.Fatalf("expected row 1 at Noon (tick=100, is_night=false), got tick=%d is_night=%v", rows[1].Tick, rows[1].IsNight)
	}
	if rows[2].Tick != 300 || !rows[2].IsNight {
		t.Fatalf("expected row 2 at Midnight (tick=300, is_night=true), got tick=%d is_night=%v", rows[2].Tick, rows[2].IsNight)
	}
}

// Verifies recording halts cleanly on total extinction and freezes pre-extinction checkpoints.
func TestRecorderStopsOnTotalExtinction(t *testing.T) {
	cfg := smallTestConfig()
	cfg.World.FoodDensity = 0
	cfg.Population.InitialSize = 5
	cfg.Population.InitialEnergy = 2.0

	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	rec, err := NewRecorder(t.TempDir(), cfg, RecorderOptions{
		TelemetryInterval:  50,
		CheckpointInterval: 2,
		MaxCheckpoints:     3,
	})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	_ = rec.Observe(eng)
	extinctTick := uint64(0)
	for i := 0; i < 40; i++ {
		eng.Step()
		if err := rec.Observe(eng); err != nil {
			t.Fatalf("Observe failed: %v", err)
		}
		if eng.Population() == 0 && extinctTick == 0 {
			extinctTick = eng.Tick()
		}
	}
	if extinctTick == 0 || !rec.Stopped() {
		t.Fatalf("expected extinction and stopped recorder, tick=%d stopped=%v", extinctTick, rec.Stopped())
	}

	rawTelemetry, _ := os.ReadFile(filepath.Join(rec.Dir(), telemetryFileName))
	beforeCount := len(strings.Split(strings.TrimSpace(string(rawTelemetry)), "\n"))
	if beforeCount != 2 {
		t.Fatalf("expected 2 telemetry rows (tick 0 + extinction tick %d), got %d", extinctTick, beforeCount)
	}
	rawEvents, _ := os.ReadFile(filepath.Join(rec.Dir(), eventsFileName))
	if !strings.Contains(string(rawEvents), `"type":"extinction"`) {
		t.Fatalf("expected extinction event in events.jsonl, got: %s", string(rawEvents))
	}

	for i := 0; i < 100; i++ {
		eng.Step()
		_ = rec.Observe(eng)
	}
	rawAfter, _ := os.ReadFile(filepath.Join(rec.Dir(), telemetryFileName))
	afterCount := len(strings.Split(strings.TrimSpace(string(rawAfter)), "\n"))
	if afterCount != beforeCount {
		t.Fatalf("recorder continued writing after extinction: before=%d after=%d", beforeCount, afterCount)
	}
}

// Verifies 4-year stagnation detection distinguishes flat single-niche runs from evolving runs.
func TestStagnationWindowDetection(t *testing.T) {
	flatYear := yearSummary{
		singleNiche: true,
		avgHidden:   1.0,
		avgMetab:    0.22,
		avgBodySize: 1.0,
		dietH:       0.92,
		dietC:       0.04,
		dietP:       0.04,
		coverShare:  0.15,
	}
	flat4 := []yearSummary{flatYear, flatYear, flatYear, flatYear}
	if !isWindowStagnant(flat4, 4) {
		t.Fatal("expected 4 identical single-niche years to be flagged as stagnant")
	}
	if isWindowStagnant(flat4[:3], 4) {
		t.Fatal("expected 3 years not to trigger 4-year stagnation")
	}

	evolvingBrain := []yearSummary{flatYear, flatYear, flatYear, flatYear}
	evolvingBrain[3].avgHidden = 1.4
	if isWindowStagnant(evolvingBrain, 4) {
		t.Fatal("expected brain growth >= 0.25 to prevent stagnation flag")
	}

	evolvingCover := []yearSummary{flatYear, flatYear, flatYear, flatYear}
	evolvingCover[3].coverShare = 0.25
	if isWindowStagnant(evolvingCover, 4) {
		t.Fatal("expected emergent cover-seeking growth to prevent stagnation flag")
	}

	multiNiche := []yearSummary{flatYear, flatYear, flatYear, flatYear}
	multiNiche[2].singleNiche = false
	if isWindowStagnant(multiNiche, 4) {
		t.Fatal("expected multi-niche year to prevent stagnation flag")
	}

	// Persistent 7+ year single-niche monoculture with flat diet and flat armor should flag stagnation
	// even if neutral mutation noise wobbles avgHidden or avgBodySize; 5 noisy years should not trigger early.
	noisyMono := []yearSummary{flatYear, flatYear, flatYear, flatYear, flatYear, flatYear, flatYear}
	noisyMono[1].avgHidden = 0.2
	noisyMono[3].avgHidden = 1.6
	noisyMono[2].avgBodySize = 1.25
	if isWindowStagnant(noisyMono[:5], DefaultStagnationYears) {
		t.Fatal("expected 5 noisy years not to trigger 7-year monoculture guard prematurely")
	}
	if !isWindowStagnant(noisyMono, DefaultStagnationYears) {
		t.Fatal("expected 7-year single-niche flat-diet monoculture to flag stagnation despite neutral hidden/size drift")
	}

	// Active armor shedding (e.g. post-predator relaxation) should prevent monoculture stagnation.
	sheddingArmor := append([]yearSummary(nil), noisyMono...)
	sheddingArmor[0].avgArmor = 0.98
	sheddingArmor[6].avgArmor = 0.93
	if isWindowStagnant(sheddingArmor, DefaultStagnationYears) {
		t.Fatal("expected active armor drift >= 0.03 to prevent monoculture stagnation flag")
	}

	// An established diet fork or emerging minor-niche cohort in the latest year should defer monoculture cutoff.
	dietForking := append([]yearSummary(nil), noisyMono...)
	dietForking[6].hasDietFork = true
	if isWindowStagnant(dietForking, DefaultStagnationYears) {
		t.Fatal("expected established diet fork in latest year to defer monoculture stagnation flag")
	}
	minorNicheEmerging := append([]yearSummary(nil), noisyMono...)
	minorNicheEmerging[6].maxMinorNiche = nicheEmergeMinPop
	if isWindowStagnant(minorNicheEmerging, DefaultStagnationYears) {
		t.Fatal("expected emerging minor-niche cohort in latest year to defer monoculture stagnation flag")
	}

	noisyMono[6].dietH = 0.85
	noisyMono[6].dietC = 0.11
	if isWindowStagnant(noisyMono, DefaultStagnationYears) {
		t.Fatal("expected active diet shift to prevent monoculture stagnation flag")
	}
}

// Verifies climate backfill handles both legacy weather-only logs and weatherless logs accurately.
func TestBackfillClimateFieldsLegacyRuns(t *testing.T) {
	meta := RunMeta{Config: smallTestConfig()}

	// Legacy run with recorded weather ("Rain"/"Drought") but missing weather_factor, climate_growth, ambient_cold.
	withWeather := []TelemetryRow{
		{TelemetrySample: simulation.TelemetrySample{Tick: 100, Season: "Spring", SeasonGrowth: 1.01}, Weather: "Rain"},
		{TelemetrySample: simulation.TelemetrySample{Tick: 24300, Season: "Winter", SeasonGrowth: 0.30}, Weather: "Drought"},
	}
	backfillClimateFields(meta, withWeather)
	if withWeather[0].WeatherFactor != 1.65 || withWeather[0].ClimateGrowth <= 1.60 {
		t.Fatalf("expected Rain factor=1.65 and boosted climate_growth, got %+v", withWeather[0])
	}
	if withWeather[1].WeatherFactor != 0.42 || withWeather[1].ClimateGrowth != 0.30 {
		t.Fatalf("expected Winter+Drought floor climate_growth=0.30, got %+v", withWeather[1])
	}
	if withWeather[1].AmbientCold <= withWeather[0].AmbientCold {
		t.Fatalf("expected Winter night ambient_cold (%.2f) > Spring noon ambient_cold (%.2f)",
			withWeather[1].AmbientCold, withWeather[0].AmbientCold)
	}

	// Legacy run without recorded weather: keeps Weather empty, uses SeasonGrowth as ClimateGrowth, and computes AmbientCold.
	withoutWeather := []TelemetryRow{
		{TelemetrySample: simulation.TelemetrySample{Tick: 100, Season: "Spring", SeasonGrowth: 1.01}},
		{TelemetrySample: simulation.TelemetrySample{Tick: 300, Season: "Spring", SeasonGrowth: 1.03}},
	}
	backfillClimateFields(meta, withoutWeather)
	if withoutWeather[0].Weather != "" || withoutWeather[0].ClimateGrowth != 1.01 {
		t.Fatalf("expected empty weather and climate_growth=season_growth, got %+v", withoutWeather[0])
	}
	if withoutWeather[1].AmbientCold <= withoutWeather[0].AmbientCold {
		t.Fatalf("expected Midnight ambient_cold (%.2f) > Noon ambient_cold (%.2f)",
			withoutWeather[1].AmbientCold, withoutWeather[0].AmbientCold)
	}
}

// Verifies colour evolution insight detects per-niche camouflage shifts and predator-prey divergence.
func TestColorEvolutionInsight(t *testing.T) {
	rows := []TelemetryRow{
		{
			TelemetrySample: simulation.TelemetrySample{
				Tick: 200, Pop: 100, Herbivores: 80, Predators: 20,
				NicheTraits: map[string]simulation.NicheTraitStats{
					"herbivore": {AvgColorR: 0.50, AvgColorG: 0.50, AvgColorB: 0.50},
					"predator":  {AvgColorR: 0.50, AvgColorG: 0.50, AvgColorB: 0.50},
				},
			},
		},
		{
			TelemetrySample: simulation.TelemetrySample{
				Tick: 32000, Pop: 120, Herbivores: 90, Predators: 30,
				NicheTraits: map[string]simulation.NicheTraitStats{
					"herbivore": {AvgColorR: 0.18, AvgColorG: 0.86, AvgColorB: 0.25},
					"predator":  {AvgColorR: 0.08, AvgColorG: 0.09, AvgColorB: 0.11},
				},
			},
		},
	}

	ins, ok := buildColorEvolutionInsight(rows)
	if !ok {
		t.Fatal("expected colour evolution insight to be generated")
	}
	if !strings.Contains(ins.Detail, "foliage") || !strings.Contains(ins.Detail, "cave shadow") || !strings.Contains(ins.Detail, "diverged") {
		t.Fatalf("expected foliage camouflage, cave shadow match, and niche divergence in detail, got: %s", ins.Detail)
	}

	// Verify intraguild predator cannibalism insight triggers when P->P kills are >= 25% of predation deaths.
	predRows := []TelemetryRow{
		{TelemetrySample: simulation.TelemetrySample{Tick: 200, Pop: 100, Herbivores: 70, Predators: 30}, DeathsPredDelta: 60, DeathsPredHerbDelta: 20, DeathsPredPredDelta: 40},
		{TelemetrySample: simulation.TelemetrySample{Tick: 400, Pop: 95, Herbivores: 68, Predators: 27}, DeathsPredDelta: 50, DeathsPredHerbDelta: 15, DeathsPredPredDelta: 35},
	}
	a := analyzeRun(RunMeta{Config: smallTestConfig()}, predRows, nil)
	foundCannibal := false
	for _, bi := range a.Insights {
		if strings.Contains(bi.Title, "Intraguild predator combat") {
			foundCannibal = true
			break
		}
	}
	if !foundCannibal {
		t.Fatalf("expected Intraguild predator combat insight, got %+v", a.Insights)
	}
}

// Verifies Era summaries, late-coexistence per-niche insights (size arms race, blind hunters,
// diurnal/nocturnal split, foliage mimicry), and ListRuns cache invalidation.
func TestEraSummariesPerNicheInsightsAndListRunsCache(t *testing.T) {
	cfg := smallTestConfig()
	cfg.World.SeasonCycleTicks = 1000

	var rows []TelemetryRow
	for i := 0; i < 12; i++ {
		tick := uint64((i + 1) * 200)
		isNight := i%2 == 1
		hSpd := 2.0
		if isNight {
			hSpd = 1.0
		}
		rows = append(rows, TelemetryRow{
			TelemetrySample: simulation.TelemetrySample{
				Tick:            tick,
				IsNight:         isNight,
				Season:          "Summer",
				Pop:             120,
				Herbivores:      100,
				Predators:       20,
				Food:            200,
				Corpses:         40,
				InCover:         10,
				AvgHidden:       3.5,
				MaxHidden:       7,
				AvgConnections:  24.5,
				AvgRecurrent:    3.2,
				RecurrentShare:  0.80,
				AvgPlasticDelta: 0.035,
				AvgLearningRate: 0.0085,
				AvgForgetRate:   0.0012,
				NicheTraits: map[string]simulation.NicheTraitStats{
					"herbivore": {
						AvgBodySize: 0.60, AvgArmor: 0.38, AvgVisionDeg: 84, AvgEyeAngleDeg: 48,
						AvgHidden: 4.2, AvgConnections: 26.0, AvgRecurrent: 3.8, AvgPlasticDelta: 0.004, AvgLearningRate: 0.006,
						AvgSpeed: hSpd, CoverShare: 0.04,
						AvgColorR: 0.65, AvgColorG: 0.45, AvgColorB: 0.54,
					},
					"predator": {
						AvgBodySize: 3.00, AvgArmor: 0.48, AvgVisionDeg: 10, AvgEyeAngleDeg: 12,
						AvgHidden: 0.1, AvgConnections: 17.0, AvgRecurrent: 0.3, AvgPlasticDelta: 0.19, AvgLearningRate: 0.020,
						AvgSpeed: 1.42, CoverShare: 0.20,
						AvgColorR: 0.46, AvgColorG: 0.90, AvgColorB: 0.26,
					},
				},
			},
			DeathsPredDelta:     20,
			DeathsPredHerbDelta: 16,
			DeathsPredPredDelta: 4,
		})
	}

	a := analyzeRun(RunMeta{Config: cfg}, rows, nil)
	if len(a.Eras) < 2 {
		t.Fatalf("expected >= 2 eras, got %d", len(a.Eras))
	}
	eraP, ok := a.Eras[0].Niches["predator"]
	if !ok {
		t.Fatalf("expected predator niche stats in era summary, got %+v", a.Eras[0])
	}
	if eraP.AvgConnections != 17.0 || eraP.AvgRecurrent != 0.3 || eraP.AvgPlasticDelta != 0.19 || eraP.AvgLearningRate != 0.02 {
		t.Fatalf("expected predator era brain/plasticity stats (17.0 conns, 0.3 rec, 0.19 delta, 0.02 lr), got %+v", eraP)
	}
	era0 := a.Eras[0]
	if era0.AvgHidden != 3.5 || era0.MaxHidden != 7 || era0.AvgConnections != 24.5 || era0.AvgRecurrent != 3.2 || era0.RecurrentShare != 0.8 || era0.AvgPlasticDelta != 0.035 || era0.AvgLearningRate != 0.0085 {
		t.Fatalf("expected era-level brain complexity aggregates, got %+v", era0)
	}
	if a.Brain.MaxHidden != 7 || a.Brain.PeakAvgHidden != 3.5 || a.Brain.FinalAvgHidden != 3.5 || a.Brain.PeakAvgConnections != 24.5 || a.Brain.FinalAvgConnections != 24.5 || a.Brain.PeakAvgRecurrent != 3.2 || a.Brain.FinalRecurrentShare != 0.8 || a.Brain.PeakPlasticDelta != 0.035 || a.Brain.FinalLearningRate != 0.0085 || a.Brain.FinalForgetRate != 0.0012 {
		t.Fatalf("expected run-level brain analysis aggregates, got %+v", a.Brain)
	}

	wantTitles := []string{
		"Predator–prey size arms race",
		"Blind / scent-guided ambush hunters",
		"Temporal niche split",
		"Cognitive split",
		"Intraguild predator combat",
	}
	for _, want := range wantTitles {
		found := false
		for _, bi := range a.Insights {
			if strings.Contains(bi.Title, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing expected insight %q in %+v", want, a.Insights)
		}
	}

	foundMimic := false
	for _, bi := range a.Insights {
		if strings.Contains(bi.Detail, "foliage-green mimicry") {
			foundMimic = true
			break
		}
	}
	if !foundMimic {
		t.Fatalf("expected foliage-green mimicry detail in insights, got %+v", a.Insights)
	}

	// Verify ListRuns caches unchanged runs and refreshes when telemetry grows.
	tmp := t.TempDir()
	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New: %v", err)
	}
	rec, err := NewRecorder(tmp, cfg, RecorderOptions{TelemetryInterval: 5, CheckpointInterval: 100})
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	defer rec.Close()
	_ = rec.Observe(eng)

	list1, err := ListRuns(tmp, rec.Dir())
	if err != nil || len(list1) != 1 || list1[0].Status != "running" {
		t.Fatalf("ListRuns #1 unexpected: err=%v list=%+v", err, list1)
	}
	// Cached hit with activeRunDir="" should flip Status from running -> stopped without stale status.
	list2, err := ListRuns(tmp, "")
	if err != nil || len(list2) != 1 || list2[0].Status != "stopped" {
		t.Fatalf("ListRuns #2 cached status unexpected: err=%v list=%+v", err, list2)
	}
	for i := 0; i < 6; i++ {
		eng.Step()
		_ = rec.Observe(eng)
	}
	list3, err := ListRuns(tmp, rec.Dir())
	if err != nil || len(list3) != 1 || list3[0].Ticks <= list1[0].Ticks {
		t.Fatalf("ListRuns #3 did not invalidate cache after new telemetry: before=%d after=%+v", list1[0].Ticks, list3)
	}
}

func TestPruneOldRunsKeepsLatestFiveAndIgnoresNonRunDirs(t *testing.T) {
	tmp := t.TempDir()
	cfg := experiment.DefaultConfig()
	cfg.ExperimentID = "prune-test"

	// Create an unrelated subdirectory that must never be deleted.
	unrelated := filepath.Join(tmp, "notes-keep-me")
	if err := os.MkdirAll(unrelated, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create 7 synthetic older runs with distinct RFC3339 timestamps.
	baseTime := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 7; i++ {
		dir := filepath.Join(tmp, "prune-test-old-"+string(rune('a'+i)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		meta := RunMeta{
			StartedAt: baseTime.Add(time.Duration(i) * time.Hour).Format(time.RFC3339),
			RunDir:    dir,
			Config:    cfg,
		}
		raw, _ := json.Marshal(meta)
		if err := os.WriteFile(filepath.Join(dir, metaFileName), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Starting a new run with default MaxRuns (5) should prune the oldest 3 runs,
	// leaving the 4 newest prior runs + the newly created active run = 5 runs total.
	rec, err := NewRecorder(tmp, cfg, RecorderOptions{DisableCheckpoints: true})
	if err != nil {
		t.Fatalf("NewRecorder failed: %v", err)
	}
	defer rec.Close()

	// Unrelated folder must remain untouched.
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("expected unrelated dir to remain untouched: %v", err)
	}
	// Active run must remain.
	if _, err := os.Stat(rec.Dir()); err != nil {
		t.Fatalf("expected active run dir to exist: %v", err)
	}
	// Oldest 3 (a, b, c) must be gone; newest 4 (d, e, f, g) must remain.
	for i := 0; i < 3; i++ {
		dir := filepath.Join(tmp, "prune-test-old-"+string(rune('a'+i)))
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected old run %s to be pruned", dir)
		}
	}
	for i := 3; i < 7; i++ {
		dir := filepath.Join(tmp, "prune-test-old-"+string(rune('a'+i)))
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("expected recent run %s to be kept: %v", dir, err)
		}
	}
}
