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
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

type observerState struct {
	mu        sync.Mutex
	cfg       experiment.Config
	engine    *simulation.Engine
	paused    bool
	targetTPS int
	actualTPS float64
}

type snapshotResponse struct {
	simulation.WorldSnapshot
	Paused    bool    `json:"paused"`
	TargetTPS int     `json:"target_tps"`
	ActualTPS float64 `json:"actual_tps"`
}

type controlRequest struct {
	Action string `json:"action"` // play, pause, toggle, step, reset, speed
	Steps  int    `json:"steps,omitempty"`
	TPS    int    `json:"tps,omitempty"`
}

type controlResponse struct {
	Tick      uint64  `json:"tick"`
	Paused    bool    `json:"paused"`
	TargetTPS int     `json:"target_tps"`
	ActualTPS float64 `json:"actual_tps"`
}

func main() {
	configPath := flag.String("config", "configs/baseline.json", "Path to experiment JSON config")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "Directory containing static web UI files")
	tps := flag.Int("tps", 30, "Initial target simulation ticks per second")
	paused := flag.Bool("paused", false, "Start simulation paused")
	flag.Parse()

	if *tps < 1 {
		*tps = 1
	}
	if *tps > 240 {
		*tps = 240
	}

	cfg, err := experiment.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	engine, err := simulation.New(cfg)
	if err != nil {
		log.Fatalf("failed to initialize simulation: %v", err)
	}

	state := &observerState{
		cfg:       cfg,
		engine:    engine,
		paused:    *paused,
		targetTPS: *tps,
	}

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

	fileServer := http.FileServer(http.Dir(*webDir))
	mux.Handle("/", noCache(fileServer))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("Primordial observer listening on http://localhost%s (experiment=%s seed=%d)", *addr, cfg.ExperimentID, cfg.Seed)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func runLoop(ctx context.Context, s *observerState) {
	const frameInterval = 20 * time.Millisecond // 50 Hz scheduler wakeups
	ticker := time.NewTicker(frameInterval)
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
			if dt > 0.25 {
				dt = 0.25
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
			if steps > 12 {
				steps = 12
				accum = 0
			} else {
				accum -= float64(steps)
			}

			for i := 0; i < steps; i++ {
				s.engine.Step()
			}
			ticksInWindow += steps

			if elapsed := now.Sub(rateWindowStart).Seconds(); elapsed >= 0.5 {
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
		WorldSnapshot: s.engine.Snapshot(),
		Paused:        s.paused,
		TargetTPS:     s.targetTPS,
		ActualTPS:     s.actualTPS,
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
		tps := req.TPS
		if tps < 1 {
			tps = 1
		}
		if tps > 240 {
			tps = 240
		}
		s.targetTPS = tps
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
		if steps > 500 {
			steps = 500
		}
		for i := 0; i < steps; i++ {
			s.engine.Step()
		}
	case "reset":
		eng, err := simulation.New(s.cfg)
		if err != nil {
			http.Error(w, fmt.Sprintf("reset failed: %v", err), http.StatusInternalServerError)
			return
		}
		s.engine = eng
	case "speed", "":
		// TPS already updated above.
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, controlResponse{
		Tick:      s.engine.Tick(),
		Paused:    s.paused,
		TargetTPS: s.targetTPS,
		ActualTPS: s.actualTPS,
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
