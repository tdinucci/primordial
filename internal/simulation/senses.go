package simulation

import (
	"math"

	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

// Physical RGB light reflectance for objects in the world (matching what the observer renders).
// The compound eye only receives raw light intensities — never pre-labeled object types.
const (
	plantColorR, plantColorG, plantColorB    = 0.15, 0.95, 0.25 // Bright green foliage
	corpseColorR, corpseColorG, corpseColorB = 0.90, 0.78, 0.12 // Yellow-amber carcass
	coverColorR, coverColorG, coverColorB    = 0.12, 0.42, 0.92 // Cool shaded cover canopy
	rockColorR, rockColorG, rockColorB       = 0.38, 0.42, 0.48 // Dim neutral rock face
	hazardColorR, hazardColorG, hazardColorB = 0.98, 0.15, 0.22 // Vivid crimson hazard

	zoneInnerSkipFrac      = 0.50 // Skip projecting a zone's rim when already deep inside it
	coverShadeFrac         = 0.65 // Cover dims local light by up to 65%
	coverThermalShieldFrac = 0.70 // Cover cuts felt chill by up to 70%
)

// buildInputs fills the 23 raw physical sensory channels for one organism:
// 12 compound-eye RGB values (2 eyes x 2 sectors, dimmed by darkness/shade), 8 left/right
// antennae chemicals (4 plumes), and 3 body sensations.
func (e *Engine) buildInputs(
	selfIdx int,
	o *organism.Organism,
	visionRange, daylight, ambientCold, coverFactor, clusterWarmth float64,
) [organism.NumInputs]float64 {
	var inputs [organism.NumInputs]float64

	// 1. Two-eye compound vision: 4 angular sectors (L-outer, L-inner, R-inner, R-outer) x RGB,
	// scaled by local ambient light (faint moonlight floor at night; dimmed 65% in cover).
	// Converged eyes overlap in front with binocular range boost; wide-set eyes open a frontal blind spot.
	ambientLight := organism.NightLightFloor + (1.0-organism.NightLightFloor)*clamp01(daylight)
	localLight := clamp01(ambientLight * (1.0 - coverShadeFrac*coverFactor))
	orgVision := o.VisionRange(visionRange, daylight)
	binoVision := o.BinocularVisionRange(visionRange, daylight)
	halfEyeCone := clamp01(o.Genome.VisionAngle/genetics.MaxVisionAngle) * genetics.MaxVisionAngle * 0.5
	eyeAngle := clamp01(o.Genome.EyeAngle/genetics.MaxEyeAngle) * genetics.MaxEyeAngle
	eyeR, eyeG, eyeB := e.senseCompoundEye(selfIdx, o, orgVision, binoVision, halfEyeCone, eyeAngle, localLight)
	for s := 0; s < world.NumVisionSectors; s++ {
		inputs[organism.InputEyeRedStart+s] = eyeR[s]
		inputs[organism.InputEyeGreenStart+s] = eyeG[s]
		inputs[organism.InputEyeBlueStart+s] = eyeB[s]
	}

	// 2. Left & right antennae: 4 raw chemical plumes (no diet-specific gain boosts).
	left, right := e.world.SenseAntennae(o.X, o.Y, o.Heading)
	inputs[organism.InputChemALeft] = clamp01(left[world.ChemPlant])
	inputs[organism.InputChemARight] = clamp01(right[world.ChemPlant])
	inputs[organism.InputChemBLeft] = clamp01(left[world.ChemDecay])
	inputs[organism.InputChemBRight] = clamp01(right[world.ChemDecay])
	inputs[organism.InputChemCLeft] = clamp01(left[world.ChemCuticle1])
	inputs[organism.InputChemCRight] = clamp01(right[world.ChemCuticle1])
	inputs[organism.InputChemDLeft] = clamp01(left[world.ChemCuticle2])
	inputs[organism.InputChemDRight] = clamp01(right[world.ChemCuticle2])

	// 3. Internal & local body sensations.
	feltCold := clamp01(ambientCold * (1.0 - clusterWarmth) * (1.0 - coverThermalShieldFrac*coverFactor))

	inputs[organism.InputEnergy] = clamp01(o.Energy / o.MaxEnergy)
	inputs[organism.InputTemperature] = 1.0 - 2.0*feltCold
	inputs[organism.InputPain] = clamp01(o.Pain)

	return inputs
}

// senseCompoundEye projects visible objects (plants, corpses, other organisms, cover, rocks,
// hazards) onto 4 angular sectors across two independent eye cones (left eye centered at -eyeAngle,
// right eye centered at +eyeAngle, each spanning 2*halfEyeCone).
//
// Sector layout:
//   - 0: Left eye outer  [-eyeAngle - halfEyeCone, -eyeAngle]
//   - 1: Left eye inner  [-eyeAngle, -eyeAngle + halfEyeCone]
//   - 2: Right eye inner [+eyeAngle - halfEyeCone, +eyeAngle]
//   - 3: Right eye outer [+eyeAngle, +eyeAngle + halfEyeCone]
//
// When eyeAngle < halfEyeCone, the two cones overlap ahead (forward binocular stereo zone
// granting binoRange). When eyeAngle > halfEyeCone, a frontal blind spot opens directly ahead.
func (e *Engine) senseCompoundEye(
	selfIdx int,
	self *organism.Organism,
	maxRange, binoRange, halfEyeCone, eyeAngle, localLight float64,
) (eyeR, eyeG, eyeB [world.NumVisionSectors]float64) {
	if maxRange <= 0 || halfEyeCone <= 0 || localLight <= 0 {
		return
	}

	binoHalf := math.Max(0, halfEyeCone-eyeAngle)
	queryRange := maxRange
	if binoHalf > 0 && binoRange > queryRange {
		queryRange = binoRange
	}

	var bestDist [world.NumVisionSectors]float64
	for s := range bestDist {
		bestDist[s] = queryRange + 1.0
	}

	recordHit := func(sec int, dist, effRange, r, g, b float64) {
		if dist > effRange || dist >= bestDist[sec] {
			return
		}
		bestDist[sec] = dist
		prox := clamp01(1.0-dist/effRange) * localLight
		eyeR[sec] = clamp01(r * prox)
		eyeG[sec] = clamp01(g * prox)
		eyeB[sec] = clamp01(b * prox)
	}

	// classifyAngle maps a relative angle to left-eye sector (0/1 or -1), right-eye sector (2/3 or -1),
	// and effective range (binoRange inside forward binocular overlap, else maxRange).
	classifyAngle := func(rel float64) (secL, secR int, effRange float64) {
		secL, secR = -1, -1
		dL := wrapAngle(rel + eyeAngle)
		if math.Abs(dL) <= halfEyeCone {
			if dL < 0 {
				secL = 0
			} else {
				secL = 1
			}
		}
		dR := wrapAngle(rel - eyeAngle)
		if math.Abs(dR) <= halfEyeCone {
			if dR < 0 {
				secR = 2
			} else {
				secR = 3
			}
		}
		if binoHalf > 0 && math.Abs(rel) <= binoHalf {
			effRange = binoRange
		} else {
			effRange = maxRange
		}
		return secL, secR, effRange
	}

	// 1. Plants and corpses (line of sight blocked by rocks and cover boundaries).
	e.world.VisitFoodInRange(self.X, self.Y, queryRange, func(f world.Food) {
		dx, dy := e.world.Delta(self.X, self.Y, f.X, f.Y)
		dist := math.Hypot(dx, dy)
		rel := wrapAngle(math.Atan2(dy, dx) - self.Heading)
		secL, secR, effRange := classifyAngle(rel)
		if (secL < 0 && secR < 0) || dist > effRange {
			return
		}
		improves := (secL >= 0 && dist < bestDist[secL]) || (secR >= 0 && dist < bestDist[secR])
		if !improves {
			return
		}
		if !e.world.HasLineOfSight(self.X, self.Y, f.X, f.Y) {
			return
		}
		r, g, b := plantColorR, plantColorG, plantColorB
		if f.Corpse {
			r, g, b = corpseColorR, corpseColorG, corpseColorB
		}
		if secL >= 0 {
			recordHit(secL, dist, effRange, r, g, b)
		}
		if secR >= 0 {
			recordHit(secR, dist, effRange, r, g, b)
		}
	})

	// 2. Other living organisms (pure body color + physical size prominence).
	queryRangeSq := queryRange * queryRange
	e.orgGrid.VisitRange(self.X, self.Y, queryRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		dx, dy := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := dx*dx + dy*dy
		if d2 > queryRangeSq {
			return
		}
		dist := math.Sqrt(d2)
		rel := wrapAngle(math.Atan2(dy, dx) - self.Heading)
		secL, secR, effRange := classifyAngle(rel)
		if (secL < 0 && secR < 0) || dist > effRange {
			return
		}
		improves := (secL >= 0 && dist < bestDist[secL]) || (secR >= 0 && dist < bestDist[secR])
		if !improves {
			return
		}
		if !e.world.HasLineOfSight(self.X, self.Y, other.X, other.Y) {
			return
		}
		r, g, b := other.BodyColor()
		sizeScale := 0.75 + 0.25*other.Radius()
		if secL >= 0 {
			recordHit(secL, dist, effRange, r*sizeScale, g*sizeScale, b*sizeScale)
		}
		if secR >= 0 {
			recordHit(secR, dist, effRange, r*sizeScale, g*sizeScale, b*sizeScale)
		}
	})

	// 3. Large terrain features: cover canopies, rock barriers, and glowing hazard zones.
	secHalf := halfEyeCone * 0.5
	secCenters := [world.NumVisionSectors]float64{
		wrapAngle(-eyeAngle - secHalf),
		wrapAngle(-eyeAngle + secHalf),
		wrapAngle(eyeAngle - secHalf),
		wrapAngle(eyeAngle + secHalf),
	}
	projectZones := func(zones []world.Zone, r, g, b float64, useDangerFade bool) {
		for _, z := range zones {
			zdx, zdy := e.world.Delta(self.X, self.Y, z.X, z.Y)
			centerDist := math.Hypot(zdx, zdy)
			if centerDist < z.Radius*zoneInnerSkipFrac {
				continue
			}
			edgeDist := math.Max(0, centerDist-z.Radius)
			if edgeDist > queryRange {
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
			zoneInBino := binoHalf > 0 && math.Abs(rel) <= angSpan+binoHalf
			for sec := 0; sec < world.NumVisionSectors; sec++ {
				if math.Abs(wrapAngle(secCenters[sec]-rel)) <= angSpan+secHalf {
					secRange := maxRange
					if zoneInBino && math.Abs(secCenters[sec]) <= secHalf+binoHalf {
						secRange = binoRange
					}
					recordHit(sec, edgeDist, secRange, r*fade, g*fade, b*fade)
				}
			}
		}
	}

	projectZones(e.world.Obstacles, rockColorR, rockColorG, rockColorB, false)
	projectZones(e.world.SafeZones, coverColorR, coverColorG, coverColorB, false)
	projectZones(e.world.DangerZones, hazardColorR, hazardColorG, hazardColorB, true)

	return eyeR, eyeG, eyeB
}
