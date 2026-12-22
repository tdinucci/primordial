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

	// NumVisionSectors is the number of angular visual slices across an organism's FOV cone.
	NumVisionSectors = 5

	// CorpseDecayTicks is how long an uneaten carcass persists before decomposing into soil nutrients.
	CorpseDecayTicks = 450
)

// Zone represents a circular region in the world (fertile food area, danger area, refuge, or cave).
type Zone struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Radius    float64 `json:"radius"`
	Fertility float64 `json:"fertility,omitempty"` // Live [0, 1] fertility for abundant food zones
}

// Food represents an edible energy unit (natural plant or carcass) at a continuous 2D coordinate.
type Food struct {
	ID     uint64  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Energy float64 `json:"energy"`
	Corpse bool    `json:"corpse,omitempty"`
	Age    uint16  `json:"age,omitempty"`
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

// New creates a World with 4 corner caves, 5 depleting fertile zones, 5 danger zones, 50 hiding spots, and initial food.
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

	margin := caveRadius * 1.15
	w.CaveZones = []Zone{
		{X: margin, Y: margin, Radius: caveRadius},
		{X: width - margin, Y: margin, Radius: caveRadius},
		{X: margin, Y: height - margin, Radius: caveRadius},
		{X: width - margin, Y: height - margin, Radius: caveRadius},
	}

	w.FoodZones = w.placeZones(DefaultFoodZoneCount, foodRadius, w.CaveZones, rng)
	for i := range w.FoodZones {
		w.FoodZones[i].Fertility = 0.65 + rng.Float64()*0.35
	}

	avoidForDanger := make([]Zone, 0, len(w.FoodZones)+len(w.CaveZones))
	avoidForDanger = append(avoidForDanger, w.CaveZones...)
	avoidForDanger = append(avoidForDanger, w.FoodZones...)
	w.DangerZones = w.placeZones(DefaultDangerZoneCount, dangerRadius, avoidForDanger, rng)
	w.RefugeZones = w.placeZones(DefaultRefugeZoneCount, refugeRadius, w.CaveZones, rng)

	for i := 0; i < maxFood; i++ {
		w.spawnFood(rng, false)
	}
	w.RebuildFoodIndex()
	return w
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
	bestClearance := -1e9

	for attempt := 0; attempt < 40; attempt++ {
		cand := Zone{
			X:      rng.Float64() * w.Width,
			Y:      rng.Float64() * w.Height,
			Radius: radius,
		}
		minClearance := 1e9
		for _, z := range siblings {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			c := math.Hypot(dx, dy) - (cand.Radius + z.Radius)
			if c < minClearance {
				minClearance = c
			}
		}
		for _, z := range avoid {
			dx, dy := w.Delta(cand.X, cand.Y, z.X, z.Y)
			c := math.Hypot(dx, dy) - (cand.Radius + z.Radius)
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
	return best
}

func (w *World) relocateFoodZone(idx int, rng *rand.Rand) {
	siblings := make([]Zone, 0, len(w.FoodZones)-1)
	for i, z := range w.FoodZones {
		if i != idx {
			siblings = append(siblings, z)
		}
	}
	avoid := make([]Zone, 0, len(w.CaveZones)+len(w.DangerZones))
	avoid = append(avoid, w.CaveZones...)
	avoid = append(avoid, w.DangerZones...)

	nz := w.placeOneZone(w.FoodZones[idx].Radius, siblings, avoid, rng)
	nz.Fertility = 0.25
	w.FoodZones[idx] = nz
}

func (w *World) spawnFood(rng *rand.Rand, depleteZone bool) {
	var x, y float64
	chosenZone := -1

	totalFert := 0.0
	for _, z := range w.FoodZones {
		if z.Fertility > 0.05 {
			totalFert += z.Fertility
		}
	}

	for attempt := 0; attempt < 8; attempt++ {
		chosenZone = -1
		if totalFert > 0 && rng.Float64() < 0.80 {
			pick := rng.Float64() * totalFert
			acc := 0.0
			for i, z := range w.FoodZones {
				if z.Fertility <= 0.05 {
					continue
				}
				acc += z.Fertility
				if pick <= acc || i == len(w.FoodZones)-1 {
					chosenZone = i
					break
				}
			}
			if chosenZone >= 0 {
				z := w.FoodZones[chosenZone]
				angle := rng.Float64() * 2 * math.Pi
				dist := math.Sqrt(rng.Float64()) * z.Radius
				x, y = w.Wrap(z.X+math.Cos(angle)*dist, z.Y+math.Sin(angle)*dist)
			}
		} else {
			x = rng.Float64() * w.Width
			y = rng.Float64() * w.Height
		}
		if !w.InRefugeZone(x, y) && !w.InCaveZone(x, y) {
			break
		}
	}

	if depleteZone && chosenZone >= 0 {
		w.FoodZones[chosenZone].Fertility -= 0.0038
		if w.FoodZones[chosenZone].Fertility < 0 {
			w.FoodZones[chosenZone].Fertility = 0
		}
	}

	w.AddFood(x, y, w.FoodEnergy, false)
}

// AddFood places a food pellet or carcass at (x, y) (wrapped to world bounds).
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
// and counts how many active food items are visible within maxRange.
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

// SenseFoodSectors projects matching food (plant or corpse) within the creature's vision cone
// onto NumVisionSectors angular slices, returning the closest proximity [0, 1] per sector.
func (w *World) SenseFoodSectors(x, y, heading, halfFOV, maxRange float64, wantCorpse bool) [NumVisionSectors]float64 {
	var sectors [NumVisionSectors]float64
	if maxRange <= 0 || halfFOV <= 0 {
		return sectors
	}
	rangeSq := maxRange * maxRange
	invRange := 1.0 / maxRange
	invFOV := 1.0 / (2.0 * halfFOV)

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
		rel := wrapAngle(math.Atan2(fdy, fdx) - heading)
		if math.Abs(rel) > halfFOV {
			return
		}
		sec := int((rel + halfFOV) * invFOV * float64(NumVisionSectors))
		if sec >= NumVisionSectors {
			sec = NumVisionSectors - 1
		}
		if sec < 0 {
			sec = 0
		}
		prox := 1.0 - math.Sqrt(d2)*invRange
		if prox > sectors[sec] {
			sectors[sec] = prox
		}
	})
	return sectors
}

// SenseEnvironmentSectors projects danger zones (negative) and shelters (positive) within
// the organism's vision cone onto NumVisionSectors slices in [-1, 1].
func (w *World) SenseEnvironmentSectors(x, y, heading, halfFOV, maxRange float64, shelters []Zone) [NumVisionSectors]float64 {
	var sectors [NumVisionSectors]float64
	if maxRange <= 0 || halfFOV <= 0 {
		return sectors
	}
	invRange := 1.0 / maxRange
	invFOV := 1.0 / (2.0 * halfFOV)

	project := func(zones []Zone, sign float64) {
		for _, z := range zones {
			zdx, zdy := w.Delta(x, y, z.X, z.Y)
			centerDist := math.Hypot(zdx, zdy)
			ed := centerDist - z.Radius
			if ed > maxRange {
				continue
			}
			if ed < 0 {
				ed = 0
			}
			prox := 1.0 - ed*invRange
			rel := wrapAngle(math.Atan2(zdy, zdx) - heading)
			if math.Abs(rel) > halfFOV {
				continue
			}
			sec := int((rel + halfFOV) * invFOV * float64(NumVisionSectors))
			if sec >= NumVisionSectors {
				sec = NumVisionSectors - 1
			}
			if sec < 0 {
				sec = 0
			}
			val := sign * prox
			if math.Abs(val) > math.Abs(sectors[sec]) {
				sectors[sec] = val
			}
		}
	}

	project(shelters, 1.0)
	project(w.DangerZones, -1.0)
	return sectors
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

// CompactAndRegrow removes consumed food, decomposes aged corpses into soil nutrients,
// depletes/relocates exhausted fertile zones, and grows new plants during daytime.
func (w *World) CompactAndRegrow(rng *rand.Rand, daylight float64, isNight bool, seasonGrowth float64) {
	kept := w.Foods[:0]
	naturalCount := 0
	type sprout struct{ x, y float64 }
	var sprouts []sprout

	for _, f := range w.Foods {
		if f.Energy <= 0 {
			continue
		}
		if f.Corpse {
			f.Age++
			if f.Age >= CorpseDecayTicks {
				// Decompose corpse: enrich nearby fertile soil and occasionally sprout a plant.
				for i := range w.FoodZones {
					dx, dy := w.Delta(f.X, f.Y, w.FoodZones[i].X, w.FoodZones[i].Y)
					r := w.FoodZones[i].Radius * 1.25
					if dx*dx+dy*dy <= r*r {
						w.FoodZones[i].Fertility = math.Min(1.0, w.FoodZones[i].Fertility+0.04)
					}
				}
				if rng.Float64() < 0.35 && !w.InCaveZone(f.X, f.Y) && !w.InRefugeZone(f.X, f.Y) {
					sprouts = append(sprouts, sprout{f.X, f.Y})
				}
				continue
			}
		} else {
			naturalCount++
		}
		kept = append(kept, f)
	}
	w.Foods = kept

	for _, sp := range sprouts {
		if naturalCount < w.MaxFood {
			w.AddFood(sp.x, sp.y, w.FoodEnergy, false)
			naturalCount++
		}
	}

	// Update fertile zones: relocate exhausted patches and slowly regenerate healthy ones in sunlight.
	for i := range w.FoodZones {
		if w.FoodZones[i].Fertility <= 0.05 {
			w.relocateFoodZone(i, rng)
		} else if !isNight && daylight > 0 {
			w.FoodZones[i].Fertility = math.Min(1.0, w.FoodZones[i].Fertility+0.0012*daylight*seasonGrowth)
		}
	}

	if isNight || daylight <= 0 {
		return
	}

	missing := w.MaxFood - naturalCount
	if missing <= 0 {
		w.RegrowthAccum = 0
		return
	}

	dayFactor := daylight * 1.9 * seasonGrowth
	w.RegrowthAccum += (float64(missing)*w.RegrowthRate + float64(w.MaxFood)*0.004) * dayFactor
	toSpawn := int(w.RegrowthAccum)
	if toSpawn > missing {
		toSpawn = missing
	}
	if toSpawn > 0 {
		w.RegrowthAccum -= float64(toSpawn)
		for i := 0; i < toSpawn; i++ {
			w.spawnFood(rng, true)
		}
	}
}
