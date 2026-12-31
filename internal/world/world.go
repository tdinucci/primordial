package world

import (
	"math"
	"math/rand/v2"
)

const (
	// FoodTileSize defines the effective world-unit tile size used to convert FoodDensity into MaxFood.
	FoodTileSize = 3.0

	DefaultFoodZoneCount = 8
	DefaultSafeZoneCount = 36
	DefaultObstacleCount = 10
	DefaultRidgeShare    = 0.40 // Share of solid obstacles shaped as elongated capsule ridges (rest are round boulders)

	// NumVisionSectors is the total number of angular visual slices across both eyes
	// (2 per eye: left-outer, left-inner, right-inner, right-outer).
	NumVisionSectors = 4

	// CorpseDecayTicks is the accumulated decay age at which an uneaten carcass finishes decomposing.
	// Warm corpses advance +3/tick (3,600t in Summer), slowing smoothly down to +1/tick (10,800t frozen in Winter)
	// so Winter die-offs persist into Spring and sustain obligate scavengers year-round.
	// Carcasses transition continuously from freshly killed (Decay=0) to fully rotted carrion (Decay=1)
	// over CorpseFullRotTicks decay units (~100t in Summer, ~300t in Winter), smoothly ramping ChemDecay
	// volatiles, visual discoloration, microbial energy loss, and fresh-meat -> carrion digestibility.
	CorpseDecayTicks       = 14400
	CorpseFullRotTicks     = 300
	corpseDecayStepWarm    = 3.0
	corpseDecayStepColdSub = 2.0
	corpseRotEnergyDecay   = 0.00008 // Fractional energy lost per decay-unit step at full rot (preserves ~55% at mid-life)
	foodMinRemainingEnergy = 0.1

	// PlantMaxAgeTicks is how long a natural plant lasts before wilting.
	PlantMaxAgeTicks = 3600
	// CoverPlantSpawnChance scales natural plant germination inside dark burrows/cover zones (0 = dark cave floor).
	CoverPlantSpawnChance = 0.0
)

const (
	// Biome sizes and terrain placement.
	foodZoneRadiusFrac       = 0.095
	largeSafeZoneRadiusFrac  = 0.040
	largeSafeZoneCount       = 5
	mediumSafeZoneEnd        = 16
	largeSafeRadiusMinFrac   = 0.048
	largeSafeRadiusSpanFrac  = 0.020
	mediumSafeRadiusMinFrac  = 0.024
	mediumSafeRadiusSpanFrac = 0.015
	smallSafeRadiusMinFrac   = 0.011
	smallSafeRadiusSpanFrac  = 0.010
	obstacleRadiusMinFrac    = 0.024
	obstacleRadiusSpanFrac   = 0.028
	ridgeRadiusMinFrac       = 0.014 // Half-thickness of elongated capsule rock ridges (~11-18u thick on 520x320)
	ridgeRadiusSpanFrac      = 0.008
	ridgeHalfLenMinFrac      = 0.040 // Half-length of capsule centerline (~44-88u total ridge span on 520x320)
	ridgeHalfLenSpanFrac     = 0.045

	// Oasis fertility dynamics: seasonal bloom waves rotate across oases and overgrazed patches
	// dry down before recovering, rewarding migration across open ground.
	oasisInitFertMin      = 0.55
	oasisInitFertSpan     = 0.45
	oasisFertFloor        = 0.15
	oasisRadiusBase       = 0.50
	oasisRadiusSpan       = 0.50
	oasisDormantDrain     = 0.00045
	oasisFertRecoveryRate = 0.00340
	oasisBloomMinFactor   = 0.15
	oasisBloomSpanFactor  = 2.60
	oasisSpawnDepletion   = 0.0019

	// Chemical emissions from plants and carcasses (volatile carrion odor carries much farther than foliage).
	plantScentBase     = 0.004
	plantScentDayAdd   = 0.008
	corpseScentMin     = 0.045
	corpseScentWarmAdd = 0.025

	// Food spawning, aging, decomposition, and logistic regrowth.
	plantAgeStepNormal         = 1
	corpseFertilityRadiusScale = 1.25
	corpseFertilityBonus       = 0.04
	corpseSproutChance         = 0.35
	corpseSproutEnergyMinFrac  = 0.80
	corpseSproutEnergySpanFrac = 0.40
	wiltedPlantFertilityBonus  = 0.005
	foodSpawnAttempts          = 8
	foodSpawnOasisProb         = 0.75
	windSpawnLocalFert         = 0.35
	defaultSpawnLocalFert      = 0.50
	plantEnergyBaseFrac        = 0.65
	plantEnergyFertFrac        = 0.70
	plantEnergyNoiseAmp        = 0.30
	plantEnergyMin             = 5.0
	plantEnergyMax             = 20.0
	regrowthWindStockFloor     = 0.30
	regrowthFertStockWeight    = 0.65
	regrowthPlantStockWeight   = 1.05
	regrowthDaylightScale      = 1.40
)

// Food represents an edible energy unit (natural plant or carcass) at a continuous 2D coordinate.
type Food struct {
	ID     uint64  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Energy float64 `json:"energy"`
	Corpse bool    `json:"corpse,omitempty"`
	Age    uint16  `json:"age,omitempty"`
	Decay  float64 `json:"decay,omitempty"` // Continuous rot progress in [0, 1] for carcasses (0 = fresh, 1 = fully rotted)
	ColorR float64 `json:"color_r,omitempty"`
	ColorG float64 `json:"color_g,omitempty"`
	ColorB float64 `json:"color_b,omitempty"`
}

// DecayProgress returns continuous carcass rot progress in [0, 1] (0 = freshly killed, 1 = fully rotted).
// Natural plants always return 0.
func (f Food) DecayProgress() float64 {
	if !f.Corpse {
		return 0
	}
	if f.Decay > 0 {
		return clamp(f.Decay, 0, 1)
	}
	return clamp(float64(f.Age)/float64(CorpseFullRotTicks), 0, 1)
}

// HasColor reports whether this food item carries an explicit inherited RGB cuticle colour.
func (f Food) HasColor() bool {
	return f.ColorR > 0 || f.ColorG > 0 || f.ColorB > 0
}

// WorldOptions configures optional terrain counts, ridge share, carcass decay timing, and spatial climate gradients.
// Zero values fall back to the original baseline defaults.
type WorldOptions struct {
	FoodZoneCount      int
	SafeZoneCount      int
	ObstacleCount      int
	RidgeShare         float64
	ThermalGradient    float64
	CorpseFullRotTicks uint16
	CorpseDecayTicks   uint16
}

// World holds the continuous 2D toroidal environment, circular zones, food resources, and spatial index.
type World struct {
	Width              float64
	Height             float64
	FoodDensity        float64
	FoodEnergy         float64
	RegrowthRate       float64
	MaxFood            int
	ThermalGradient    float64
	CorpseFullRotTicks uint16
	CorpseDecayTicks   uint16

	FoodZones []Zone
	SafeZones []Zone
	Obstacles []Zone

	Chemicals     [NumChemicals][]float32
	scentScratch  [NumChemicals][]float32
	solidScent    []bool
	Foods         []Food
	NextFoodID    uint64
	RegrowthAccum float64

	foodGrid *SpatialGrid
	zIndex   zoneIndex
}

// New creates a World with baseline cover zones, terrain barriers, fertile oases, and staggered-age initial plants.
func New(width, height, foodDensity, foodEnergy, regrowthRate float64, rng *rand.Rand) *World {
	return NewWithOptions(width, height, foodDensity, foodEnergy, regrowthRate, WorldOptions{}, rng)
}

// NewWithOptions creates a World with configurable terrain zone counts and spatial thermal gradient.
func NewWithOptions(width, height, foodDensity, foodEnergy, regrowthRate float64, opts WorldOptions, rng *rand.Rand) *World {
	maxFood := int((width / FoodTileSize) * (height / FoodTileSize) * foodDensity)
	if foodDensity > 0 && maxFood < 1 {
		maxFood = 1
	}

	fullRot := opts.CorpseFullRotTicks
	if fullRot == 0 {
		fullRot = CorpseFullRotTicks
	}
	decayTicks := opts.CorpseDecayTicks
	if decayTicks == 0 {
		decayTicks = CorpseDecayTicks
	}
	if decayTicks < fullRot {
		decayTicks = fullRot
	}

	w := &World{
		Width:              width,
		Height:             height,
		FoodDensity:        foodDensity,
		FoodEnergy:         foodEnergy,
		RegrowthRate:       regrowthRate,
		MaxFood:            maxFood,
		ThermalGradient:    clamp(opts.ThermalGradient, 0, 1),
		CorpseFullRotTicks: fullRot,
		CorpseDecayTicks:   decayTicks,
		Foods:              make([]Food, 0, maxFood),
		NextFoodID:         1,
		foodGrid:           NewSpatialGrid(width, height, defaultGridCellSize),
	}
	for c := 0; c < NumChemicals; c++ {
		w.Chemicals[c] = make([]float32, ScentCols*ScentRows)
		w.scentScratch[c] = make([]float32, ScentCols*ScentRows)
	}

	w.initTerrainAndZones(rng, opts)

	for i := 0; i < maxFood; i++ {
		w.spawnFood(rng, false)
		if len(w.Foods) > 0 {
			w.Foods[len(w.Foods)-1].Age = uint16(rng.IntN(PlantMaxAgeTicks))
		}
	}
	w.RebuildFoodIndex()
	return w
}

// LatitudePoleFactor returns a smooth C∞ toroidal latitude factor in [0, 1]:
// 0.0 at the warm equator (y = Height/2) and 1.0 at the wrapped top/bottom poles (y = 0, Height).
func (w *World) LatitudePoleFactor(y float64) float64 {
	if w.Height <= 0 {
		return 0.5
	}
	normY := math.Mod(y, w.Height)
	if normY < 0 {
		normY += w.Height
	}
	return (1.0 - math.Cos(2.0*math.Pi*(normY/w.Height-0.5))) * 0.5
}

// LocalAmbientCold returns the physical ambient cold [0, 1] at world coordinate y.
// When ThermalGradient == 0, returns globalCold unchanged (exact baseline behavior).
func (w *World) LocalAmbientCold(globalCold, y float64) float64 {
	if w.ThermalGradient <= 0 {
		return clamp(globalCold, 0, 1)
	}
	pole := w.LatitudePoleFactor(y)
	return clamp(globalCold+w.ThermalGradient*(pole-0.5), 0, 1)
}

func (w *World) initTerrainAndZones(rng *rand.Rand, opts WorldOptions) {
	worldScale := math.Sqrt(w.Width * w.Height)
	foodRadius := worldScale * foodZoneRadiusFrac

	safeCount := opts.SafeZoneCount
	if safeCount <= 0 {
		safeCount = DefaultSafeZoneCount
	}
	obstacleCount := opts.ObstacleCount
	if obstacleCount <= 0 {
		obstacleCount = DefaultObstacleCount
	}
	foodCount := opts.FoodZoneCount
	if foodCount <= 0 {
		foodCount = DefaultFoodZoneCount
	}

	largeCount := largeSafeZoneCount
	medEnd := mediumSafeZoneEnd
	if safeCount != DefaultSafeZoneCount {
		largeCount = max(1, int(math.Round(float64(safeCount)*float64(largeSafeZoneCount)/float64(DefaultSafeZoneCount))))
		medEnd = min(safeCount, max(largeCount, int(math.Round(float64(safeCount)*float64(mediumSafeZoneEnd)/float64(DefaultSafeZoneCount)))))
	}

	// Varied-size circular cover zones.
	w.SafeZones = make([]Zone, 0, safeCount)
	for i := 0; i < safeCount; i++ {
		var r float64
		switch {
		case i < largeCount:
			r = worldScale * (largeSafeRadiusMinFrac + rng.Float64()*largeSafeRadiusSpanFrac)
		case i < medEnd:
			r = worldScale * (mediumSafeRadiusMinFrac + rng.Float64()*mediumSafeRadiusSpanFrac)
		default:
			r = worldScale * (smallSafeRadiusMinFrac + rng.Float64()*smallSafeRadiusSpanFrac)
		}
		w.SafeZones = append(w.SafeZones, w.placeOneZone(r, w.SafeZones, nil, rng))
	}

	// Solid rock barriers (mix of elongated capsule ridges and round boulders) blocking movement,
	// line of sight, and chemical scent diffusion.
	ridgeShare := opts.RidgeShare
	if ridgeShare <= 0 {
		ridgeShare = DefaultRidgeShare
	}
	ridgeCount := int(math.Round(float64(obstacleCount) * clamp(ridgeShare, 0, 1)))
	w.Obstacles = make([]Zone, 0, obstacleCount)
	for i := 0; i < obstacleCount; i++ {
		if i < ridgeCount {
			r := worldScale * (ridgeRadiusMinFrac + rng.Float64()*ridgeRadiusSpanFrac)
			halfLen := worldScale * (ridgeHalfLenMinFrac + rng.Float64()*ridgeHalfLenSpanFrac)
			angle := rng.Float64() * math.Pi
			w.Obstacles = append(w.Obstacles, w.placeOneCapsuleZone(r, halfLen, angle, w.Obstacles, w.SafeZones, rng))
		} else {
			r := worldScale * (obstacleRadiusMinFrac + rng.Float64()*obstacleRadiusSpanFrac)
			w.Obstacles = append(w.Obstacles, w.placeOneZone(r, w.Obstacles, w.SafeZones, rng))
		}
	}
	w.RebuildObstacleCache()

	// Large cover zones and rock barriers act as keep-out anchors for oases.
	keepOut := make([]Zone, 0, len(w.Obstacles)+largeCount)
	for _, z := range w.SafeZones {
		if z.Radius >= worldScale*largeSafeZoneRadiusFrac {
			keepOut = append(keepOut, z)
		}
	}
	keepOut = append(keepOut, w.Obstacles...)

	// Uniform pulsing oases: each breathes between oasisFertFloor and 1.0 fertility.
	w.FoodZones = w.placeZones(foodCount, foodRadius, keepOut, rng)
	for i := range w.FoodZones {
		z := &w.FoodZones[i]
		z.BaseRadius = foodRadius
		z.Fertility = oasisInitFertMin + rng.Float64()*oasisInitFertSpan
		z.Radius = foodRadius * (oasisRadiusBase + oasisRadiusSpan*math.Sqrt(z.Fertility))
	}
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

// AddFood places a food pellet or generic carcass at (x, y) (wrapped to world bounds).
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

// AddCorpse places a freshly dead carcass at (x, y) preserving the organism's physical RGB coloration.
func (w *World) AddCorpse(x, y, energy, r, g, b float64) {
	if energy <= 0 {
		return
	}
	wx, wy := w.Wrap(x, y)
	w.Foods = append(w.Foods, Food{
		ID:     w.NextFoodID,
		X:      wx,
		Y:      wy,
		Energy: energy,
		Corpse: true,
		ColorR: clamp(r, 0, 1),
		ColorG: clamp(g, 0, 1),
		ColorB: clamp(b, 0, 1),
	})
	w.NextFoodID++
}

// ConsumeFoodAmount removes up to maxAmount of raw energy from food at idx and returns
// the amount actually consumed, leaving any remainder on the ground for subsequent bites.
func (w *World) ConsumeFoodAmount(idx int, maxAmount float64) float64 {
	if idx < 0 || idx >= len(w.Foods) || maxAmount <= 0 {
		return 0
	}
	e := w.Foods[idx].Energy
	if e <= 0 {
		return 0
	}
	if maxAmount >= e || e-maxAmount <= foodMinRemainingEnergy {
		w.Foods[idx].Energy = 0
		return e
	}
	w.Foods[idx].Energy = e - maxAmount
	return maxAmount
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
		if d2 <= rangeSq && (d2 < bestDistSq || (d2 == bestDistSq && (idx < 0 || f.ID < w.Foods[idx].ID))) {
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

// VisitFoodIndexInRange invokes fn with the index and Food value for every active item within maxRange.
func (w *World) VisitFoodIndexInRange(x, y, maxRange float64, fn func(idx int, f Food, dx, dy, distSq float64)) {
	if maxRange <= 0 {
		return
	}
	rangeSq := maxRange * maxRange
	w.foodGrid.VisitRange(x, y, maxRange, func(i int) {
		f := w.Foods[i]
		if f.Energy <= 0 {
			return
		}
		fdx, fdy := w.Delta(x, y, f.X, f.Y)
		d2 := fdx*fdx + fdy*fdy
		if d2 <= rangeSq {
			fn(i, f, fdx, fdy, d2)
		}
	})
}

// VisitFoodInRange invokes fn for every active plant or corpse within maxRange of (x, y).
func (w *World) VisitFoodInRange(x, y, maxRange float64, fn func(Food)) {
	w.VisitFoodIndexInRange(x, y, maxRange, func(_ int, f Food, _, _, _ float64) {
		fn(f)
	})
}

type sproutPoint struct {
	x, y float64
}

// CompactAndRegrow removes consumed food, wilts aged plants, decays carcasses into soil nutrients
// (slowing decay in cold/Winter), rotates seasonal oasis bloom waves, and grows new plants in daylight.
func (w *World) CompactAndRegrow(rng *rand.Rand, daylight float64, isNight bool, seasonGrowth, ambientCold, seasonPhase float64) {
	w.DecayChemicals()
	w.EmitBurrowScent()

	naturalCount, sprouts := w.ageAndDecomposeFood(rng, daylight, ambientCold)
	for _, sp := range sprouts {
		if naturalCount < w.MaxFood {
			energy := w.FoodEnergy * (corpseSproutEnergyMinFrac + rng.Float64()*corpseSproutEnergySpanFrac)
			w.AddFood(sp.x, sp.y, energy, false)
			naturalCount++
		}
	}

	w.updateFoodZones(daylight, isNight, seasonGrowth, seasonPhase)
	w.regrowPlants(rng, naturalCount, daylight, isNight, seasonGrowth)
}

func (w *World) ageAndDecomposeFood(rng *rand.Rand, daylight, ambientCold float64) (naturalCount int, sprouts []sproutPoint) {
	globalCorpseAgeStep := uint16(clampInt(int(math.Round(corpseDecayStepWarm-corpseDecayStepColdSub*clamp(ambientCold, 0, 1))), 1, int(corpseDecayStepWarm)))
	plantEmit := plantScentBase + plantScentDayAdd*clamp(daylight, 0, 1)
	globalWarmth := 1.0 - clamp(ambientCold, 0, 1)

	kept := w.Foods[:0]
	for _, f := range w.Foods {
		if f.Energy <= 0 {
			continue
		}
		if f.Corpse {
			corpseAgeStep := globalCorpseAgeStep
			warmth := globalWarmth
			if w.ThermalGradient > 0 {
				localCold := w.LocalAmbientCold(ambientCold, f.Y)
				corpseAgeStep = uint16(clampInt(int(math.Round(corpseDecayStepWarm-corpseDecayStepColdSub*localCold)), 1, int(corpseDecayStepWarm)))
				warmth = 1.0 - localCold
			}
			f.Age += corpseAgeStep
			fullRot := w.CorpseFullRotTicks
			if fullRot == 0 {
				fullRot = CorpseFullRotTicks
			}
			decayLimit := w.CorpseDecayTicks
			if decayLimit == 0 {
				decayLimit = CorpseDecayTicks
			}
			f.Decay = clamp(float64(f.Age)/float64(fullRot), 0, 1)
			if f.Decay > 0 {
				// Decay volatiles and microbial energy loss ramp smoothly with continuous rot progress
				// (0 at fresh death -> full strength at Decay=1), faster in warmth and slower when frozen.
				w.DepositChemical(ChemDecay, f.X, f.Y, f.Decay*(corpseScentMin+corpseScentWarmAdd*warmth))
				f.Energy *= math.Max(0, 1.0-corpseRotEnergyDecay*f.Decay*float64(corpseAgeStep))
			}
			if f.Age >= decayLimit || f.Energy <= foodMinRemainingEnergy {
				w.enrichNearbyFoodZones(f.X, f.Y, corpseFertilityRadiusScale, corpseFertilityBonus)
				if rng.Float64() < corpseSproutChance && !w.InObstacle(f.X, f.Y) && (!w.InSafeZone(f.X, f.Y) || rng.Float64() < CoverPlantSpawnChance) {
					sprouts = append(sprouts, sproutPoint{f.X, f.Y})
				}
				continue
			}
		} else {
			w.DepositChemical(ChemPlant, f.X, f.Y, plantEmit)
			f.Age += plantAgeStepNormal
			if f.Age >= PlantMaxAgeTicks {
				w.enrichNearbyFoodZones(f.X, f.Y, 1.0, wiltedPlantFertilityBonus)
				continue
			}
			naturalCount++
		}
		kept = append(kept, f)
	}
	w.Foods = kept
	return naturalCount, sprouts
}

func (w *World) enrichNearbyFoodZones(x, y, radiusScale, bonus float64) {
	for i := range w.FoodZones {
		dx, dy := w.Delta(x, y, w.FoodZones[i].X, w.FoodZones[i].Y)
		r := w.FoodZones[i].Radius * radiusScale
		if dx*dx+dy*dy <= r*r {
			w.FoodZones[i].Fertility = math.Min(1.0, w.FoodZones[i].Fertility+bonus)
		}
	}
}

func (w *World) updateFoodZones(daylight float64, isNight bool, seasonGrowth, seasonPhase float64) {
	n := len(w.FoodZones)
	for i := range w.FoodZones {
		z := &w.FoodZones[i]
		if z.BaseRadius <= 0 {
			z.BaseRadius = z.Radius
		}
		phaseOffset := 0.0
		if n > 0 {
			phaseOffset = 2 * math.Pi * float64(i) / float64(n)
		}
		bloom := 0.5 + 0.5*math.Sin(seasonPhase*2*math.Pi+phaseOffset)
		bloomRecovery := oasisBloomMinFactor + oasisBloomSpanFactor*bloom

		if !isNight && daylight > 0 {
			latScale := 1.0
			if w.ThermalGradient > 0 {
				latScale = clamp(1.0-0.65*w.ThermalGradient*w.LatitudePoleFactor(z.Y), 0.20, 1.0)
			}
			z.Fertility = math.Min(1.0, z.Fertility+oasisFertRecoveryRate*bloomRecovery*daylight*seasonGrowth*latScale)
		}
		if dormant := 1.0 - bloom; dormant > 0 && z.Fertility > oasisFertFloor {
			z.Fertility = math.Max(oasisFertFloor, z.Fertility-oasisDormantDrain*dormant)
		}
		z.Radius = z.BaseRadius * (oasisRadiusBase + oasisRadiusSpan*math.Sqrt(z.Fertility))
	}
}

func (w *World) regrowPlants(rng *rand.Rand, naturalCount int, daylight float64, isNight bool, seasonGrowth float64) {
	if isNight || daylight <= 0 {
		return
	}
	missing := w.MaxFood - naturalCount
	if missing <= 0 {
		w.RegrowthAccum = 0
		return
	}

	maxF := float64(w.MaxFood)
	room := float64(missing) / maxF
	plantFrac := float64(naturalCount) / maxF
	fertFrac := 0.0
	if len(w.FoodZones) > 0 {
		sumFert := 0.0
		for _, z := range w.FoodZones {
			sumFert += z.Fertility
		}
		fertFrac = sumFert / float64(len(w.FoodZones))
	}
	effectiveStock := maxF * (regrowthWindStockFloor + regrowthFertStockWeight*fertFrac + regrowthPlantStockWeight*plantFrac)
	dayFactor := daylight * regrowthDaylightScale * seasonGrowth
	w.RegrowthAccum += effectiveStock * room * w.RegrowthRate * dayFactor
	toSpawn := min(int(w.RegrowthAccum), missing)
	if toSpawn > 0 {
		w.RegrowthAccum -= float64(toSpawn)
		for i := 0; i < toSpawn; i++ {
			w.spawnFood(rng, true)
		}
	}
}

func (w *World) spawnFood(rng *rand.Rand, depleteZone bool) {
	var x, y float64
	chosenZone := -1
	localFert := defaultSpawnLocalFert

	totalFert := 0.0
	for _, z := range w.FoodZones {
		totalFert += z.Fertility
	}

	for attempt := 0; attempt < foodSpawnAttempts; attempt++ {
		chosenZone = -1
		if totalFert > 0 && rng.Float64() < foodSpawnOasisProb {
			pick := rng.Float64() * totalFert
			acc := 0.0
			for i, z := range w.FoodZones {
				acc += z.Fertility
				if pick <= acc || i == len(w.FoodZones)-1 {
					chosenZone = i
					break
				}
			}
			if chosenZone >= 0 {
				z := w.FoodZones[chosenZone]
				localFert = z.Fertility
				angle := rng.Float64() * 2 * math.Pi
				dist := math.Sqrt(rng.Float64()) * z.Radius
				x, y = w.Wrap(z.X+math.Cos(angle)*dist, z.Y+math.Sin(angle)*dist)
			}
		} else {
			x = rng.Float64() * w.Width
			y = rng.Float64() * w.Height
			localFert = windSpawnLocalFert
		}
		if !w.InObstacle(x, y) && (!w.InSafeZone(x, y) || rng.Float64() < CoverPlantSpawnChance) {
			break
		}
	}
	if w.InSafeZone(x, y) && rng.Float64() >= CoverPlantSpawnChance {
		return
	}
	if w.ThermalGradient > 0 && depleteZone {
		// Frozen polar latitudes germinate fewer plants, keeping equatorial oases lush while
		// leaving cold tundra bands sparse (and rich in long-frozen carcasses).
		germProb := clamp(1.0-0.70*w.ThermalGradient*w.LatitudePoleFactor(y), 0.20, 1.0)
		if rng.Float64() > germProb {
			return
		}
	}

	if depleteZone && chosenZone >= 0 {
		z := &w.FoodZones[chosenZone]
		z.Fertility = math.Max(oasisFertFloor, z.Fertility-oasisSpawnDepletion)
	}

	maxE := math.Max(plantEnergyMax, w.FoodEnergy*1.5)
	energy := w.FoodEnergy * (plantEnergyBaseFrac + plantEnergyFertFrac*localFert + (rng.Float64()-0.5)*plantEnergyNoiseAmp)
	w.AddFood(x, y, clamp(energy, plantEnergyMin, maxE), false)
}

func clamp(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(hi, v))
}
