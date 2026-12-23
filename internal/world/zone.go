package world

import (
	"math"
	"math/rand/v2"
)

const (
	zoneMinAspect         = 0.10
	zoneRimRampFraction   = 0.25 // Depth ramps smoothly 0 -> 1 across outer 25% of ellipse
	geomEpsilon           = 1e-9
	resolveEpsilon        = 1e-6
	ellipseAspectMin      = 0.45
	ellipseAspectSpan     = 0.53
	zonePlacementAttempts = 40
	zoneInitBestClearance = -1e9
	zoneInitMinClearance  = 1e9
	zoneOverlapPenalty    = 1000.0
	losChordSampleSteps   = 3
	losChordSampleStep    = 0.12
)

// Zone represents a rotated elliptical region in the world (oasis, cover, hazard, or rock barrier).
type Zone struct {
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Radius     float64 `json:"radius"` // Major-axis radius
	BaseRadius float64 `json:"base_radius,omitempty"`
	Angle      float64 `json:"angle,omitempty"`     // Rotation in radians
	Aspect     float64 `json:"aspect,omitempty"`    // Minor/major axis ratio in (0.1, 1.0]; 1.0 = circle
	Fertility  float64 `json:"fertility,omitempty"` // Live [0, 1] fertility for food zones
	LifeTicks  uint64  `json:"life_ticks,omitempty"`
	MaxLife    uint64  `json:"max_life,omitempty"`
}

func (z Zone) effAspect() float64 {
	if z.Aspect <= zoneMinAspect || z.Aspect > 1.0 {
		return 1.0
	}
	return z.Aspect
}

func (z Zone) toLocal(dx, dy float64) (lx, ly float64) {
	if z.Angle == 0 {
		return dx, dy
	}
	c := math.Cos(-z.Angle)
	s := math.Sin(-z.Angle)
	return dx*c - dy*s, dx*s + dy*c
}

func (z Zone) toWorld(lx, ly float64) (dx, dy float64) {
	if z.Angle == 0 {
		return lx, ly
	}
	c := math.Cos(z.Angle)
	s := math.Sin(z.Angle)
	return lx*c - ly*s, lx*s + ly*c
}

// Depth returns a smooth interior depth in [0, 1]: 0 outside/at rim, ramping smoothly to 1
// across the outer zoneRimRampFraction of the ellipse.
func (z Zone) Depth(dx, dy float64) float64 {
	if dx*dx+dy*dy > z.Radius*z.Radius {
		return 0
	}
	rx := z.Radius
	ry := z.Radius * z.effAspect()
	if rx <= geomEpsilon || ry <= geomEpsilon {
		return 0
	}
	lx, ly := z.toLocal(dx, dy)
	normalizedDist := math.Hypot(lx/rx, ly/ry)
	if normalizedDist >= 1.0 {
		return 0
	}
	return math.Min(1.0, (1.0-normalizedDist)/zoneRimRampFraction)
}

// Contains reports whether toroidal offset (dx, dy) from zone center lies inside the ellipse.
func (z Zone) Contains(dx, dy float64) bool {
	return z.Depth(dx, dy) > 0
}

func assignRandomEllipse(z *Zone, rng *rand.Rand) {
	z.Angle = rng.Float64() * 2 * math.Pi
	z.Aspect = ellipseAspectMin + rng.Float64()*ellipseAspectSpan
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

// ResolveObstacles pushes a circular body cleanly outside any overlapping terrain barrier.
func (w *World) ResolveObstacles(x, y, radius float64) (float64, float64) {
	for _, z := range w.Obstacles {
		dx, dy := w.Delta(z.X, z.Y, x, y)
		maxR := z.Radius + radius
		if dx*dx+dy*dy > maxR*maxR {
			continue
		}
		lx, ly := z.toLocal(dx, dy)
		rx := z.Radius + radius
		ry := z.Radius*z.effAspect() + radius
		nx := lx / rx
		ny := ly / ry
		d := math.Hypot(nx, ny)
		if d < 1.0 {
			if d < resolveEpsilon {
				nx, ny, d = 1, 0, 1
			}
			inv := 1.0 / d
			wx, wy := z.toWorld(nx*inv*rx, ny*inv*ry)
			x, y = w.Wrap(z.X+wx, z.Y+wy)
		}
	}
	return x, y
}

func (w *World) segmentCrossesZone(z Zone, x1, y1, sx, sy, invLenSq float64) bool {
	ox, oy := w.Delta(x1, y1, z.X, z.Y)
	t := clamp((ox*sx+oy*sy)*invLenSq, 0, 1)
	cx := sx*t - ox
	cy := sy*t - oy
	if cx*cx+cy*cy >= z.Radius*z.Radius {
		return false
	}
	if z.Contains(cx, cy) {
		return true
	}
	for k := 1; k <= losChordSampleSteps; k++ {
		dt := float64(k) * losChordSampleStep
		for _, sign := range [2]float64{-1, 1} {
			ts := t + sign*dt
			if ts < 0 || ts > 1 {
				continue
			}
			if z.Contains(sx*ts-ox, sy*ts-oy) {
				return true
			}
		}
	}
	return false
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
