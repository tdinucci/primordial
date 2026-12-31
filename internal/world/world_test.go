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

	// Clear the obstacle before testing open-air scent deposit, sensing, and diffusion at (50, 50).
	w.Obstacles = nil
	w.RebuildObstacleCache()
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
		for len(w.Foods) > 0 && ticks < CorpseDecayTicks+100 {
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

// Verifies partial bite-sized consumption leaves remaining food energy on the ground
// and rotting carcasses lose energy gradually once past the fresh window.
func TestPartialFoodBitesAndCarcassRot(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 88))
	w := New(120, 120, 0.0, 10, 0.0, rng)
	w.Foods = []Food{{ID: 1, X: 50, Y: 50, Energy: 30, Corpse: true}}

	// Partial bites drain incrementally instead of deleting the entire carcass in one tick.
	b1 := w.ConsumeFoodAmount(0, 12)
	if math.Abs(b1-12) > 1e-9 || math.Abs(w.Foods[0].Energy-18) > 1e-9 {
		t.Fatalf("expected bite=12 and remaining=18, got bite=%v rem=%v", b1, w.Foods[0].Energy)
	}
	b2 := w.ConsumeFoodAmount(0, 25)
	if math.Abs(b2-18) > 1e-9 || w.Foods[0].Energy != 0 {
		t.Fatalf("expected final bite=18 and remaining=0, got bite=%v rem=%v", b2, w.Foods[0].Energy)
	}

	// Continuous carcass decay: fresh carcass (Age=0, Decay=0) emits faint/zero odor initially,
	// then Decay progresses smoothly toward 1.0 as ChemDecay scent ramps up and energy decays gradually.
	w.Foods = []Food{{ID: 2, X: 50, Y: 50, Energy: 40, Corpse: true, Age: 0}}
	for i := 0; i < 10; i++ {
		w.CompactAndRegrow(rng, 0.0, true, 1.0, 0.0, 0.25)
	}
	earlyDecay := w.Foods[0].DecayProgress()
	earlyScent := w.Chemicals[ChemDecay][w.scentCell(50, 50)]
	if !(earlyDecay > 0 && earlyDecay < 0.15) {
		t.Fatalf("expected early continuous decay in (0, 0.15), got %.3f", earlyDecay)
	}
	w.Foods[0].Age = CorpseFullRotTicks
	for i := 0; i < 80; i++ {
		w.CompactAndRegrow(rng, 0.0, true, 1.0, 0.0, 0.25)
	}
	if len(w.Foods) != 1 || !(w.Foods[0].Energy > 30 && w.Foods[0].Energy < 39.5) || w.Foods[0].DecayProgress() != 1.0 {
		t.Fatalf("expected fully rotted carcass energy to decay smoothly into (30, 39.5) with Decay=1, got %+v", w.Foods)
	}
	if rotScent := w.Chemicals[ChemDecay][w.scentCell(50, 50)]; rotScent <= earlyScent*5.0 {
		t.Fatalf("expected fully rotted carcass ChemDecay (%.4f) >> early fresh scent (%.4f)", rotScent, earlyScent)
	}
}

// Verifies size-graded burrow apertures admit bodies within z.Radius*BurrowApertureRatio
// and cleanly exclude oversized bodies outside the burrow rim.
func TestBurrowApertureExclusion(t *testing.T) {
	rng := rand.New(rand.NewPCG(19, 29))
	w := New(200, 200, 0.0, 10, 0.0, rng)
	w.Obstacles = nil
	smallBurrow := Zone{X: 40, Y: 50, Radius: 6.0} // max body radius = 0.96
	mediumDen := Zone{X: 100, Y: 50, Radius: 12.0} // max body radius = 1.92
	largeCave := Zone{X: 160, Y: 50, Radius: 24.0} // max body radius = 3.84
	w.SafeZones = []Zone{smallBurrow, mediumDen, largeCave}

	// Small prey (0.6x) fits freely into the small burrow.
	x, y := w.ResolveObstacles(42, 50, 0.6)
	if math.Abs(x-42) > 1e-9 || math.Abs(y-50) > 1e-9 || w.CoverFactor(x, y) <= 0 {
		t.Fatalf("expected 0.6x body to enter small burrow freely, got (%.2f,%.2f) cover=%.2f", x, y, w.CoverFactor(x, y))
	}

	// Mid-sized body (1.5x) is excluded from the small burrow, but enters the medium den.
	x, y = w.ResolveObstacles(42, 50, 1.5)
	if dist := math.Hypot(x-smallBurrow.X, y-smallBurrow.Y); dist < smallBurrow.Radius+1.5-1e-6 || w.CoverFactor(x, y) > 0 {
		t.Fatalf("expected 1.5x body pushed outside small burrow (dist>=7.5), got dist=%.3f cover=%.2f", dist, w.CoverFactor(x, y))
	}
	x, y = w.ResolveObstacles(102, 50, 1.5)
	if math.Abs(x-102) > 1e-9 || w.CoverFactor(x, y) <= 0 {
		t.Fatalf("expected 1.5x body to enter medium den freely, got (%.2f,%.2f) cover=%.2f", x, y, w.CoverFactor(x, y))
	}

	// Giant predator (3.0x) is excluded from medium den, but fits inside large cave.
	x, y = w.ResolveObstacles(102, 50, 3.0)
	if dist := math.Hypot(x-mediumDen.X, y-mediumDen.Y); dist < mediumDen.Radius+3.0-1e-6 || w.CoverFactor(x, y) > 0 {
		t.Fatalf("expected 3.0x body pushed outside medium den (dist>=15.0), got dist=%.3f cover=%.2f", dist, w.CoverFactor(x, y))
	}
	x, y = w.ResolveObstacles(162, 50, 3.0)
	if math.Abs(x-162) > 1e-9 || w.CoverFactor(x, y) <= 0 {
		t.Fatalf("expected 3.0x body to enter large cave freely, got (%.2f,%.2f) cover=%.2f", x, y, w.CoverFactor(x, y))
	}

	// Mega-giant (4.5x) is excluded even from the large cave.
	x, y = w.ResolveObstacles(162, 50, 4.5)
	if dist := math.Hypot(x-largeCave.X, y-largeCave.Y); dist < largeCave.Radius+4.5-1e-6 || w.CoverFactor(x, y) > 0 {
		t.Fatalf("expected 4.5x body pushed outside large cave (dist>=28.5), got dist=%.3f cover=%.2f", dist, w.CoverFactor(x, y))
	}
}

// Verifies custom terrain counts, toroidal thermal latitude gradients, and polar carcass preservation.
func TestWorldOptionsAndThermalGradient(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 41))
	opts := WorldOptions{
		FoodZoneCount:   4,
		SafeZoneCount:   18,
		ObstacleCount:   24,
		ThermalGradient: 0.75,
	}
	w := NewWithOptions(200, 120, 0.0, 12, 0.0, opts, rng)
	if len(w.FoodZones) != 4 || len(w.SafeZones) != 18 || len(w.Obstacles) != 24 {
		t.Fatalf("unexpected zone counts: food=%d safe=%d obs=%d", len(w.FoodZones), len(w.SafeZones), len(w.Obstacles))
	}

	// Equator (y=H/2) is warmer than poles (y=0 and y=H), and y=0 wraps smoothly to y=H.
	eqCold := w.LocalAmbientCold(0.40, 60)
	poleTop := w.LocalAmbientCold(0.40, 0)
	poleBot := w.LocalAmbientCold(0.40, 120)
	if !(eqCold < 0.10 && poleTop > 0.70 && math.Abs(poleTop-poleBot) < 1e-9) {
		t.Fatalf("unexpected latitude cold profile: eq=%.3f top=%.3f bot=%.3f", eqCold, poleTop, poleBot)
	}

	// Baseline (ThermalGradient == 0) keeps uniform cold across all latitudes.
	wBase := New(200, 120, 0.0, 12, 0.0, rand.New(rand.NewPCG(31, 41)))
	if wBase.LocalAmbientCold(0.40, 0) != 0.40 || wBase.LocalAmbientCold(0.40, 60) != 0.40 {
		t.Fatalf("expected uniform cold on baseline world")
	}

	// On a thermal-gradient world, a polar carcass ages slower than an equatorial carcass.
	w.Foods = []Food{
		{ID: 1, X: 100, Y: 60, Energy: 50, Corpse: true}, // Equator
		{ID: 2, X: 100, Y: 2, Energy: 50, Corpse: true},  // Pole
	}
	for i := 0; i < 100; i++ {
		w.CompactAndRegrow(rng, 1.0, false, 1.0, 0.40, 0.375)
	}
	if len(w.Foods) != 2 || w.Foods[0].Age <= w.Foods[1].Age*2 {
		t.Fatalf("expected equatorial carcass age (%d) >> polar carcass age (%d)", w.Foods[0].Age, w.Foods[1].Age)
	}
}

// Verifies elongated capsule rock ridges: collision push on sides & end-caps, line-of-sight blocking,
// impermeable scent diffusion across the wall, and antenna occlusion preventing smelling through rock.
func TestCapsuleRidgesAndScentBlocking(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 88))
	w := New(520, 320, 0.0, 12, 0.0, rng)
	w.SafeZones = nil

	// Place a vertical capsule ridge centered at (260, 160), half-length=40 (y in [120..200]), radius=8.
	ridge := Zone{X: 260, Y: 160, Radius: 8, HalfLen: 40, Angle: math.Pi * 0.5}
	w.Obstacles = []Zone{ridge}
	w.RebuildObstacleCache()

	// 1. Contains and ResolveObstacles work along the full ridge length and rounded ends.
	if !w.InObstacle(260, 195) || !w.InObstacle(265, 130) {
		t.Fatalf("expected points inside capsule ridge to report InObstacle=true")
	}
	if w.InObstacle(260, 212) || w.InObstacle(272, 160) {
		t.Fatalf("expected points outside capsule ridge to report InObstacle=false")
	}
	px, py := w.ResolveObstacles(264, 185, 1.5)
	if px < 269.4 || math.Abs(py-185) > 1e-6 {
		t.Fatalf("expected body overlapping east side of vertical ridge to be pushed to x>=269.5, got (%.2f, %.2f)", px, py)
	}

	// 2. Line of sight is blocked across the entire ridge body & end-caps, but clear beyond the ends.
	if w.HasLineOfSight(240, 125, 280, 125) || w.HasLineOfSight(240, 195, 280, 195) {
		t.Fatalf("expected capsule ridge to block sightlines crossing near either end")
	}
	if !w.HasLineOfSight(240, 215, 280, 215) {
		t.Fatalf("expected sightline past the rounded end-cap to be clear")
	}

	// 3. Scent deposited on the west face of the ridge does NOT leak straight through to the east face,
	//    while remaining strong on the west face (cells at x=248 and x=272 sit just outside the 252..268 wall).
	for c := 0; c < NumChemicals; c++ {
		clear(w.Chemicals[c])
	}
	for tick := 0; tick < 60; tick++ {
		w.DepositChemical(ChemCuticle1, 248, 160, 0.5)
		w.DecayChemicals()
	}
	westVal := w.ChemicalAt(ChemCuticle1, 248, 160)
	insideWall := w.ChemicalAt(ChemCuticle1, 260, 160)
	eastVal := w.ChemicalAt(ChemCuticle1, 272, 160)
	if westVal <= 0.10 || insideWall != 0 || eastVal != 0 {
		t.Fatalf("expected scent blocked by solid ridge: west=%.4f inside=%.4f east=%.4f", westVal, insideWall, eastVal)
	}

	// 4. Antennae cannot poke through the ridge to smell the opposite side.
	// Organism standing on east face at (270, 160) facing west (heading=Pi) has antennaReach=9 which reaches
	// inside/across the wall; ObstacleBlocksSegment must prevent reading west-side scent.
	left, right := w.SenseAntennae(270, 160, math.Pi)
	if left[ChemCuticle1] > 0 || right[ChemCuticle1] > 0 {
		t.Fatalf("expected antennae blocked by rock ridge not to smell opposite side: L=%.4f R=%.4f",
			left[ChemCuticle1], right[ChemCuticle1])
	}

	// 5. Default world generation with RidgeShare produces both capsule ridges and round boulders.
	wGen := NewWithOptions(520, 320, 0.0, 12, 0.0, WorldOptions{ObstacleCount: 10, RidgeShare: 0.40}, rand.New(rand.NewPCG(5, 6)))
	ridges := 0
	for _, ob := range wGen.Obstacles {
		if ob.IsCapsule() {
			ridges++
		}
	}
	if ridges != 4 {
		t.Fatalf("expected 4 capsule ridges at RidgeShare=0.40 of 10 obstacles, got %d", ridges)
	}
}

// Verifies burrows emit a localized ChemEarth halo (strong inside, smooth homing gradient just
// outside the rim, zero far away) that respects solid rock barriers.
func TestBurrowEarthScentHaloAndRockBlocking(t *testing.T) {
	w := New(520, 320, 0.0, 12, 0.0, rand.New(rand.NewPCG(19, 23)))
	w.SafeZones = []Zone{{X: 160, Y: 160, Radius: 10}}
	w.Obstacles = []Zone{{X: 178, Y: 160, Radius: 5, HalfLen: 20, Angle: math.Pi * 0.5}} // wall east of burrow
	w.RebuildObstacleCache()
	for c := 0; c < NumChemicals; c++ {
		clear(w.Chemicals[c])
	}

	for tick := 0; tick < 120; tick++ {
		w.DecayChemicals()
		w.EmitBurrowScent()
	}

	inside := w.ChemicalAt(ChemEarth, 160, 160)
	nearWest := w.ChemicalAt(ChemEarth, 146, 160) // ~4u outside west rim
	farOpen := w.ChemicalAt(ChemEarth, 320, 160)  // far open terrain
	behindRock := w.ChemicalAt(ChemEarth, 186, 160)

	if inside < 0.50 {
		t.Fatalf("expected strong ChemEarth inside burrow, got %.4f", inside)
	}
	if nearWest <= 0.05 || nearWest >= inside {
		t.Fatalf("expected smooth external homing halo (0.05 < near < inside), got near=%.4f inside=%.4f", nearWest, inside)
	}
	if farOpen != 0 {
		t.Fatalf("expected localized ChemEarth to decay to 0 in far open terrain, got %.4f", farOpen)
	}
	if behindRock != 0 {
		t.Fatalf("expected solid rock ridge east of burrow to block ChemEarth, got %.4f", behindRock)
	}

	// An organism just west-south of the burrow facing north should smell more ChemEarth on its right antenna (east).
	left, right := w.SenseAntennae(142, 166, -math.Pi*0.5)
	if right[ChemEarth] <= left[ChemEarth] {
		t.Fatalf("expected right antenna (pointing toward burrow) to read more ChemEarth than left: L=%.4f R=%.4f",
			left[ChemEarth], right[ChemEarth])
	}
}
