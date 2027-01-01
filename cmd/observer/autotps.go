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
	defaultAutoTPSSync      = true
	defaultAutoTPSInterval  = 60 * time.Second
	defaultTargetCPUPct     = 65.0
	defaultMaxTempC         = 68.0
	autoTPSDeadbandPct      = 10.0
	autoTPSThermalHoldDelta = 5.0
	autoTPSStepUpFrac       = 0.20
	autoTPSStepDownFrac     = 0.15
	autoTPSThermalDownFrac  = 0.18
	autoTPSClusterSlack     = 1.15 // Allow up to +15% above slowest unpaused peer so synced nodes can ramp together
	autoTPSDisplayPollEvery = 5 * time.Second
	autoTPSSmoothAlpha      = 0.40 // EMA blend for 5s tick-rate samples (~12-15s smooth gossip TPS)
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
	// Prefer explicit CPU thermal zones, falling back to thermal_zone0 (standard on Linux thermal sysfs).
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
	saturated := curTarget > minTargetTPS && actualTPS > 0 &&
		actualTPS < float64(curTarget)*0.85 &&
		(float64(curTarget)-actualTPS) >= 0.75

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
	keepingPace := curTarget == minTargetTPS || actualTPS >= float64(curTarget)*0.90
	if cpuPct < loBand && keepingPace {
		step := max(1, int(math.Round(float64(curTarget)*autoTPSStepUpFrac)))
		return clampTPS(curTarget + step), "cpu_headroom"
	}

	return curTarget, "in_band"
}

// applyClusterTPSCap applies a peer-to-peer soft ceiling derived from the slowest live unpaused peer.
// Using +15% slack (and at least +1 TPS) avoids ratchet-down feedback loops while keeping all
// nodes evolving at a balanced pace regardless of hardware differences.
func applyClusterTPSCap(localNext int, localReason string, slowestPeerPace float64, hasPeer bool) (next int, capTPS int, reason string) {
	localNext = clampTPS(localNext)
	if !hasPeer || slowestPeerPace <= 0 {
		return localNext, 0, localReason
	}
	capTPS = clampTPS(max(int(math.Round(slowestPeerPace*autoTPSClusterSlack)), int(math.Floor(slowestPeerPace))+1))
	if localNext > capTPS {
		return capTPS, capTPS, "cluster_sync"
	}
	return localNext, capTPS, localReason
}

func runAutoTPSLoop(ctx context.Context, s *observerState, interval time.Duration, targetCPU, maxTempC float64, syncCluster bool) {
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
	lastPollTime := lastAdjust

	s.mu.Lock()
	prevPollTick := s.engine.Tick()
	prevAdjTick := prevPollTick
	s.mu.Unlock()
	pausedDuringWindow := false
	pausedPrevPoll := false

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

			var slowestPace float64
			var slowestPeer string
			var hasSlowest bool
			if syncCluster && s.cluster != nil {
				slowestPace, slowestPeer, hasSlowest = s.cluster.SlowestPeerPace()
			}
			var liveCap int
			if hasSlowest {
				_, liveCap, _ = applyClusterTPSCap(maxTargetTPS, "", slowestPace, true)
			}

			s.mu.Lock()
			if hasDispCPU {
				s.cpuPct = dispCPU
			}
			if hasTemp {
				s.cpuTempC = tempC
				s.hasCPUTemp = true
			}
			s.clusterTPSCap = liveCap
			if hasSlowest {
				s.clusterTPSPeer = slowestPeer
			} else {
				s.clusterTPSPeer = ""
			}
			paused := s.paused
			enabled := s.autoTPS
			curTarget := s.targetTPS
			curTick := s.engine.Tick()

			// Compute smooth 5-second rolling TPS (eliminates 0.5s integer quantization & brief I/O dips).
			pollDt := now.Sub(lastPollTime).Seconds()
			if paused || pausedPrevPoll || curTick < prevPollTick || pollDt <= 0 {
				if paused {
					s.smoothedTPS = 0
					pausedDuringWindow = true
				}
				if curTick < prevPollTick {
					// Reset/auto-restart occurred during this window.
					pausedDuringWindow = true
				}
			} else if pollDt >= 1.0 {
				pollTPS := float64(curTick-prevPollTick) / pollDt
				if s.smoothedTPS <= 0 {
					s.smoothedTPS = pollTPS
				} else {
					s.smoothedTPS = s.smoothedTPS*(1.0-autoTPSSmoothAlpha) + pollTPS*autoTPSSmoothAlpha
				}
			}
			prevPollTick = curTick
			lastPollTime = now
			pausedPrevPoll = paused
			smoothed := s.smoothedTPS
			s.mu.Unlock()

			if now.Sub(lastAdjust) < interval {
				continue
			}
			adjDt := now.Sub(lastAdjust).Seconds()
			windowCPU, hasWindowCPU := cpuUsagePercent(prevAdj, cur)
			prevAdj = cur
			lastAdjust = now

			var windowActualTPS float64
			if !pausedDuringWindow && curTick >= prevAdjTick && adjDt > 0 {
				windowActualTPS = float64(curTick-prevAdjTick) / adjDt
			} else {
				windowActualTPS = smoothed
			}
			prevAdjTick = curTick
			wasPausedOrReset := pausedDuringWindow
			pausedDuringWindow = false

			if !enabled || paused {
				continue
			}

			nextTarget := curTarget
			reason := "in_band"
			if hasWindowCPU && !wasPausedOrReset {
				nextTarget, reason = computeNextTPS(curTarget, windowActualTPS, windowCPU, tempC, hasTemp, targetCPU, maxTempC)
			}
			if syncCluster && hasSlowest {
				nextTarget, _, reason = applyClusterTPSCap(nextTarget, reason, slowestPace, true)
			}
			if nextTarget != curTarget {
				s.mu.Lock()
				// Re-check autoTPS and targetTPS in case the user manually adjusted mid-tick.
				if s.autoTPS && !s.paused && s.targetTPS == curTarget {
					s.targetTPS = nextTarget
					if reason == "cluster_sync" {
						log.Printf("Auto-TPS: %d -> %d (cluster_sync peer=%s@%.1f | cpu=%.1f%% temp=%.1fC actual=%.1f)",
							curTarget, nextTarget, slowestPeer, slowestPace, windowCPU, tempC, windowActualTPS)
					} else {
						log.Printf("Auto-TPS: %d -> %d (%s | cpu=%.1f%% temp=%.1fC actual=%.1f)",
							curTarget, nextTarget, reason, windowCPU, tempC, windowActualTPS)
					}
				}
				s.mu.Unlock()
			}
		}
	}
}
