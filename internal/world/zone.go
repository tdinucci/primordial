package world

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"unsafe"
)

const (
	zoneGridCellSize = 24.0
	maxBitmaskZones  = 64
)

type zoneIndex struct {
	cols     int
	rows     int
	invCellW float64
	invCellH float64

	obstMasks []uint64
	safeMasks []uint64
	obstReady bool
	safeReady bool

	obstLen int
	obstPtr *Zone
	safeLen int
	safePtr *Zone
}

func (zi *zoneIndex) matches(obst, safe []Zone) bool {
	if len(obst) != zi.obstLen || len(safe) != zi.safeLen {
		return false
	}
	var op, sp *Zone
	if len(obst) > 0 {
		op = unsafe.SliceData(obst)
	}
	if len(safe) > 0 {
		sp = unsafe.SliceData(safe)
	}
	return op == zi.obstPtr && sp == zi.safePtr
}

func (w *World) rebuildZoneIndex() {
	zi := &w.zIndex
	zi.obstLen = len(w.Obstacles)
	zi.safeLen = len(w.SafeZones)
	if len(w.Obstacles) > 0 {
		zi.obstPtr = unsafe.SliceData(w.Obstacles)
	} else {
		zi.obstPtr = nil
	}
	if len(w.SafeZones) > 0 {
		zi.safePtr = unsafe.SliceData(w.SafeZones)
	} else {
		zi.safePtr = nil
	}

	if w.Width <= 0 || w.Height <= 0 {
		zi.obstReady = false
		zi.safeReady = false
		return
	}

	cols := max(1, int(math.Floor(w.Width/zoneGridCellSize)))
	rows := max(1, int(math.Floor(w.Height/zoneGridCellSize)))
	zi.cols = cols
	zi.rows = rows
	zi.invCellW = float64(cols) / w.Width
	zi.invCellH = float64(rows) / w.Height
	n := cols * rows

	if len(w.Obstacles) <= maxBitmaskZones {
		if len(zi.obstMasks) != n {
			zi.obstMasks = make([]uint64, n)
		} else {
			clear(zi.obstMasks)
		}
		fillZoneMasks(zi.obstMasks, w.Obstacles, cols, rows, zi.invCellW, zi.invCellH)
		zi.obstReady = true
	} else {
		zi.obstReady = false
	}

	if len(w.SafeZones) <= maxBitmaskZones {
		if len(zi.safeMasks) != n {
			zi.safeMasks = make([]uint64, n)
		} else {
			clear(zi.safeMasks)
		}
		fillZoneMasks(zi.safeMasks, w.SafeZones, cols, rows, zi.invCellW, zi.invCellH)
		zi.safeReady = true
	} else {
		zi.safeReady = false
	}
}

func fillZoneMasks(masks []uint64, zones []Zone, cols, rows int, invCellW, invCellH float64) {
	for i := range zones {
		z := &zones[i]
		if z.IsCapsule() && z.axisX == 0 && z.axisY == 0 {
			z.axisX = math.Cos(z.Angle)
			z.axisY = math.Sin(z.Angle)
		}
		bound := z.BoundingRadius()
		if bound <= 0 {
			continue
		}
		bit := uint64(1) << uint(i)
		minCol := int(math.Floor((z.X - bound) * invCellW))
		maxCol := int(math.Floor((z.X + bound) * invCellW))
		minRow := int(math.Floor((z.Y - bound) * invCellH))
		maxRow := int(math.Floor((z.Y + bound) * invCellH))
		if maxCol-minCol+1 >= cols {
			minCol, maxCol = 0, cols-1
		}
		if maxRow-minRow+1 >= rows {
			minRow, maxRow = 0, rows-1
		}
		for row := minRow; row <= maxRow; row++ {
			wr := row % rows
			if wr < 0 {
				wr += rows
			}
			rowOff := wr * cols
			for col := minCol; col <= maxCol; col++ {
				wc := col % cols
				if wc < 0 {
					wc += cols
				}
				masks[rowOff+wc] |= bit
			}
		}
	}
}

// EnsureZoneIndex guarantees the static rock/burrow spatial index is up to date.
// Call once before parallel read-only queries (e.g. at the start of Engine.Step).
func (w *World) EnsureZoneIndex() {
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
}

func (zi *zoneIndex) cellIdx(x, y float64) int {
	cx := int(math.Floor(x * zi.invCellW))
	if cx < 0 || cx >= zi.cols {
		cx %= zi.cols
		if cx < 0 {
			cx += zi.cols
		}
	}
	cy := int(math.Floor(y * zi.invCellH))
	if cy < 0 || cy >= zi.rows {
		cy %= zi.rows
		if cy < 0 {
			cy += zi.rows
		}
	}
	return cy*zi.cols + cx
}

func (zi *zoneIndex) maskInAABB(masks []uint64, minX, maxX, minY, maxY float64) uint64 {
	minCol := int(math.Floor(minX * zi.invCellW))
	maxCol := int(math.Floor(maxX * zi.invCellW))
	minRow := int(math.Floor(minY * zi.invCellH))
	maxRow := int(math.Floor(maxY * zi.invCellH))
	cols, rows := zi.cols, zi.rows

	rowCount := maxRow - minRow + 1
	if rowCount >= rows {
		minRow = 0
		rowCount = rows
	} else {
		minRow %= rows
		if minRow < 0 {
			minRow += rows
		}
	}
	colCount := maxCol - minCol + 1
	if colCount >= cols {
		minCol = 0
		colCount = cols
	} else {
		minCol %= cols
		if minCol < 0 {
			minCol += cols
		}
	}

	var mask uint64
	ry := minRow
	for ny := 0; ny < rowCount; ny++ {
		rowOff := ry * cols
		rx := minCol
		for nx := 0; nx < colCount; nx++ {
			mask |= masks[rowOff+rx]
			rx++
			if rx == cols {
				rx = 0
			}
		}
		ry++
		if ry == rows {
			ry = 0
		}
	}
	return mask
}

// QueryObstacleMaskInRange returns a bitmask of Obstacles potentially within radius of (x, y).
// Returns ok=false when the spatial bitmask is unavailable (e.g. >64 obstacles).
func (w *World) QueryObstacleMaskInRange(x, y, radius float64) (uint64, bool) {
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
	if !w.zIndex.obstReady {
		return 0, false
	}
	return w.zIndex.maskInAABB(w.zIndex.obstMasks, x-radius, x+radius, y-radius, y+radius), true
}

// QuerySafeZoneMaskInRange returns a bitmask of SafeZones potentially within radius of (x, y).
// Returns ok=false when the spatial bitmask is unavailable (e.g. >64 safe zones).
func (w *World) QuerySafeZoneMaskInRange(x, y, radius float64) (uint64, bool) {
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
	if !w.zIndex.safeReady {
		return 0, false
	}
	return w.zIndex.maskInAABB(w.zIndex.safeMasks, x-radius, x+radius, y-radius, y+radius), true
}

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
	var d2 float64
	if z.HalfLen <= geomEpsilon {
		d2 = dx*dx + dy*dy
	} else {
		cx, cy := z.closestOnAxis(dx, dy)
		rx, ry := dx-cx, dy-cy
		d2 = rx*rx + ry*ry
	}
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
	if z.HalfLen <= geomEpsilon {
		return dx*dx+dy*dy < z.Radius*z.Radius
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
	if len(w.SafeZones) == 0 {
		return 0
	}
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
	best := 0.0
	if w.zIndex.safeReady {
		mask := w.zIndex.safeMasks[w.zIndex.cellIdx(x, y)]
		for mask != 0 {
			i := bits.TrailingZeros64(mask)
			mask &= mask - 1
			z := &w.SafeZones[i]
			dx, dy := w.Delta(z.X, z.Y, x, y)
			if d := z.Depth(dx, dy); d > best {
				best = d
			}
		}
		return best
	}
	for i := range w.SafeZones {
		z := &w.SafeZones[i]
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
	if len(w.Obstacles) == 0 {
		return false
	}
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
	if w.zIndex.obstReady {
		mask := w.zIndex.obstMasks[w.zIndex.cellIdx(x, y)]
		for mask != 0 {
			i := bits.TrailingZeros64(mask)
			mask &= mask - 1
			z := &w.Obstacles[i]
			dx, dy := w.Delta(z.X, z.Y, x, y)
			if z.Contains(dx, dy) {
				return true
			}
		}
		return false
	}
	for i := range w.Obstacles {
		z := &w.Obstacles[i]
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
	if len(w.Obstacles) == 0 && len(w.SafeZones) == 0 {
		return nx, ny, false, 0
	}
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}

	var impactDX, impactDY float64
	if len(w.Obstacles) > 0 {
		if w.zIndex.obstReady {
			mask := w.zIndex.maskInAABB(w.zIndex.obstMasks, nx-radius, nx+radius, ny-radius, ny+radius)
			var checked uint64
			for mask != 0 {
				i := bits.TrailingZeros64(mask)
				bit := uint64(1) << uint(i)
				mask &^= bit
				checked |= bit
				px, py := w.pushOutsideZone(nx, ny, radius, w.Obstacles[i])
				if px != nx || py != ny {
					pushDX, pushDY := w.Delta(nx, ny, px, py)
					impactDX -= pushDX
					impactDY -= pushDY
					hitRock = true
					nx, ny = px, py
					// If pushed into a neighboring cell, include any unvisited obstacles there too.
					mask |= w.zIndex.maskInAABB(w.zIndex.obstMasks, nx-radius, nx+radius, ny-radius, ny+radius) &^ checked
				}
			}
		} else {
			for i := range w.Obstacles {
				px, py := w.pushOutsideZone(nx, ny, radius, w.Obstacles[i])
				if px != nx || py != ny {
					pushDX, pushDY := w.Delta(nx, ny, px, py)
					impactDX -= pushDX
					impactDY -= pushDY
					hitRock = true
					nx, ny = px, py
				}
			}
		}
	}
	if hitRock {
		impactAngle = math.Atan2(impactDY, impactDX)
	}

	if len(w.SafeZones) > 0 {
		if w.zIndex.safeReady {
			mask := w.zIndex.maskInAABB(w.zIndex.safeMasks, nx-radius, nx+radius, ny-radius, ny+radius)
			var checked uint64
			for mask != 0 {
				i := bits.TrailingZeros64(mask)
				bit := uint64(1) << uint(i)
				mask &^= bit
				checked |= bit
				z := &w.SafeZones[i]
				if z.BlocksBody(radius) {
					px, py := w.pushOutsideZone(nx, ny, radius, *z)
					if px != nx || py != ny {
						nx, ny = px, py
						mask |= w.zIndex.maskInAABB(w.zIndex.safeMasks, nx-radius, nx+radius, ny-radius, ny+radius) &^ checked
					}
				}
			}
		} else {
			for i := range w.SafeZones {
				z := &w.SafeZones[i]
				if z.BlocksBody(radius) {
					nx, ny = w.pushOutsideZone(nx, ny, radius, *z)
				}
			}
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

func (w *World) segmentCrossesZone(z *Zone, x1, y1, sx, sy, invLenSq float64) bool {
	ox, oy := w.Delta(x1, y1, z.X, z.Y)
	t := clamp((ox*sx+oy*sy)*invLenSq, 0, 1)
	cx := sx*t - ox
	cy := sy*t - oy
	bound := z.Radius + z.HalfLen
	if cx*cx+cy*cy >= bound*bound {
		return false
	}
	if z.HalfLen <= geomEpsilon {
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
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}
	if w.zIndex.obstReady {
		minX, maxX := x1, x1+sx
		if maxX < minX {
			minX, maxX = maxX, minX
		}
		minY, maxY := y1, y1+sy
		if maxY < minY {
			minY, maxY = maxY, minY
		}
		mask := w.zIndex.maskInAABB(w.zIndex.obstMasks, minX, maxX, minY, maxY)
		for mask != 0 {
			i := bits.TrailingZeros64(mask)
			mask &= mask - 1
			if w.segmentCrossesZone(&w.Obstacles[i], x1, y1, sx, sy, invLenSq) {
				return true
			}
		}
		return false
	}
	for i := range w.Obstacles {
		if w.segmentCrossesZone(&w.Obstacles[i], x1, y1, sx, sy, invLenSq) {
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
	if !w.zIndex.matches(w.Obstacles, w.SafeZones) {
		w.rebuildZoneIndex()
	}

	minX, maxX := x1, x1+sx
	if maxX < minX {
		minX, maxX = maxX, minX
	}
	minY, maxY := y1, y1+sy
	if maxY < minY {
		minY, maxY = maxY, minY
	}

	if len(w.Obstacles) > 0 {
		if w.zIndex.obstReady {
			mask := w.zIndex.maskInAABB(w.zIndex.obstMasks, minX, maxX, minY, maxY)
			for mask != 0 {
				i := bits.TrailingZeros64(mask)
				mask &= mask - 1
				if w.segmentCrossesZone(&w.Obstacles[i], x1, y1, sx, sy, invLenSq) {
					return false
				}
			}
		} else {
			for i := range w.Obstacles {
				if w.segmentCrossesZone(&w.Obstacles[i], x1, y1, sx, sy, invLenSq) {
					return false
				}
			}
		}
	}

	if len(w.SafeZones) > 0 {
		if w.zIndex.safeReady {
			mask := w.zIndex.maskInAABB(w.zIndex.safeMasks, minX, maxX, minY, maxY)
			for mask != 0 {
				i := bits.TrailingZeros64(mask)
				mask &= mask - 1
				z := &w.SafeZones[i]
				if !w.segmentCrossesZone(z, x1, y1, sx, sy, invLenSq) {
					continue
				}
				dx1, dy1 := w.Delta(z.X, z.Y, x1, y1)
				if !z.Contains(dx1, dy1) {
					return false
				}
				dx2, dy2 := w.Delta(z.X, z.Y, x2, y2)
				if !z.Contains(dx2, dy2) {
					return false
				}
			}
		} else {
			for i := range w.SafeZones {
				z := &w.SafeZones[i]
				if !w.segmentCrossesZone(z, x1, y1, sx, sy, invLenSq) {
					continue
				}
				dx1, dy1 := w.Delta(z.X, z.Y, x1, y1)
				if !z.Contains(dx1, dy1) {
					return false
				}
				dx2, dy2 := w.Delta(z.X, z.Y, x2, y2)
				if !z.Contains(dx2, dy2) {
					return false
				}
			}
		}
	}
	return true
}
