package persistence

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

const (
	// Default recording cadence and retention bounds.
	DefaultTelemetryInterval  = 200  // Sample twice per 400-tick day (exact Noon & Midnight)
	DefaultCheckpointInterval = 5000 // Save 1 gzipped checkpoint every 5,000 ticks
	DefaultMaxCheckpoints     = 10   // Keep last 10 rolling checkpoints
	DefaultMaxRuns            = 5    // Keep the 5 most recent recorded runs on disk (prune older runs on new run start)
	DefaultBottleneckPop      = 30   // Log a bottleneck event below this population
	DefaultStagnationYears    = 5    // Flag stagnation after 5 consecutive flat single-niche years
	DefaultMonocultureYears   = 7    // Flag stagnation after 7 consecutive single-niche years with flat diet/armor regardless of neutral drift

	bottleneckRecoveryMult  = 2
	nicheEmergeMinPop       = 5
	fallbackDayCycle        = 400
	fallbackSeasonCycle     = 32000
	maxRunDirSuffixAttempts = 100

	// Stagnation thresholds across DefaultStagnationYears consecutive years.
	stagnantSingleNicheShare = 0.98
	stagnantMaxHiddenDrift   = 0.25
	stagnantMaxTraitDrift    = 0.03
	stagnantMaxBehaviorDrift = 0.05

	runDirPerm         = 0o755
	logFilePerm        = 0o644
	metaFileName       = "meta.json"
	configFileName     = "config.json"
	telemetryFileName  = "telemetry.jsonl"
	eventsFileName     = "events.jsonl"
	checkpointsDirName = "checkpoints"
	checkpointPrefix   = "tick-"
	checkpointExt      = ".json.gz"
)

// RecorderOptions configures how often telemetry and checkpoints are written.
// Zero values fall back to package defaults; set DisableCheckpoints to skip checkpoint files.
// Set MaxRuns < 0 to disable automatic cleanup of older run directories.
type RecorderOptions struct {
	TelemetryInterval  uint64
	CheckpointInterval uint64
	MaxCheckpoints     int
	MaxRuns            int
	BottleneckPop      int
	StagnationYears    int
	DisableCheckpoints bool
	AutoTweak          *AutoTweakInfo
}

func (o RecorderOptions) withDefaults() RecorderOptions {
	if o.TelemetryInterval == 0 {
		o.TelemetryInterval = DefaultTelemetryInterval
	}
	if !o.DisableCheckpoints {
		if o.CheckpointInterval == 0 {
			o.CheckpointInterval = DefaultCheckpointInterval
		}
		if o.MaxCheckpoints <= 0 {
			o.MaxCheckpoints = DefaultMaxCheckpoints
		}
	}
	if o.MaxRuns == 0 {
		o.MaxRuns = DefaultMaxRuns
	}
	if o.BottleneckPop <= 0 {
		o.BottleneckPop = DefaultBottleneckPop
	}
	if o.StagnationYears <= 0 {
		o.StagnationYears = DefaultStagnationYears
	}
	return o
}

// RunMeta is written once to meta.json at the start of every recorded run.
type RunMeta struct {
	StartedAt          string            `json:"started_at"`
	RunDir             string            `json:"run_dir"`
	TelemetryInterval  uint64            `json:"telemetry_interval"`
	CheckpointInterval uint64            `json:"checkpoint_interval"`
	MaxCheckpoints     int               `json:"max_checkpoints"`
	Config             experiment.Config `json:"config"`
	AutoTweak          *AutoTweakInfo    `json:"auto_tweak,omitempty"`
}

// TelemetryRow is one JSONL line in telemetry.jsonl, combining state summary with windowed deltas.
// Legacy fields (weather, climate_growth, danger/illness) remain optional for reading older runs.
type TelemetryRow struct {
	simulation.TelemetrySample
	Weather             string  `json:"weather,omitempty"`
	WeatherFactor       float64 `json:"weather_factor,omitempty"`
	ClimateGrowth       float64 `json:"climate_growth,omitempty"`
	BirthsDelta         uint64  `json:"births"`
	DeathsStarveDelta   uint64  `json:"deaths_starve"`
	DeathsOldAgeDelta   uint64  `json:"deaths_old_age"`
	DeathsPredDelta     uint64  `json:"deaths_predation"`
	DeathsPredHerbDelta uint64  `json:"deaths_pred_h,omitempty"`
	DeathsPredScavDelta uint64  `json:"deaths_pred_s,omitempty"`
	DeathsPredPredDelta uint64  `json:"deaths_pred_p,omitempty"`
	DeathsPredOmniDelta uint64  `json:"deaths_pred_o,omitempty"`
	DeathsDangerDelta   uint64  `json:"deaths_danger,omitempty"`
	DeathsIllnessDelta  uint64  `json:"deaths_illness,omitempty"`
}

// RunEvent is one JSONL line in events.jsonl marking a milestone or crisis.
type RunEvent struct {
	Tick    uint64         `json:"tick"`
	Day     uint64         `json:"day"`
	Season  string         `json:"season"`
	Weather string         `json:"weather,omitempty"`
	Type    string         `json:"type"`
	Pop     int            `json:"pop"`
	Details map[string]any `json:"details,omitempty"`
}

// yearDigest accumulates one simulation year's metrics to detect multi-year stagnation.
type yearDigest struct {
	samples        int
	singleNicheAll bool
	maxMinorNiche  int
	hasDietFork    bool
	sumHidden      float64
	sumMetab       float64
	sumBodySize    float64
	sumArmor       float64
	sumDietH       float64
	sumDietC       float64
	sumDietP       float64
	sumCoverShare  float64
}

func newYearDigest() yearDigest {
	return yearDigest{singleNicheAll: true}
}

func (y *yearDigest) add(s simulation.TelemetrySample) {
	if s.Pop <= 0 {
		return
	}
	y.samples++
	popF := float64(s.Pop)
	maxNiche := max(s.Herbivores, max(s.Scavengers, max(s.Predators, s.Omnivores)))
	if float64(maxNiche)/popF < stagnantSingleNicheShare {
		y.singleNicheAll = false
	}
	if minor := s.Pop - maxNiche; minor > y.maxMinorNiche {
		y.maxMinorNiche = minor
	}
	y.sumHidden += s.AvgHidden
	y.sumMetab += s.AvgMetabolism
	y.sumBodySize += s.AvgBodySize
	y.sumArmor += s.AvgArmor
	y.sumDietH += s.AvgHerbivory
	y.sumDietC += s.AvgCarrion
	y.sumDietP += s.AvgCarnivory
	y.sumCoverShare += float64(s.InCover) / popF
}

type yearSummary struct {
	singleNiche   bool
	maxMinorNiche int
	hasDietFork   bool
	avgHidden     float64
	avgMetab      float64
	avgBodySize   float64
	avgArmor      float64
	dietH         float64
	dietC         float64
	dietP         float64
	coverShare    float64
}

func (y yearDigest) finish() yearSummary {
	if y.samples == 0 {
		return yearSummary{}
	}
	n := float64(y.samples)
	return yearSummary{
		singleNiche:   y.singleNicheAll,
		maxMinorNiche: y.maxMinorNiche,
		hasDietFork:   y.hasDietFork,
		avgHidden:     y.sumHidden / n,
		avgMetab:      y.sumMetab / n,
		avgBodySize:   y.sumBodySize / n,
		avgArmor:      y.sumArmor / n,
		dietH:         y.sumDietH / n,
		dietC:         y.sumDietC / n,
		dietP:         y.sumDietP / n,
		coverShare:    y.sumCoverShare / n,
	}
}

// Recorder streams compact telemetry, milestone events, and rolling gzipped checkpoints for one run.
// It automatically stops recording if total extinction occurs so pre-extinction checkpoints stay frozen.
type Recorder struct {
	dir          string
	ckptDir      string
	opts         RecorderOptions
	season       uint64
	sampleOffset uint64 // Aligns twice-daily sampling to exact Noon & Midnight

	telemetryFile *os.File
	eventsFile    *os.File

	stopped       bool
	stagnant      bool
	inBottleneck  bool
	lastYear      uint64
	activeNiches  map[string]bool
	recordedForks map[uint64]bool
	currentYear   yearDigest
	yearHistory   []yearSummary

	prevSample   simulation.TelemetrySample
	hasPrev      bool
	lastSampleAt uint64
}

// NewRecorder creates a new run folder under baseDir, writes config.json + meta.json, and opens JSONL logs.
func NewRecorder(baseDir string, cfg experiment.Config, opts RecorderOptions) (*Recorder, error) {
	opts = opts.withDefaults()
	runDir, err := createUniqueRunDir(baseDir, cfg.ExperimentID, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	ckptDir := filepath.Join(runDir, checkpointsDirName)
	if !opts.DisableCheckpoints {
		if err := os.MkdirAll(ckptDir, runDirPerm); err != nil {
			return nil, fmt.Errorf("create checkpoints dir: %w", err)
		}
	}

	cfgBytes, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal run config: %w", err)
	}
	if err := os.WriteFile(filepath.Join(runDir, configFileName), cfgBytes, logFilePerm); err != nil {
		return nil, fmt.Errorf("write run config: %w", err)
	}

	meta := RunMeta{
		StartedAt:          time.Now().UTC().Format(time.RFC3339),
		RunDir:             runDir,
		TelemetryInterval:  opts.TelemetryInterval,
		CheckpointInterval: opts.CheckpointInterval,
		MaxCheckpoints:     opts.MaxCheckpoints,
		Config:             cfg,
		AutoTweak:          opts.AutoTweak,
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal run meta: %w", err)
	}
	if err := os.WriteFile(filepath.Join(runDir, metaFileName), metaBytes, logFilePerm); err != nil {
		return nil, fmt.Errorf("write run meta: %w", err)
	}

	telemetryFile, err := os.OpenFile(filepath.Join(runDir, telemetryFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFilePerm)
	if err != nil {
		return nil, fmt.Errorf("open telemetry log: %w", err)
	}
	eventsFile, err := os.OpenFile(filepath.Join(runDir, eventsFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFilePerm)
	if err != nil {
		_ = telemetryFile.Close()
		return nil, fmt.Errorf("open events log: %w", err)
	}

	dayCycle := cfg.World.DayCycleTicks
	if dayCycle == 0 {
		dayCycle = fallbackDayCycle
	}
	seasonCycle := cfg.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycle
	}

	sampleOffset := uint64(0)
	if opts.TelemetryInterval*2 == dayCycle {
		sampleOffset = opts.TelemetryInterval / 2
	}

	if opts.MaxRuns > 0 {
		_, _ = PruneOldRuns(baseDir, opts.MaxRuns, runDir)
	}

	return &Recorder{
		dir:           runDir,
		ckptDir:       ckptDir,
		opts:          opts,
		season:        seasonCycle,
		sampleOffset:  sampleOffset,
		telemetryFile: telemetryFile,
		eventsFile:    eventsFile,
		activeNiches:  make(map[string]bool),
		recordedForks: make(map[uint64]bool),
		currentYear:   newYearDigest(),
	}, nil
}

// Dir returns the run directory path where config.json, meta.json, logs, and checkpoints are stored.
func (r *Recorder) Dir() string {
	return r.dir
}

// Stopped reports whether recording has halted (e.g. after total extinction).
func (r *Recorder) Stopped() bool {
	return r.stopped
}

// Stagnant reports whether the run has been flagged as evolutionarily stagnant.
func (r *Recorder) Stagnant() bool {
	return r.stagnant
}

// Observe inspects the engine after a tick, logging telemetry/events/checkpoints on schedule.
func (r *Recorder) Observe(eng *simulation.Engine) error {
	if r == nil || r.stopped {
		return nil
	}

	tick := eng.Tick()
	extinct := eng.Population() == 0
	onCadence := tick > r.lastSampleAt && tick%r.opts.TelemetryInterval == r.sampleOffset
	shouldSample := extinct || !r.hasPrev || onCadence

	if shouldSample {
		if err := r.recordSample(eng); err != nil {
			return err
		}
	}

	if !r.stopped && !r.opts.DisableCheckpoints && tick > 0 && tick%r.opts.CheckpointInterval == 0 {
		if _, err := r.saveCheckpoint(eng, false); err != nil {
			return err
		}
	}
	return nil
}

// DumpNow writes an immediate telemetry sample and gzipped checkpoint on demand, returning the checkpoint path.
func (r *Recorder) DumpNow(eng *simulation.Engine) (string, error) {
	if r == nil {
		return "", fmt.Errorf("recorder is nil")
	}
	if err := r.recordSample(eng); err != nil {
		return "", err
	}
	return r.saveCheckpoint(eng, true)
}

// RecordEvent appends an immediate milestone event (such as migration_in / migration_out) to events.jsonl.
func (r *Recorder) RecordEvent(eng *simulation.Engine, eventType string, details map[string]any) error {
	if r == nil || r.stopped || r.eventsFile == nil || eng == nil {
		return nil
	}
	s := eng.TelemetrySample()
	return appendJSONLine(r.eventsFile, RunEvent{
		Tick:    s.Tick,
		Day:     s.Day,
		Season:  s.Season,
		Type:    eventType,
		Pop:     s.Pop,
		Details: details,
	})
}

// Close flushes and closes the underlying log files.
func (r *Recorder) Close() error {
	if r == nil {
		return nil
	}
	var firstErr error
	if r.telemetryFile != nil {
		if err := r.telemetryFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.telemetryFile = nil
	}
	if r.eventsFile != nil {
		if err := r.eventsFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.eventsFile = nil
	}
	return firstErr
}

func (r *Recorder) recordSample(eng *simulation.Engine) error {
	sample := eng.TelemetrySample()
	row := TelemetryRow{TelemetrySample: sample}
	if r.hasPrev {
		row.BirthsDelta = subSat(sample.TotalBirths, r.prevSample.TotalBirths)
		row.DeathsStarveDelta = subSat(sample.DeathsStarvation, r.prevSample.DeathsStarvation)
		row.DeathsOldAgeDelta = subSat(sample.DeathsOldAge, r.prevSample.DeathsOldAge)
		row.DeathsPredDelta = subSat(sample.DeathsPredation, r.prevSample.DeathsPredation)
		row.DeathsPredHerbDelta = subSat(sample.DeathsPredHerbivore, r.prevSample.DeathsPredHerbivore)
		row.DeathsPredScavDelta = subSat(sample.DeathsPredScavenger, r.prevSample.DeathsPredScavenger)
		row.DeathsPredPredDelta = subSat(sample.DeathsPredPredator, r.prevSample.DeathsPredPredator)
		row.DeathsPredOmniDelta = subSat(sample.DeathsPredOmnivore, r.prevSample.DeathsPredOmnivore)
	}

	if err := appendJSONLine(r.telemetryFile, row); err != nil {
		return fmt.Errorf("write telemetry row: %w", err)
	}

	if err := r.checkEvents(sample, row); err != nil {
		return err
	}
	if !r.stopped {
		if err := r.recordEstablishedForks(eng, sample); err != nil {
			return err
		}
	}

	r.prevSample = sample
	r.hasPrev = true
	r.lastSampleAt = sample.Tick
	return nil
}

func (r *Recorder) recordEstablishedForks(eng *simulation.Engine, s simulation.TelemetrySample) error {
	for _, ef := range eng.EstablishedForks() {
		if r.recordedForks[ef.LineageID] {
			continue
		}
		r.recordedForks[ef.LineageID] = true
		if ef.Trigger == "diet" {
			r.currentYear.hasDietFork = true
		}
		if err := r.writeEvent(s, "lineage_forked", map[string]any{
			"lineage_id":        ef.LineageID,
			"parent_lineage_id": ef.ParentLineageID,
			"founded_tick":      ef.FoundedTick,
			"niche":             ef.Niche,
			"pop":               ef.Pop,
			"trigger":           ef.Trigger,
			"reason":            ef.Reason,
			"detail":            ef.Detail,
			"diet_distance":     roundFloat(ef.DietDistance, 3),
			"genome_distance":   roundFloat(ef.GenomeDistance, 3),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recorder) checkEvents(s simulation.TelemetrySample, row TelemetryRow) error {
	if s.Pop == 0 {
		err := r.writeEvent(s, "extinction", map[string]any{
			"food":             s.Food,
			"corpses":          s.Corpses,
			"deaths_starve":    row.DeathsStarveDelta,
			"deaths_old_age":   row.DeathsOldAgeDelta,
			"deaths_predation": row.DeathsPredDelta,
		})
		r.stopped = true
		return err
	}

	r.currentYear.add(s)

	if !r.inBottleneck && s.Pop < r.opts.BottleneckPop {
		r.inBottleneck = true
		if err := r.writeEvent(s, "bottleneck", map[string]any{
			"food":          s.Food,
			"corpses":       s.Corpses,
			"deaths_starve": row.DeathsStarveDelta,
			"lineages":      s.Lineages,
		}); err != nil {
			return err
		}
	} else if r.inBottleneck && s.Pop >= r.opts.BottleneckPop*bottleneckRecoveryMult {
		r.inBottleneck = false
	}

	nicheCounts := [4]struct {
		name  string
		count int
	}{
		{"herbivore", s.Herbivores},
		{"scavenger", s.Scavengers},
		{"predator", s.Predators},
		{"omnivore", s.Omnivores},
	}
	if !r.hasPrev {
		for _, nc := range nicheCounts {
			if nc.count >= nicheEmergeMinPop {
				r.activeNiches[nc.name] = true
			}
		}
	} else {
		for _, nc := range nicheCounts {
			wasActive := r.activeNiches[nc.name]
			if !wasActive && nc.count >= nicheEmergeMinPop {
				r.activeNiches[nc.name] = true
				if err := r.writeEvent(s, "niche_emerged", map[string]any{
					"niche": nc.name,
					"count": nc.count,
				}); err != nil {
					return err
				}
			} else if wasActive && nc.count == 0 {
				r.activeNiches[nc.name] = false
				if err := r.writeEvent(s, "niche_extinct", map[string]any{
					"niche": nc.name,
				}); err != nil {
					return err
				}
			}
		}
	}

	year := s.Tick / r.season
	if year > r.lastYear {
		r.lastYear = year
		r.yearHistory = append(r.yearHistory, r.currentYear.finish())
		r.currentYear = newYearDigest()

		yearDetails := map[string]any{
			"year":       year + 1,
			"max_gen":    s.MaxGen,
			"lineages":   s.Lineages,
			"avg_hidden": s.AvgHidden,
		}
		if len(s.NicheTraits) > 0 {
			yearDetails["niche_traits"] = s.NicheTraits
		}
		if err := r.writeEvent(s, "new_year", yearDetails); err != nil {
			return err
		}

		isStagnantNow := isWindowStagnant(r.yearHistory, r.opts.StagnationYears)
		if isStagnantNow && !r.stagnant {
			r.stagnant = true
			if err := r.writeEvent(s, "stagnant", map[string]any{
				"years":      r.opts.StagnationYears,
				"lineages":   s.Lineages,
				"avg_hidden": s.AvgHidden,
			}); err != nil {
				return err
			}
		} else if !isStagnantNow {
			r.stagnant = false
		}
	}
	return nil
}

func isWindowStagnant(history []yearSummary, windowYears int) bool {
	if windowYears <= 0 || len(history) < windowYears {
		return false
	}
	spread := func(win []yearSummary, get func(yearSummary) float64) float64 {
		lo, hi := get(win[0]), get(win[0])
		for _, y := range win[1:] {
			v := get(y)
			if v < lo {
				lo = v
			}
			if v > hi {
				hi = v
			}
		}
		return hi - lo
	}
	allSingleNiche := func(win []yearSummary) bool {
		for _, y := range win {
			if !y.singleNiche {
				return false
			}
		}
		return true
	}

	// 1. Short window (default 5 years): single niche AND all tracked traits/behaviors flat.
	win := history[len(history)-windowYears:]
	if allSingleNiche(win) &&
		spread(win, func(y yearSummary) float64 { return y.avgHidden }) < stagnantMaxHiddenDrift &&
		spread(win, func(y yearSummary) float64 { return y.avgMetab }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.avgBodySize }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.avgArmor }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.dietH }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.dietC }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.dietP }) < stagnantMaxTraitDrift &&
		spread(win, func(y yearSummary) float64 { return y.coverShare }) < stagnantMaxBehaviorDrift {
		return true
	}

	// 2. Long monoculture guard (default 7+ years): persistent single niche with flat diet
	//    and flat armor, even if neutral mutation noise wobbles hidden neurons or body size.
	//    Defer if the latest year shows an emerging minor-niche cohort or established diet fork.
	monoYears := max(DefaultMonocultureYears, windowYears+2)
	if len(history) >= monoYears {
		longWin := history[len(history)-monoYears:]
		latest := longWin[len(longWin)-1]
		activeRadiation := latest.hasDietFork || latest.maxMinorNiche >= nicheEmergeMinPop
		if !activeRadiation &&
			allSingleNiche(longWin) &&
			spread(longWin, func(y yearSummary) float64 { return y.avgArmor }) < stagnantMaxTraitDrift &&
			spread(longWin, func(y yearSummary) float64 { return y.dietH }) < stagnantMaxTraitDrift &&
			spread(longWin, func(y yearSummary) float64 { return y.dietC }) < stagnantMaxTraitDrift &&
			spread(longWin, func(y yearSummary) float64 { return y.dietP }) < stagnantMaxTraitDrift {
			return true
		}
	}
	return false
}

func (r *Recorder) writeEvent(s simulation.TelemetrySample, eventType string, details map[string]any) error {
	ev := RunEvent{
		Tick:    s.Tick,
		Day:     s.Day,
		Season:  s.Season,
		Type:    eventType,
		Pop:     s.Pop,
		Details: details,
	}
	if err := appendJSONLine(r.eventsFile, ev); err != nil {
		return fmt.Errorf("write event %q: %w", eventType, err)
	}
	return nil
}

func (r *Recorder) saveCheckpoint(eng *simulation.Engine, manual bool) (string, error) {
	if err := os.MkdirAll(r.ckptDir, runDirPerm); err != nil {
		return "", fmt.Errorf("ensure checkpoints dir: %w", err)
	}
	name := fmt.Sprintf("%s%09d%s", checkpointPrefix, eng.Tick(), checkpointExt)
	if manual {
		name = fmt.Sprintf("manual-%s", name)
	}
	path := filepath.Join(r.ckptDir, name)
	if err := eng.Save(path); err != nil {
		return "", fmt.Errorf("save checkpoint %q: %w", path, err)
	}
	if !manual {
		r.pruneRollingCheckpoints()
	}
	return path, nil
}

func (r *Recorder) pruneRollingCheckpoints() {
	if r.opts.MaxCheckpoints <= 0 {
		return
	}
	entries, err := os.ReadDir(r.ckptDir)
	if err != nil {
		return
	}
	var rolling []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, checkpointPrefix) && strings.HasSuffix(name, checkpointExt) {
			rolling = append(rolling, name)
		}
	}
	sort.Strings(rolling)
	for len(rolling) > r.opts.MaxCheckpoints {
		_ = os.Remove(filepath.Join(r.ckptDir, rolling[0]))
		rolling = rolling[1:]
	}
}

func createUniqueRunDir(baseDir, expID string, now time.Time) (string, error) {
	if err := os.MkdirAll(baseDir, runDirPerm); err != nil {
		return "", fmt.Errorf("create runs base dir %q: %w", baseDir, err)
	}
	safeExp := sanitizeName(expID)
	stamp := now.Format("20060102-150405")
	base := filepath.Join(baseDir, fmt.Sprintf("%s-%s", safeExp, stamp))
	for i := 1; i <= maxRunDirSuffixAttempts; i++ {
		cand := base
		if i > 1 {
			cand = fmt.Sprintf("%s-%d", base, i)
		}
		err := os.Mkdir(cand, runDirPerm)
		if err == nil {
			return cand, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("create run dir %q: %w", cand, err)
		}
	}
	return "", fmt.Errorf("could not allocate unique run dir under %q", baseDir)
}

func sanitizeName(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "run"
	}
	return b.String()
}

func appendJSONLine(f *os.File, v any) error {
	if f == nil {
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = f.Write(data)
	return err
}

func subSat(cur, prev uint64) uint64 {
	if cur <= prev {
		return 0
	}
	return cur - prev
}

func roundFloat(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}

// PruneOldRuns deletes the oldest recorded run directories under baseDir so at most maxRuns
// remain on disk. Only directories containing meta.json or telemetry.jsonl are considered,
// and keepDir (typically the newly started active run) is never deleted.
func PruneOldRuns(baseDir string, maxRuns int, keepDir string) (int, error) {
	if maxRuns <= 0 || baseDir == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	absKeep := ""
	if keepDir != "" {
		absKeep, _ = filepath.Abs(keepDir)
	}

	type runCandidate struct {
		path    string
		name    string
		started time.Time
		isKeep  bool
	}

	var candidates []runCandidate
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		full := filepath.Join(baseDir, entry.Name())
		metaPath := filepath.Join(full, metaFileName)
		telPath := filepath.Join(full, telemetryFileName)
		hasMeta := fileExists(metaPath)
		hasTel := fileExists(telPath)
		if !hasMeta && !hasTel {
			continue
		}

		absFull, _ := filepath.Abs(full)
		isKeep := absKeep != "" && absFull == absKeep

		var started time.Time
		if hasMeta {
			if raw, err := os.ReadFile(metaPath); err == nil {
				var m RunMeta
				if json.Unmarshal(raw, &m) == nil && m.StartedAt != "" {
					if t, err := time.Parse(time.RFC3339, m.StartedAt); err == nil {
						started = t
					}
				}
			}
		}
		if started.IsZero() {
			if info, err := entry.Info(); err == nil {
				started = info.ModTime()
			}
		}
		candidates = append(candidates, runCandidate{
			path:    full,
			name:    entry.Name(),
			started: started,
			isKeep:  isKeep,
		})
	}

	if len(candidates) <= maxRuns {
		return 0, nil
	}

	// Keep the active run first, then newest runs by StartedAt (falling back to name).
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].isKeep != candidates[j].isKeep {
			return candidates[i].isKeep
		}
		if !candidates[i].started.Equal(candidates[j].started) {
			return candidates[i].started.After(candidates[j].started)
		}
		return candidates[i].name > candidates[j].name
	})

	removed := 0
	var firstErr error
	for _, c := range candidates[maxRuns:] {
		if c.isKeep {
			continue
		}
		if err := os.RemoveAll(c.path); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		removed++
	}
	return removed, firstErr
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
