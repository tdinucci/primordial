package main

import "testing"

func TestComputeNextTPS(t *testing.T) {
	// 1. Cool & underloaded (30% CPU, 35C, hitting target 10 TPS) -> ramps up ~20% to 12.
	next, reason := computeNextTPS(10, 10.0, 30.0, 35.0, true, 65.0, 68.0)
	if next <= 10 || reason != "cpu_headroom" {
		t.Fatalf("expected ramp up on cool/underloaded node, got next=%d reason=%q", next, reason)
	}

	// 2. Inside target deadband (62% CPU, 45C) -> holds steady.
	next, reason = computeNextTPS(20, 20.0, 62.0, 45.0, true, 65.0, 68.0)
	if next != 20 || reason != "in_band" {
		t.Fatalf("expected hold inside deadband, got next=%d reason=%q", next, reason)
	}

	// 3. High CPU (85% CPU, 55C) -> steps down.
	next, reason = computeNextTPS(30, 29.0, 85.0, 55.0, true, 65.0, 68.0)
	if next >= 30 || reason != "cpu_high" {
		t.Fatalf("expected step down on high CPU, got next=%d reason=%q", next, reason)
	}

	// 4. Saturated actualTPS (target 20, actual 11, CPU 55%) -> steps down toward sustainable TPS.
	next, reason = computeNextTPS(20, 11.0, 55.0, 42.0, true, 65.0, 68.0)
	if next >= 20 || reason != "tps_saturated" {
		t.Fatalf("expected step down when actualTPS lags targetTPS, got next=%d reason=%q", next, reason)
	}

	// 5. Thermal hold zone (65C with 68C cap, even at 30% CPU) -> holds steady (does not ramp up).
	next, reason = computeNextTPS(20, 20.0, 30.0, 65.0, true, 65.0, 68.0)
	if next != 20 || reason != "thermal_hold" {
		t.Fatalf("expected thermal hold near ceiling, got next=%d reason=%q", next, reason)
	}

	// 6. Over thermal ceiling (70C >= 68C, even at 40% CPU) -> steps down immediately.
	next, reason = computeNextTPS(20, 20.0, 40.0, 70.0, true, 65.0, 68.0)
	if next >= 20 || reason != "thermal_high" {
		t.Fatalf("expected thermal throttle above maxTempC, got next=%d reason=%q", next, reason)
	}

	// 7. Low TPS (target=3, actual=2.95 or slight jitter 2.5): never gets trapped in a 2<->3 quantization loop.
	next, reason = computeNextTPS(3, 2.95, 5.0, 28.0, true, 65.0, 68.0)
	if next <= 3 || reason != "cpu_headroom" {
		t.Fatalf("expected low-TPS node with ample headroom to ramp 3->4, got next=%d reason=%q", next, reason)
	}
	next, reason = computeNextTPS(3, 2.5, 5.0, 28.0, true, 65.0, 68.0)
	if next < 3 {
		t.Fatalf("expected minor 0.5 TPS jitter at target=3 not to trigger tps_saturated, got next=%d reason=%q", next, reason)
	}
}

func TestApplyClusterTPSCap(t *testing.T) {
	// 1. Fast node (wanting 240 TPS) is capped near slowest peer (~58 TPS -> 67 TPS).
	next, capTPS, reason := applyClusterTPSCap(240, "cpu_headroom", 58.0, true)
	if next != 67 || capTPS != 67 || reason != "cluster_sync" {
		t.Fatalf("expected cluster sync cap at 67, got next=%d cap=%d reason=%q", next, capTPS, reason)
	}

	// 2. Equal nodes ramping up together at 10 TPS -> cap is 12 (+15%), so 10 -> 12 succeeds without ratchet-down.
	next, capTPS, reason = applyClusterTPSCap(12, "cpu_headroom", 10.0, true)
	if next != 12 || capTPS != 12 || reason != "cpu_headroom" {
		t.Fatalf("expected synced peers to ramp 10->12 cleanly, got next=%d cap=%d reason=%q", next, capTPS, reason)
	}

	// 3. Low TPS (5 TPS) still gets at least +1 headroom (6 TPS) so nodes never deadlock.
	next, capTPS, reason = applyClusterTPSCap(6, "cpu_headroom", 5.0, true)
	if next != 6 || capTPS != 6 || reason != "cpu_headroom" {
		t.Fatalf("expected +1 floor at low TPS, got next=%d cap=%d reason=%q", next, capTPS, reason)
	}

	// 4. Solo node (no peers) has no cap.
	next, capTPS, reason = applyClusterTPSCap(120, "cpu_headroom", 0, false)
	if next != 120 || capTPS != 0 || reason != "cpu_headroom" {
		t.Fatalf("expected uncapped solo node, got next=%d cap=%d reason=%q", next, capTPS, reason)
	}
}
