package simulation

import (
	"math"

	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

// Physical RGB light reflectance for objects in the world (matching what the observer renders).
// The insect's compound eye only receives raw light intensities — never pre-labeled object types.
const (
	plantColorR, plantColorG, plantColorB     = 0.15, 0.95, 0.25 // Bright green foliage
	corpseColorR, corpseColorG, corpseColorB  = 0.90, 0.78, 0.12 // Yellow-amber carcass
	coverColorR, coverColorG, coverColorB     = 0.12, 0.42, 0.92 // Cool shaded cover canopy
	rockColorR, rockColorG, rockColorB        = 0.38, 0.42, 0.48 // Dim neutral rock face
	hazardColorR, hazardColorG, hazardColorB  = 0.98, 0.15, 0.22 // Vivid crimson hazard

	zoneInnerSkipFrac       = 0.50 // Skip projecting a zone's rim when already deep inside it
	coverShadeFrac          = 0.65 // Cover dims local light by up to 65%
	coverThermalShieldFrac  = 0.70 // Cover cuts felt chill by up to 70%
	carrionAntennaGainScale = 1.50 // Higher Carrion boosts decay-volatile antenna sensitivity
	rockTouchMargin         = 0.60 // Extra margin beyond body radius to feel rock contact
)

// buildInputs fills the 31 raw physical sensory channels for one insect:
// 15 compound-eye RGB values, 10 left/right antennae chemical readings, and 6 body sensations.
func (e *Engine) buildInputs(
	selfIdx int,
	o *organism.Organism,
	visionRange, daylight, ambientCold, coverFactor, clusterWarmth float64,
) [organism.NumInputs]float64 {
	var inputs [organism.NumInputs]float64

	// 1. Compound-eye vision: 5 angular sectors x (Red, Green, Blue).
	orgVision := o.VisionRange(visionRange, daylight)
	halfFOV := o.Genome.VisionAngle * 0.5
	eyeR, eyeG, eyeB := e.senseCompoundEye(selfIdx, o, orgVision, halfFOV)
	for s := 0; s < world.NumVisionSectors; s++ {
		inputs[organism.InputEyeRedStart+s] = eyeR[s]
		inputs[organism.InputEyeGreenStart+s] = eyeG[s]
		inputs[organism.InputEyeBlueStart+s] = eyeB[s]
	}

	// 2. Left & right antennae: 5 raw chemical plumes (no pre-subtracted stereo gradient).
	left, right := e.world.SenseAntennae(o.X, o.Y, o.Heading)
	decayGain := 1.0 + carrionAntennaGainScale*o.Genome.Carrion
	inputs[organism.InputChemALeft] = clamp01(left[world.ChemPlant])
	inputs[organism.InputChemARight] = clamp01(right[world.ChemPlant])
	inputs[organism.InputChemBLeft] = clamp01(left[world.ChemDecay] * decayGain)
	inputs[organism.InputChemBRight] = clamp01(right[world.ChemDecay] * decayGain)
	inputs[organism.InputChemCLeft] = clamp01(left[world.ChemHazard])
	inputs[organism.InputChemCRight] = clamp01(right[world.ChemHazard])
	inputs[organism.InputChemDLeft] = clamp01(left[world.ChemCuticle1])
	inputs[organism.InputChemDRight] = clamp01(right[world.ChemCuticle1])
	inputs[organism.InputChemELeft] = clamp01(left[world.ChemCuticle2])
	inputs[organism.InputChemERight] = clamp01(right[world.ChemCuticle2])

	// 3. Internal & local body sensations (no pre-labeled "safe" or "danger").
	localLight := clamp01(daylight * (1.0 - coverShadeFrac*coverFactor))
	feltCold := clamp01(ambientCold * (1.0 - clusterWarmth) * (1.0 - coverThermalShieldFrac*coverFactor))
	touch := coverFactor
	if touch < 1.0 && e.touchingObstacle(o.X, o.Y, o.Radius()+rockTouchMargin) {
		touch = 1.0
	}

	inputs[organism.InputEnergy] = clamp01(o.Energy / o.MaxEnergy)
	inputs[organism.InputStamina] = clamp01(o.Stamina / organism.MaxStamina)
	inputs[organism.InputLight] = localLight
	inputs[organism.InputTemperature] = 1.0 - 2.0*feltCold
	inputs[organism.InputTouch] = clamp01(touch)
	inputs[organism.InputPain] = clamp01(o.Pain)

	return inputs
}

// senseCompoundEye projects all visible objects (plants, corpses, other insects, cover, rocks,
// hazards) onto 5 angular sectors using a simple 1D nearest-object depth buffer per sector.
func (e *Engine) senseCompoundEye(
	selfIdx int,
	self *organism.Organism,
	maxRange, halfFOV float64,
) (eyeR, eyeG, eyeB [world.NumVisionSectors]float64) {
	if maxRange <= 0 || halfFOV <= 0 {
		return
	}

	var bestDist [world.NumVisionSectors]float64
	for s := range bestDist {
		bestDist[s] = maxRange + 1.0
	}

	invRange := 1.0 / maxRange
	invFOV := 1.0 / (2.0 * halfFOV)
	secWidth := (2.0 * halfFOV) / float64(world.NumVisionSectors)
	halfSec := secWidth * 0.5

	recordHit := func(sec int, dist, r, g, b float64) {
		if dist >= bestDist[sec] {
			return
		}
		bestDist[sec] = dist
		prox := clamp01(1.0 - dist*invRange)
		eyeR[sec] = clamp01(r * prox)
		eyeG[sec] = clamp01(g * prox)
		eyeB[sec] = clamp01(b * prox)
	}

	sectorForAngle := func(rel float64) (int, bool) {
		if math.Abs(rel) > halfFOV {
			return 0, false
		}
		sec := int((rel + halfFOV) * invFOV * float64(world.NumVisionSectors))
		if sec < 0 {
			sec = 0
		} else if sec >= world.NumVisionSectors {
			sec = world.NumVisionSectors - 1
		}
		return sec, true
	}

	// 1. Plants and corpses (line of sight blocked by rocks and cover boundaries).
	e.world.VisitFoodInRange(self.X, self.Y, maxRange, func(f world.Food) {
		dx, dy := e.world.Delta(self.X, self.Y, f.X, f.Y)
		dist := math.Hypot(dx, dy)
		rel := wrapAngle(math.Atan2(dy, dx) - self.Heading)
		sec, ok := sectorForAngle(rel)
		if !ok || dist >= bestDist[sec] {
			return
		}
		if !e.world.HasLineOfSight(self.X, self.Y, f.X, f.Y) {
			return
		}
		if f.Corpse {
			recordHit(sec, dist, corpseColorR, corpseColorG, corpseColorB)
		} else {
			recordHit(sec, dist, plantColorR, plantColorG, plantColorB)
		}
	})

	// 2. Other living insects (pure body color + physical size prominence, no pre-computed threat).
	rangeSq := maxRange * maxRange
	e.orgGrid.VisitRange(self.X, self.Y, maxRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		dx, dy := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := dx*dx + dy*dy
		if d2 > rangeSq {
			return
		}
		dist := math.Sqrt(d2)
		rel := wrapAngle(math.Atan2(dy, dx) - self.Heading)
		sec, ok := sectorForAngle(rel)
		if !ok || dist >= bestDist[sec] {
			return
		}
		if !e.world.HasLineOfSight(self.X, self.Y, other.X, other.Y) {
			return
		}
		r, g, b := other.BodyColor()
		sizeScale := 0.75 + 0.25*other.Radius()
		recordHit(sec, dist, r*sizeScale, g*sizeScale, b*sizeScale)
	})

	// 3. Large terrain features: cover canopies, rock barriers, and glowing hazard zones.
	projectZones := func(zones []world.Zone, r, g, b float64, useDangerFade bool) {
		for _, z := range zones {
			zdx, zdy := e.world.Delta(self.X, self.Y, z.X, z.Y)
			centerDist := math.Hypot(zdx, zdy)
			if centerDist < z.Radius*zoneInnerSkipFrac {
				continue
			}
			edgeDist := math.Max(0, centerDist-z.Radius)
			if edgeDist > maxRange {
				continue
			}
			fade := 1.0
			if useDangerFade {
				fade = e.world.DangerIntensity(z.X, z.Y)
				if fade <= 0 {
					continue
				}
			}
			rel := wrapAngle(math.Atan2(zdy, zdx) - self.Heading)
			angSpan := math.Asin(math.Min(1.0, z.Radius/centerDist))
			for sec := 0; sec < world.NumVisionSectors; sec++ {
				secCenter := -halfFOV + (float64(sec)+0.5)*secWidth
				if math.Abs(wrapAngle(secCenter-rel)) <= angSpan+halfSec {
					recordHit(sec, edgeDist, r*fade, g*fade, b*fade)
				}
			}
		}
	}

	projectZones(e.world.Obstacles, rockColorR, rockColorG, rockColorB, false)
	projectZones(e.world.SafeZones, coverColorR, coverColorG, coverColorB, false)
	projectZones(e.world.DangerZones, hazardColorR, hazardColorG, hazardColorB, true)

	return eyeR, eyeG, eyeB
}

func (e *Engine) touchingObstacle(x, y, reach float64) bool {
	for _, z := range e.world.Obstacles {
		dx, dy := e.world.Delta(z.X, z.Y, x, y)
		r := z.Radius + reach
		if dx*dx+dy*dy <= r*r {
			return true
		}
	}
	return false
}
