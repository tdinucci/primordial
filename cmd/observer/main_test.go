package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/persistence"
	"github.com/tdinucci/primordial/internal/simulation"
)

func TestObserverRunsAndDumpEndpoints(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 80
	cfg.Population.InitialSize = 30
	cfg.Population.MaximumSize = 80

	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	runsDir := t.TempDir()
	state := &observerState{
		cfg:       cfg,
		runsDir:   runsDir,
		engine:    eng,
		targetTPS: defaultTargetTPS,
	}
	state.startRecorderLocked(nil)
	defer func() {
		if state.recorder != nil {
			_ = state.recorder.Close()
		}
	}()

	// Step a few ticks and trigger a manual dump.
	state.mu.Lock()
	for i := 0; i < 5; i++ {
		state.stepEngineLocked()
	}
	state.mu.Unlock()

	dumpReq := httptest.NewRequest(http.MethodPost, "/api/dump", nil)
	dumpRec := httptest.NewRecorder()
	state.handleDump(dumpRec, dumpReq)
	if dumpRec.Code != http.StatusOK {
		t.Fatalf("POST /api/dump status=%d body=%s", dumpRec.Code, dumpRec.Body.String())
	}

	// List recorded runs via GET /api/runs.
	listReq := httptest.NewRequest(http.MethodGet, "/api/runs", nil)
	listRec := httptest.NewRecorder()
	state.handleRunsList(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/runs status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listPayload struct {
		Runs []persistence.RunSummary `json:"runs"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listPayload); err != nil {
		t.Fatalf("decode /api/runs: %v", err)
	}
	if len(listPayload.Runs) != 1 || listPayload.Runs[0].Status != "running" {
		t.Fatalf("unexpected /api/runs payload: %+v", listPayload.Runs)
	}

	// Fetch run detail via GET /api/runs/detail?id=...
	runID := listPayload.Runs[0].ID
	detReq := httptest.NewRequest(http.MethodGet, "/api/runs/detail?id="+runID, nil)
	detRec := httptest.NewRecorder()
	state.handleRunDetail(detRec, detReq)
	if detRec.Code != http.StatusOK {
		t.Fatalf("GET /api/runs/detail status=%d body=%s", detRec.Code, detRec.Body.String())
	}
	var detail persistence.RunDetail
	if err := json.Unmarshal(detRec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode /api/runs/detail: %v", err)
	}
	if detail.Summary.Seed != cfg.Seed || len(detail.Checkpoints) != 1 || len(detail.Telemetry) < 2 {
		t.Fatalf("unexpected /api/runs/detail: seed=%d ckpts=%d rows=%d",
			detail.Summary.Seed, len(detail.Checkpoints), len(detail.Telemetry))
	}

	// Verify zoomed range query (from_tick / to_tick) succeeds cleanly.
	zoomReq := httptest.NewRequest(http.MethodGet, "/api/runs/detail?id="+runID+"&from_tick=0&to_tick=5", nil)
	zoomRec := httptest.NewRecorder()
	state.handleRunDetail(zoomRec, zoomReq)
	if zoomRec.Code != http.StatusOK {
		t.Fatalf("GET /api/runs/detail zoomed status=%d body=%s", zoomRec.Code, zoomRec.Body.String())
	}
}

func TestObserverAutoRestartOnExtinction(t *testing.T) {
	cfg := experiment.DefaultConfig()
	cfg.World.Width = 100
	cfg.World.Height = 80
	cfg.World.FoodDensity = 0.0
	cfg.Population.InitialSize = 10
	cfg.Population.InitialEnergy = 1.0 // Starves within a few ticks

	eng, err := simulation.New(cfg)
	if err != nil {
		t.Fatalf("simulation.New failed: %v", err)
	}

	runsDir := t.TempDir()
	state := &observerState{
		cfg:         cfg,
		runsDir:     runsDir,
		engine:      eng,
		autoRestart: true,
		targetTPS:   defaultTargetTPS,
	}
	state.startRecorderLocked(nil)
	defer func() {
		if state.recorder != nil {
			_ = state.recorder.Close()
		}
	}()

	// Step until extinction triggers an automatic restart with tweaked config.
	state.mu.Lock()
	for i := 0; i < 40 && state.autoRestartCount == 0; i++ {
		state.stepEngineLocked()
	}
	state.mu.Unlock()

	if state.autoRestartCount != 1 {
		t.Fatalf("expected 1 auto-restart after extinction, got %d", state.autoRestartCount)
	}
	if state.cfg.Seed != cfg.Seed+1 {
		t.Fatalf("expected incremented seed %d, got %d", cfg.Seed+1, state.cfg.Seed)
	}

	runs, err := persistence.ListRuns(runsDir, state.activeRunDir())
	if err != nil {
		t.Fatalf("ListRuns failed: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs (extinct + auto-restarted), got %d", len(runs))
	}

	// Verify the new run recorded AutoTweak metadata linking back to the extinct run.
	detail, err := persistence.LoadRunDetail(runsDir, runs[0].ID, state.activeRunDir(), 200, 0, 0)
	if err != nil {
		t.Fatalf("LoadRunDetail failed: %v", err)
	}
	if detail.Meta.AutoTweak == nil || detail.Meta.AutoTweak.Trigger != persistence.TriggerExtinction {
		t.Fatalf("expected AutoTweak metadata with trigger=extinction, got %+v", detail.Meta.AutoTweak)
	}
	if detail.Meta.AutoTweak.ParentRunID != runs[1].ID {
		t.Fatalf("expected parent_run_id=%q, got %q", runs[1].ID, detail.Meta.AutoTweak.ParentRunID)
	}

	// Verify /api/control can toggle auto_restart off.
	ctrlReq := httptest.NewRequest(http.MethodPost, "/api/control", strings.NewReader(`{"action":"auto_restart"}`))
	ctrlRec := httptest.NewRecorder()
	state.handleControl(ctrlRec, ctrlReq)
	if ctrlRec.Code != http.StatusOK {
		t.Fatalf("POST /api/control auto_restart status=%d body=%s", ctrlRec.Code, ctrlRec.Body.String())
	}
	var ctrlResp controlResponse
	if err := json.Unmarshal(ctrlRec.Body.Bytes(), &ctrlResp); err != nil {
		t.Fatalf("decode controlResponse: %v", err)
	}
	if ctrlResp.AutoRestart {
		t.Fatalf("expected auto_restart toggled false")
	}
}
