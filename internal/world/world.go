package world

import (
	"math"
	"math/rand/v2"
)

const (
	// FoodTileSize defines the effective world-unit tile size used to convert FoodDensity into MaxFood.
	FoodTileSize = 3.0
	// defaultCellSize is the spatial hash grid cell size in world units.
	defaultCellSize = 14.0

	DefaultFoodZoneCount   = 5
	DefaultDangerZoneCount = 5
	DefaultRefugeZoneCount = 50
	DefaultCaveZoneCount   = 4
)

// Zone represents a circular region in the world (fertile food area or lethal danger area).
type Zone struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Radius float64 `json:"radius"`
}

// Food represents an edible energy unit at a continuous 2D coordinate.
type Food struct {
	ID     uint64  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Energy float64 `json:"energy"`
	Corpse bool    `json:"corpse,omitempty"`
}

// SpatialGrid partitions 2D toroidal space into uniform cells for fast neighbor queries.
type SpatialGrid struct {
	width  float64
	height float64
	cellW  float64
	cellH  float64
	cols   int
	rows   int
	cells  [][]int
}

// NewSpatialGrid constructs a reusable spatial hash grid for a world of (width, height).
func NewSpatialGrid(width, height, cellSize float64) *SpatialGrid {
	if cellSize <= 0 {
		cellSize = defaultCellSize
	}
	cols := int(math.Floor(width / cellSize))
	rows := int(math.Floor(height / cellSize))
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return &SpatialGrid{
		width:  width,
		height: height,
		cellW:  width / float64(cols),
		cellH:  height / float64(rows),
		cols:   cols,
		rows:   rows,
		cells:  make([][]int, cols*rows),
	}
}

// Clear empties all cells while keeping backing slice capacity.
func (g *SpatialGrid) Clear() {
	for i := range g.cells {
		g.cells[i] = g.cells[i][:0]
	}
}

// Insert adds item index idx at world coordinate (x, y).
func (g *SpatialGrid) Insert(idx int, x, y float64) {
	cx := g.colOf(x)
	cy := g.rowOf(y)
	c := cy*g.cols + cx
	g.cells[c] = append(g.cells[c], idx)
}

func (g *SpatialGrid) colOf(x float64) int {
	cx := int(math.Floor(x / g.cellW))
	cx %= g.cols
	if cx < 0 {
		cx += g.cols
	}
	return cx
}

func (g *SpatialGrid) rowOf(y float64) int {
	cy := int(math.Floor(y / g.cellH))
	cy %= g.rows
	if cy < 0 {
		cy += g.rows
	}
	return cy
}

// VisitRange invokes fn for each item index in cells overlapping radius around (x, y).
// Each overlapping cell is visited at most once even on small toroidal worlds.
func (g *SpatialGrid) VisitRange(x, y, radius float64, fn func(idx int)) {
	rX := int(math.Ceil(radius / g.cellW))
	rY := int(math.Ceil(radius / g.cellH))
	cx := g.colOf(x)
	cy := g.rowOf(y)

	fullX := 2*rX+1 >= g.cols
	fullY := 2*rY+1 >= g.rows

	if fullX && fullY {
		for _, bucket := range g.cells {
			for _, idx := range bucket {
				fn(idx)
			}
		}
		return
	}

	minDY, maxDY := -rY, rY
	if fullY {
		minDY, maxDY = 0, g.rows-1
	}
	minDX, maxDX := -rX, rX
	if fullX {
		minDX, maxDX = 0, g.cols-1
	}

	for dy := minDY; dy <= maxDY; dy++ {
		ry := (cy + dy) % g.rows
		if ry < 0 {
			ry += g.rows
		}
		rowOff := ry * g.cols
		for dx := minDX; dx <= maxDX; dx++ {
			rx := (cx + dx) % g.cols
			if rx < 0 {
				rx += g.cols
			}
			for _, idx := range g.cells[rowOff+rx] {
				fn(idx)
			}
		}
	}
}

// World holds the continuous 2D toroidal environment, zones, food resources, and spatial index.
type World struct {
	Width        float64
	Height       float64
	FoodDensity  float64
	FoodEnergy   float64
	RegrowthRate float64
	MaxFood      int

	FoodZones   []Zone
	DangerZones []Zone
	RefugeZones []Zone
	CaveZones   []Zone

	Foods         []Food
	NextFoodID    uint64
	RegrowthAccum float64

	foodGrid *SpatialGrid
}

// New creates a World with 5 fertile food zones, 5 danger zones, and an initial food supply.
func New(width, height, foodDensity, foodEnergy, regrowthRate float64, rng *rand.Rand) *World {
	maxFood := int((width / FoodTileSize) * (height / FoodTileSize) * foodDensity)
	if foodDensity > 0 && maxFood < 1 {
		maxFood = 1
	}

	w := &World{
		Width:        width,
		Height:       height,
		FoodDensity:  foodDensity,
		FoodEnergy:   foodEnergy,
		RegrowthRate: regrowthRate,
		MaxFood:      maxFood,
		Foods:        make([]Food, 0, maxFood),
		NextFoodID:   1,
		foodGrid:     NewSpatialGrid(width, height, defaultCellSize),
	}

	minDim := math.Min(width, height)
	foodRadius := minDim * 0.11   // ~44 units on a 400x400 world
	dangerRadius := minDim * 0.08 // ~32 units on a 400x400 world
	refugeRadius := math.Max(4.0, math.Min(6.2, minDim*0.016))
	caveRadius := minDim * 0.06 // ~24 units in each corner on a 400x400 world

	// Place the 4 predator caves tucked into the 4 corners of the map.
	margin := caveRadius * 1.15
	w.CaveZones = []Zone{
		{X: margin, Y: margin, Radius: caveRadius},
		{X: width - margin, Y: margin, Radius: caveRadius},
		{X: margin, Y: height - margin, Radius: caveRadius},
		{X: width - margin, Y: height - margin, Radius: caveRadius},
	}

	w.FoodZones = w.placeZones(DefaultFoodZoneCount, foodRadius, w.CaveZones, rng)
	avoidForDanger := make([]Zone, 0, len(w.FoodZones)+len(w.CaveZones))
	avoidForDanger = append(avoidForDanger, w.CaveZones...)
	avoidForDanger = append(avoidForDanger, w.FoodZones...)
	w.DangerZones = w.placeZones(DefaultDangerZoneCount, dangerRadius, avoidForDanger, rng)
	w.RefugeZones = w.placeZones(DefaultRefugeZoneCount, refugeRadius, w.CaveZones, rng)

	for i := 0; i < maxFood; i++ {
		w.spawnFood(rng)
	}
	w.RebuildFoodIndex()
	return w
}

func (w *World) placeZones(count int, radius float64, avoid []Zone, rng *rand.Rand) []Zone {
	zones := make([]Zone, 0, count)
	for i := 0; i < count; i++ {
		best := Zone{
			X:      rng.Float64() * w.Width,
			Y:      rng.Float64() * w.Height,
			Radius: radius,
		}
		bestClearance := -1e9

		// Pick the best-spaced candidate from deterministic random trials.
		for attempt := 0; attempt < 40; attempt++ {
			cand := Zone{
				X:      rng.Float64() * w.Width,
				Y:      rng.Float64() * w.Height,
				Radius: radius,
			}
			minClearance := 1e9
			for _, z := range zones {
				dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
				c := math.Hypot(dx, dy) - (cand.Radius + z.Radius)
				if c < minClearance {
					minClearance = c
				}
			}
			for _, z := range avoid {
				dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
				c := math.Hypot(dx, dy) - (cand.Radius + z.Radius)
				// Strongly penalize overlapping avoided zones (e.g., caves) so refuges never sit inside them.
				if c < 0 {
					c -= 1000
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
		zones = append(zones, best)
	}
	return zones
}

func (w *World) spawnFood(rng *rand.Rand) {
	var x, y float64
	for attempt := 0; attempt < 8; attempt++ {
		// 80% of natural food spawns inside one of the fertile zones; 20% spawns across the open world.
		if len(w.FoodZones) > 0 && rng.Float64() < 0.80 {
			z := w.FoodZones[rng.IntN(len(w.FoodZones))]
			angle := rng.Float64() * 2 * math.Pi
			dist := math.Sqrt(rng.Float64()) * z.Radius
			x, y = w.Wrap(z.X+math.Cos(angle)*dist, z.Y+math.Sin(angle)*dist)
		} else {
			x = rng.Float64() * w.Width
			y = rng.Float64() * w.Height
		}
		if !w.InRefugeZone(x, y) && !w.InCaveZone(x, y) {
			break
		}
	}
	w.AddFood(x, y, w.FoodEnergy, false)
}

// AddFood places a food pellet at (x, y) (wrapped to world bounds).
func (w *World) AddFood(x, y, energy float64, corpse bool) {
	if energy <= 0 {
		return
	}
	wx, wy := w.Wrap(x, y)
	w.Foods = append(w.Foods, Food{
		ID:     w.NextFoodID,
		X:      wx,
		Y:      wy,
		Energy: energy,
		Corpse: corpse,
	})
	w.NextFoodID++
}

// InCaveZone reports whether (x, y) lies inside any predator cave.
func (w *World) InCaveZone(x, y float64) bool {
	for _, z := range w.CaveZones {
		dx, dy := w.Delta(x, y, z.X, z.Y)
		if dx*dx+dy*dy <= z.Radius*z.Radius {
			return true
		}
	}
	return false
}

// NearestCaveInCone returns the signed vector to the nearest cave visible within the vision cone
// (or any cave the organism is already inside) and the distance to its edge.
func (w *World) NearestCaveInCone(x, y, heading, halfFOV, maxRange float64) (dx, dy, edgeDist float64, found bool) {
	return w.nearestZoneInCone(w.CaveZones, x, y, heading, halfFOV, maxRange)
}

// InRefugeZone reports whether (x, y) lies inside any hiding spot.
func (w *World) InRefugeZone(x, y float64) bool {
	for _, z := range w.RefugeZones {
		dx, dy := w.Delta(x, y, z.X, z.Y)
		if dx*dx+dy*dy <= z.Radius*z.Radius {
			return true
		}
	}
	return false
}

// NearestRefugeInCone returns the signed vector to the nearest hiding spot visible within the vision cone
// (or any hiding spot the organism is already inside) and the distance to its edge.
func (w *World) NearestRefugeInCone(x, y, heading, halfFOV, maxRange float64) (dx, dy, edgeDist float64, found bool) {
	return w.nearestZoneInCone(w.RefugeZones, x, y, heading, halfFOV, maxRange)
}

// NearestDangerInCone returns the signed vector to the nearest danger zone visible within the vision cone
// (or any danger zone the organism is already inside) and the distance to its edge.
func (w *World) NearestDangerInCone(x, y, heading, halfFOV, maxRange float64) (dx, dy, edgeDist float64, found bool) {
	return w.nearestZoneInCone(w.DangerZones, x, y, heading, halfFOV, maxRange)
}

func (w *World) nearestZoneInCone(zones []Zone, x, y, heading, halfFOV, maxRange float64) (dx, dy, edgeDist float64, found bool) {
	bestEdge := maxRange
	for _, z := range zones {
		zdx, zdy := w.Delta(x, y, z.X, z.Y)
		centerDist := math.Hypot(zdx, zdy)
		ed := centerDist - z.Radius
		if ed < 0 {
			ed = 0
		}
		if ed > bestEdge {
			continue
		}
		// Inside a zone is always felt; outside requires the zone edge to intersect the vision cone.
		if ed > 0 && halfFOV < math.Pi {
			rel := math.Abs(wrapAngle(math.Atan2(zdy, zdx) - heading))
			angHalf := math.Asin(math.Min(1.0, z.Radius/centerDist))
			if rel > halfFOV+angHalf {
				continue
			}
		}
		if !found || ed < bestEdge {
			found = true
			bestEdge = ed
			dx = zdx
			dy = zdy
		}
	}
	return dx, dy, bestEdge, found
}

// PushOutOfRefuges moves a body of bodyRadius cleanly outside any hiding spot it overlaps.
func (w *World) PushOutOfRefuges(x, y, bodyRadius float64) (float64, float64) {
	for _, z := range w.RefugeZones {
		dx, dy := w.Delta(z.X, z.Y, x, y)
		minDist := z.Radius + bodyRadius
		dist := math.Hypot(dx, dy)
		if dist < minDist {
			if dist < 1e-6 {
				dx, dy, dist = 1, 0, 1
			}
			scale := minDist / dist
			x, y = w.Wrap(z.X+dx*scale, z.Y+dy*scale)
		}
	}
	return x, y
}

// InDangerZone reports whether (x, y) lies inside any danger zone.
func (w *World) InDangerZone(x, y float64) bool {
	for _, z := range w.DangerZones {
		dx, dy := w.Delta(x, y, z.X, z.Y)
		if dx*dx+dy*dy <= z.Radius*z.Radius {
			return true
		}
	}
	return false
}

// NearestDanger returns the signed vector to the nearest danger zone center and the distance
// to its edge (0 if inside) when within maxRange of the zone's edge.
func (w *World) NearestDanger(x, y, maxRange float64) (dx, dy, edgeDist float64, found bool) {
	bestEdge := maxRange
	for _, z := range w.DangerZones {
		zdx, zdy := w.Delta(x, y, z.X, z.Y)
		centerDist := math.Hypot(zdx, zdy)
		ed := centerDist - z.Radius
		if ed < 0 {
			ed = 0
		}
		if ed <= bestEdge {
			if !found || ed < bestEdge {
				found = true
				bestEdge = ed
				dx = zdx
				dy = zdy
			}
		}
	}
	return dx, dy, bestEdge, found
}

// Wrap maps (x, y) into [0, Width) x [0, Height) using toroidal wrap-around.
func (w *World) Wrap(x, y float64) (float64, float64) {
	x = math.Mod(x, w.Width)
	if x < 0 {
		x += w.Width
	}
	y = math.Mod(y, w.Height)
	if y < 0 {
		y += w.Height
	}
	return x, y
}

// Delta returns the shortest signed toroidal vector from (x1, y1) to (x2, y2).
func (w *World) Delta(x1, y1, x2, y2 float64) (float64, float64) {
	dx := x2 - x1
	if dx > w.Width*0.5 {
		dx -= w.Width
	} else if dx < -w.Width*0.5 {
		dx += w.Width
	}
	dy := y2 - y1
	if dy > w.Height*0.5 {
		dy -= w.Height
	} else if dy < -w.Height*0.5 {
		dy += w.Height
	}
	return dx, dy
}

// RebuildFoodIndex refreshes the spatial hash grid from active food items.
func (w *World) RebuildFoodIndex() {
	w.foodGrid.Clear()
	for i := range w.Foods {
		if w.Foods[i].Energy > 0 {
			w.foodGrid.Insert(i, w.Foods[i].X, w.Foods[i].Y)
		}
	}
}

// NearestFood finds the closest active food item within maxRange of (x, y)
// and also counts how many active food items are visible within maxRange.
// Returns idx == -1 if no food is in range.
func (w *World) NearestFood(x, y, maxRange float64) (idx int, dx, dy, dist float64, count int) {
	idx = -1
	bestDistSq := maxRange * maxRange
	rangeSq := bestDistSq

	w.foodGrid.VisitRange(x, y, maxRange, func(i int) {
		f := w.Foods[i]
		if f.Energy <= 0 {
			return
		}
		fdx, fdy := w.Delta(x, y, f.X, f.Y)
		d2 := fdx*fdx + fdy*fdy
		if d2 <= rangeSq {
			count++
			if d2 < bestDistSq || (d2 == bestDistSq && (idx < 0 || f.ID < w.Foods[idx].ID)) {
				bestDistSq = d2
				idx = i
				dx = fdx
				dy = fdy
			}
		}
	})

	if idx >= 0 {
		dist = math.Sqrt(bestDistSq)
	}
	return idx, dx, dy, dist, count
}

// NearestFoodByKind finds the closest active food item matching wantCorpse within maxRange.
func (w *World) NearestFoodByKind(x, y, maxRange float64, wantCorpse bool) (idx int, dx, dy, dist float64) {
	idx = -1
	bestDistSq := maxRange * maxRange
	rangeSq := bestDistSq

	w.foodGrid.VisitRange(x, y, maxRange, func(i int) {
		f := w.Foods[i]
		if f.Energy <= 0 || f.Corpse != wantCorpse {
			return
		}
		fdx, fdy := w.Delta(x, y, f.X, f.Y)
		d2 := fdx*fdx + fdy*fdy
		if d2 <= rangeSq {
			if d2 < bestDistSq || (d2 == bestDistSq && (idx < 0 || f.ID < w.Foods[idx].ID)) {
				bestDistSq = d2
				idx = i
				dx = fdx
				dy = fdy
			}
		}
	})

	if idx >= 0 {
		dist = math.Sqrt(bestDistSq)
	}
	return idx, dx, dy, dist
}

// NearestFoodInCone finds the closest active food item matching wantCorpse within maxRange
// and inside the organism's vision cone [heading-halfFOV, heading+halfFOV].
func (w *World) NearestFoodInCone(x, y, heading, halfFOV, maxRange float64, wantCorpse bool) (idx int, dx, dy, dist float64) {
	idx = -1
	bestDistSq := maxRange * maxRange
	rangeSq := bestDistSq

	w.foodGrid.VisitRange(x, y, maxRange, func(i int) {
		f := w.Foods[i]
		if f.Energy <= 0 || f.Corpse != wantCorpse {
			return
		}
		fdx, fdy := w.Delta(x, y, f.X, f.Y)
		d2 := fdx*fdx + fdy*fdy
		if d2 > rangeSq {
			return
		}
		if halfFOV < math.Pi && d2 > 1e-12 {
			if math.Abs(wrapAngle(math.Atan2(fdy, fdx)-heading)) > halfFOV {
				return
			}
		}
		if d2 < bestDistSq || (d2 == bestDistSq && (idx < 0 || f.ID < w.Foods[idx].ID)) {
			bestDistSq = d2
			idx = i
			dx = fdx
			dy = fdy
		}
	})

	if idx >= 0 {
		dist = math.Sqrt(bestDistSq)
	}
	return idx, dx, dy, dist
}

func wrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

// ConsumeFood marks food at idx as eaten and returns its energy (0 if already consumed).
func (w *World) ConsumeFood(idx int) float64 {
	if idx < 0 || idx >= len(w.Foods) {
		return 0
	}
	e := w.Foods[idx].Energy
	if e <= 0 {
		return 0
	}
	w.Foods[idx].Energy = 0
	return e
}

// CompactAndRegrow removes consumed food items and replenishes natural food during the day only,
// scaling smoothly with daylight across dawn and dusk transitions.
func (w *World) CompactAndRegrow(rng *rand.Rand, daylight float64, isNight bool) {
	kept := w.Foods[:0]
	naturalCount := 0
	for _, f := range w.Foods {
		if f.Energy > 0 {
			kept = append(kept, f)
			if !f.Corpse {
				naturalCount++
			}
		}
	}
	w.Foods = kept

	if isNight || daylight <= 0 {
		return
	}

	missing := w.MaxFood - naturalCount
	if missing <= 0 {
		w.RegrowthAccum = 0
		return
	}

	// Scale daytime photosynthesis so total 24-hour food inflow remains balanced despite zero night growth.
	dayFactor := daylight * 1.9
	w.RegrowthAccum += (float64(missing)*w.RegrowthRate + float64(w.MaxFood)*0.004) * dayFactor
	toSpawn := int(w.RegrowthAccum)
	if toSpawn > missing {
		toSpawn = missing
	}
	if toSpawn > 0 {
		w.RegrowthAccum -= float64(toSpawn)
		for i := 0; i < toSpawn; i++ {
			w.spawnFood(rng)
		}
	}
}
