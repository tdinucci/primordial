package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/tdinucci/primordial/internal/cluster"
	"github.com/tdinucci/primordial/internal/simulation"
)

func TestValidateProxyPath(t *testing.T) {
	valid := []string{
		"/api/health",
		"/api/snapshot",
		"/api/cluster",
		"/api/runs",
		"/api/runs/detail?id=exp-001&max_points=400",
	}
	for _, p := range valid {
		if _, ok := validateProxyPath(p); !ok {
			t.Fatalf("expected valid proxy path %q", p)
		}
	}

	invalid := []string{
		"",
		"/",
		"/api/control",
		"/api/migrate",
		"/api/migrate/now",
		"/api/dump",
		"http://evil.example/api/snapshot",
		"//evil.example/api/snapshot",
		"/api/runs/../../etc/passwd",
		"api/snapshot",
	}
	for _, p := range invalid {
		if _, ok := validateProxyPath(p); ok {
			t.Fatalf("expected disallowed proxy path %q", p)
		}
	}
}

func TestWithCORS(t *testing.T) {
	h := withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
	}))

	// Preflight OPTIONS
	req := httptest.NewRequest(http.MethodOptions, "/api/snapshot", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for OPTIONS, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("expected ACAO=*, got %q", got)
	}

	// Normal GET
	req2 := httptest.NewRequest(http.MethodGet, "/api/snapshot", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected 200 + ACAO=*, got %d / %q", rec2.Code, rec2.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestHandleClusterProxy(t *testing.T) {
	// Fake peer server
	peerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "node_id": "pi-test"})
			return
		}
		http.NotFound(w, r)
	}))
	defer peerSrv.Close()

	u, err := url.Parse(peerSrv.URL)
	if err != nil {
		t.Fatal(err)
	}

	node := cluster.NewNode(cluster.Config{
		NodeName:    "local",
		Environment: "exp-001",
		HTTPPort:    8080,
		ClusterPort: 0,
		SeedPeers:   []string{u.Host},
	}, func() (string, simulation.HardshipMetrics) {
		return "exp-001", simulation.HardshipMetrics{}
	})
	st := &observerState{nodeName: "local", cluster: node}

	// Allowed peer + path succeeds
	req := httptest.NewRequest(http.MethodGet, "/api/cluster/proxy?addr="+url.QueryEscape(u.Host)+"&path=/api/health", nil)
	rec := httptest.NewRecorder()
	st.handleClusterProxy(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Unknown peer is rejected (404)
	reqBadPeer := httptest.NewRequest(http.MethodGet, "/api/cluster/proxy?addr=127.0.0.1:1&path=/api/health", nil)
	recBadPeer := httptest.NewRecorder()
	st.handleClusterProxy(recBadPeer, reqBadPeer)
	if recBadPeer.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown peer, got %d", recBadPeer.Code)
	}

	// Disallowed mutating path is rejected (400)
	reqBadPath := httptest.NewRequest(http.MethodGet, "/api/cluster/proxy?addr="+url.QueryEscape(u.Host)+"&path=/api/control", nil)
	recBadPath := httptest.NewRecorder()
	st.handleClusterProxy(recBadPath, reqBadPath)
	if recBadPath.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for disallowed path, got %d", recBadPath.Code)
	}
}
