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

	// NumVisionSectors is the total number of angular visual slices across both eyes
	// (2 per eye: left-outer, left-inner, right-inner, right-outer).
	NumVisionSectors = 4

	// CorpseDecayTicks is the accumulated decay age at which an uneaten carcass decomposes.
	// Warm corpses advance +4/tick (450t in Summer), slowing smoothly down to +1/tick (1,800t frozen in Winter).
	// Fresh carcasses stay clean for CorpseSpoilStartAge decay units (180t in peak Summer, 720t in Winter)
	// before rotting begins, giving predators time to finish eating a fresh kill.
	CorpseDecayTicks       = 1800
	CorpseSpoilStartAge    = 720
	corpseSpoilWarmFloor   = 0.35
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
	weatherSeasonGrowthMin     = 0.48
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

	// Oasis fertility dynamics: seasonal bloom waves rotate across oases and overgrazed patches
	// dry down before recovering, rewarding migration across open ground.
	oasisInitFertMin       = 0.55
	oasisInitFertSpan      = 0.45
	oasisFertFloor         = 0.15
	oasisRadiusBase        = 0.50
	oasisRadiusSpan        = 0.50
	oasisDroughtDrain      = 0.00025
	oasisDormantDrain      = 0.00045
	oasisFertRecoveryRate  = 0.00340
	oasisBloomMinFactor    = 0.15
	oasisBloomSpanFactor   = 2.60
	oasisSpawnDepletion    = 0.0019
	rainMoistureMultiplier = 2.4

	// Ephemeral danger zone lifecycle.
	dangerLifeMinTicks     = 420
	dangerLifeSpanTicks    = 580
	dangerRespawnMinTicks  = 220
	dangerRespawnSpanTicks = 420
	dangerFadeTicks        = 80

	// Chemical emissions from plants and carcasses.
	plantScentBase     = 0.004
	plantScentDayAdd   = 0.008
	corpseScentMin     = 0.012
	corpseScentWarmAdd = 0.010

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
	regrowthDaylightScale      = 1.9
	minCombinedClimateGrowth   = 0.30 // Prevents Winter + Drought compounding into a total food wipeout
)

// WeatherKind represents the stochastic global weather regime.
type WeatherKind uint8

const (
	WeatherMild WeatherKind = iota
	WeatherRain
	WeatherDrought
)

// String returns the human-readable weather regime label ("Mild", "Rain", "Drought").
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

// ParseWeatherKind parses a weather name string into its WeatherKind.
func ParseWeatherKind(name string) (WeatherKind, bool) {
	switch name {
	case "Mild":
		return WeatherMild, true
	case "Rain":
		return WeatherRain, true
	case "Drought":
		return WeatherDrought, true
	default:
		return WeatherMild, false
	}
}

// CombinedClimateGrowth returns the clamped effective regrowth multiplier combining season and weather.
func CombinedClimateGrowth(seasonGrowth, weatherFactor float64) float64 {
	return math.Max(minCombinedClimateGrowth, seasonGrowth*weatherFactor)
}

// CorpseSpoilage returns the spoilage intensity [0, 1] of a carcass given its accumulated
// decay age and ambientCold. Fresh carcasses are clean; warm aged carcasses spoil strongly,
// while freezing Winter cold keeps carcasses cleaner.
func CorpseSpoilage(age uint16, ambientCold float64) float64 {
	if age <= CorpseSpoilStartAge {
		return 0
	}
	ageFrac := clamp(float64(age-CorpseSpoilStartAge)/float64(CorpseDecayTicks-CorpseSpoilStartAge), 0, 1)
	warmth := corpseSpoilWarmFloor + (1.0-corpseSpoilWarmFloor)*(1.0-clamp(ambientCold, 0, 1))
	return ageFrac * warmth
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

// World holds the continuous 2D toroidal environment, circular zones, food resources, and spatial index.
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

	Chemicals     [NumChemicals][]float32
	scentScratch  []float32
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
		Foods:            make([]Food, 0, maxFood),
		NextFoodID:       1,
		Weather:          WeatherMild,
		WeatherTicks:     weatherMinTicks + uint64(rng.IntN(weatherSpanTicks)),
		DangerSpawnTicks: dangerRespawnMinTicks + uint64(rng.IntN(dangerRespawnSpanTicks)),
		foodGrid:         NewSpatialGrid(width, height, defaultGridCellSize),
	}
	for c := 0; c < NumChemicals; c++ {
		w.Chemicals[c] = make([]float32, ScentCols*ScentRows)
	}
	w.scentScratch = make([]float32, ScentCols*ScentRows)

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

	// Varied-size circular cover zones.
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
		w.SafeZones = append(w.SafeZones, w.placeOneZone(r, w.SafeZones, nil, rng))
	}

	// Solid rock barriers blocking movement and line of sight.
	w.Obstacles = make([]Zone, 0, DefaultObstacleCount)
	for i := 0; i < DefaultObstacleCount; i++ {
		r := worldScale * (obstacleRadiusMinFrac + rng.Float64()*obstacleRadiusSpanFrac)
		w.Obstacles = append(w.Obstacles, w.placeOneZone(r, w.Obstacles, w.SafeZones, rng))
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
		z.BaseRadius = foodRadius
		z.Fertility = oasisInitFertMin + rng.Float64()*oasisInitFertSpan
		z.Radius = foodRadius * (oasisRadiusBase + oasisRadiusSpan*math.Sqrt(z.Fertility))
	}

	// Ephemeral danger zones: fade in, persist, fade out, and respawn elsewhere.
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

// EffectiveClimateGrowth returns the combined seasonal and weather plant regrowth multiplier.
func (w *World) EffectiveClimateGrowth(seasonGrowth float64) float64 {
	return CombinedClimateGrowth(seasonGrowth, w.Weather.GrowthFactor())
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

// NearestCorpse finds the closest active carcass within maxRange. When freshOnly is true,
// only unspoiled carcasses (Age <= CorpseSpoilStartAge) are considered.
func (w *World) NearestCorpse(x, y, maxRange float64, freshOnly bool) (idx int, dx, dy, dist float64) {
	idx = -1
	bestDistSq := maxRange * maxRange
	rangeSq := bestDistSq

	w.foodGrid.VisitRange(x, y, maxRange, func(i int) {
		f := w.Foods[i]
		if f.Energy <= 0 || !f.Corpse {
			return
		}
		if freshOnly && f.Age > CorpseSpoilStartAge {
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

// VisitFoodInRange invokes fn for every active plant or corpse within maxRange of (x, y).
func (w *World) VisitFoodInRange(x, y, maxRange float64, fn func(Food)) {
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
		if fdx*fdx+fdy*fdy <= rangeSq {
			fn(f)
		}
	})
}

type sproutPoint struct {
	x, y float64
}

// CompactAndRegrow removes consumed food, wilts aged plants, decomposes corpses into soil nutrients
// (slowing decay in cold/Winter), updates weather and hazards, rotates seasonal oasis bloom waves,
// and grows new plants in daylight.
func (w *World) CompactAndRegrow(rng *rand.Rand, daylight float64, isNight bool, seasonGrowth, ambientCold, seasonPhase float64) {
	w.updateWeather(rng, seasonGrowth)
	w.DecayChemicals()
	w.updateDangerZones(rng)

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
	plantAgeStep := uint16(plantAgeStepNormal)
	if w.Weather == WeatherDrought {
		plantAgeStep = plantAgeStepDrought
	}
	corpseAgeStep := uint16(clampInt(int(math.Round(corpseDecayStepWarm-corpseDecayStepColdSub*clamp(ambientCold, 0, 1))), 1, int(corpseDecayStepWarm)))
	plantEmit := plantScentBase + plantScentDayAdd*clamp(daylight, 0, 1)

	kept := w.Foods[:0]
	for _, f := range w.Foods {
		if f.Energy <= 0 {
			continue
		}
		if f.Corpse {
			warmth := 1.0 - clamp(ambientCold, 0, 1)
			spoilage := CorpseSpoilage(f.Age, ambientCold)
			w.DepositChemical(ChemDecay, f.X, f.Y, corpseScentMin+corpseScentWarmAdd*warmth*spoilage)
			f.Age += corpseAgeStep
			if f.Age >= CorpseDecayTicks {
				w.enrichNearbyFoodZones(f.X, f.Y, corpseFertilityRadiusScale, corpseFertilityBonus)
				if rng.Float64() < corpseSproutChance && !w.InObstacle(f.X, f.Y) && (!w.InSafeZone(f.X, f.Y) || rng.Float64() < CoverPlantSpawnChance) {
					sprouts = append(sprouts, sproutPoint{f.X, f.Y})
				}
				continue
			}
		} else {
			w.DepositChemical(ChemPlant, f.X, f.Y, plantEmit)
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
	climateGrowth := w.EffectiveClimateGrowth(seasonGrowth)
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

	if depleteZone && chosenZone >= 0 {
		z := &w.FoodZones[chosenZone]
		z.Fertility = math.Max(oasisFertFloor, z.Fertility-oasisSpawnDepletion)
	}

	energy := w.FoodEnergy * (plantEnergyBaseFrac + plantEnergyFertFrac*localFert + (rng.Float64()-0.5)*plantEnergyNoiseAmp)
	w.AddFood(x, y, clamp(energy, plantEnergyMin, plantEnergyMax), false)
}

func clamp(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(hi, v))
}
