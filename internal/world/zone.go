package world

import (
	"math"
	"math/rand/v2"
)

const (
	// BurrowApertureRatio scales a cover zone's radius into the maximum organism body radius
	// that can physically enter its tunnel entrance. Bodies larger than z.Radius * BurrowApertureRatio
	// are pushed cleanly outside the rim like a solid rock barrier, making small burrows true prey
	// refuges without trapping giants inside via interior speed drag.
	BurrowApertureRatio = 0.16

	zoneRimRampFraction   = 0.25 // Depth ramps smoothly 0 -> 1 across outer 25% of radius
	geomEpsilon           = 1e-9
	resolveEpsilon        = 1e-6
	zonePlacementAttempts = 40
	zoneInitBestClearance = -1e9
	zoneInitMinClearance  = 1e9
	zoneOverlapPenalty    = 1000.0
)

// Zone represents a circular region in the world (oasis, cover, or rock barrier).
type Zone struct {
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Radius     float64 `json:"radius"`
	BaseRadius float64 `json:"base_radius,omitempty"`
	Fertility  float64 `json:"fertility,omitempty"` // Live [0, 1] fertility for food zones
}

// Depth returns a smooth interior depth in [0, 1]: 0 outside/at rim, ramping smoothly to 1
// across the outer zoneRimRampFraction of the circle.
func (z Zone) Depth(dx, dy float64) float64 {
	if z.Radius <= geomEpsilon {
		return 0
	}
	d2 := dx*dx + dy*dy
	if d2 >= z.Radius*z.Radius {
		return 0
	}
	normalizedDist := math.Sqrt(d2) / z.Radius
	return math.Min(1.0, (1.0-normalizedDist)/zoneRimRampFraction)
}

// Contains reports whether toroidal offset (dx, dy) from zone center lies inside the circle.
func (z Zone) Contains(dx, dy float64) bool {
	return z.Radius > geomEpsilon && dx*dx+dy*dy < z.Radius*z.Radius
}

// BurrowMaxRadius returns the maximum organism body radius that can fit inside this cover zone.
func (z Zone) BurrowMaxRadius() float64 {
	return z.Radius * BurrowApertureRatio
}

// BlocksBody reports whether a circular body of the given radius is too large to enter this cover zone.
func (z Zone) BlocksBody(radius float64) bool {
	return z.Radius > geomEpsilon && radius > z.BurrowMaxRadius()
}

func (w *World) placeZones(count int, radius float64, avoid []Zone, rng *rand.Rand) []Zone {
	zones := make([]Zone, 0, count)
	for i := 0; i < count; i++ {
		zones = append(zones, w.placeOneZone(radius, zones, avoid, rng))
	}
	return zones
}

func (w *World) placeOneZone(radius float64, siblings, avoid []Zone, rng *rand.Rand) Zone {
	best := Zone{
		X:      rng.Float64() * w.Width,
		Y:      rng.Float64() * w.Height,
		Radius: radius,
	}
	bestClearance := zoneInitBestClearance

	for attempt := 0; attempt < zonePlacementAttempts; attempt++ {
		cand := Zone{
			X:      rng.Float64() * w.Width,
			Y:      rng.Float64() * w.Height,
			Radius: radius,
		}
		minClearance := zoneInitMinClearance
		for _, z := range siblings {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			if c := math.Hypot(dx, dy) - (cand.Radius + z.Radius); c < minClearance {
				minClearance = c
			}
		}
		for _, z := range avoid {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			c := math.Hypot(dx, dy) - (cand.Radius + z.Radius)
			if c < 0 {
				c -= zoneOverlapPenalty
			}
			if c < minClearance {
				minClearance = c
			}
		}
		if minClearance > bestClearance {
			bestClearance = minClearance
			best = cand
		}
	}
	return best
}

// CoverFactor returns the peak shelter depth [0, 1] at (x, y) across all cover zones.
func (w *World) CoverFactor(x, y float64) float64 {
	best := 0.0
	for _, z := range w.SafeZones {
		dx, dy := w.Delta(z.X, z.Y, x, y)
		if d := z.Depth(dx, dy); d > best {
			best = d
		}
	}
	return best
}

// InSafeZone reports whether (x, y) lies inside any cover zone.
func (w *World) InSafeZone(x, y float64) bool {
	return w.CoverFactor(x, y) > 0
}

// InObstacle reports whether (x, y) lies inside any solid terrain barrier.
func (w *World) InObstacle(x, y float64) bool {
	for _, z := range w.Obstacles {
		dx, dy := w.Delta(z.X, z.Y, x, y)
		if z.Contains(dx, dy) {
			return true
		}
	}
	return false
}

// pushOutsideZone pushes a circular body cleanly outside a single circular zone rim.
func (w *World) pushOutsideZone(x, y, radius float64, z Zone) (float64, float64) {
	dx, dy := w.Delta(z.X, z.Y, x, y)
	minDist := z.Radius + radius
	d2 := dx*dx + dy*dy
	if d2 >= minDist*minDist {
		return x, y
	}
	d := math.Sqrt(d2)
	if d < resolveEpsilon {
		return w.Wrap(z.X+minDist, z.Y)
	}
	scale := minDist / d
	return w.Wrap(z.X+dx*scale, z.Y+dy*scale)
}

// ResolveObstacles pushes a circular body cleanly outside any overlapping solid terrain barrier
// and any cover zone whose burrow aperture is too tight for the body's radius.
func (w *World) ResolveObstacles(x, y, radius float64) (float64, float64) {
	for _, z := range w.Obstacles {
		x, y = w.pushOutsideZone(x, y, radius, z)
	}
	for _, z := range w.SafeZones {
		if z.BlocksBody(radius) {
			x, y = w.pushOutsideZone(x, y, radius, z)
		}
	}
	return x, y
}

func (w *World) segmentCrossesZone(z Zone, x1, y1, sx, sy, invLenSq float64) bool {
	ox, oy := w.Delta(x1, y1, z.X, z.Y)
	t := clamp((ox*sx+oy*sy)*invLenSq, 0, 1)
	cx := sx*t - ox
	cy := sy*t - oy
	return cx*cx+cy*cy < z.Radius*z.Radius
}

// HasLineOfSight reports whether the shortest toroidal segment from (x1, y1) to (x2, y2)
// is clear of all terrain barriers and cover-zone boundaries.
// Two points inside the same cover zone can still see each other.
func (w *World) HasLineOfSight(x1, y1, x2, y2 float64) bool {
	if len(w.Obstacles) == 0 && len(w.SafeZones) == 0 {
		return true
	}
	sx, sy := w.Delta(x1, y1, x2, y2)
	segLenSq := sx*sx + sy*sy
	if segLenSq < geomEpsilon {
		return true
	}
	invLenSq := 1.0 / segLenSq
	for _, ob := range w.Obstacles {
		if w.segmentCrossesZone(ob, x1, y1, sx, sy, invLenSq) {
			return false
		}
	}
	for _, z := range w.SafeZones {
		dx1, dy1 := w.Delta(z.X, z.Y, x1, y1)
		dx2, dy2 := w.Delta(z.X, z.Y, x2, y2)
		in1 := z.Contains(dx1, dy1)
		in2 := z.Contains(dx2, dy2)
		if in1 && in2 {
			continue
		}
		if in1 != in2 {
			return false
		}
		if w.segmentCrossesZone(z, x1, y1, sx, sy, invLenSq) {
			return false
		}
	}
	return true
}
