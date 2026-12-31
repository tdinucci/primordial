package main

import (
	"context"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAutoTPS          = true
	defaultAutoTPSInterval  = 60 * time.Second
	defaultTargetCPUPct     = 65.0
	defaultMaxTempC         = 68.0
	autoTPSDeadbandPct      = 10.0
	autoTPSThermalHoldDelta = 5.0
	autoTPSStepUpFrac       = 0.20
	autoTPSStepDownFrac     = 0.15
	autoTPSThermalDownFrac  = 0.18
	autoTPSDisplayPollEvery = 5 * time.Second
)

type cpuTimes struct {
	busy  uint64
	total uint64
	valid bool
}

func readCPUTimes() cpuTimes {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return cpuTimes{}
		}
		var vals []uint64
		for _, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				break
			}
			vals = append(vals, v)
		}
		if len(vals) < 4 {
			return cpuTimes{}
		}
		var total uint64
		for _, v := range vals {
			total += v
		}
		idle := vals[3]
		if len(vals) >= 5 {
			idle += vals[4] // iowait
		}
		if total <= idle {
			return cpuTimes{busy: 0, total: total, valid: true}
		}
		return cpuTimes{busy: total - idle, total: total, valid: true}
	}
	return cpuTimes{}
}

func cpuUsagePercent(prev, cur cpuTimes) (float64, bool) {
	if !prev.valid || !cur.valid || cur.total <= prev.total {
		return 0, false
	}
	dt := cur.total - prev.total
	var db uint64
	if cur.busy > prev.busy {
		db = cur.busy - prev.busy
	}
	pct := 100.0 * float64(db) / float64(dt)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct, true
}

func readCPUTempC() (float64, bool) {
	// Prefer explicit CPU thermal zones, falling back to thermal_zone0 (standard on Raspberry Pi).
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	var fallbackTemp float64
	hasFallback := false
	for _, z := range zones {
		rawTemp, err := os.ReadFile(filepath.Join(z, "temp"))
		if err != nil {
			continue
		}
		milli, err := strconv.ParseFloat(strings.TrimSpace(string(rawTemp)), 64)
		if err != nil || milli <= 0 {
			continue
		}
		tempC := milli / 1000.0
		if tempC < 5 || tempC > 130 {
			continue
		}
		rawType, _ := os.ReadFile(filepath.Join(z, "type"))
		tname := strings.ToLower(strings.TrimSpace(string(rawType)))
		if tname == "cpu-thermal" || strings.Contains(tname, "x86_pkg") || strings.Contains(tname, "cpu") {
			return tempC, true
		}
		if !hasFallback || strings.HasSuffix(z, "thermal_zone0") {
			fallbackTemp = tempC
			hasFallback = true
		}
	}
	return fallbackTemp, hasFallback
}

// computeNextTPS decides the next target TPS from measured CPU utilization, SoC temperature,
// and actual achieved TPS using a smooth deadband + thermal ceiling.
func computeNextTPS(
	curTarget int,
	actualTPS float64,
	cpuPct float64,
	tempC float64,
	hasTemp bool,
	targetCPU float64,
	maxTempC float64,
) (int, string) {
	curTarget = clampTPS(curTarget)
	if targetCPU <= 0 {
		targetCPU = defaultTargetCPUPct
	}
	if maxTempC <= 0 {
		maxTempC = defaultMaxTempC
	}

	// 1. Hard thermal ceiling takes top priority.
	if hasTemp && tempC >= maxTempC {
		next := int(math.Floor(float64(curTarget) * (1.0 - autoTPSThermalDownFrac)))
		if next >= curTarget && curTarget > minTargetTPS {
			next = curTarget - 1
		}
		return clampTPS(next), "thermal_high"
	}

	// 2. Step down if CPU exceeds upper deadband OR the engine cannot keep up with current target.
	hiBand := targetCPU + autoTPSDeadbandPct
	loBand := math.Max(10.0, targetCPU-autoTPSDeadbandPct)
	saturated := curTarget > minTargetTPS && actualTPS > 0 && actualTPS < float64(curTarget)*0.85

	if cpuPct > hiBand || saturated {
		next := int(math.Floor(float64(curTarget) * (1.0 - autoTPSStepDownFrac)))
		if saturated {
			// Pull target closer to sustainable actualTPS so /api/snapshot never stalls.
			capNearActual := int(math.Round(actualTPS * 1.05))
			if capNearActual < next {
				floorStep := int(math.Floor(float64(curTarget) * 0.75))
				next = max(capNearActual, floorStep)
			}
		}
		if next >= curTarget && curTarget > minTargetTPS {
			next = curTarget - 1
		}
		reason := "cpu_high"
		if saturated && cpuPct <= hiBand {
			reason = "tps_saturated"
		}
		return clampTPS(next), reason
	}

	// 3. Thermal hold zone (within 5°C of maxTempC): do not ramp up further.
	if hasTemp && tempC >= maxTempC-autoTPSThermalHoldDelta {
		return curTarget, "thermal_hold"
	}

	// 4. Ramp up smoothly when CPU has headroom and simulation is cleanly keeping pace.
	keepingPace := curTarget == minTargetTPS || actualTPS >= float64(curTarget)*0.92
	if cpuPct < loBand && keepingPace {
		step := max(1, int(math.Round(float64(curTarget)*autoTPSStepUpFrac)))
		return clampTPS(curTarget + step), "cpu_headroom"
	}

	return curTarget, "in_band"
}

func runAutoTPSLoop(ctx context.Context, s *observerState, interval time.Duration, targetCPU, maxTempC float64) {
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	pollEvery := autoTPSDisplayPollEvery
	if pollEvery > interval {
		pollEvery = interval
	}

	prevDisp := readCPUTimes()
	prevAdj := prevDisp
	lastAdjust := time.Now()

	// Seed initial temperature immediately for UI display.
	if tempC, ok := readCPUTempC(); ok {
		s.mu.Lock()
		s.cpuTempC = tempC
		s.hasCPUTemp = true
		s.mu.Unlock()
	}

	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cur := readCPUTimes()
			dispCPU, hasDispCPU := cpuUsagePercent(prevDisp, cur)
			prevDisp = cur
			tempC, hasTemp := readCPUTempC()

			s.mu.Lock()
			if hasDispCPU {
				s.cpuPct = dispCPU
			}
			if hasTemp {
				s.cpuTempC = tempC
				s.hasCPUTemp = true
			}
			paused := s.paused
			enabled := s.autoTPS
			curTarget := s.targetTPS
			actual := s.actualTPS
			s.mu.Unlock()

			if now.Sub(lastAdjust) < interval {
				continue
			}
			windowCPU, hasWindowCPU := cpuUsagePercent(prevAdj, cur)
			prevAdj = cur
			lastAdjust = now

			if !enabled || paused || !hasWindowCPU {
				continue
			}

			nextTarget, reason := computeNextTPS(curTarget, actual, windowCPU, tempC, hasTemp, targetCPU, maxTempC)
			if nextTarget != curTarget {
				s.mu.Lock()
				// Re-check autoTPS and targetTPS in case the user manually adjusted mid-tick.
				if s.autoTPS && !s.paused && s.targetTPS == curTarget {
					s.targetTPS = nextTarget
					log.Printf("Auto-TPS: %d -> %d (%s | cpu=%.1f%% temp=%.1fC actual=%.1f)",
						curTarget, nextTarget, reason, windowCPU, tempC, actual)
				}
				s.mu.Unlock()
			}
		}
	}
}
