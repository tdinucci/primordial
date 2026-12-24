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
		gotIdx, _, _, gotDist := w.NearestFoodByKind(q[0], q[1], maxRange, false)

		wantIdx := -1
		wantDistSq := maxRange * maxRange
		for i, f := range w.Foods {
			if f.Corpse {
				continue
			}
			dx, dy := w.Delta(q[0], q[1], f.X, f.Y)
			d2 := dx*dx + dy*dy
			if d2 <= maxRange*maxRange {
				if d2 < wantDistSq || (d2 == wantDistSq && (wantIdx < 0 || f.ID < w.Foods[wantIdx].ID)) {
					wantDistSq = d2
					wantIdx = i
				}
			}
		}

		if gotIdx != wantIdx {
			t.Fatalf("query %v: got idx=%d, want idx=%d", q, gotIdx, wantIdx)
		}
		if gotIdx >= 0 && math.Abs(gotDist-math.Sqrt(wantDistSq)) > 1e-12 {
			t.Fatalf("query %v: got dist=%v, want %v", q, gotDist, math.Sqrt(wantDistSq))
		}
	}
}

// Verifies line-of-sight blocking by circular terrain obstacles and scent deposit/sensing/decay.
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
	// Verify spatial diffusion spreads a portion of the plume into neighboring cells.
	cellW := w.Width / float64(ScentCols)
	if neighbor := w.ChemicalAt(ChemPlant, 57+cellW, 56); neighbor <= 0 {
		t.Fatalf("expected ChemPlant to diffuse into adjacent cell, got %v", neighbor)
	}
}

// Verifies circular zone hit-testing and smooth interior depth ramping.
func TestZoneShapes(t *testing.T) {
	c := Zone{X: 50, Y: 50, Radius: 20}
	if !c.Contains(19, 0) || !c.Contains(0, 19) || c.Contains(20, 0) || c.Contains(15, 15) {
		t.Fatal("circular Zone.Contains failed")
	}
	if dRim, dMid, dDeep := c.Depth(19, 0), c.Depth(17.5, 0), c.Depth(10, 0); !(dRim > 0 && dRim < dMid && dMid < dDeep && dDeep == 1.0) {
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

	if w.HasLineOfSight(30, 50, 50, 50) {
		t.Fatal("expected LOS from outside into cover to be blocked")
	}
	if w.HasLineOfSight(50, 50, 70, 50) {
		t.Fatal("expected LOS from inside cover to outside to be blocked")
	}
	if w.HasLineOfSight(30, 50, 70, 50) {
		t.Fatal("expected LOS straight through cover to be blocked")
	}
	if !w.HasLineOfSight(45, 50, 55, 50) {
		t.Fatal("expected LOS between two points in the same cover zone to be clear")
	}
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

// Verifies stochastic weather transitions across all regimes and ecological effects of Rain vs Drought.
func TestWeatherTransitionsAndEffects(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 88))
	w := New(120, 120, 0.08, 10, 0.01, rng)

	seen := map[WeatherKind]int{}
	for tick := 0; tick < 12000; tick++ {
		w.CompactAndRegrow(rng, 1.0, false, 1.0, 0.2, 0.25)
		seen[w.Weather]++
	}
	for _, kind := range []WeatherKind{WeatherMild, WeatherRain, WeatherDrought} {
		if seen[kind] == 0 {
			t.Fatalf("expected weather regime %s to occur over 12,000 ticks, counts=%v", kind, seen)
		}
	}

	// Verify combined climate growth floor prevents Winter + Drought collapse below 0.22x.
	w.Weather = WeatherDrought
	if eff := w.EffectiveClimateGrowth(0.30); eff != minCombinedClimateGrowth {
		t.Fatalf("expected Winter+Drought combined growth floor %.2f, got %.4f", minCombinedClimateGrowth, eff)
	}

	// Verify Drought ages plants twice as fast as Mild.
	w.Weather = WeatherDrought
	w.WeatherTicks = 100
	w.Foods = []Food{{ID: 1, X: 50, Y: 50, Energy: 10, Age: 0}}
	w.CompactAndRegrow(rng, 0.0, true, 1.0, 0.0, 0.25)
	if len(w.Foods) != 1 || w.Foods[0].Age != plantAgeStepDrought {
		t.Fatalf("expected Drought plant age step %d, got foods=%+v", plantAgeStepDrought, w.Foods)
	}

	// Verify Rain boosts oasis fertility recovery over Mild, while Drought drains fertility.
	measureFertDelta := func(kind WeatherKind) float64 {
		wrng := rand.New(rand.NewPCG(13, 29))
		ww := New(120, 120, 0.0, 10, 0.0, wrng)
		ww.Foods = ww.Foods[:0]
		ww.FoodZones = []Zone{{X: 60, Y: 60, Radius: 15, BaseRadius: 15, Fertility: 0.60}}
		ww.Weather = kind
		ww.WeatherTicks = 100
		ww.CompactAndRegrow(wrng, 1.0, false, 1.0, 0.0, 0.25)
		return ww.FoodZones[0].Fertility - 0.60
	}
	rainDelta := measureFertDelta(WeatherRain)
	mildDelta := measureFertDelta(WeatherMild)
	droughtDelta := measureFertDelta(WeatherDrought)
	if !(rainDelta > mildDelta && mildDelta > 0 && droughtDelta < 0) {
		t.Fatalf("expected rain (%.5f) > mild (%.5f) > 0 > drought (%.5f)", rainDelta, mildDelta, droughtDelta)
	}

	// Verify carcass spoilage is 0 when fresh and higher in warm weather than freezing Winter.
	if s := CorpseSpoilage(CorpseSpoilStartAge, 0.0); s != 0 {
		t.Fatalf("expected fresh carcass spoilage 0, got %v", s)
	}
	warmSpoil := CorpseSpoilage(1500, 0.0)
	coldSpoil := CorpseSpoilage(1500, 1.0)
	if !(warmSpoil > coldSpoil*2 && coldSpoil > 0) {
		t.Fatalf("expected warm spoilage (%.3f) > 2x cold spoilage (%.3f) > 0", warmSpoil, coldSpoil)
	}
}
