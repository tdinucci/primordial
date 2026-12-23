package persistence

import (
	"encoding/json"
	"fmt"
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
	DefaultTelemetryInterval  = 200  // Record 1 telemetry row twice per 400-tick day
	DefaultCheckpointInterval = 5000 // Save 1 gzipped checkpoint every 5,000 ticks
	DefaultMaxCheckpoints     = 10   // Keep last 10 rolling checkpoints (~2-3 MB max)
	DefaultBottleneckPop      = 30   // Log a bottleneck event below this population

	bottleneckRecoveryMult  = 2    // Clear bottleneck state once pop reaches 2x threshold
	nicheEmergeMinPop       = 5    // Minority niche counts as emerged at >= 5 organisms
	torporSurgeMinPop       = 10   // Minimum population to evaluate torpor surge
	torporSurgeEnterFrac    = 0.10 // Trigger torpor_surge when >= 10% are in torpor
	torporSurgeClearFrac    = 0.05 // Clear torpor_surge when < 5% are in torpor
	fallbackSeasonCycle     = 32000
	maxRunDirSuffixAttempts = 100

	runDirPerm         = 0o755
	logFilePerm        = 0o644
	metaFileName       = "meta.json"
	telemetryFileName  = "telemetry.jsonl"
	eventsFileName     = "events.jsonl"
	checkpointsDirName = "checkpoints"
	checkpointPrefix   = "tick-"
	checkpointExt      = ".json.gz"
)

// RecorderOptions configures how often telemetry and checkpoints are written.
// Zero values fall back to package defaults; set DisableCheckpoints to skip checkpoint files.
type RecorderOptions struct {
	TelemetryInterval  uint64
	CheckpointInterval uint64
	MaxCheckpoints     int
	BottleneckPop      int
	DisableCheckpoints bool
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
	if o.BottleneckPop <= 0 {
		o.BottleneckPop = DefaultBottleneckPop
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
}

// TelemetryRow is one JSONL line in telemetry.jsonl, combining state summary with windowed deltas.
type TelemetryRow struct {
	simulation.TelemetrySample
	BirthsDelta       uint64 `json:"births"`
	SexualBirthsDelta uint64 `json:"sexual_births"`
	DeathsStarveDelta uint64 `json:"deaths_starve"`
	DeathsOldAgeDelta uint64 `json:"deaths_old_age"`
	DeathsPredDelta   uint64 `json:"deaths_predation"`
	DeathsDangerDelta uint64 `json:"deaths_danger"`
}

// RunEvent is one JSONL line in events.jsonl marking a milestone or crisis.
type RunEvent struct {
	Tick    uint64         `json:"tick"`
	Day     uint64         `json:"day"`
	Season  string         `json:"season"`
	Weather string         `json:"weather"`
	Type    string         `json:"type"`
	Pop     int            `json:"pop"`
	Details map[string]any `json:"details,omitempty"`
}

// Recorder streams compact telemetry, milestone events, and rolling gzipped checkpoints for one run.
// It automatically stops recording if total extinction occurs so pre-extinction checkpoints stay frozen.
type Recorder struct {
	dir     string
	ckptDir string
	opts    RecorderOptions
	season  uint64

	telemetryFile *os.File
	eventsFile    *os.File

	stopped       bool
	inBottleneck  bool
	inTorporSurge bool
	lastYear      uint64
	activeNiches  map[string]bool

	prevSample   simulation.TelemetrySample
	hasPrev      bool
	lastSampleAt uint64
}

// NewRecorder creates a new run folder under baseDir, writes meta.json, and opens JSONL logs.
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

	meta := RunMeta{
		StartedAt:          time.Now().UTC().Format(time.RFC3339),
		RunDir:             runDir,
		TelemetryInterval:  opts.TelemetryInterval,
		CheckpointInterval: opts.CheckpointInterval,
		MaxCheckpoints:     opts.MaxCheckpoints,
		Config:             cfg,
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

	seasonCycle := cfg.World.SeasonCycleTicks
	if seasonCycle == 0 {
		seasonCycle = fallbackSeasonCycle
	}

	return &Recorder{
		dir:           runDir,
		ckptDir:       ckptDir,
		opts:          opts,
		season:        seasonCycle,
		telemetryFile: telemetryFile,
		eventsFile:    eventsFile,
		activeNiches:  make(map[string]bool),
	}, nil
}

// Dir returns the run directory path where meta.json, logs, and checkpoints are stored.
func (r *Recorder) Dir() string {
	return r.dir
}

// Stopped reports whether recording has halted (e.g. after total extinction).
func (r *Recorder) Stopped() bool {
	return r.stopped
}

// Observe inspects the engine after a tick, logging telemetry/events/checkpoints on schedule.
// It is a fast no-op on non-sample ticks and stops completely once total extinction is recorded.
func (r *Recorder) Observe(eng *simulation.Engine) error {
	if r == nil || r.stopped {
		return nil
	}

	tick := eng.Tick()
	extinct := eng.Population() == 0
	shouldSample := extinct || !r.hasPrev || (tick > r.lastSampleAt && tick%r.opts.TelemetryInterval == 0)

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
		row.SexualBirthsDelta = subSat(sample.SexualBirths, r.prevSample.SexualBirths)
		row.DeathsStarveDelta = subSat(sample.DeathsStarvation, r.prevSample.DeathsStarvation)
		row.DeathsOldAgeDelta = subSat(sample.DeathsOldAge, r.prevSample.DeathsOldAge)
		row.DeathsPredDelta = subSat(sample.DeathsPredation, r.prevSample.DeathsPredation)
		row.DeathsDangerDelta = subSat(sample.DeathsDanger, r.prevSample.DeathsDanger)
	}

	if err := appendJSONLine(r.telemetryFile, row); err != nil {
		return fmt.Errorf("write telemetry row: %w", err)
	}

	if err := r.checkEvents(sample, row); err != nil {
		return err
	}

	r.prevSample = sample
	r.hasPrev = true
	r.lastSampleAt = sample.Tick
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
			"deaths_danger":    row.DeathsDangerDelta,
		})
		r.stopped = true
		return err
	}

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

	nicheCounts := [3]struct {
		name  string
		count int
	}{
		{"scavenger", s.Scavengers},
		{"predator", s.Predators},
		{"omnivore", s.Omnivores},
	}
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

	if s.Pop >= torporSurgeMinPop {
		torporFrac := float64(s.InTorpor) / float64(s.Pop)
		if !r.inTorporSurge && torporFrac >= torporSurgeEnterFrac {
			r.inTorporSurge = true
			if err := r.writeEvent(s, "torpor_surge", map[string]any{
				"in_torpor": s.InTorpor,
				"in_cover":  s.InCover,
				"share":     torporFrac,
			}); err != nil {
				return err
			}
		} else if r.inTorporSurge && torporFrac < torporSurgeClearFrac {
			r.inTorporSurge = false
		}
	}

	year := s.Tick / r.season
	if year > r.lastYear {
		r.lastYear = year
		if err := r.writeEvent(s, "new_year", map[string]any{
			"year":       year + 1,
			"max_gen":    s.MaxGen,
			"lineages":   s.Lineages,
			"avg_hidden": s.AvgHidden,
			"in_torpor":  s.InTorpor,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recorder) writeEvent(s simulation.TelemetrySample, eventType string, details map[string]any) error {
	ev := RunEvent{
		Tick:    s.Tick,
		Day:     s.Day,
		Season:  s.Season,
		Weather: s.Weather,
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
