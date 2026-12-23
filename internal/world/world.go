package world

import (
	"math"
	"math/rand/v2"
)

const (
	// FoodTileSize defines the effective world-unit tile size used to convert FoodDensity into MaxFood.
	FoodTileSize = 3.0

	DefaultFoodZoneCount   = 8
	DefaultDangerZoneCount = 5
	DefaultSafeZoneCount   = 36
	DefaultObstacleCount   = 10

	// NumVisionSectors is the number of angular visual slices across an organism's FOV cone.
	NumVisionSectors = 5

	// CorpseDecayBudget is the accumulated decay age at which an uneaten carcass decomposes.
	// Warm corpses advance +4/tick (450t in Summer), slowing smoothly down to +1/tick (1,800t frozen in Winter).
	CorpseDecayTicks       = 1800
	corpseDecayStepWarm    = 4.0
	corpseDecayStepColdSub = 3.0

	// PlantMaxAgeTicks is how long a natural plant lasts before wilting (ages 2x faster in Drought).
	PlantMaxAgeTicks = 1800
	// CoverPlantSpawnChance scales natural plant germination inside cover zones relative to open ground.
	CoverPlantSpawnChance = 0.12
)

const (
	// Weather growth multipliers and Markov transition parameters.
	weatherMildGrowthFactor    = 1.00
	weatherRainGrowthFactor    = 1.65
	weatherDroughtGrowthFactor = 0.42
	weatherSeasonGrowthMin     = 0.30
	weatherSeasonGrowthMax     = 1.50
	weatherRainChanceMin       = 0.14
	weatherRainChanceSpan      = 0.22
	weatherDroughtChanceMax    = 0.36
	weatherDroughtChanceSpan   = 0.18
	weatherMinTicks            = 280
	weatherSpanTicks           = 500

	// Biome sizes and terrain placement.
	foodZoneRadiusFrac       = 0.095
	dangerZoneRadiusMinFrac  = 0.055
	dangerZoneRadiusSpanFrac = 0.025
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

	// Oasis fertility dynamics: seasonal bloom waves rotate across oases so herds must scout and migrate.
	oasisInitFertMin       = 0.55
	oasisInitFertSpan      = 0.45
	oasisFertFloor         = 0.25
	oasisRadiusBase        = 0.50
	oasisRadiusSpan        = 0.50
	oasisDroughtDrain      = 0.00025
	oasisDormantDrain      = 0.00045
	oasisFertRecoveryRate  = 0.00180
	oasisBloomMinFactor    = 0.15
	oasisBloomSpanFactor   = 2.60
	oasisSpawnDepletion    = 0.0015
	rainMoistureMultiplier = 2.4

	// Ephemeral danger zone lifecycle (uniform across all hazards).
	dangerLifeMinTicks     = 420
	dangerLifeSpanTicks    = 580
	dangerRespawnMinTicks  = 220
	dangerRespawnSpanTicks = 420
	dangerFadeTicks        = 80

	// Environment sector projection inner-core skip fraction.
	envZoneInnerSkipFrac = 0.5

	// Food spawning, aging, decomposition, and logistic regrowth.
	plantAgeStepNormal         = 1
	plantAgeStepDrought        = 2
	corpseFertilityRadiusScale = 1.25
	corpseFertilityBonus       = 0.04
	corpseSproutChance         = 0.35
	corpseSproutEnergyMinFrac  = 0.80
	corpseSproutEnergySpanFrac = 0.40
	wiltedPlantFertilityBonus  = 0.005
	foodSpawnAttempts          = 8
	foodSpawnOasisProb         = 0.62
	foodSpawnSeedProbCutoff    = 0.90
	foodSpawnZonePointTries    = 6
	seedClusterDistMin         = 4.0
	seedClusterDistSpan        = 11.0
	seedClusterLocalFert       = 0.45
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
	regrowthDaylightScale      = 1.9
	minCombinedClimateGrowth   = 0.22 // Prevents Winter + Drought compounding into a total food wipeout
)

// WeatherKind represents the stochastic global weather regime.
type WeatherKind uint8

const (
	WeatherMild WeatherKind = iota
	WeatherRain
	WeatherDrought
)

func (wk WeatherKind) String() string {
	switch wk {
	case WeatherRain:
		return "Rain"
	case WeatherDrought:
		return "Drought"
	default:
		return "Mild"
	}
}

// GrowthFactor returns the plant regrowth multiplier for this weather regime.
func (wk WeatherKind) GrowthFactor() float64 {
	switch wk {
	case WeatherRain:
		return weatherRainGrowthFactor
	case WeatherDrought:
		return weatherDroughtGrowthFactor
	default:
		return weatherMildGrowthFactor
	}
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
	SafeZones   []Zone
	Obstacles   []Zone

	ScentHerb     []float32
	ScentCarr     []float32
	ScentCarn     []float32
	Foods         []Food
	NextFoodID    uint64
	RegrowthAccum float64

	Weather          WeatherKind
	WeatherTicks     uint64
	DangerSpawnTicks uint64

	foodGrid *SpatialGrid
}

// New creates a World with cover zones, terrain barriers, fertile oases, ephemeral hazards,
// stochastic weather, and staggered-age initial plants.
func New(width, height, foodDensity, foodEnergy, regrowthRate float64, rng *rand.Rand) *World {
	maxFood := int((width / FoodTileSize) * (height / FoodTileSize) * foodDensity)
	if foodDensity > 0 && maxFood < 1 {
		maxFood = 1
	}

	w := &World{
		Width:            width,
		Height:           height,
		FoodDensity:      foodDensity,
		FoodEnergy:       foodEnergy,
		RegrowthRate:     regrowthRate,
		MaxFood:          maxFood,
		ScentHerb:        make([]float32, ScentCols*ScentRows),
		ScentCarr:        make([]float32, ScentCols*ScentRows),
		ScentCarn:        make([]float32, ScentCols*ScentRows),
		Foods:            make([]Food, 0, maxFood),
		NextFoodID:       1,
		Weather:          WeatherMild,
		WeatherTicks:     weatherMinTicks + uint64(rng.IntN(weatherSpanTicks)),
		DangerSpawnTicks: dangerRespawnMinTicks + uint64(rng.IntN(dangerRespawnSpanTicks)),
		foodGrid:         NewSpatialGrid(width, height, defaultGridCellSize),
	}

	w.initTerrainAndZones(rng)

	for i := 0; i < maxFood; i++ {
		w.spawnFood(rng, false)
		if len(w.Foods) > 0 {
			w.Foods[len(w.Foods)-1].Age = uint16(rng.IntN(PlantMaxAgeTicks))
		}
	}
	w.RebuildFoodIndex()
	return w
}

func (w *World) initTerrainAndZones(rng *rand.Rand) {
	worldScale := math.Sqrt(w.Width * w.Height)
	foodRadius := worldScale * foodZoneRadiusFrac

	// Varied-size cover zones (large caverns placed first, then medium dens & small alcoves).
	w.SafeZones = make([]Zone, 0, DefaultSafeZoneCount)
	for i := 0; i < DefaultSafeZoneCount; i++ {
		var r float64
		switch {
		case i < largeSafeZoneCount:
			r = worldScale * (largeSafeRadiusMinFrac + rng.Float64()*largeSafeRadiusSpanFrac)
		case i < mediumSafeZoneEnd:
			r = worldScale * (mediumSafeRadiusMinFrac + rng.Float64()*mediumSafeRadiusSpanFrac)
		default:
			r = worldScale * (smallSafeRadiusMinFrac + rng.Float64()*smallSafeRadiusSpanFrac)
		}
		z := w.placeOneZone(r, w.SafeZones, nil, rng)
		assignRandomEllipse(&z, rng)
		w.SafeZones = append(w.SafeZones, z)
	}

	// Solid rock barriers blocking movement and line of sight.
	w.Obstacles = make([]Zone, 0, DefaultObstacleCount)
	for i := 0; i < DefaultObstacleCount; i++ {
		r := worldScale * (obstacleRadiusMinFrac + rng.Float64()*obstacleRadiusSpanFrac)
		z := w.placeOneZone(r, w.Obstacles, w.SafeZones, rng)
		assignRandomEllipse(&z, rng)
		w.Obstacles = append(w.Obstacles, z)
	}

	// Large cover zones and rock barriers act as keep-out anchors for oases and hazards.
	keepOut := make([]Zone, 0, len(w.Obstacles)+largeSafeZoneCount)
	for _, z := range w.SafeZones {
		if z.Radius >= worldScale*largeSafeZoneRadiusFrac {
			keepOut = append(keepOut, z)
		}
	}
	keepOut = append(keepOut, w.Obstacles...)

	// Uniform pulsing oases: each breathes between oasisFertFloor and 1.0 fertility.
	w.FoodZones = w.placeZones(DefaultFoodZoneCount, foodRadius, keepOut, rng)
	for i := range w.FoodZones {
		z := &w.FoodZones[i]
		assignRandomEllipse(z, rng)
		z.BaseRadius = foodRadius
		z.Fertility = oasisInitFertMin + rng.Float64()*oasisInitFertSpan
		z.Radius = foodRadius * (oasisRadiusBase + oasisRadiusSpan*math.Sqrt(z.Fertility))
	}

	// Uniform ephemeral danger zones: fade in, persist, fade out, and respawn elsewhere.
	w.DangerZones = make([]Zone, 0, DefaultDangerZoneCount)
	for i := 0; i < DefaultDangerZoneCount; i++ {
		w.DangerZones = append(w.DangerZones, w.newDangerZone(worldScale, keepOut, rng))
	}
}

func (w *World) newDangerZone(worldScale float64, extraAvoid []Zone, rng *rand.Rand) Zone {
	radius := worldScale * (dangerZoneRadiusMinFrac + rng.Float64()*dangerZoneRadiusSpanFrac)
	avoid := make([]Zone, 0, len(extraAvoid)+len(w.FoodZones))
	avoid = append(avoid, extraAvoid...)
	avoid = append(avoid, w.FoodZones...)
	z := w.placeOneZone(radius, w.DangerZones, avoid, rng)
	assignRandomEllipse(&z, rng)
	z.BaseRadius = radius
	life := dangerLifeMinTicks + uint64(rng.IntN(dangerLifeSpanTicks))
	z.MaxLife = life
	z.LifeTicks = life
	return z
}

func (w *World) updateDangerZones(rng *rand.Rand) {
	kept := w.DangerZones[:0]
	for _, z := range w.DangerZones {
		if z.MaxLife > 0 {
			if z.LifeTicks <= 1 {
				continue
			}
			z.LifeTicks--
		}
		kept = append(kept, z)
	}
	w.DangerZones = kept

	if w.DangerSpawnTicks > 0 {
		w.DangerSpawnTicks--
		return
	}
	w.DangerSpawnTicks = dangerRespawnMinTicks + uint64(rng.IntN(dangerRespawnSpanTicks))

	if len(w.DangerZones) >= DefaultDangerZoneCount {
		return
	}
	worldScale := math.Sqrt(w.Width * w.Height)
	w.DangerZones = append(w.DangerZones, w.newDangerZone(worldScale, w.SafeZones, rng))
}

func (w *World) updateWeather(rng *rand.Rand, seasonGrowth float64) {
	if w.WeatherTicks > 0 {
		w.WeatherTicks--
		return
	}
	t := clamp((seasonGrowth-weatherSeasonGrowthMin)/(weatherSeasonGrowthMax-weatherSeasonGrowthMin), 0, 1)
	rainChance := weatherRainChanceMin + weatherRainChanceSpan*t
	droughtChance := weatherDroughtChanceMax - weatherDroughtChanceSpan*t
	r := rng.Float64()
	switch {
	case r < rainChance:
		w.Weather = WeatherRain
	case r < rainChance+droughtChance:
		w.Weather = WeatherDrought
	default:
		w.Weather = WeatherMild
	}
	w.WeatherTicks = weatherMinTicks + uint64(rng.IntN(weatherSpanTicks))
}

// DangerIntensity returns the peak hazard intensity [0, 1] at (x, y), ramping smoothly
// across both temporal fade-in/fade-out and spatial rim depth.
func (w *World) DangerIntensity(x, y float64) float64 {
	best := 0.0
	for _, z := range w.DangerZones {
		dx, dy := w.Delta(z.X, z.Y, x, y)
		depth := z.Depth(dx, dy)
		if depth <= 0 {
			continue
		}
		fade := 1.0
		if z.MaxLife > 0 {
			elapsed := z.MaxLife - z.LifeTicks
			if elapsed < dangerFadeTicks {
				fade = float64(elapsed) / float64(dangerFadeTicks)
			}
			if z.LifeTicks < dangerFadeTicks {
				fade = math.Min(fade, float64(z.LifeTicks)/float64(dangerFadeTicks))
			}
		}
		if intensity := fade * depth; intensity > best {
			best = intensity
		}
	}
	return best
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

// RebuildFoodIndex refreshes the spatial hash grid from active food items.
func (w *World) RebuildFoodIndex() {
	w.foodGrid.Clear()
	for i := range w.Foods {
		if w.Foods[i].Energy > 0 {
			w.foodGrid.Insert(i, w.Foods[i].X, w.Foods[i].Y)
		}
	}
}

// NearestFood finds the closest active food item within maxRange of (x, y) and counts matches.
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

// SenseFoodSectors projects matching food (plant or corpse) within the vision cone onto NumVisionSectors slices.
// Plants require line of sight around obstacles; corpse scent passes around terrain.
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
		if !wantCorpse && !w.HasLineOfSight(x, y, f.X, f.Y) {
			return
		}
		sec := clampInt(int((rel+halfFOV)*invFOV*float64(NumVisionSectors)), 0, NumVisionSectors-1)
		prox := 1.0 - math.Sqrt(d2)*invRange
		if prox > sectors[sec] {
			sectors[sec] = prox
		}
	})
	return sectors
}

// SenseEnvironmentSectors projects danger zones (negative) and shelters (positive) onto NumVisionSectors slices in [-1, 1].
func (w *World) SenseEnvironmentSectors(x, y, heading, halfFOV, maxRange float64, shelters []Zone) [NumVisionSectors]float64 {
	var sectors [NumVisionSectors]float64
	if maxRange <= 0 || halfFOV <= 0 {
		return sectors
	}
	invRange := 1.0 / maxRange
	secWidth := (2.0 * halfFOV) / float64(NumVisionSectors)
	halfSec := secWidth * 0.5

	project := func(zones []Zone, sign float64) {
		for _, z := range zones {
			zdx, zdy := w.Delta(x, y, z.X, z.Y)
			centerDist := math.Hypot(zdx, zdy)
			if centerDist < z.Radius*envZoneInnerSkipFrac {
				continue
			}
			edgeDist := math.Max(0, centerDist-z.Radius)
			if edgeDist > maxRange {
				continue
			}
			prox := 1.0 - edgeDist*invRange
			rel := wrapAngle(math.Atan2(zdy, zdx) - heading)
			angSpan := math.Asin(math.Min(1.0, z.Radius/centerDist))
			val := sign * prox
			for sec := 0; sec < NumVisionSectors; sec++ {
				secCenter := -halfFOV + (float64(sec)+0.5)*secWidth
				if math.Abs(wrapAngle(secCenter-rel)) <= angSpan+halfSec && math.Abs(val) > math.Abs(sectors[sec]) {
					sectors[sec] = val
				}
			}
		}
	}

	project(shelters, 1.0)
	project(w.DangerZones, -1.0)
	return sectors
}

type sproutPoint struct {
	x, y float64
}

// CompactAndRegrow removes consumed food, wilts aged plants, decomposes corpses into soil nutrients
// (slowing decay in cold/Winter), updates weather and hazards, rotates seasonal oasis bloom waves,
// and grows new plants in daylight.
func (w *World) CompactAndRegrow(rng *rand.Rand, daylight float64, isNight bool, seasonGrowth, ambientCold, seasonPhase float64) {
	w.updateWeather(rng, seasonGrowth)
	w.updateDangerZones(rng)
	w.DecayScent()

	naturalCount, sprouts := w.ageAndDecomposeFood(rng, ambientCold)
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

func (w *World) ageAndDecomposeFood(rng *rand.Rand, ambientCold float64) (naturalCount int, sprouts []sproutPoint) {
	plantAgeStep := uint16(plantAgeStepNormal)
	if w.Weather == WeatherDrought {
		plantAgeStep = plantAgeStepDrought
	}
	corpseAgeStep := uint16(clampInt(int(math.Round(corpseDecayStepWarm-corpseDecayStepColdSub*clamp(ambientCold, 0, 1))), 1, int(corpseDecayStepWarm)))

	kept := w.Foods[:0]
	for _, f := range w.Foods {
		if f.Energy <= 0 {
			continue
		}
		if f.Corpse {
			f.Age += corpseAgeStep
			if f.Age >= CorpseDecayTicks {
				w.enrichNearbyFoodZones(f.X, f.Y, corpseFertilityRadiusScale, corpseFertilityBonus)
				if rng.Float64() < corpseSproutChance && !w.InObstacle(f.X, f.Y) && (!w.InSafeZone(f.X, f.Y) || rng.Float64() < CoverPlantSpawnChance) {
					sprouts = append(sprouts, sproutPoint{f.X, f.Y})
				}
				continue
			}
		} else {
			f.Age += plantAgeStep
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
	moisture := 1.0
	if w.Weather == WeatherRain {
		moisture = rainMoistureMultiplier
	}
	n := len(w.FoodZones)
	for i := range w.FoodZones {
		z := &w.FoodZones[i]
		if z.BaseRadius <= 0 {
			z.BaseRadius = z.Radius
		}
		// Smooth rotating bloom wave across oases so peak fertility migrates around the map each year.
		phaseOffset := 0.0
		if n > 0 {
			phaseOffset = 2 * math.Pi * float64(i) / float64(n)
		}
		bloom := 0.5 + 0.5*math.Sin(seasonPhase*2*math.Pi+phaseOffset)
		bloomRecovery := oasisBloomMinFactor + oasisBloomSpanFactor*bloom

		if w.Weather == WeatherDrought {
			if z.Fertility > oasisFertFloor {
				z.Fertility = math.Max(oasisFertFloor, z.Fertility-oasisDroughtDrain)
			}
		} else if !isNight && daylight > 0 {
			z.Fertility = math.Min(1.0, z.Fertility+oasisFertRecoveryRate*bloomRecovery*daylight*seasonGrowth*moisture)
		}
		// Dormant oases gently subside toward the floor so peak grazing shifts cleanly to blooming patches.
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
	climateGrowth := math.Max(minCombinedClimateGrowth, seasonGrowth*w.Weather.GrowthFactor())
	dayFactor := daylight * regrowthDaylightScale * climateGrowth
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

	var plantIdx []int
	for i := range w.Foods {
		if !w.Foods[i].Corpse && w.Foods[i].Energy > 0 {
			plantIdx = append(plantIdx, i)
		}
	}

	for attempt := 0; attempt < foodSpawnAttempts; attempt++ {
		chosenZone = -1
		roll := rng.Float64()
		if totalFert > 0 && roll < foodSpawnOasisProb {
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
				for tries := 0; tries < foodSpawnZonePointTries; tries++ {
					angle := rng.Float64() * 2 * math.Pi
					dist := math.Sqrt(rng.Float64()) * z.Radius
					ox, oy := math.Cos(angle)*dist, math.Sin(angle)*dist
					if z.Contains(ox, oy) || tries == foodSpawnZonePointTries-1 {
						x, y = w.Wrap(z.X+ox, z.Y+oy)
						break
					}
				}
			}
		} else if len(plantIdx) > 0 && roll < foodSpawnSeedProbCutoff {
			parent := w.Foods[plantIdx[rng.IntN(len(plantIdx))]]
			angle := rng.Float64() * 2 * math.Pi
			dist := seedClusterDistMin + rng.Float64()*seedClusterDistSpan
			x, y = w.Wrap(parent.X+math.Cos(angle)*dist, parent.Y+math.Sin(angle)*dist)
			localFert = seedClusterLocalFert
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

	if depleteZone && chosenZone >= 0 {
		z := &w.FoodZones[chosenZone]
		z.Fertility = math.Max(oasisFertFloor, z.Fertility-oasisSpawnDepletion)
	}

	energy := w.FoodEnergy * (plantEnergyBaseFrac + plantEnergyFertFrac*localFert + (rng.Float64()-0.5)*plantEnergyNoiseAmp)
	w.AddFood(x, y, clamp(energy, plantEnergyMin, plantEnergyMax), false)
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

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
