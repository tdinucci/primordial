package simulation

import (
	"math"
	"math/bits"

	"github.com/tdinucci/primordial/internal/genetics"
	"github.com/tdinucci/primordial/internal/organism"
	"github.com/tdinucci/primordial/internal/world"
)

// Physical RGB light reflectance for non-evolving environmental objects in the world.
// The compound eye receives raw lit RGB intensities against sunlit seasonal ground —
// never pre-labeled object types.
const (
	summerGroundR, summerGroundG, summerGroundB = 0.48, 0.33, 0.20 // Warm sunlit earth brown in Summer
	winterGroundR, winterGroundG, winterGroundB = 0.62, 0.67, 0.74 // Pale frosty blue-gray terrain in Winter

	plantColorR, plantColorG, plantColorB                         = 0.14, 0.92, 0.22 // Bright green foliage
	freshCorpseColorR, freshCorpseColorG, freshCorpseColorB       = 0.78, 0.64, 0.12 // Warm ochre-amber fresh carcass
	rottingCorpseColorR, rottingCorpseColorG, rottingCorpseColorB = 0.34, 0.26, 0.58 // Cool bruised violet-slate rotting carrion (distinct from plants and red-avoided threats)
	coverColorR, coverColorG, coverColorB                         = 0.04, 0.05, 0.08 // Dark shadowed cave/burrow mouth (negative contrast in daylight)
	rockColorR, rockColorG, rockColorB                            = 0.58, 0.60, 0.63 // Neutral pale stone barrier

	zoneInnerSkipFrac = 0.50 // Skip projecting a zone's rim when already deep inside it
	coverShadeFrac    = 0.65 // Shaded burrow/cave interior dims visibility by up to 65%
)

// CorpseColor returns the physical RGB reflectance of a carcass, blending smoothly from the dead
// organism's inherited cuticle colour (or warm ochre fallback) toward bruised violet-slate as Decay -> 1.
func CorpseColor(f world.Food) (r, g, b float64) {
	baseR, baseG, baseB := freshCorpseColorR, freshCorpseColorG, freshCorpseColorB
	if f.HasColor() {
		baseR, baseG, baseB = f.ColorR, f.ColorG, f.ColorB
	}
	decay := f.DecayProgress()
	r = baseR + decay*(rottingCorpseColorR-baseR)
	g = baseG + decay*(rottingCorpseColorG-baseG)
	b = baseB + decay*(rottingCorpseColorB-baseB)
	return clamp01(r), clamp01(g), clamp01(b)
}

// GroundColor returns the global ambient ground RGB reflectance for the current seasonal phase,
// shifting smoothly from warm sunlit earth in mid-Summer to pale frosty terrain in mid-Winter.
func GroundColor(seasonPhase float64) (r, g, b float64) {
	return GroundColorAt(seasonPhase, 0, 0.5)
}

// GroundColorAt returns local physical ground RGB reflectance combining seasonal phase and any
// spatial thermal gradient (poleFrac = 0 at warm equator, 1 at freezing poles).
func GroundColorAt(seasonPhase, thermalGradient, poleFrac float64) (r, g, b float64) {
	seasonWave := math.Sin((seasonPhase - seasonWavePhaseShift) * 2 * math.Pi)
	winterFrac := (1.0 - seasonWave) * 0.5
	if thermalGradient > 0 {
		winterFrac += thermalGradient * (poleFrac - 0.5)
	}
	winterFrac = clamp01(winterFrac)
	r = summerGroundR + winterFrac*(winterGroundR-summerGroundR)
	g = summerGroundG + winterFrac*(winterGroundG-summerGroundG)
	b = summerGroundB + winterFrac*(winterGroundB-summerGroundB)
	return r, g, b
}

// buildInputs fills the 28 raw physical sensory channels for one organism:
// 12 compound-eye RGB values (2 eyes x 2 sectors against sunlit seasonal ground, dimmed by
// night and cave shade), 10 left/right antennae chemicals (5 plumes), energy, temperature,
// and 4-quadrant directional pain.
func (e *Engine) buildInputs(
	selfIdx int,
	o *organism.Organism,
	visionRange, daylight, seasonPhase, ambientCold, coverFactor, clusterWarmth float64,
) [organism.NumInputs]float64 {
	var inputs [organism.NumInputs]float64

	// 1. Two-eye compound vision: 4 angular sectors (L-outer, L-inner, R-inner, R-outer) x RGB.
	// Ambient light dims smoothly from full daylight (1.0) down to NightLightFloor at midnight,
	// and shaded cave interiors dim incoming light further by coverShadeFrac.
	ambientLight := organism.NightLightFloor + (1.0-organism.NightLightFloor)*clamp01(daylight)
	localLight := clamp01(ambientLight * (1.0 - coverShadeFrac*coverFactor))
	bgR, bgG, bgB := GroundColorAt(seasonPhase, e.world.ThermalGradient, e.world.LatitudePoleFactor(o.Y))
	orgVision := o.VisionRange(visionRange, daylight)
	binoVision := o.BinocularVisionRange(visionRange, daylight)
	halfEyeCone := clamp01(o.Genome.VisionAngle/genetics.MaxVisionAngle) * genetics.MaxVisionAngle * 0.5
	eyeAngle := clamp01(o.Genome.EyeAngle/genetics.MaxEyeAngle) * genetics.MaxEyeAngle
	eyeR, eyeG, eyeB := e.senseCompoundEye(selfIdx, o, orgVision, binoVision, halfEyeCone, eyeAngle, localLight, bgR, bgG, bgB)
	for s := 0; s < world.NumVisionSectors; s++ {
		inputs[organism.InputEyeRedStart+s] = eyeR[s]
		inputs[organism.InputEyeGreenStart+s] = eyeG[s]
		inputs[organism.InputEyeBlueStart+s] = eyeB[s]
	}

	// 2. Left & right antennae: 5 raw chemical plumes scaled uniformly by evolvable SmellGain.
	left, right := e.world.SenseAntennae(o.X, o.Y, o.Heading)
	smellGain := o.SmellSensitivity()
	inputs[organism.InputChemALeft] = clamp01(left[world.ChemPlant] * smellGain)
	inputs[organism.InputChemARight] = clamp01(right[world.ChemPlant] * smellGain)
	inputs[organism.InputChemBLeft] = clamp01(left[world.ChemDecay] * smellGain)
	inputs[organism.InputChemBRight] = clamp01(right[world.ChemDecay] * smellGain)
	inputs[organism.InputChemCLeft] = clamp01(left[world.ChemCuticle1] * smellGain)
	inputs[organism.InputChemCRight] = clamp01(right[world.ChemCuticle1] * smellGain)
	inputs[organism.InputChemDLeft] = clamp01(left[world.ChemCuticle2] * smellGain)
	inputs[organism.InputChemDRight] = clamp01(right[world.ChemCuticle2] * smellGain)
	inputs[organism.InputChemELeft] = clamp01(left[world.ChemEarth] * smellGain)
	inputs[organism.InputChemERight] = clamp01(right[world.ChemEarth] * smellGain)

	// 3. Internal & local body sensations.
	feltCold := clamp01(ambientCold * (1.0 - clusterWarmth) * (1.0 - organism.CoverColdShieldMax*coverFactor))

	inputs[organism.InputEnergy] = clamp01(o.Energy / o.MaxEnergy)
	inputs[organism.InputTemperature] = 1.0 - 2.0*feltCold
	inputs[organism.InputPainFrontLeft] = clamp01(o.Pain[organism.PainQuadFrontLeft])
	inputs[organism.InputPainFrontRight] = clamp01(o.Pain[organism.PainQuadFrontRight])
	inputs[organism.InputPainRearLeft] = clamp01(o.Pain[organism.PainQuadRearLeft])
	inputs[organism.InputPainRearRight] = clamp01(o.Pain[organism.PainQuadRearRight])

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
	maxRange, binoRange, halfEyeCone, eyeAngle, localLight, bgR, bgG, bgB float64,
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
		eyeR[s] = clamp01(bgR * localLight)
		eyeG[s] = clamp01(bgG * localLight)
		eyeB[s] = clamp01(bgB * localLight)
	}
	maxBestDist := queryRange + 1.0
	maxBestDistSq := maxBestDist * maxBestDist

	recordHit := func(sec int, dist, effRange, r, g, b float64) {
		if dist > effRange || dist >= bestDist[sec] {
			return
		}
		bestDist[sec] = dist
		prox := clamp01(1.0 - dist/effRange)
		eyeR[sec] = clamp01((bgR + prox*(r-bgR)) * localLight)
		eyeG[sec] = clamp01((bgG + prox*(g-bgG)) * localLight)
		eyeB[sec] = clamp01((bgB + prox*(b-bgB)) * localLight)
		mb := bestDist[0]
		if bestDist[1] > mb {
			mb = bestDist[1]
		}
		if bestDist[2] > mb {
			mb = bestDist[2]
		}
		if bestDist[3] > mb {
			mb = bestDist[3]
		}
		maxBestDist = mb
		maxBestDistSq = mb * mb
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

	// Fast dot-product FOV pre-cull avoids math.Sqrt and math.Atan2 for out-of-cone objects.
	cosH, sinH := math.Cos(self.Heading), math.Sin(self.Heading)
	maxFOV := eyeAngle + halfEyeCone
	hasFOVCull := maxFOV < math.Pi-1e-6
	var cosMaxFOV, cosMaxFOVSq float64
	if hasFOVCull {
		cosMaxFOV = math.Cos(maxFOV)
		cosMaxFOVSq = cosMaxFOV * cosMaxFOV
	}
	inMaxFOV := func(dx, dy, d2 float64) bool {
		if d2 <= 1e-18 {
			return true
		}
		fwd := dx*cosH + dy*sinH
		if cosMaxFOV >= 0 {
			return fwd >= -1e-9 && fwd*fwd >= d2*cosMaxFOVSq-1e-12
		}
		return fwd >= 0 || fwd*fwd <= d2*cosMaxFOVSq+1e-12
	}

	// 1. Project large terrain features (rocks & cover canopies) first so closer walls tighten
	//    bestDist[sec] early and prune line-of-sight checks for occluded food and organisms behind them.
	secHalf := halfEyeCone * 0.5
	secCenters := [world.NumVisionSectors]float64{
		wrapAngle(-eyeAngle - secHalf),
		wrapAngle(-eyeAngle + secHalf),
		wrapAngle(eyeAngle - secHalf),
		wrapAngle(eyeAngle + secHalf),
	}
	projectOneZone := func(z *world.Zone, r, g, b float64) {
		zdx, zdy := e.world.Delta(self.X, self.Y, z.X, z.Y)
		centerDistSq := zdx*zdx + zdy*zdy
		maxBound := queryRange + z.BoundingRadius()
		if centerDistSq > maxBound*maxBound {
			return
		}

		var edgeDist, rel, angSpan float64
		if !z.IsCapsule() {
			centerDist := math.Sqrt(centerDistSq)
			if centerDist < z.Radius*zoneInnerSkipFrac {
				return
			}
			edgeDist = math.Max(0, centerDist-z.Radius)
			if edgeDist > queryRange || edgeDist >= maxBestDist {
				return
			}
			rel = wrapAngle(math.Atan2(zdy, zdx) - self.Heading)
			angSpan = math.Asin(math.Min(1.0, z.Radius/centerDist))
		} else {
			// Capsule ridge: compute closest surface distance and angular silhouette spanning both rounded end-caps.
			ax, ay := z.UnitAxis()
			proj := max(-z.HalfLen, min(z.HalfLen, (-zdx)*ax+(-zdy)*ay))
			px, py := zdx+ax*proj, zdy+ay*proj
			distP := math.Sqrt(px*px + py*py)
			edgeDist = math.Max(0, distP-z.Radius)
			if edgeDist > queryRange || edgeDist >= maxBestDist {
				return
			}
			relP := wrapAngle(math.Atan2(py, px) - self.Heading)
			capSpan := func(vx, vy float64) (dAng, halfSpan float64) {
				d := math.Sqrt(vx*vx + vy*vy)
				dAng = wrapAngle(math.Atan2(vy, vx) - self.Heading - relP)
				halfSpan = math.Asin(math.Min(1.0, z.Radius/math.Max(z.Radius, d)))
				return dAng, halfSpan
			}
			dA, spanA := capSpan(zdx-ax*z.HalfLen, zdy-ay*z.HalfLen)
			dB, spanB := capSpan(zdx+ax*z.HalfLen, zdy+ay*z.HalfLen)
			spanP := math.Asin(math.Min(1.0, z.Radius/math.Max(z.Radius, distP)))
			lo := min(dA-spanA, min(dB-spanB, -spanP))
			hi := max(dA+spanA, max(dB+spanB, spanP))
			rel = wrapAngle(relP + 0.5*(lo+hi))
			angSpan = math.Min(math.Pi, 0.5*(hi-lo))
		}

		zoneInBino := binoHalf > 0 && math.Abs(rel) <= angSpan+binoHalf
		for sec := 0; sec < world.NumVisionSectors; sec++ {
			if math.Abs(wrapAngle(secCenters[sec]-rel)) <= angSpan+secHalf {
				secRange := maxRange
				if zoneInBino && math.Abs(secCenters[sec]) <= secHalf+binoHalf {
					secRange = binoRange
				}
				recordHit(sec, edgeDist, secRange, r, g, b)
			}
		}
	}

	if len(e.world.Obstacles) > 0 {
		if mask, ok := e.world.QueryObstacleMaskInRange(self.X, self.Y, queryRange); ok {
			for mask != 0 {
				idx := bits.TrailingZeros64(mask)
				mask &= mask - 1
				projectOneZone(&e.world.Obstacles[idx], rockColorR, rockColorG, rockColorB)
			}
		} else {
			for i := range e.world.Obstacles {
				projectOneZone(&e.world.Obstacles[i], rockColorR, rockColorG, rockColorB)
			}
		}
	}
	if len(e.world.SafeZones) > 0 {
		if mask, ok := e.world.QuerySafeZoneMaskInRange(self.X, self.Y, queryRange); ok {
			for mask != 0 {
				idx := bits.TrailingZeros64(mask)
				mask &= mask - 1
				projectOneZone(&e.world.SafeZones[idx], coverColorR, coverColorG, coverColorB)
			}
		} else {
			for i := range e.world.SafeZones {
				projectOneZone(&e.world.SafeZones[i], coverColorR, coverColorG, coverColorB)
			}
		}
	}

	// 2. Plants and corpses (line of sight blocked by rocks and cover boundaries).
	e.world.VisitFoodIndexInRange(self.X, self.Y, queryRange, func(_ int, f world.Food, dx, dy, d2 float64) {
		if d2 >= maxBestDistSq {
			return
		}
		if hasFOVCull && !inMaxFOV(dx, dy, d2) {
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
		if !e.world.HasLineOfSight(self.X, self.Y, f.X, f.Y) {
			return
		}
		r, g, b := plantColorR, plantColorG, plantColorB
		if f.Corpse {
			r, g, b = CorpseColor(f)
		}
		if secL >= 0 {
			recordHit(secL, dist, effRange, r, g, b)
		}
		if secR >= 0 {
			recordHit(secR, dist, effRange, r, g, b)
		}
	})

	// 3. Other living organisms (heritable cuticle RGB reflectance; larger bodies extend closer).
	orgQueryRange := queryRange + organism.BaseBodyRadius*4.0
	orgQueryRangeSq := orgQueryRange * orgQueryRange
	e.orgGrid.VisitRange(self.X, self.Y, orgQueryRange, func(otherIdx int) {
		if otherIdx == selfIdx {
			return
		}
		other := e.organisms[otherIdx]
		if !other.Alive {
			return
		}
		dx, dy := e.world.Delta(self.X, self.Y, other.X, other.Y)
		d2 := dx*dx + dy*dy
		if d2 > orgQueryRangeSq {
			return
		}
		otherRad := other.Radius()
		lim := maxBestDist + otherRad
		if d2 >= lim*lim {
			return
		}
		if hasFOVCull && !inMaxFOV(dx, dy, d2) {
			return
		}
		dist := math.Sqrt(d2)
		edgeDist := math.Max(0, dist-otherRad)
		rel := wrapAngle(math.Atan2(dy, dx) - self.Heading)
		secL, secR, effRange := classifyAngle(rel)
		if (secL < 0 && secR < 0) || edgeDist > effRange {
			return
		}
		improves := (secL >= 0 && edgeDist < bestDist[secL]) || (secR >= 0 && edgeDist < bestDist[secR])
		if !improves {
			return
		}
		if !e.world.HasLineOfSight(self.X, self.Y, other.X, other.Y) {
			return
		}
		r, g, b := other.BodyColor()
		if secL >= 0 {
			recordHit(secL, edgeDist, effRange, r, g, b)
		}
		if secR >= 0 {
			recordHit(secR, edgeDist, effRange, r, g, b)
		}
	})

	return eyeR, eyeG, eyeB
}
