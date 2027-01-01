package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tdinucci/primordial/internal/cluster"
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
	defaultTargetTPS         = 30
	defaultMigrateEveryYears = 2.0
	defaultMigrateCount      = 6
	minTargetTPS             = 1
	maxTargetTPS           = 240
	httpReadHeaderTimeout  = 5 * time.Second
	httpShutdownTimeout    = 3 * time.Second
	schedulerFrameInterval = 20 * time.Millisecond // 50 Hz scheduler wakeups
	maxFrameDeltaSec       = 0.25
	maxStepsPerFrame       = 12
	tpsSampleWindowSec     = 1.0
	maxManualSteps         = 500
	defaultReportMaxPoints = 1600
	maxReportMaxPoints     = 5000
)

type observerState struct {
	mu               sync.Mutex
	ctx              context.Context
	nodeName         string
	cfg              experiment.Config
	runsDir          string
	maxRuns          int
	engine           *simulation.Engine
	recorder         *persistence.Recorder
	cluster          *cluster.Node
	paused           bool
	autoRestart      bool
	autoRestartCount int
	autoTPS          bool
	cpuPct           float64
	cpuTempC         float64
	hasCPUTemp       bool
	clusterTPSCap    int
	clusterTPSPeer   string
	targetTPS        int
	actualTPS        float64
	smoothedTPS      float64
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
		MaxRuns:   s.maxRuns,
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

	// Hardship-driven stochastic migration check (once per simulated day, non-blocking HTTP send).
	if s.cluster != nil {
		dayCycle := s.cfg.World.DayCycleTicks
		seasonCycle := s.cfg.World.SeasonCycleTicks
		if dayCycle == 0 {
			dayCycle = 400
		}
		if seasonCycle == 0 {
			seasonCycle = 32000
		}
		tick := s.engine.Tick()
		if tick > 0 && tick%dayCycle == 0 {
			h := s.engine.Hardship()
			if ok, count := s.cluster.ShouldMigrate(tick, dayCycle, seasonCycle, h); ok && s.cluster.TryBeginMigration() {
				go s.runEmigration(count, h, "")
			}
		}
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

	nextCfg, tweakInfo := persistence.ProposeNextConfig(s.cfg, prevRunID, trigger, analysis)
	nextEngine, err := simulation.New(nextCfg)
	if err != nil {
		log.Printf("warning: auto-restart failed to build next simulation: %v", err)
		return
	}

	s.cfg = nextCfg
	nextEngine.SetNodeName(s.nodeName)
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
	NodeID           string  `json:"node_id,omitempty"`
	Paused           bool    `json:"paused"`
	AutoRestart      bool    `json:"auto_restart"`
	AutoRestartCount int     `json:"auto_restart_count"`
	AutoTPS          bool    `json:"auto_tps"`
	CPUPct           float64 `json:"cpu_pct"`
	CPUTempC         float64 `json:"cpu_temp_c,omitempty"`
	ClusterTPSCap    int     `json:"cluster_tps_cap,omitempty"`
	ClusterTPSPeer   string  `json:"cluster_tps_peer,omitempty"`
	TargetTPS        int     `json:"target_tps"`
	ActualTPS        float64 `json:"actual_tps"`
}

type controlRequest struct {
	Action      string `json:"action"` // play, pause, toggle, step, reset, speed, auto_restart, auto_tps
	Steps       int    `json:"steps,omitempty"`
	TPS         int    `json:"tps,omitempty"`
	AutoRestart *bool  `json:"auto_restart,omitempty"`
	AutoTPS     *bool  `json:"auto_tps,omitempty"`
}

type controlResponse struct {
	Tick             uint64  `json:"tick"`
	Paused           bool    `json:"paused"`
	AutoRestart      bool    `json:"auto_restart"`
	AutoRestartCount int     `json:"auto_restart_count"`
	AutoTPS          bool    `json:"auto_tps"`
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
	maxRuns := flag.Int("max-runs", persistence.DefaultMaxRuns, "Maximum number of recorded runs to keep on disk (oldest pruned on each new run; <0 disables pruning)")
	autoRestart := flag.Bool("auto-restart", defaultAutoRestart, "Automatically diagnose, tweak parameters, and restart on extinction or 3-year single-niche stagnation")
	tps := flag.Int("tps", defaultTargetTPS, "Initial target simulation ticks per second")
	autoTPS := flag.Bool("auto-tps", defaultAutoTPS, "Automatically scale target TPS based on CPU load and temperature")
	autoTPSSync := flag.Bool("auto-tps-sync", defaultAutoTPSSync, "Soft-cap Auto-TPS near the slowest live unpaused peer so all worlds evolve at a balanced pace")
	autoTPSInterval := flag.Duration("auto-tps-interval", defaultAutoTPSInterval, "How often Auto-TPS adjusts target TPS")
	targetCPU := flag.Float64("target-cpu", defaultTargetCPUPct, "Target CPU utilization percentage for Auto-TPS (±10% deadband)")
	maxTemp := flag.Float64("max-temp", defaultMaxTempC, "CPU thermal ceiling in °C for Auto-TPS")
	paused := flag.Bool("paused", false, "Start simulation paused")
	nodeName := flag.String("node-name", defaultNodeName(), "Device identity used for cluster discovery and lineage migration history")
	clusterPort := flag.Int("cluster-port", cluster.DefaultClusterPort, "UDP port for zero-config LAN peer discovery/gossip (0 to disable)")
	peersFlag := flag.String("peers", "", "Optional comma-separated seed peer URLs/host:ports (merged with LAN gossip)")
	migrateEvery := flag.Float64("migrate-every-years", defaultMigrateEveryYears, "Base mean simulated years between hardship-driven migrations (0 to disable)")
	migrateCount := flag.Int("migrate-count", defaultMigrateCount, "Base number of organisms per migration wave")
	flag.Parse()

	initialTPS := clampTPS(*tps)
	httpPort := parseListenPort(*addr)

	cfg, err := experiment.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	engine, err := simulation.New(cfg)
	if err != nil {
		log.Fatalf("failed to initialize simulation: %v", err)
	}
	cleanNode := strings.TrimSpace(*nodeName)
	engine.SetNodeName(cleanNode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	state := &observerState{
		ctx:         ctx,
		nodeName:    cleanNode,
		cfg:         cfg,
		runsDir:     *runsDir,
		maxRuns:     *maxRuns,
		engine:      engine,
		paused:      *paused,
		autoRestart: *autoRestart,
		autoTPS:     *autoTPS,
		targetTPS:   initialTPS,
	}

	var seedPeers []string
	for _, raw := range strings.Split(*peersFlag, ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			seedPeers = append(seedPeers, trimmed)
		}
	}
	state.cluster = cluster.NewNode(cluster.Config{
		NodeName:          cleanNode,
		Environment:       cfg.ExperimentID,
		HTTPPort:          httpPort,
		ClusterPort:       *clusterPort,
		SeedPeers:         seedPeers,
		MigrateEveryYears: *migrateEvery,
		MigrateCount:      *migrateCount,
	}, func() (string, simulation.HardshipMetrics) {
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.cfg.ExperimentID, state.engine.Hardship()
	})
	state.cluster.SetPaceProvider(func() (int, float64, bool) {
		state.mu.Lock()
		defer state.mu.Unlock()
		pace := state.smoothedTPS
		if pace <= 0 {
			pace = state.actualTPS
		}
		return state.targetTPS, pace, state.paused
	})
	if *clusterPort > 0 || len(seedPeers) > 0 {
		go state.cluster.Run(ctx)
	}

	state.startRecorderLocked(nil)
	defer func() {
		state.mu.Lock()
		if state.recorder != nil {
			_ = state.recorder.Close()
		}
		state.mu.Unlock()
	}()

	go runLoop(ctx, state)
	go runAutoTPSLoop(ctx, state, *autoTPSInterval, *targetCPU, *maxTemp, *autoTPSSync)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "node_id": cleanNode})
	})
	mux.HandleFunc("/api/snapshot", state.handleSnapshot)
	mux.HandleFunc("/api/control", state.handleControl)
	mux.HandleFunc("/api/organism", state.handleOrganism)
	mux.HandleFunc("/api/dump", state.handleDump)
	mux.HandleFunc("/api/runs", state.handleRunsList)
	mux.HandleFunc("/api/runs/detail", state.handleRunDetail)
	mux.HandleFunc("/api/cluster", state.handleClusterStatus)
	mux.HandleFunc("/api/cluster/proxy", state.handleClusterProxy)
	mux.HandleFunc("/api/migrate", state.handleMigrateIn)
	mux.HandleFunc("/api/migrate/now", state.handleMigrateNow)

	fileServer := http.FileServer(http.Dir(*webDir))
	mux.Handle("/", noCache(fileServer))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           withCORS(mux),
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
	tempC := 0.0
	if s.hasCPUTemp {
		tempC = s.cpuTempC
	}
	resp := snapshotResponse{
		WorldSnapshot:    s.engine.Snapshot(),
		NodeID:           s.nodeName,
		Paused:           s.paused,
		AutoRestart:      s.autoRestart,
		AutoRestartCount: s.autoRestartCount,
		AutoTPS:          s.autoTPS,
		CPUPct:           s.cpuPct,
		CPUTempC:         tempC,
		ClusterTPSCap:    s.clusterTPSCap,
		ClusterTPSPeer:   s.clusterTPSPeer,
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
		if req.Action != "auto_tps" && req.AutoTPS == nil {
			s.autoTPS = false
		}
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
		eng.SetNodeName(s.nodeName)
		s.engine = eng
		s.startRecorderLocked(nil)
	case "auto_restart":
		if req.AutoRestart != nil {
			s.autoRestart = *req.AutoRestart
		} else {
			s.autoRestart = !s.autoRestart
		}
	case "auto_tps":
		if req.AutoTPS != nil {
			s.autoTPS = *req.AutoTPS
		} else {
			s.autoTPS = !s.autoTPS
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
		AutoTPS:          s.autoTPS,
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

func defaultNodeName() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return "primordial"
	}
	return strings.TrimSuffix(strings.TrimSpace(host), ".local")
}

func parseListenPort(addr string) int {
	_, portStr, err := net.SplitHostPort(addr)
	if err == nil {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			return p
		}
	}
	if strings.HasPrefix(addr, ":") {
		if p, err := strconv.Atoi(strings.TrimPrefix(addr, ":")); err == nil && p > 0 {
			return p
		}
	}
	return 8080
}

func (s *observerState) handleClusterStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.cluster == nil {
		writeJSON(w, http.StatusOK, cluster.StatusSnapshot{Enabled: false, NodeID: s.nodeName})
		return
	}
	writeJSON(w, http.StatusOK, s.cluster.Status())
}

var allowedProxyPaths = map[string]bool{
	"/api/health":      true,
	"/api/snapshot":    true,
	"/api/cluster":     true,
	"/api/runs":        true,
	"/api/runs/detail": true,
}

func validateProxyPath(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.Contains(raw, "..") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return "", false
	}
	if !allowedProxyPaths[u.Path] {
		return "", false
	}
	return u.RequestURI(), true
}

func (s *observerState) handleClusterProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.cluster == nil {
		http.Error(w, "cluster is disabled", http.StatusBadRequest)
		return
	}
	addr := strings.TrimSpace(r.URL.Query().Get("addr"))
	cleanPath, ok := validateProxyPath(r.URL.Query().Get("path"))
	if addr == "" || !ok {
		http.Error(w, "invalid peer addr or disallowed path", http.StatusBadRequest)
		return
	}

	var matchedPeer *cluster.PeerInfo
	for _, p := range s.cluster.Status().Peers {
		if p.Addr == addr {
			cp := p
			matchedPeer = &cp
			break
		}
	}
	if matchedPeer == nil {
		http.Error(w, "peer not found in live cluster", http.StatusNotFound)
		return
	}

	reqCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	targetURL := "http://" + matchedPeer.Addr + cleanPath
	upReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, "bad proxy target", http.StatusBadRequest)
		return
	}
	resp, err := http.DefaultClient.Do(upReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("peer unreachable: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 16<<20))
}

func (s *observerState) handleMigrateIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var batch simulation.MigrationBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, fmt.Sprintf("invalid migration batch: %v", err), http.StatusBadRequest)
		return
	}
	if len(batch.Migrants) == 0 {
		http.Error(w, "empty migration batch", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	res := s.engine.ImportMigrants(batch)
	if res.Imported > 0 && s.recorder != nil {
		nicheCounts := map[string]int{}
		for _, m := range batch.Migrants {
			if m.Niche != "" {
				nicheCounts[m.Niche]++
			}
		}
		_ = s.recorder.RecordEvent(s.engine, "migration_in", map[string]any{
			"source_device":      batch.SourceDevice,
			"source_environment": batch.SourceEnvironment,
			"source_tick":        batch.SourceTick,
			"source_hardship":    batch.Hardship,
			"imported":           res.Imported,
			"lineage_ids":        res.LineageIDs,
			"niches":             nicheCounts,
		})
	}
	s.mu.Unlock()

	if res.Imported > 0 && s.cluster != nil {
		s.cluster.RecordEvent("in", batch.SourceDevice, batch.SourceEnvironment, res.Imported, batch.Hardship, res.ReceiverTick)
		log.Printf("Migration IN: %d organisms arrived from %s (%s) -> lineages %v",
			res.Imported, batch.SourceDevice, batch.SourceEnvironment, res.LineageIDs)
	}
	writeJSON(w, http.StatusOK, res)
}

type migrateNowRequest struct {
	Count  int    `json:"count,omitempty"`
	Target string `json:"target,omitempty"` // Optional peer node_id or addr
}

func (s *observerState) handleMigrateNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.cluster == nil {
		http.Error(w, "cluster is disabled", http.StatusBadRequest)
		return
	}
	var req migrateNowRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Count <= 0 {
		req.Count = s.cluster.Status().MigrateCount
	}
	if !s.cluster.TryBeginMigration() {
		http.Error(w, "migration already in flight", http.StatusConflict)
		return
	}
	s.mu.Lock()
	h := s.engine.Hardship()
	s.mu.Unlock()

	sent, peer, res, err := s.runEmigration(req.Count, h, req.Target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sent":               sent,
		"target_device":      peer.NodeID,
		"target_addr":        peer.Addr,
		"target_environment": res.ReceiverEnv,
		"receiver_lineages":  res.LineageIDs,
		"hardship":           h.Hardship,
	})
}

func (s *observerState) runEmigration(count int, h simulation.HardshipMetrics, preferredTarget string) (int, cluster.PeerInfo, simulation.MigrationImportResult, error) {
	var tick uint64
	succeeded := false
	defer func() {
		s.cluster.EndMigration(tick, succeeded)
	}()

	s.mu.Lock()
	tick = s.engine.Tick()
	selfEnv := s.cfg.ExperimentID
	batch, orgIDs := s.engine.SelectMigrants(count, 0, 0)
	s.mu.Unlock()

	if len(batch.Migrants) == 0 {
		return 0, cluster.PeerInfo{}, simulation.MigrationImportResult{}, fmt.Errorf("no eligible migrants (pop too small)")
	}

	targets := s.cluster.RankedTargets(selfEnv)
	if preferredTarget != "" {
		var filtered []cluster.PeerInfo
		for _, p := range targets {
			if p.NodeID == preferredTarget || p.Addr == preferredTarget {
				filtered = append(filtered, p)
			}
		}
		if len(filtered) > 0 {
			targets = filtered
		}
	}
	if len(targets) == 0 {
		return 0, cluster.PeerInfo{}, simulation.MigrationImportResult{}, fmt.Errorf("no live peers discovered")
	}

	var lastErr error
	for _, peer := range targets {
		res, err := s.cluster.SendBatch(s.ctx, peer, batch)
		if err != nil {
			lastErr = err
			log.Printf("Migration attempt to %s (%s) failed: %v", peer.NodeID, peer.Addr, err)
			continue
		}
		if res.Imported <= 0 {
			lastErr = fmt.Errorf("peer %s skipped all migrants", peer.NodeID)
			continue
		}

		// Peer ACKed import: commit emigration (remove exported organisms from sender).
		s.mu.Lock()
		removed := s.engine.CommitEmigration(orgIDs)
		if s.recorder != nil {
			nicheCounts := map[string]int{}
			for _, m := range batch.Migrants {
				if m.Niche != "" {
					nicheCounts[m.Niche]++
				}
			}
			_ = s.recorder.RecordEvent(s.engine, "migration_out", map[string]any{
				"target_device":      res.ReceiverDevice,
				"target_environment": res.ReceiverEnv,
				"sent":               res.Imported,
				"removed":            removed,
				"hardship":           h.Hardship,
				"hunger":             h.Hunger,
				"scarcity":           h.Scarcity,
				"chill":              h.Chill,
				"niches":             nicheCounts,
			})
		}
		s.mu.Unlock()

		s.cluster.RecordEvent("out", res.ReceiverDevice, res.ReceiverEnv, res.Imported, h.Hardship, tick)
		log.Printf("Migration OUT: %d organisms emigrated to %s (%s) [hardship=%.2f hunger=%.2f scarcity=%.2f chill=%.2f]",
			res.Imported, res.ReceiverDevice, res.ReceiverEnv, h.Hardship, h.Hunger, h.Scarcity, h.Chill)
		succeeded = true
		return res.Imported, peer, res, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("migration failed")
	}
	return 0, cluster.PeerInfo{}, simulation.MigrationImportResult{}, lastErr
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		next.ServeHTTP(w, r)
	})
}
