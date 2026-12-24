package world

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Verifies the toroidal spatial hash grid returns identical nearest-food results to a brute-force scan.
func TestSpatialGridMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(99, 101))
	w := New(100, 100, 0.15, 25, 0.01, rng)

	const maxRange = 20.0
	for _, q := range [][2]float64{{1, 1}, {99, 99}, {50, 50}, {0.5, 50}, {99.5, 0.5}} {
		gotIdx, _, _, gotDist, gotCount := w.NearestFood(q[0], q[1], maxRange)

		wantIdx := -1
		wantDistSq := maxRange * maxRange
		wantCount := 0
		for i, f := range w.Foods {
			dx, dy := w.Delta(q[0], q[1], f.X, f.Y)
			d2 := dx*dx + dy*dy
			if d2 <= maxRange*maxRange {
				wantCount++
				if d2 < wantDistSq || (d2 == wantDistSq && (wantIdx < 0 || f.ID < w.Foods[wantIdx].ID)) {
					wantDistSq = d2
					wantIdx = i
				}
			}
		}

		if gotIdx != wantIdx || gotCount != wantCount {
			t.Fatalf("query %v: got (idx=%d, count=%d), want (idx=%d, count=%d)",
				q, gotIdx, gotCount, wantIdx, wantCount)
		}
		if gotIdx >= 0 && math.Abs(gotDist-math.Sqrt(wantDistSq)) > 1e-12 {
			t.Fatalf("query %v: got dist=%v, want %v", q, gotDist, math.Sqrt(wantDistSq))
		}
	}
}

// Verifies line-of-sight blocking by terrain obstacles and scent trail deposit/sensing/decay.
func TestLineOfSightAndScent(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 13))
	w := New(100, 100, 0.05, 10, 0.01, rng)
	w.Obstacles = []Zone{{X: 50, Y: 50, Radius: 10}}
	w.SafeZones = nil

	if w.HasLineOfSight(30, 50, 70, 50) {
		t.Fatal("expected obstacle at (50,50) to block LOS from (30,50) to (70,50)")
	}
	if !w.HasLineOfSight(30, 20, 70, 20) {
		t.Fatal("expected clear LOS from (30,20) to (70,20)")
	}

	for c := 0; c < NumChemicals; c++ {
		clear(w.Chemicals[c])
	}
	// Deposit ChemPlant to the ahead-right of (50, 50) facing east (heading=0), and ChemDecay to ahead-left.
	w.DepositChemical(ChemPlant, 57, 56, 0.8)
	w.DepositChemical(ChemDecay, 57, 44, 0.6)
	left, right := w.SenseAntennae(50, 50, 0)
	if right[ChemPlant] <= 0 || left[ChemPlant] != 0 {
		t.Fatalf("expected right antenna to smell ChemPlant (%v) and left 0 (%v)", right[ChemPlant], left[ChemPlant])
	}
	if left[ChemDecay] <= 0 || right[ChemDecay] != 0 {
		t.Fatalf("expected left antenna to smell ChemDecay (%v) and right 0 (%v)", left[ChemDecay], right[ChemDecay])
	}
	w.DecayChemicals()
	_, rightAfter := w.SenseAntennae(50, 50, 0)
	if rightAfter[ChemPlant] >= right[ChemPlant] {
		t.Fatalf("expected chemical plume to decay: before=%v after=%v", right[ChemPlant], rightAfter[ChemPlant])
	}
}

// Verifies rotated ellipse geometry hit-testing and smooth interior depth ramping.
func TestZoneShapes(t *testing.T) {
	// Horizontal ellipse: Radius=20, Aspect=0.5 => rx=20, ry=10.
	ell := Zone{X: 50, Y: 50, Radius: 20, Angle: 0, Aspect: 0.5}
	if !ell.Contains(18, 0) || ell.Contains(0, 14) {
		t.Fatal("ellipse Contains failed for oval geometry")
	}

	// Rotated 90 degrees: major axis now vertical => (0, 18) inside, (14, 0) outside.
	rot := Zone{X: 50, Y: 50, Radius: 20, Angle: math.Pi / 2, Aspect: 0.5}
	if !rot.Contains(0, 18) || rot.Contains(14, 0) {
		t.Fatal("rotated ellipse Contains failed")
	}

	// Depth should ramp smoothly from 0 at rim to 1 in the interior.
	if dRim, dMid, dDeep := ell.Depth(19, 0), ell.Depth(17.5, 0), ell.Depth(10, 0); !(dRim > 0 && dRim < dMid && dMid < dDeep && dDeep == 1.0) {
		t.Fatalf("expected smooth interior depth ramp: rim=%v mid=%v deep=%v", dRim, dMid, dDeep)
	}
}

// Verifies overgrazed worlds (few living plants, depleted soil) regrow more slowly than healthy mid-density worlds.
func TestLogisticRegrowthSlowsWhenOvergrazed(t *testing.T) {
	runTrial := func(seed uint64, initPlants int, fert float64) int {
		rng := rand.New(rand.NewPCG(seed, seed+1))
		w := New(200, 200, 0.12, 10, 0.012, rng)
		w.Foods = w.Foods[:0]
		w.SafeZones = nil
		for i := range w.FoodZones {
			w.FoodZones[i].Fertility = fert
		}
		for i := 0; i < initPlants; i++ {
			w.AddFood(rng.Float64()*w.Width, rng.Float64()*w.Height, 10, false)
		}
		w.Weather = WeatherMild
		w.WeatherTicks = 100
		w.RegrowthAccum = 0
		before := len(w.Foods)
		for tick := 0; tick < 5; tick++ {
			w.CompactAndRegrow(rng, 1.0, false, 1.0, 0.0, 0.25)
		}
		return len(w.Foods) - before
	}

	barren := runTrial(42, 0, 0.0)
	healthy := runTrial(42, 260, 0.65)
	if barren <= 0 {
		t.Fatalf("expected faint wind-seed recovery even when barren, got %d", barren)
	}
	if healthy*2 <= barren*3 {
		t.Fatalf("expected healthy mid-density regrowth (%d) to significantly exceed overgrazed regrowth (%d)", healthy, barren)
	}
}

// Verifies cover zones block outside-in, inside-out, and through LOS while allowing same-zone sight.
func TestCoverLineOfSight(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 23))
	w := New(100, 100, 0.05, 10, 0.01, rng)
	w.Obstacles = nil
	w.SafeZones = []Zone{{X: 50, Y: 50, Radius: 12}}

	// Outside -> inside blocked.
	if w.HasLineOfSight(30, 50, 50, 50) {
		t.Fatal("expected LOS from outside into cover to be blocked")
	}
	// Inside -> outside blocked.
	if w.HasLineOfSight(50, 50, 70, 50) {
		t.Fatal("expected LOS from inside cover to outside to be blocked")
	}
	// Straight through blocked.
	if w.HasLineOfSight(30, 50, 70, 50) {
		t.Fatal("expected LOS straight through cover to be blocked")
	}
	// Inside same cover zone allowed.
	if !w.HasLineOfSight(45, 50, 55, 50) {
		t.Fatal("expected LOS between two points in the same cover zone to be clear")
	}
	// Clear line outside cover allowed.
	if !w.HasLineOfSight(30, 20, 70, 20) {
		t.Fatal("expected clear LOS outside cover to remain visible")
	}
}

// Verifies carcasses decay much more slowly in freezing Winter cold than in hot Summer.
func TestColdPreservesCarcasses(t *testing.T) {
	runDecay := func(ambientCold float64) int {
		rng := rand.New(rand.NewPCG(5, 9))
		w := New(100, 100, 0.0, 10, 0.0, rng)
		w.Foods = w.Foods[:0]
		w.AddFood(50, 50, 30, true)
		ticks := 0
		for len(w.Foods) > 0 && ticks < 3000 {
			w.CompactAndRegrow(rng, 0.0, true, 1.0, ambientCold, 0.75)
			ticks++
		}
		return ticks
	}

	warmTicks := runDecay(0.0)
	coldTicks := runDecay(1.0)
	if coldTicks < warmTicks*3 {
		t.Fatalf("expected freezing carcasses (%d ticks) to persist >= 3x longer than warm carcasses (%d ticks)", coldTicks, warmTicks)
	}
}
