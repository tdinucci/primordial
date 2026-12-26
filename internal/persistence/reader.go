package persistence

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tdinucci/primordial/internal/simulation"
)

const (
	defaultMaxChartPoints     = 1600
	scannerInitBufBytes       = 64 * 1024
	scannerMaxLineBytes       = 4 * 1024 * 1024
	minInsightSamples         = 6
	seasonalSpeedRatioMax     = 0.85
	diurnalCoverDiffMin       = 0.08
	diurnalSpeedRatioDiff     = 0.15
	herdingClusterMin         = 2.2
	swarmingClusterMin        = 5.0
	meaningfulHuddleWarmth    = 0.08
	seasonalHuddleDiffMin     = 0.04
	meaningfulHiddenGain      = 0.35
	meaningfulMetabDrift      = 0.025
	meaningfulArmorDrift      = 0.15
	meaningfulVisionDriftDeg  = 18.0
	meaningfulPlasticActivity = 0.08
	meaningfulRecurrentShare  = 0.25
	collapseLookbackRows      = 25
)

// CheckpointInfo describes one saved checkpoint file inside a run directory.
type CheckpointInfo struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Tick      uint64 `json:"tick"`
	SizeBytes int64  `json:"size_bytes"`
	Manual    bool   `json:"manual,omitempty"`
}

// RunSummary is a compact entry returned by ListRuns for the report run-picker.
type RunSummary struct {
	ID              string  `json:"id"`
	Dir             string  `json:"dir"`
	ConfigPath      string  `json:"config_path"`
	ExperimentID    string  `json:"experiment_id"`
	Seed            uint64  `json:"seed"`
	StartedAt       string  `json:"started_at"`
	Status          string  `json:"status"` // "running", "extinct", "stagnant", "stopped"
	Ticks           uint64  `json:"ticks"`
	Days            uint64  `json:"days"`
	Years           float64 `json:"years"`
	FinalPop        int     `json:"final_pop"`
	PeakPop         int     `json:"peak_pop"`
	MaxGen          uint32  `json:"max_gen"`
	Extinct         bool    `json:"extinct"`
	Stagnant        bool    `json:"stagnant"`
	AutoTweaked     bool    `json:"auto_tweaked,omitempty"`
	CheckpointCount int     `json:"checkpoint_count"`
}

// NicheSummary captures peak prevalence and survival status for one derived niche.
type NicheSummary struct {
	Niche      string  `json:"niche"`
	PeakCount  int     `json:"peak_count"`
	PeakShare  float64 `json:"peak_share"`
	FinalCount int     `json:"final_count"`
	EmergedAt  uint64  `json:"emerged_at,omitempty"`
}

// DeathTotals aggregates windowed deaths across the entire recorded run.
type DeathTotals struct {
	Starvation uint64 `json:"starvation"`
	Predation  uint64 `json:"predation"`
	Danger     uint64 `json:"danger"`
	Illness    uint64 `json:"illness"`
	OldAge     uint64 `json:"old_age"`
	Total      uint64 `json:"total"`
}

// BehaviorInsight is a plain-English finding detected from full-resolution run telemetry.
type BehaviorInsight struct {
	Category string `json:"category"` // "outcome", "seasonal", "diurnal", "social", "evolution", "niches"
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

// RunAnalysis holds exact full-resolution aggregates and emergent behavior insights for one run.
type RunAnalysis struct {
	TotalRows        int               `json:"total_rows"`
	PeakPop          int               `json:"peak_pop"`
	PeakPopTick      uint64            `json:"peak_pop_tick"`
	MinPop           int               `json:"min_pop"`
	MinPopTick       uint64            `json:"min_pop_tick"`
	MinPopSeason     string            `json:"min_pop_season"`
	MinPopWeather    string            `json:"min_pop_weather,omitempty"`
	FinalPop         int               `json:"final_pop"`
	FinalTick        uint64            `json:"final_tick"`
	FinalDay         uint64            `json:"final_day"`
	FinalSeason      string            `json:"final_season"`
	FinalWeather     string            `json:"final_weather,omitempty"`
	HasWeather       bool              `json:"has_weather,omitempty"`
	MildShare        float64           `json:"mild_share,omitempty"`
	RainShare        float64           `json:"rain_share,omitempty"`
	DroughtShare     float64           `json:"drought_share,omitempty"`
	YearsElapsed     float64           `json:"years_elapsed"`
	MaxGen           uint32            `json:"max_gen"`
	OldestAge        uint64            `json:"oldest_age"`
	PeakHidden       float64           `json:"peak_hidden"`
	PeakHuddleWarmth float64           `json:"peak_huddle_warmth"`
	PeakClusterIndex float64           `json:"peak_cluster_index"`
	WinterHuddleAvg  float64           `json:"winter_huddle_avg"`
	SummerHuddleAvg  float64           `json:"summer_huddle_avg"`
	NoonCoverAvg     float64           `json:"noon_cover_avg"`
	NightCoverAvg    float64           `json:"night_cover_avg"`
	NoonSpeedAvg     float64           `json:"noon_speed_avg"`
	NightSpeedAvg    float64           `json:"night_speed_avg"`
	Deaths           DeathTotals       `json:"deaths"`
	CollapseSeason   string            `json:"collapse_season,omitempty"`
	CollapseDeaths   DeathTotals       `json:"collapse_deaths,omitempty"`
	Niches           []NicheSummary    `json:"niches"`
	Insights         []BehaviorInsight `json:"insights"`
}

// RunDetail is the full payload served to the web Report page for a single run.
type RunDetail struct {
	Summary     RunSummary       `json:"summary"`
	Meta        RunMeta          `json:"meta"`
	Analysis    RunAnalysis      `json:"analysis"`
	Events      []RunEvent       `json:"events"`
	Telemetry   []TelemetryRow   `json:"telemetry"`
	Checkpoints []CheckpointInfo `json:"checkpoints"`
}

// ListRuns scans baseDir and returns newest-first summaries for all valid recorded runs.
func ListRuns(baseDir, activeRunDir string) ([]RunSummary, error) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []RunSummary{}, nil
		}
		return nil, fmt.Errorf("read runs dir %q: %w", baseDir, err)
	}

	absActive := ""
	if activeRunDir != "" {
		absActive, _ = filepath.Abs(activeRunDir)
	}

	runs := make([]RunSummary, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		runDir := filepath.Join(baseDir, entry.Name())
		meta, err := readRunMeta(runDir)
		if err != nil {
			continue
		}
		rows, err := readTelemetryRows(filepath.Join(runDir, telemetryFileName))
		if err != nil {
			continue
		}
		events, _ := readRunEvents(filepath.Join(runDir, eventsFileName))
		ckpts := listCheckpoints(runDir)

		absRun, _ := filepath.Abs(runDir)
		isActive := absActive != "" && absRun == absActive
		runs = append(runs, buildRunSummary(entry.Name(), runDir, meta, rows, events, len(ckpts), isActive))
	}

	sort.Slice(runs, func(i, j int) bool {
		if runs[i].StartedAt != runs[j].StartedAt {
			return runs[i].StartedAt > runs[j].StartedAt
		}
		return runs[i].ID > runs[j].ID
	})
	return runs, nil
}

// LoadRunDetail reads full run metadata, events, analysis, checkpoints, and chart-ready telemetry.
func LoadRunDetail(baseDir, runID, activeRunDir string, maxPoints int, fromTick, toTick uint64) (RunDetail, error) {
	if runID == "" || strings.Contains(runID, "/") || strings.Contains(runID, "\\") || strings.Contains(runID, "..") {
		return RunDetail{}, fmt.Errorf("invalid run id %q", runID)
	}
	if maxPoints <= 0 {
		maxPoints = defaultMaxChartPoints
	}

	runDir := filepath.Join(baseDir, runID)
	meta, err := readRunMeta(runDir)
	if err != nil {
		return RunDetail{}, err
	}
	rows, err := readTelemetryRows(filepath.Join(runDir, telemetryFileName))
	if err != nil {
		return RunDetail{}, err
	}
	backfillClimateFields(meta, rows)
	events, err := readRunEvents(filepath.Join(runDir, eventsFileName))
	if err != nil {
		return RunDetail{}, err
	}
	ckpts := listCheckpoints(runDir)

	absActive, _ := filepath.Abs(activeRunDir)
	absRun, _ := filepath.Abs(runDir)
	isActive := activeRunDir != "" && absRun == absActive

	summary := buildRunSummary(runID, runDir, meta, rows, events, len(ckpts), isActive)
	analysis := analyzeRun(meta, rows, events)
	windowRows := filterTelemetryRange(rows, fromTick, toTick)
	thinned := downsampleTelemetry(windowRows, events, maxPoints)

	return RunDetail{
		Summary:     summary,
		Meta:        meta,
		Analysis:    analysis,
		Events:      events,
		Telemetry:   thinned,
		Checkpoints: ckpts,
	}, nil
}

func filterTelemetryRange(rows []TelemetryRow, fromTick, toTick uint64) []TelemetryRow {
	if len(rows) == 0 || (fromTick == 0 && toTick == 0) {
		return rows
	}
	start := 0
	if fromTick > 0 {
		for start < len(rows) && rows[start].Tick < fromTick {
			start++
		}
		if start > 0 {
			start--
		}
	}
	end := len(rows)
	if toTick > 0 {
		end = start
		for end < len(rows) && rows[end].Tick <= toTick {
			end++
		}
		if end < len(rows) {
			end++
		}
	}
	if start >= end {
		return []TelemetryRow{}
	}
	return rows[start:end]
}

func buildRunSummary(id, runDir string, meta RunMeta, rows []TelemetryRow, events []RunEvent, ckptCount int, isActive bool) RunSummary {
	seasonCycle := meta.Config.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycle
	}

	extinct := false
	stagnant := false
	for _, ev := range events {
		if ev.Type == "extinction" {
			extinct = true
		}
		if ev.Type == "stagnant" {
			stagnant = true
		}
	}

	peakPop := 0
	var ticks, days uint64
	var finalPop int
	var maxGen uint32
	for _, row := range rows {
		if row.Pop > peakPop {
			peakPop = row.Pop
		}
		if row.MaxGen > maxGen {
			maxGen = row.MaxGen
		}
	}
	if len(rows) > 0 {
		last := rows[len(rows)-1]
		ticks = last.Tick
		days = last.Day
		finalPop = last.Pop
		if finalPop == 0 {
			extinct = true
		}
	}

	status := "stopped"
	switch {
	case extinct:
		status = "extinct"
	case stagnant:
		status = "stagnant"
	case isActive:
		status = "running"
	}

	cfgPath := filepath.Join(runDir, configFileName)
	if _, err := os.Stat(cfgPath); err != nil {
		cfgPath = filepath.Join(runDir, metaFileName)
	}

	return RunSummary{
		ID:              id,
		Dir:             runDir,
		ConfigPath:      cfgPath,
		ExperimentID:    meta.Config.ExperimentID,
		Seed:            meta.Config.Seed,
		StartedAt:       meta.StartedAt,
		Status:          status,
		Ticks:           ticks,
		Days:            days,
		Years:           roundFloat(float64(ticks)/float64(seasonCycle), 2),
		FinalPop:        finalPop,
		PeakPop:         peakPop,
		MaxGen:          maxGen,
		Extinct:         extinct,
		Stagnant:        stagnant,
		AutoTweaked:     meta.AutoTweak != nil,
		CheckpointCount: ckptCount,
	}
}

func analyzeRun(meta RunMeta, rows []TelemetryRow, events []RunEvent) RunAnalysis {
	seasonCycle := meta.Config.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycle
	}

	niches := []NicheSummary{
		{Niche: "herbivore"},
		{Niche: "scavenger"},
		{Niche: "predator"},
		{Niche: "omnivore"},
	}
	a := RunAnalysis{
		TotalRows: len(rows),
		Niches:    niches,
	}
	if len(rows) == 0 {
		return a
	}

	a.MinPop = math.MaxInt
	var winterSpeedSum, summerSpeedSum float64
	var winterHuddleSum, summerHuddleSum float64
	var winterCount, summerCount int
	var mildCount, rainCount, droughtCount int
	var noonCoverSum, noonSpeedSum, nightCoverSum, nightSpeedSum float64
	var noonCount, nightCount int
	var clusterSum, huddleSum float64
	var livingRows int
	var peakPlastic float64

	for _, r := range rows {
		a.Deaths.Starvation += r.DeathsStarveDelta
		a.Deaths.Predation += r.DeathsPredDelta
		a.Deaths.Danger += r.DeathsDangerDelta
		a.Deaths.Illness += r.DeathsIllnessDelta
		a.Deaths.OldAge += r.DeathsOldAgeDelta

		switch r.Weather {
		case "Mild":
			mildCount++
		case "Rain":
			rainCount++
		case "Drought":
			droughtCount++
		}

		if r.Pop > a.PeakPop {
			a.PeakPop = r.Pop
			a.PeakPopTick = r.Tick
		}
		if r.Pop > 0 && r.Pop < a.MinPop {
			a.MinPop = r.Pop
			a.MinPopTick = r.Tick
			a.MinPopSeason = r.Season
			a.MinPopWeather = r.Weather
		}
		if r.MaxGen > a.MaxGen {
			a.MaxGen = r.MaxGen
		}
		if r.OldestAge > a.OldestAge {
			a.OldestAge = r.OldestAge
		}
		if r.AvgHidden > a.PeakHidden {
			a.PeakHidden = r.AvgHidden
		}
		if r.AvgPlasticDelta > peakPlastic {
			peakPlastic = r.AvgPlasticDelta
		}
		if r.ClusterIndex > a.PeakClusterIndex {
			a.PeakClusterIndex = r.ClusterIndex
		}
		if r.AvgHuddleWarmth > a.PeakHuddleWarmth {
			a.PeakHuddleWarmth = r.AvgHuddleWarmth
		}

		if r.Pop <= 0 {
			continue
		}
		livingRows++
		popF := float64(r.Pop)
		coverShare := float64(r.InCover) / popF
		clusterSum += r.ClusterIndex
		huddleSum += r.AvgHuddleWarmth

		counts := [4]int{r.Herbivores, r.Scavengers, r.Predators, r.Omnivores}
		for i, c := range counts {
			if c > a.Niches[i].PeakCount {
				a.Niches[i].PeakCount = c
			}
			if share := float64(c) / popF; share > a.Niches[i].PeakShare {
				a.Niches[i].PeakShare = share
			}
			if a.Niches[i].EmergedAt == 0 && c >= nicheEmergeMinPop && r.Tick > 0 {
				a.Niches[i].EmergedAt = r.Tick
			}
		}

		if r.Season == "Winter" {
			winterHuddleSum += r.AvgHuddleWarmth
			winterSpeedSum += r.AvgSpeed
			winterCount++
		} else if r.Season == "Summer" {
			summerHuddleSum += r.AvgHuddleWarmth
			summerSpeedSum += r.AvgSpeed
			summerCount++
		}

		if r.Tick > 0 {
			if r.IsNight {
				nightCoverSum += coverShare
				nightSpeedSum += r.AvgSpeed
				nightCount++
			} else {
				noonCoverSum += coverShare
				noonSpeedSum += r.AvgSpeed
				noonCount++
			}
		}
	}

	if a.MinPop == math.MaxInt {
		a.MinPop = 0
	}
	a.Deaths.Total = a.Deaths.Starvation + a.Deaths.Predation + a.Deaths.Danger + a.Deaths.Illness + a.Deaths.OldAge

	last := rows[len(rows)-1]
	a.FinalPop = last.Pop
	a.FinalTick = last.Tick
	a.FinalDay = last.Day
	a.FinalSeason = last.Season
	a.FinalWeather = last.Weather
	if weatherTotal := mildCount + rainCount + droughtCount; weatherTotal > 0 {
		a.HasWeather = true
		wt := float64(weatherTotal)
		a.MildShare = float64(mildCount) / wt
		a.RainShare = float64(rainCount) / wt
		a.DroughtShare = float64(droughtCount) / wt
	}
	a.YearsElapsed = roundFloat(float64(last.Tick)/float64(seasonCycle), 2)
	if last.Pop == 0 {
		a.CollapseSeason, a.CollapseDeaths, _, _ = computeCollapseWindow(rows)
	}
	a.Niches[0].FinalCount = last.Herbivores
	a.Niches[1].FinalCount = last.Scavengers
	a.Niches[2].FinalCount = last.Predators
	a.Niches[3].FinalCount = last.Omnivores

	if winterCount > 0 {
		a.WinterHuddleAvg = winterHuddleSum / float64(winterCount)
	}
	if summerCount > 0 {
		a.SummerHuddleAvg = summerHuddleSum / float64(summerCount)
	}
	if noonCount > 0 {
		a.NoonCoverAvg = noonCoverSum / float64(noonCount)
		a.NoonSpeedAvg = noonSpeedSum / float64(noonCount)
	}
	if nightCount > 0 {
		a.NightCoverAvg = nightCoverSum / float64(nightCount)
		a.NightSpeedAvg = nightSpeedSum / float64(nightCount)
	}

	avgCluster := 1.0
	avgHuddle := 0.0
	if livingRows > 0 {
		avgCluster = clusterSum / float64(livingRows)
		avgHuddle = huddleSum / float64(livingRows)
	}
	winterSpeedAvg := 0.0
	if winterCount > 0 {
		winterSpeedAvg = winterSpeedSum / float64(winterCount)
	}
	summerSpeedAvg := 0.0
	if summerCount > 0 {
		summerSpeedAvg = summerSpeedSum / float64(summerCount)
	}

	a.Insights = buildBehaviorInsights(rows, events, a, avgCluster, avgHuddle, winterSpeedAvg, summerSpeedAvg, peakPlastic, winterCount, summerCount, noonCount, nightCount)
	return a
}

func buildBehaviorInsights(
	rows []TelemetryRow,
	events []RunEvent,
	a RunAnalysis,
	avgCluster, avgHuddle, winterSpeedAvg, summerSpeedAvg, peakPlastic float64,
	winterCount, summerCount, noonCount, nightCount int,
) []BehaviorInsight {
	var insights []BehaviorInsight
	if len(rows) == 0 {
		return insights
	}
	first := rows[0]
	last := rows[len(rows)-1]

	// 1. Outcome / extinction post-mortem or survival summary.
	if last.Pop == 0 {
		collapseSeason, winDeaths, startIdx, peakBefore := computeCollapseWindow(rows)
		topCause, topPct := dominantDeathCause(winDeaths)
		insights = append(insights, BehaviorInsight{
			Category: "outcome",
			Title:    fmt.Sprintf("Extinction at tick %d (%s)", last.Tick, last.Season),
			Detail: fmt.Sprintf("Collapse began in %s from %d down to 0 over %d ticks; %d%% of collapse deaths were %s (plants left: %d).",
				collapseSeason, peakBefore, last.Tick-rows[startIdx].Tick, topPct, topCause, last.Food),
		})
	} else {
		insights = append(insights, BehaviorInsight{
			Category: "outcome",
			Title:    fmt.Sprintf("Survived %.2f years (%d ticks)", a.YearsElapsed, last.Tick),
			Detail: fmt.Sprintf("Population ranged from a bottleneck of %d (%s, tick %d) up to %d, currently %d across %d lineages.",
				a.MinPop, a.MinPopSeason, a.MinPopTick, a.PeakPop, last.Pop, last.Lineages),
		})
	}

	for _, ev := range events {
		if ev.Type == "stagnant" {
			insights = append(insights, BehaviorInsight{
				Category: "outcome",
				Title:    fmt.Sprintf("Stagnation flagged at tick %d", ev.Tick),
				Detail:   "A single niche dominated with minimal brain, trait, or behavioral drift for 3 consecutive years.",
			})
			break
		}
	}

	// 2. Emergent niches.
	var emerged []string
	for _, n := range a.Niches[1:] {
		if n.PeakCount >= nicheEmergeMinPop {
			status := fmt.Sprintf("still active (%d)", n.FinalCount)
			if n.FinalCount == 0 {
				status = "later died out"
			}
			emerged = append(emerged, fmt.Sprintf("%ss peaked at %d (%.0f%%, %s)", n.Niche, n.PeakCount, n.PeakShare*100, status))
		}
	}
	if len(emerged) > 0 {
		insights = append(insights, BehaviorInsight{
			Category: "niches",
			Title:    "Niche diversification",
			Detail:   strings.Join(emerged, "; ") + ".",
		})
	} else if len(rows) >= minInsightSamples {
		insights = append(insights, BehaviorInsight{
			Category: "niches",
			Title:    "Herbivore-only ecosystem",
			Detail:   "No other ecological niche (scavenger, predator, or omnivore) reached 5+ simultaneous organisms during this run.",
		})
	}

	// 3. Seasonal behavior.
	if winterCount >= minInsightSamples && summerCount >= minInsightSamples && summerSpeedAvg > 0 && winterSpeedAvg/summerSpeedAvg <= seasonalSpeedRatioMax {
		insights = append(insights, BehaviorInsight{
			Category: "seasonal",
			Title:    "Winter activity slowdown",
			Detail: fmt.Sprintf("Organisms moved %.0f%% slower in Winter (%.2f vs. %.2f in Summer) to conserve energy.",
				(1.0-winterSpeedAvg/summerSpeedAvg)*100, winterSpeedAvg, summerSpeedAvg),
		})
	}

	// 4. Day / Night rhythm.
	if noonCount >= minInsightSamples && nightCount >= minInsightSamples {
		if a.NightCoverAvg-a.NoonCoverAvg >= diurnalCoverDiffMin {
			insights = append(insights, BehaviorInsight{
				Category: "diurnal",
				Title:    "Nightly sheltering in cover",
				Detail: fmt.Sprintf("%.1f%% of organisms sheltered in cover at midnight vs. %.1f%% at noon.",
					a.NightCoverAvg*100, a.NoonCoverAvg*100),
			})
		}
		if a.NoonSpeedAvg > 0 && a.NightSpeedAvg > 0 {
			ratio := a.NightSpeedAvg / a.NoonSpeedAvg
			if ratio <= 1.0-diurnalSpeedRatioDiff {
				insights = append(insights, BehaviorInsight{
					Category: "diurnal",
					Title:    "Diurnal activity cycle",
					Detail: fmt.Sprintf("Average movement slowed by %.0f%% at midnight (%.2f) compared to noon (%.2f).",
						(1.0-ratio)*100, a.NightSpeedAvg, a.NoonSpeedAvg),
				})
			} else if ratio >= 1.0+diurnalSpeedRatioDiff {
				insights = append(insights, BehaviorInsight{
					Category: "diurnal",
					Title:    "Nocturnal activity shift",
					Detail: fmt.Sprintf("Average movement rose %.0f%% at midnight (%.2f) compared to noon (%.2f).",
						(ratio-1.0)*100, a.NightSpeedAvg, a.NoonSpeedAvg),
				})
			}
		}
	}

	// 5. Spatial clustering / herding / swarming.
	if len(rows) >= minInsightSamples {
		switch {
		case avgCluster >= swarmingClusterMin:
			insights = append(insights, BehaviorInsight{
				Category: "social",
				Title:    fmt.Sprintf("Tight swarming (%.1fx density)", avgCluster),
				Detail:   fmt.Sprintf("Organisms clustered tightly together (average %.1fx uniform density, peak %.1fx).", avgCluster, a.PeakClusterIndex),
			})
		case avgCluster >= herdingClusterMin:
			insights = append(insights, BehaviorInsight{
				Category: "social",
				Title:    fmt.Sprintf("Herding / oasis grouping (%.1fx density)", avgCluster),
				Detail:   fmt.Sprintf("Organisms aggregated at %.1fx uniform density (peak %.1fx) around productive meadows and cover.", avgCluster, a.PeakClusterIndex),
			})
		default:
			insights = append(insights, BehaviorInsight{
				Category: "social",
				Title:    fmt.Sprintf("Dispersed foraging (%.1fx density)", avgCluster),
				Detail:   "Organisms stayed fairly spread out across the map rather than tightly swarming.",
			})
		}

		if winterCount >= minInsightSamples && summerCount >= minInsightSamples && a.WinterHuddleAvg-a.SummerHuddleAvg >= seasonalHuddleDiffMin {
			insights = append(insights, BehaviorInsight{
				Category: "social",
				Title:    "Seasonal social clustering",
				Detail: fmt.Sprintf("Organisms clustered tighter in Winter, cutting exposed chill drain by %.1f%% on average vs. %.1f%% in Summer (peak %.1f%%).",
					a.WinterHuddleAvg*100, a.SummerHuddleAvg*100, a.PeakHuddleWarmth*100),
			})
		} else if avgHuddle >= meaningfulHuddleWarmth {
			insights = append(insights, BehaviorInsight{
				Category: "social",
				Title:    fmt.Sprintf("Social cluster warmth (%.1f%% avg)", avgHuddle*100),
				Detail: fmt.Sprintf("Close-proximity clustering cut exposed chill loss by %.1f%% on average (peak %.1f%%).",
					avgHuddle*100, a.PeakHuddleWarmth*100),
			})
		}
	}

	// 6. Brain complexity, trait drift, and lifetime plasticity.
	lastLiving := last
	if lastLiving.Pop == 0 && len(rows) >= 2 {
		lastLiving = rows[len(rows)-2]
	}
	if lastLiving.Pop > 0 {
		var evoParts []string
		if a.PeakHidden-first.AvgHidden >= meaningfulHiddenGain {
			evoParts = append(evoParts, fmt.Sprintf("hidden neurons grew from %.2f to %.2f (peak %.2f)", first.AvgHidden, lastLiving.AvgHidden, a.PeakHidden))
		}
		if math.Abs(lastLiving.AvgMetabolism-first.AvgMetabolism) >= meaningfulMetabDrift {
			dir := "dropped"
			if lastLiving.AvgMetabolism > first.AvgMetabolism {
				dir = "rose"
			}
			evoParts = append(evoParts, fmt.Sprintf("metabolism %s %.3f -> %.3f", dir, first.AvgMetabolism, lastLiving.AvgMetabolism))
		}
		if math.Abs(lastLiving.AvgArmor-first.AvgArmor) >= meaningfulArmorDrift {
			dir := "lightened"
			if lastLiving.AvgArmor > first.AvgArmor {
				dir = "thickened"
			}
			evoParts = append(evoParts, fmt.Sprintf("carapace armor %s %.0f%% -> %.0f%%", dir, first.AvgArmor*100, lastLiving.AvgArmor*100))
		}
		if first.AvgVisionDeg > 0 && math.Abs(lastLiving.AvgVisionDeg-first.AvgVisionDeg) >= meaningfulVisionDriftDeg {
			dir := "narrowed (longer range)"
			if lastLiving.AvgVisionDeg > first.AvgVisionDeg {
				dir = "widened (broader cone)"
			}
			evoParts = append(evoParts, fmt.Sprintf("per-eye cone %s %.0f° -> %.0f°", dir, first.AvgVisionDeg, lastLiving.AvgVisionDeg))
		}
		if first.AvgEyeAngleDeg > 0 && math.Abs(lastLiving.AvgEyeAngleDeg-first.AvgEyeAngleDeg) >= meaningfulVisionDriftDeg {
			dir := "converged (binocular front)"
			if lastLiving.AvgEyeAngleDeg > first.AvgEyeAngleDeg {
				dir = "diverged (lateral/rear awareness)"
			}
			evoParts = append(evoParts, fmt.Sprintf("eye placement %s ±%.0f° -> ±%.0f°", dir, first.AvgEyeAngleDeg, lastLiving.AvgEyeAngleDeg))
		}
		if lastLiving.RecurrentShare >= meaningfulRecurrentShare {
			evoParts = append(evoParts, fmt.Sprintf("%.0f%% of brains use recurrent working memory (avg %.2f recurrent edges)", lastLiving.RecurrentShare*100, lastLiving.AvgRecurrent))
		}
		if peakPlastic >= meaningfulPlasticActivity {
			evoParts = append(evoParts, fmt.Sprintf("lifetime Hebbian learning was active (peak Δ %.2f)", peakPlastic))
		}
		if len(evoParts) > 0 {
			insights = append(insights, BehaviorInsight{
				Category: "evolution",
				Title:    fmt.Sprintf("Evolutionary drift (max gen %d)", a.MaxGen),
				Detail:   strings.Join(evoParts, "; ") + ".",
			})
		}
	}

	return insights
}

func computeCollapseWindow(rows []TelemetryRow) (season string, deaths DeathTotals, startIdx, peakBefore int) {
	if len(rows) == 0 {
		return "", DeathTotals{}, 0, 0
	}
	anchor := len(rows) - 1
	for anchor > 0 {
		r := rows[anchor]
		onlyLingeringPredators := r.Herbivores == 0 && r.Scavengers == 0 && r.Omnivores == 0 && r.Predators > 0
		if r.Pop < DefaultBottleneckPop || onlyLingeringPredators {
			anchor--
			continue
		}
		break
	}
	startIdx = max(0, anchor-collapseLookbackRows)
	for _, r := range rows[startIdx:] {
		if r.Pop > peakBefore {
			peakBefore = r.Pop
		}
		deaths.Starvation += r.DeathsStarveDelta
		deaths.Predation += r.DeathsPredDelta
		deaths.Danger += r.DeathsDangerDelta
		deaths.Illness += r.DeathsIllnessDelta
		deaths.OldAge += r.DeathsOldAgeDelta
	}
	deaths.Total = deaths.Starvation + deaths.Predation + deaths.Danger + deaths.Illness + deaths.OldAge
	return rows[anchor].Season, deaths, startIdx, peakBefore
}

func dominantDeathCause(d DeathTotals) (string, int) {
	total := d.Starvation + d.Predation + d.Danger + d.Illness + d.OldAge
	if total == 0 {
		return "unknown causes", 0
	}
	bestName := "starvation"
	bestVal := d.Starvation
	if d.Predation > bestVal {
		bestName, bestVal = "predation", d.Predation
	}
	if d.Danger > bestVal {
		bestName, bestVal = "hazards", d.Danger
	}
	if d.Illness > bestVal {
		bestName, bestVal = "illness", d.Illness
	}
	if d.OldAge > bestVal {
		bestName, bestVal = "old age", d.OldAge
	}
	return bestName, int(math.Round(float64(bestVal) / float64(total) * 100))
}

func downsampleTelemetry(rows []TelemetryRow, events []RunEvent, maxPoints int) []TelemetryRow {
	if len(rows) <= maxPoints || maxPoints < 2 {
		return rows
	}
	eventTicks := make(map[uint64]struct{}, len(events))
	for _, ev := range events {
		eventTicks[ev.Tick] = struct{}{}
	}
	step := float64(len(rows)-1) / float64(maxPoints-1)
	keep := make([]bool, len(rows))
	keep[0] = true
	keep[len(rows)-1] = true
	for i := 0; i < maxPoints; i++ {
		idx := int(math.Round(float64(i) * step))
		if idx >= 0 && idx < len(rows) {
			keep[idx] = true
		}
	}
	for i, r := range rows {
		if _, ok := eventTicks[r.Tick]; ok {
			keep[i] = true
		}
	}
	out := make([]TelemetryRow, 0, maxPoints+len(events))
	for i, ok := range keep {
		if ok {
			out = append(out, rows[i])
		}
	}
	return out
}

// backfillClimateFields populates derived climate metrics on legacy telemetry files
// (pre-weather runs or pre-ambient_cold runs) without overwriting recorded values.
func backfillClimateFields(meta RunMeta, rows []TelemetryRow) {
	if len(rows) == 0 {
		return
	}
	hasRecordedCold := false
	for i := range rows {
		if rows[i].AmbientCold > 0 {
			hasRecordedCold = true
			break
		}
	}
	dayCycle := meta.Config.World.DayCycleTicks
	seasonCycle := meta.Config.World.SeasonCycleTicks
	for i := range rows {
		r := &rows[i]
		if !hasRecordedCold {
			_, _, _, _, _, _, _, cold := simulation.ClimateAtTick(r.Tick, dayCycle, seasonCycle)
			r.AmbientCold = cold
		}
		if r.Weather != "" {
			if r.WeatherFactor <= 0 {
				r.WeatherFactor = legacyWeatherFactor(r.Weather)
			}
			if r.ClimateGrowth <= 0 {
				r.ClimateGrowth = math.Max(0.30, r.SeasonGrowth*r.WeatherFactor)
			}
		} else if r.ClimateGrowth <= 0 {
			r.ClimateGrowth = r.SeasonGrowth
		}
	}
}

func legacyWeatherFactor(name string) float64 {
	switch name {
	case "Rain":
		return 1.65
	case "Drought":
		return 0.42
	default:
		return 1.0
	}
}

func readRunMeta(runDir string) (RunMeta, error) {
	data, err := os.ReadFile(filepath.Join(runDir, metaFileName))
	if err != nil {
		return RunMeta{}, err
	}
	var meta RunMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return RunMeta{}, fmt.Errorf("parse %s: %w", metaFileName, err)
	}
	return meta, nil
}

func readTelemetryRows(path string) ([]TelemetryRow, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []TelemetryRow{}, nil
		}
		return nil, err
	}
	defer f.Close()

	rows := make([]TelemetryRow, 0, 256)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, scannerInitBufBytes), scannerMaxLineBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row TelemetryRow
		if err := json.Unmarshal([]byte(line), &row); err == nil {
			rows = append(rows, row)
		}
	}
	return rows, sc.Err()
}

func readRunEvents(path string) ([]RunEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []RunEvent{}, nil
		}
		return nil, err
	}
	defer f.Close()

	events := make([]RunEvent, 0, 32)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, scannerInitBufBytes), scannerMaxLineBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev RunEvent
		if err := json.Unmarshal([]byte(line), &ev); err == nil {
			events = append(events, ev)
		}
	}
	return events, sc.Err()
}

func listCheckpoints(runDir string) []CheckpointInfo {
	ckptDir := filepath.Join(runDir, checkpointsDirName)
	entries, err := os.ReadDir(ckptDir)
	if err != nil {
		return []CheckpointInfo{}
	}
	out := make([]CheckpointInfo, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, checkpointExt) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		manual := strings.HasPrefix(name, "manual-")
		trimmed := strings.TrimPrefix(name, "manual-")
		trimmed = strings.TrimPrefix(trimmed, checkpointPrefix)
		trimmed = strings.TrimSuffix(trimmed, checkpointExt)
		tick, _ := strconv.ParseUint(trimmed, 10, 64)
		out = append(out, CheckpointInfo{
			Name:      name,
			Path:      filepath.Join(ckptDir, name),
			Tick:      tick,
			SizeBytes: info.Size(),
			Manual:    manual,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tick != out[j].Tick {
			return out[i].Tick > out[j].Tick
		}
		return out[i].Name > out[j].Name
	})
	return out
}
