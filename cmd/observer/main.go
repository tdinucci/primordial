package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/persistence"
	"github.com/tdinucci/primordial/internal/simulation"
)

const (
	defaultConfigPath      = "configs/baseline.json"
	defaultListenAddr      = ":8080"
	defaultWebDir          = "web"
	defaultRunsDir         = "data/runs"
	defaultAutoRestart     = true
	defaultTargetTPS       = 30
	minTargetTPS           = 1
	maxTargetTPS           = 240
	httpReadHeaderTimeout  = 5 * time.Second
	httpShutdownTimeout    = 3 * time.Second
	schedulerFrameInterval = 20 * time.Millisecond // 50 Hz scheduler wakeups
	maxFrameDeltaSec       = 0.25
	maxStepsPerFrame       = 12
	tpsSampleWindowSec     = 0.5
	maxManualSteps         = 500
	defaultReportMaxPoints = 1600
	maxReportMaxPoints     = 5000
)

type observerState struct {
	mu               sync.Mutex
	cfg              experiment.Config
	runsDir          string
	engine           *simulation.Engine
	recorder         *persistence.Recorder
	paused           bool
	autoRestart      bool
	autoRestartCount int
	bestAnchor       *experiment.Config
	targetTPS        int
	actualTPS        float64
}

func (s *observerState) startRecorderLocked(tweak *persistence.AutoTweakInfo) {
	if s.recorder != nil {
		_ = s.recorder.Close()
		s.recorder = nil
	}
	if s.runsDir == "" {
		return
	}
	rec, err := persistence.NewRecorder(s.runsDir, s.cfg, persistence.RecorderOptions{
		AutoTweak: tweak,
	})
	if err != nil {
		log.Printf("warning: failed to start run recorder: %v", err)
		return
	}
	if err := rec.Observe(s.engine); err != nil {
		log.Printf("warning: initial telemetry write failed: %v", err)
	}
	s.recorder = rec
	log.Printf("Recording run data to %s", rec.Dir())
}

func (s *observerState) stepEngineLocked() {
	s.engine.Step()
	if s.recorder != nil {
		if err := s.recorder.Observe(s.engine); err != nil {
			log.Printf("warning: recorder observe failed at tick %d: %v", s.engine.Tick(), err)
		}
	}
	if !s.autoRestart || s.cfg.Population.InitialSize <= 0 {
		return
	}
	switch {
	case s.engine.Population() == 0:
		s.autoRestartRunLocked(persistence.TriggerExtinction)
	case s.recorder != nil && s.recorder.Stagnant():
		s.autoRestartRunLocked(persistence.TriggerStagnant)
	}
}

func (s *observerState) autoRestartRunLocked(trigger string) {
	prevRunID := ""
	var analysis persistence.RunAnalysis

	if s.recorder != nil {
		prevDir := s.recorder.Dir()
		prevRunID = filepath.Base(prevDir)
		_ = s.recorder.Close()
		s.recorder = nil

		if analyzed, err := persistence.AnalyzeRunDir(prevDir); err == nil {
			analysis = analyzed
		} else {
			log.Printf("warning: failed to analyze finished run %s: %v", prevRunID, err)
		}
	}

	if analysis.YearsElapsed >= persistence.BestAnchorYears {
		anchorCopy := s.cfg
		s.bestAnchor = &anchorCopy
	}

	nextCfg, tweakInfo := persistence.ProposeNextConfig(s.cfg, prevRunID, trigger, analysis, s.bestAnchor)
	nextEngine, err := simulation.New(nextCfg)
	if err != nil {
		log.Printf("warning: auto-restart failed to build next simulation: %v", err)
		return
	}

	s.cfg = nextCfg
	s.engine = nextEngine
	s.autoRestartCount++
	s.startRecorderLocked(&tweakInfo)

	log.Printf("Auto-restarted run #%d after %s (%s): %s | changes=%v",
		s.autoRestartCount, trigger, tweakInfo.Diagnosis, tweakInfo.Reason, formatChanges(tweakInfo.Changes))
}

func formatChanges(changes []persistence.ParamChange) string {
	parts := make([]string, 0, len(changes))
	for _, c := range changes {
		parts = append(parts, fmt.Sprintf("%s:%g->%g", c.Param, c.From, c.To))
	}
	return strings.Join(parts, ", ")
}

type snapshotResponse struct {
	simulation.WorldSnapshot
	Paused           bool    `json:"paused"`
	AutoRestart      bool    `json:"auto_restart"`
	AutoRestartCount int     `json:"auto_restart_count"`
	TargetTPS        int     `json:"target_tps"`
	ActualTPS        float64 `json:"actual_tps"`
}

type controlRequest struct {
	Action      string `json:"action"` // play, pause, toggle, step, reset, speed, auto_restart
	Steps       int    `json:"steps,omitempty"`
	TPS         int    `json:"tps,omitempty"`
	AutoRestart *bool  `json:"auto_restart,omitempty"`
}

type controlResponse struct {
	Tick             uint64  `json:"tick"`
	Paused           bool    `json:"paused"`
	AutoRestart      bool    `json:"auto_restart"`
	AutoRestartCount int     `json:"auto_restart_count"`
	TargetTPS        int     `json:"target_tps"`
	ActualTPS        float64 `json:"actual_tps"`
}

func clampTPS(tps int) int {
	if tps < minTargetTPS {
		return minTargetTPS
	}
	if tps > maxTargetTPS {
		return maxTargetTPS
	}
	return tps
}

func main() {
	configPath := flag.String("config", defaultConfigPath, "Path to experiment JSON config")
	addr := flag.String("addr", defaultListenAddr, "HTTP listen address")
	webDir := flag.String("web", defaultWebDir, "Directory containing static web UI files")
	runsDir := flag.String("runs-dir", defaultRunsDir, "Directory for automatic run telemetry & checkpoints (empty to disable)")
	autoRestart := flag.Bool("auto-restart", defaultAutoRestart, "Automatically diagnose, tweak parameters, and restart on extinction or 4-year single-niche stagnation")
	tps := flag.Int("tps", defaultTargetTPS, "Initial target simulation ticks per second")
	paused := flag.Bool("paused", false, "Start simulation paused")
	flag.Parse()

	initialTPS := clampTPS(*tps)

	cfg, err := experiment.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	engine, err := simulation.New(cfg)
	if err != nil {
		log.Fatalf("failed to initialize simulation: %v", err)
	}

	state := &observerState{
		cfg:         cfg,
		runsDir:     *runsDir,
		engine:      engine,
		paused:      *paused,
		autoRestart: *autoRestart,
		targetTPS:   initialTPS,
	}
	state.startRecorderLocked(nil)
	defer func() {
		state.mu.Lock()
		if state.recorder != nil {
			_ = state.recorder.Close()
		}
		state.mu.Unlock()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go runLoop(ctx, state)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/snapshot", state.handleSnapshot)
	mux.HandleFunc("/api/control", state.handleControl)
	mux.HandleFunc("/api/organism", state.handleOrganism)
	mux.HandleFunc("/api/dump", state.handleDump)
	mux.HandleFunc("/api/runs", state.handleRunsList)
	mux.HandleFunc("/api/runs/detail", state.handleRunDetail)

	fileServer := http.FileServer(http.Dir(*webDir))
	mux.Handle("/", noCache(fileServer))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: httpReadHeaderTimeout,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	displayAddr := *addr
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "localhost" + displayAddr
	}
	log.Printf("Primordial observer listening on http://%s (experiment=%s seed=%d)", displayAddr, cfg.ExperimentID, cfg.Seed)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func runLoop(ctx context.Context, s *observerState) {
	ticker := time.NewTicker(schedulerFrameInterval)
	defer ticker.Stop()

	var accum float64
	lastTick := time.Now()
	rateWindowStart := lastTick
	ticksInWindow := 0

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			dt := now.Sub(lastTick).Seconds()
			lastTick = now
			if dt > maxFrameDeltaSec {
				dt = maxFrameDeltaSec
			}

			s.mu.Lock()
			if s.paused {
				accum = 0
				s.actualTPS = 0
				rateWindowStart = now
				ticksInWindow = 0
				s.mu.Unlock()
				continue
			}

			accum += dt * float64(s.targetTPS)
			steps := int(accum)
			if steps > maxStepsPerFrame {
				steps = maxStepsPerFrame
				accum = 0
			} else {
				accum -= float64(steps)
			}

			for i := 0; i < steps; i++ {
				s.stepEngineLocked()
			}
			ticksInWindow += steps

			if elapsed := now.Sub(rateWindowStart).Seconds(); elapsed >= tpsSampleWindowSec {
				s.actualTPS = float64(ticksInWindow) / elapsed
				rateWindowStart = now
				ticksInWindow = 0
			}
			s.mu.Unlock()
		}
	}
}

func (s *observerState) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	resp := snapshotResponse{
		WorldSnapshot:    s.engine.Snapshot(),
		Paused:           s.paused,
		AutoRestart:      s.autoRestart,
		AutoRestartCount: s.autoRestartCount,
		TargetTPS:        s.targetTPS,
		ActualTPS:        s.actualTPS,
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, resp)
}

func (s *observerState) handleControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req controlRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid json: %v", err), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if req.TPS > 0 {
		s.targetTPS = clampTPS(req.TPS)
	}

	switch req.Action {
	case "play":
		s.paused = false
	case "pause":
		s.paused = true
	case "toggle":
		s.paused = !s.paused
	case "step":
		s.paused = true
		steps := req.Steps
		if steps <= 0 {
			steps = 1
		}
		if steps > maxManualSteps {
			steps = maxManualSteps
		}
		for i := 0; i < steps; i++ {
			s.stepEngineLocked()
		}
	case "reset":
		eng, err := simulation.New(s.cfg)
		if err != nil {
			http.Error(w, fmt.Sprintf("reset failed: %v", err), http.StatusInternalServerError)
			return
		}
		s.engine = eng
		s.startRecorderLocked(nil)
	case "auto_restart":
		if req.AutoRestart != nil {
			s.autoRestart = *req.AutoRestart
		} else {
			s.autoRestart = !s.autoRestart
		}
	case "speed", "":
		// TPS already updated above.
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, controlResponse{
		Tick:             s.engine.Tick(),
		Paused:           s.paused,
		AutoRestart:      s.autoRestart,
		AutoRestartCount: s.autoRestartCount,
		TargetTPS:        s.targetTPS,
		ActualTPS:        s.actualTPS,
	})
}

func (s *observerState) handleOrganism(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rawID := r.URL.Query().Get("id")
	id, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil || id == 0 {
		http.Error(w, "invalid organism id", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	detail, ok := s.engine.InspectOrganism(id)
	s.mu.Unlock()

	if !ok {
		http.Error(w, "organism not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *observerState) handleDump(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.recorder == nil {
		http.Error(w, "recording is disabled", http.StatusBadRequest)
		return
	}
	ckptPath, err := s.recorder.DumpNow(s.engine)
	if err != nil {
		http.Error(w, fmt.Sprintf("dump failed: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":       s.engine.Tick(),
		"run_dir":    s.recorder.Dir(),
		"checkpoint": ckptPath,
	})
}

func (s *observerState) activeRunDir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recorder == nil {
		return ""
	}
	return s.recorder.Dir()
}

func (s *observerState) handleRunsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.runsDir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"runs": []persistence.RunSummary{}})
		return
	}
	runs, err := persistence.ListRuns(s.runsDir, s.activeRunDir())
	if err != nil {
		http.Error(w, fmt.Sprintf("list runs failed: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *observerState) handleRunDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.runsDir == "" {
		http.Error(w, "recording is disabled", http.StatusBadRequest)
		return
	}
	runID := r.URL.Query().Get("id")
	if runID == "" {
		http.Error(w, "missing run id", http.StatusBadRequest)
		return
	}
	maxPoints := defaultReportMaxPoints
	if rawMax := r.URL.Query().Get("max_points"); rawMax != "" {
		if parsed, err := strconv.Atoi(rawMax); err == nil && parsed > 0 {
			maxPoints = min(parsed, maxReportMaxPoints)
		}
	}
	var fromTick, toTick uint64
	if rawFrom := r.URL.Query().Get("from_tick"); rawFrom != "" {
		fromTick, _ = strconv.ParseUint(rawFrom, 10, 64)
	}
	if rawTo := r.URL.Query().Get("to_tick"); rawTo != "" {
		toTick, _ = strconv.ParseUint(rawTo, 10, 64)
	}
	detail, err := persistence.LoadRunDetail(s.runsDir, runID, s.activeRunDir(), maxPoints, fromTick, toTick)
	if err != nil {
		http.Error(w, fmt.Sprintf("load run %q failed: %v", runID, err), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		next.ServeHTTP(w, r)
	})
}
