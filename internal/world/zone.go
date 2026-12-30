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

// Zone represents a circular or capsule-shaped (rounded ridge) region in the world.
// When HalfLen == 0 it is a circle of Radius; when HalfLen > 0 it is a capsule whose
// centerline extends ±HalfLen along Angle from (X, Y) with rounded end-caps of Radius.
type Zone struct {
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Radius     float64 `json:"radius"`
	HalfLen    float64 `json:"half_len,omitempty"`
	Angle      float64 `json:"angle,omitempty"`
	BaseRadius float64 `json:"base_radius,omitempty"`
	Fertility  float64 `json:"fertility,omitempty"` // Live [0, 1] fertility for food zones

	// Precomputed unit axis along Angle (populated by RebuildObstacleCache to avoid trig in hot loops).
	axisX float64
	axisY float64
}

// IsCapsule reports whether this zone is an elongated capsule ridge (HalfLen > 0) rather than a circle.
func (z Zone) IsCapsule() bool {
	return z.HalfLen > geomEpsilon
}

// BoundingRadius returns the radius of the minimal enclosing circle centered at (X, Y).
func (z Zone) BoundingRadius() float64 {
	return z.Radius + z.HalfLen
}

// UnitAxis returns the unit direction vector along the capsule's centerline.
func (z Zone) UnitAxis() (ax, ay float64) {
	if z.axisX != 0 || z.axisY != 0 {
		return z.axisX, z.axisY
	}
	return math.Cos(z.Angle), math.Sin(z.Angle)
}

// closestOnAxis projects offset (dx, dy) from zone center onto the capsule centerline segment
// [-HalfLen, +HalfLen], returning the offset of the closest centerline point.
// For a circle (HalfLen == 0), this returns (0, 0).
func (z Zone) closestOnAxis(dx, dy float64) (cx, cy float64) {
	if !z.IsCapsule() {
		return 0, 0
	}
	ax, ay := z.UnitAxis()
	proj := clamp(dx*ax+dy*ay, -z.HalfLen, z.HalfLen)
	return ax * proj, ay * proj
}

// Depth returns a smooth interior depth in [0, 1]: 0 outside/at rim, ramping smoothly to 1
// across the outer zoneRimRampFraction of the zone radius.
func (z Zone) Depth(dx, dy float64) float64 {
	if z.Radius <= geomEpsilon {
		return 0
	}
	cx, cy := z.closestOnAxis(dx, dy)
	rx, ry := dx-cx, dy-cy
	d2 := rx*rx + ry*ry
	if d2 >= z.Radius*z.Radius {
		return 0
	}
	normalizedDist := math.Sqrt(d2) / z.Radius
	return math.Min(1.0, (1.0-normalizedDist)/zoneRimRampFraction)
}

// Contains reports whether toroidal offset (dx, dy) from zone center lies inside the circle or capsule.
func (z Zone) Contains(dx, dy float64) bool {
	if z.Radius <= geomEpsilon {
		return false
	}
	cx, cy := z.closestOnAxis(dx, dy)
	rx, ry := dx-cx, dy-cy
	return rx*rx+ry*ry < z.Radius*z.Radius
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
	return w.placeOneCapsuleZone(radius, 0, 0, siblings, avoid, rng)
}

func (w *World) placeOneCapsuleZone(radius, halfLen, angle float64, siblings, avoid []Zone, rng *rand.Rand) Zone {
	ax, ay := math.Cos(angle), math.Sin(angle)
	best := Zone{
		X:       rng.Float64() * w.Width,
		Y:       rng.Float64() * w.Height,
		Radius:  radius,
		HalfLen: halfLen,
		Angle:   angle,
		axisX:   ax,
		axisY:   ay,
	}
	bestClearance := zoneInitBestClearance
	candBound := best.BoundingRadius()

	for attempt := 0; attempt < zonePlacementAttempts; attempt++ {
		cand := Zone{
			X:       rng.Float64() * w.Width,
			Y:       rng.Float64() * w.Height,
			Radius:  radius,
			HalfLen: halfLen,
			Angle:   angle,
			axisX:   ax,
			axisY:   ay,
		}
		minClearance := zoneInitMinClearance
		for _, z := range siblings {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			if c := math.Hypot(dx, dy) - (candBound + z.BoundingRadius()); c < minClearance {
				minClearance = c
			}
		}
		for _, z := range avoid {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			c := math.Hypot(dx, dy) - (candBound + z.BoundingRadius())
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

// pushOutsideZone pushes a circular body cleanly outside a circular or capsule zone rim.
func (w *World) pushOutsideZone(x, y, radius float64, z Zone) (float64, float64) {
	dx, dy := w.Delta(z.X, z.Y, x, y)
	cx, cy := z.closestOnAxis(dx, dy)
	rx, ry := dx-cx, dy-cy
	minDist := z.Radius + radius
	d2 := rx*rx + ry*ry
	if d2 >= minDist*minDist {
		return x, y
	}
	d := math.Sqrt(d2)
	if d < resolveEpsilon {
		// Push perpendicular to the capsule centerline (or +X for a circle) when dead-center.
		nx, ny := 1.0, 0.0
		if z.IsCapsule() {
			ax, ay := z.UnitAxis()
			nx, ny = -ay, ax
		}
		return w.Wrap(z.X+cx+nx*minDist, z.Y+cy+ny*minDist)
	}
	scale := minDist / d
	return w.Wrap(z.X+cx+rx*scale, z.Y+cy+ry*scale)
}

// ResolveObstacles pushes a circular body cleanly outside any overlapping solid terrain barrier
// and any cover zone whose burrow aperture is too tight for the body's radius.
func (w *World) ResolveObstacles(x, y, radius float64) (float64, float64) {
	nx, ny, _, _ := w.ResolveObstaclesWithImpact(x, y, radius)
	return nx, ny
}

// ResolveObstaclesWithImpact resolves solid obstacle and burrow-aperture collisions like ResolveObstacles,
// additionally reporting whether the body struck a solid rock obstacle (w.Obstacles) and the world angle
// pointing from the organism toward the rock contact surface.
func (w *World) ResolveObstaclesWithImpact(x, y, radius float64) (nx, ny float64, hitRock bool, impactAngle float64) {
	nx, ny = x, y
	var impactDX, impactDY float64
	for _, z := range w.Obstacles {
		px, py := w.pushOutsideZone(nx, ny, radius, z)
		if px != nx || py != ny {
			pushDX, pushDY := w.Delta(nx, ny, px, py)
			impactDX -= pushDX
			impactDY -= pushDY
			hitRock = true
			nx, ny = px, py
		}
	}
	if hitRock {
		impactAngle = math.Atan2(impactDY, impactDX)
	}
	for _, z := range w.SafeZones {
		if z.BlocksBody(radius) {
			nx, ny = w.pushOutsideZone(nx, ny, radius, z)
		}
	}
	return nx, ny, hitRock, impactAngle
}

// segmentSegmentDistSq returns the minimum squared distance between
// segment P(t) = t*(d1x, d1y) (t in [0, 1]) and segment Q(u) = (q0x, q0y) + u*(d2x, d2y) (u in [0, 1]).
func segmentSegmentDistSq(d1x, d1y, q0x, q0y, d2x, d2y float64) float64 {
	rx, ry := -q0x, -q0y
	a := d1x*d1x + d1y*d1y
	e := d2x*d2x + d2y*d2y
	f := d2x*rx + d2y*ry
	c := d1x*rx + d1y*ry
	b := d1x*d2x + d1y*d2y
	denom := a*e - b*b

	t := 0.0
	if denom > geomEpsilon {
		t = clamp((b*f-c*e)/denom, 0, 1)
	}
	u := (b*t + f) / e
	if u < 0 {
		u = 0
		t = clamp(-c/a, 0, 1)
	} else if u > 1 {
		u = 1
		t = clamp((b-c)/a, 0, 1)
	}

	px := t*d1x - (q0x + u*d2x)
	py := t*d1y - (q0y + u*d2y)
	return px*px + py*py
}

func (w *World) segmentCrossesZone(z Zone, x1, y1, sx, sy, invLenSq float64) bool {
	ox, oy := w.Delta(x1, y1, z.X, z.Y)
	t := clamp((ox*sx+oy*sy)*invLenSq, 0, 1)
	cx := sx*t - ox
	cy := sy*t - oy
	bound := z.BoundingRadius()
	if cx*cx+cy*cy >= bound*bound {
		return false
	}
	if !z.IsCapsule() {
		return true
	}
	ax, ay := z.UnitAxis()
	q0x := ox - ax*z.HalfLen
	q0y := oy - ay*z.HalfLen
	d2x := ax * 2.0 * z.HalfLen
	d2y := ay * 2.0 * z.HalfLen
	return segmentSegmentDistSq(sx, sy, q0x, q0y, d2x, d2y) < z.Radius*z.Radius
}

// ObstacleBlocksSegment reports whether any solid terrain obstacle intersects the shortest
// toroidal segment from (x1, y1) to (x2, y2). Used for both vision and antenna smell occlusion.
func (w *World) ObstacleBlocksSegment(x1, y1, x2, y2 float64) bool {
	if len(w.Obstacles) == 0 {
		return false
	}
	sx, sy := w.Delta(x1, y1, x2, y2)
	segLenSq := sx*sx + sy*sy
	if segLenSq < geomEpsilon {
		return false
	}
	invLenSq := 1.0 / segLenSq
	for _, ob := range w.Obstacles {
		if w.segmentCrossesZone(ob, x1, y1, sx, sy, invLenSq) {
			return true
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
