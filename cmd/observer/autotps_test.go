package main

import "testing"

func TestComputeNextTPS(t *testing.T) {
	// 1. Cool & underloaded (30% CPU, 35C, hitting target 10 TPS) -> ramps up ~20% to 12.
	next, reason := computeNextTPS(10, 10.0, 30.0, 35.0, true, 65.0, 68.0)
	if next <= 10 || reason != "cpu_headroom" {
		t.Fatalf("expected ramp up on cool/underloaded Pi, got next=%d reason=%q", next, reason)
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
}
