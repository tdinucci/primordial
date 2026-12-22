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
