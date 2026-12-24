package organism

import (
	"math"
	"math/rand/v2"

	"github.com/tdinucci/primordial/internal/genetics"
)

// Internal physiological curve coefficients.
const (
	// Ecological niche classification threshold (purely for metrics & UI).
	nicheSpecialistThreshold = 0.55

	// Lifecycle scaling: nymphs start smaller/weaker; elders taper down after 70% BioAge.
	defaultBodySize        = 1.0
	nymphMinScale          = 0.55 // growthScale = 0.55 + 0.45*Maturity
	elderMinVitality       = 0.40 // Vitality tapers 1.0 -> 0.40 over final 30% of MaxBioAge
	elderMinPerfScale      = 0.40 // vitalityScale = 0.40 + 0.60*Vitality
	fragilityPenalty       = 0.35 // Extra damage vulnerability for nymphs, elders, and dormant insects
	senescenceMetabPenalty = 0.35

	// Body-size allometry exponents.
	bodySizeEnergyExponent = 1.30
	bodySizeBioAgeExponent = 0.55
	bodySizeMetabExponent  = 1.35
	bodySizeTurnExponent   = 0.35

	// Diet morphology & trait weights.
	carrionEnergyWeight   = 1.08
	carnivoreEnergyWeight = 1.25
	carrionRadiusBonus    = 0.10
	carnivoreRadiusBonus  = 0.35
	carrionSpeedWeight    = 1.06
	carnivoreSpeedWeight  = 1.15
	carrionVisionWeight   = 1.15
	carnivoreVisionWeight = 1.14

	// Compound-eye optics & olfaction curves.
	minVisionAngleRad        = 0.35
	visionFOVExponent        = 0.58
	visionRangeScaleMin      = 0.60
	visionRangeScaleMax      = 2.20
	nightVisionFloor         = 0.08
	carrionNightVisionBonus  = 0.14
	predatorNightVisionBonus = 0.22
	baseScentFraction        = 0.12
	carrionScentScale        = 1.55
	carrionScentExponent     = 1.15
	minEyeFOVFraction        = 0.05

	// Digestion, mandible bite power, and carcass drop curves.
	dietDigestionExponent = 1.38
	plantEfficiencyMax    = 1.06
	corpseEfficiencyMax   = 1.45
	meatEfficiencyMax     = 1.35
	biteDamageMax         = 116.0
	biteDamageExponent    = 1.35
	predatedCorpseBase    = 24.0
	predatedCorpsePerSize = 14.0
	naturalCorpseBase     = 30.0
	naturalCorpsePerSize  = 24.0

	// Locomotion, stamina, neural/eye upkeep, and exposed chill stress.
	sprintingDisplayThreshold = 0.15
	speedSmoothingPrev        = 0.60
	speedSmoothingTarget      = 0.40
	staminaRestSpeedCutoff    = 0.50
	staminaRestRecoveryBonus  = 0.40
	hiddenNeuronCost          = 0.0006
	connectionCost            = 0.0005
	eyeCostFactor             = 0.06
	movementCostFactor        = 0.22
	carrionUpkeepRate         = 0.006
	carnivoreUpkeepRate       = 0.04
	carnivoreUpkeepExponent   = 1.85
	coldSensBase              = 0.28
	coldSensCarnivoryScale    = 0.32
	coldSensCarnivoryExponent = 1.40
	coldSizeHeatLossExponent  = 0.80 // Smaller insect bodies chill faster when exposed (surface-area-to-volume)

	// Reproduction energy shares and thresholds.
	asexualChildEnergyFrac       = 0.45
	asexualOverheadFrac          = 0.05
	sexualInitiatorThresholdFrac = 0.85
	sexualPartnerThresholdFrac   = 0.55
	sexualInitiatorChildFrac     = 0.28
	sexualPartnerChildFrac       = 0.22
	sexualInitiatorOverheadFrac  = 0.03
	sexualPartnerOverheadFrac    = 0.02
	childHeadingJitterRad        = 0.60

	// Pain sensation scaling and decay.
	painDamageScale = 15.0 // 15 energy damage saturates Pain to 1.0
	painDecayFactor = 0.65
	painClearFloor  = 0.01
)

// --- Lifecycle & Body Scaling ---

func effectiveBodySize(g genetics.Genome) float64 {
	if g.BodySize <= 0 {
		return defaultBodySize
	}
	return g.BodySize
}

func (o *Organism) bodySize() float64 {
	return effectiveBodySize(o.Genome)
}

func (o *Organism) growthScale() float64 {
	return nymphMinScale + (1.0-nymphMinScale)*clamp(o.Maturity, 0, 1)
}

func (o *Organism) vitalityScale() float64 {
	return elderMinPerfScale + (1.0-elderMinPerfScale)*o.Vitality()
}

// EnergyMultiplier smoothly scales energy storage capacity from continuous diet affinities.
func EnergyMultiplier(g genetics.Genome) float64 {
	return g.Herbivory + carrionEnergyWeight*g.Carrion + carnivoreEnergyWeight*g.Carnivory
}

// MaxEnergyForGenome calculates adult energy capacity from baseMaxEnergy, BodySize, and diet.
func MaxEnergyForGenome(baseMaxEnergy float64, g genetics.Genome) float64 {
	size := effectiveBodySize(g)
	return baseMaxEnergy * math.Pow(size, bodySizeEnergyExponent) * EnergyMultiplier(g)
}

// MaxBioAgeForGenome returns the metabolic-wear lifespan budget scaled by BodySize.
func MaxBioAgeForGenome(g genetics.Genome) float64 {
	size := effectiveBodySize(g)
	return BaseBioAgeBudget * math.Pow(size, bodySizeBioAgeExponent)
}

// LifeFraction returns BioAge / MaxBioAge in [0, 1+].
func (o *Organism) LifeFraction() float64 {
	if o.MaxBioAge <= 0 {
		return 0
	}
	return o.BioAge / o.MaxBioAge
}

// Vitality returns 1.0 before SenescenceStartFrac (70% of MaxBioAge), then tapers smoothly to elderMinVitality.
func (o *Organism) Vitality() float64 {
	frac := o.LifeFraction()
	if frac <= SenescenceStartFrac {
		return 1.0
	}
	t := clamp((frac-SenescenceStartFrac)/(1.0-SenescenceStartFrac), 0, 1)
	return 1.0 - (1.0-elderMinVitality)*t
}

// Vulnerability returns incoming damage scaling (>1.0 for fragile nymphs, elders, or deeply dormant insects).
func (o *Organism) Vulnerability() float64 {
	return 1.0 +
		fragilityPenalty*(1.0-clamp(o.Maturity, 0, 1)) +
		fragilityPenalty*(1.0-o.Vitality()) +
		fragilityPenalty*clamp(o.Dormancy, 0, 1)
}

// Niche returns this organism's derived ecological classification.
func (o *Organism) Niche() Niche {
	return ClassifyDiet(o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory)
}

// IsAdult reports whether the insect has completed nymph maturation.
func (o *Organism) IsAdult() bool { return o.Maturity >= 1.0 }

// Radius returns physical collision radius scaled smoothly by diet bulk, BodySize, and growth.
func (o *Organism) Radius() float64 {
	dietScale := 1.0 + carrionRadiusBonus*o.Genome.Carrion + carnivoreRadiusBonus*o.Genome.Carnivory
	return BaseBodyRadius * dietScale * o.bodySize() * o.growthScale()
}

// BodyColor returns the insect's physical RGB reflectance in [0, 1], blending smoothly across
// diet morphology (green-teal herbivores, amber scavengers, magenta-red predators).
func (o *Organism) BodyColor() (r, g, b float64) {
	h, c, p := o.Genome.Herbivory, o.Genome.Carrion, o.Genome.Carnivory
	r = 0.15*h + 0.95*c + 0.95*p
	g = 0.85*h + 0.68*c + 0.22*p
	b = 0.65*h + 0.10*c + 0.58*p
	return r, g, b
}

// --- Senses ---

// NightVisionFloor returns this organism's minimum visual range fraction in full darkness.
// Predators and scavengers retain significantly stronger night vision than herbivores.
func (o *Organism) NightVisionFloor() float64 {
	return clamp(
		nightVisionFloor+carrionNightVisionBonus*o.Genome.Carrion+predatorNightVisionBonus*o.Genome.Carnivory,
		nightVisionFloor,
		1.0,
	)
}

// VisionRange computes effective visual distance using a fixed-budget compound-eye trade-off
// scaled smoothly by ambient daylight and diet optics.
func (o *Organism) VisionRange(baseRange, daylight float64) float64 {
	angle := clamp(o.Genome.VisionAngle, minVisionAngleRad, 2*math.Pi)
	fovScale := clamp(math.Pow(math.Pi/angle, visionFOVExponent), visionRangeScaleMin, visionRangeScaleMax)
	nightFloor := o.NightVisionFloor()
	lightScale := nightFloor + (1.0-nightFloor)*clamp(daylight, 0, 1)
	dietVision := o.Genome.Herbivory + carrionVisionWeight*o.Genome.Carrion + carnivoreVisionWeight*o.Genome.Carnivory
	return baseRange * fovScale * lightScale * dietVision
}

// ScentRange returns night-proof carrion olfaction distance scaling super-linearly with Carrion.
func (o *Organism) ScentRange(baseRange float64) float64 {
	return baseRange * (baseScentFraction + carrionScentScale*math.Pow(o.Genome.Carrion, carrionScentExponent))
}

// --- Diet, Digestion & Mandibles ---

func dietAboveFloor(weight float64) float64 {
	return clamp((weight-DietZeroFloor)/(1.0-DietZeroFloor), 0, 1)
}

// PlantEfficiency returns the plant digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) PlantEfficiency() float64 {
	h := dietAboveFloor(o.Genome.Herbivory)
	if h <= 0 {
		return 0
	}
	return math.Pow(h, dietDigestionExponent) * plantEfficiencyMax
}

// CorpseEfficiency returns the corpse digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) CorpseEfficiency() float64 {
	c := dietAboveFloor(o.Genome.Carrion)
	if c <= 0 {
		return 0
	}
	return math.Pow(c, dietDigestionExponent) * corpseEfficiencyMax
}

// MeatEfficiency returns the fresh-meat digestion multiplier, ramping smoothly from 0 above DietZeroFloor.
func (o *Organism) MeatEfficiency() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	return math.Pow(p, dietDigestionExponent) * meatEfficiencyMax
}

// BiteDamage returns peak mandible attack damage ramping smoothly from 0 above DietZeroFloor,
// scaled by BodySize, growth, vitality, and arousal (deeply dormant insects must warm up to strike at full force).
func (o *Organism) BiteDamage() float64 {
	p := dietAboveFloor(o.Genome.Carnivory)
	if p <= 0 {
		return 0
	}
	arousal := 1.0 - DormancyBitePenalty*clamp(o.Dormancy, 0, 1)
	return biteDamageMax * math.Pow(p, biteDamageExponent) * o.bodySize() * o.growthScale() * o.vitalityScale() * arousal
}

// CorpseEnergy returns the carcass energy dropped when this insect dies.
func (o *Organism) CorpseEnergy(killedByPredation bool) float64 {
	size := o.bodySize()
	if killedByPredation {
		return (predatedCorpseBase + predatedCorpsePerSize*size) * o.growthScale()
	}
	return (naturalCorpseBase + naturalCorpsePerSize*size) * o.growthScale()
}

// --- Dormancy, Ectotherm Chill & Social Clustering ---

// TargetDormancy returns the equilibrium dormancy depth in [0, 1] for an insect given
// its speed ratio, shelter depth, and ambient cold.
// Warm stillness inside cover caps at shallow quiescence (DormancyWarmCap);
// freezing winter stillness inside cover deepens smoothly into full diapause (1.0).
func TargetDormancy(speedRatio, coverFactor, ambientCold float64) float64 {
	cover := clamp(coverFactor, 0, 1)
	if cover <= 0 || speedRatio >= DormancyStartSpeed {
		return 0
	}
	stillness := clamp((DormancyStartSpeed-speedRatio)/(DormancyStartSpeed-DormancyFullSpeed), 0, 1)
	coldDepth := DormancyWarmCap + (1.0-DormancyWarmCap)*clamp(ambientCold, 0, 1)
	return cover * stillness * coldDepth
}

// ClusterWarmth maps distance-weighted nearby neighbor body mass to a smooth
// cold-reduction fraction in [0, ClusterWarmthMax).
func ClusterWarmth(neighborMass float64) float64 {
	if neighborMass <= 0 {
		return 0
	}
	return ClusterWarmthMax * (neighborMass / (neighborMass + ClusterWarmthHalfSat))
}

// exposedColdStress returns the chill intensity in [0, 1] remaining after shelter and social clustering.
func exposedColdStress(env Environment) float64 {
	coldStress := clamp((env.AmbientCold-ColdStressStart)/(1.0-ColdStressStart), 0, 1)
	exposure := 1.0 - clamp(env.CoverFactor, 0, 1)
	clusterShield := 1.0 - clamp(env.ClusterWarmth, 0, ClusterWarmthMax)
	return coldStress * exposure * clusterShield
}

// updateDormancy shifts o.Dormancy gradually toward TargetDormancy so entering diapause
// takes commitment (~67 ticks) and waking up requires a warm-up (~25 ticks).
func (o *Organism) updateDormancy(speedRatio, coverFactor, ambientCold float64) {
	target := TargetDormancy(speedRatio, coverFactor, ambientCold)
	if target > o.Dormancy {
		o.Dormancy = math.Min(target, o.Dormancy+DormancyEnterRate)
	} else if target < o.Dormancy {
		o.Dormancy = math.Max(target, o.Dormancy-DormancyWakeRate)
	}
}

// --- Locomotion & Stamina ---

func (o *Organism) moveAndUpdateStamina(thrust, turn, sprintOutput float64, env Environment) (dx, dy, speedRatio, sprintEnergy float64) {
	size := o.bodySize()
	growth := o.growthScale()
	perf := o.vitalityScale()

	// Base speed reflects diet morphology, lifecycle stage, dormancy sluggishness, and ectotherm chill.
	dietSpeed := o.Genome.Herbivory + carrionSpeedWeight*o.Genome.Carrion + carnivoreSpeedWeight*o.Genome.Carnivory
	arousalScale := 1.0 - DormancySpeedPenalty*clamp(o.Dormancy, 0, 1)
	chillScale := 1.0 - ColdSpeedPenalty*exposedColdStress(env)
	effectiveMaxSpeed := env.MaxSpeed * dietSpeed * growth * perf * arousalScale * chillScale

	// Continuous sprint effort scaled by forward thrust and available stamina.
	sprintIntent := sprintOutput * clamp(thrust, 0, 1)
	staminaAvail := clamp(o.Stamina/ExhaustionRecoverMin, 0, 1)
	sprintEffort := sprintIntent * staminaAvail
	o.Sprinting = sprintEffort > sprintingDisplayThreshold

	effectiveMaxSpeed *= 1.0 + (SprintSpeedMultiplier-1.0)*sprintEffort
	sprintEnergy = SprintEnergyCost * sprintEffort

	turnLimit := MaxTurnRate / math.Pow(size, bodySizeTurnExponent)
	o.Heading = wrapAngle(o.Heading + turn*turnLimit)

	targetSpeed := (thrust + 1.0) * 0.5 * effectiveMaxSpeed
	o.Speed = o.Speed*speedSmoothingPrev + targetSpeed*speedSmoothingTarget
	dx = math.Cos(o.Heading) * o.Speed
	dy = math.Sin(o.Heading) * o.Speed

	if effectiveMaxSpeed > 0 {
		speedRatio = o.Speed / effectiveMaxSpeed
	}

	restFrac := clamp((staminaRestSpeedCutoff-speedRatio)/staminaRestSpeedCutoff, 0, 1)
	restBoost := 1.0 + staminaRestRecoveryBonus*restFrac
	recovery := StaminaRecoveryRate * growth * perf * restBoost
	o.Stamina = clamp(o.Stamina+recovery*(1.0-sprintEffort)-SprintStaminaDrain*sprintEffort, 0, MaxStamina)

	return dx, dy, speedRatio, sprintEnergy
}

// --- Energy Burn & Rate-of-Living Aging ---

func (o *Organism) tickEnergyAndAging(speedRatio, sprintEnergy float64, env Environment) (cost, ageDrip float64) {
	size := o.bodySize()
	growth := o.growthScale()
	vitality := o.Vitality()

	fovFrac := clamp(o.Genome.VisionAngle/(2*math.Pi), minEyeFOVFraction, 1.0)
	brainCost := float64(o.Brain.NumHidden())*hiddenNeuronCost + float64(len(o.Brain.Connections))*connectionCost
	eyeCost := eyeCostFactor * fovFrac

	// Anatomical upkeep: convex in Carnivory so proto-predators aren't crushed before mandibles mature.
	dietUpkeep := carrionUpkeepRate*o.Genome.Carrion +
		carnivoreUpkeepRate*math.Pow(o.Genome.Carnivory, carnivoreUpkeepExponent)
	sizeMetabScale := math.Pow(size, bodySizeMetabExponent) * growth
	senescenceWear := 1.0 + senescenceMetabPenalty*(1.0-vitality)
	metab := (o.Genome.Metabolism + dietUpkeep) * sizeMetabScale * senescenceWear

	// Shelter calms baseline metabolism; ramping dormancy cuts metabolic, neural, and aging costs
	// from shallow summer quiescence down to deep winter diapause.
	cover := clamp(env.CoverFactor, 0, 1)
	dorm := clamp(o.Dormancy, 0, 1)
	ageDrip = BioAgeTimeDrip
	metab *= 1.0 - cover*(1.0-ShelterMetabolismFactor)
	if dorm > 0 {
		metab *= 1.0 - dorm*(1.0-DormancyMetabFactor)
		neuralScale := 1.0 - dorm*(1.0-DormancyNeuralFactor)
		brainCost *= neuralScale
		eyeCost *= neuralScale
		ageDrip *= 1.0 - dorm*(1.0-DormancyAgingFactor)
	}

	// Exposed chill stress scales with cold, exposure, body surface-area-to-volume, and social clustering.
	coldSens := coldSensBase + coldSensCarnivoryScale*math.Pow(o.Genome.Carnivory, coldSensCarnivoryExponent)
	sizeHeatLoss := math.Pow(size, -coldSizeHeatLossExponent)
	coldExposure := ColdExposureCostMax * coldSens * sizeHeatLoss * exposedColdStress(env)

	moveCost := movementCostFactor * speedRatio * speedRatio
	cost = metab + coldExposure + brainCost + eyeCost + sprintEnergy + moveCost
	return cost, ageDrip
}

// --- Combat, Feeding & Reproduction ---

// DrainEnergy saps energy (e.g. inside a hazard zone), registers pain, and kills if energy runs out.
func (o *Organism) DrainEnergy(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Pain = clamp(o.Pain+amount/painDamageScale, 0, 1)
	o.Energy -= amount
	if o.Energy <= 0 {
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathDanger
	}
}

// TakeBiteDamage removes energy from an attacked insect, registers pain, and returns (killed, actualDrained).
func (o *Organism) TakeBiteDamage(damage float64) (killed bool, drained float64) {
	if damage <= 0 || !o.Alive {
		return false, 0
	}
	o.Pain = clamp(o.Pain+damage/painDamageScale, 0, 1)
	if damage >= o.Energy {
		drained = o.Energy
		o.Energy = 0
		o.Alive = false
		o.DeathCause = DeathPredation
		return true, drained
	}
	o.Energy -= damage
	return false, damage
}

// PayBiteCost applies the metabolic and stamina cost of attempting a mandible bite scaled by effort in [0, 1].
func (o *Organism) PayBiteCost(effort float64) {
	eff := clamp(effort, 0, 1)
	energyCost := BiteEnergyCost * eff
	o.Energy = math.Max(0, o.Energy-energyCost)
	o.EnergySpent += energyCost
	o.BioAge += energyCost
	o.Stamina = math.Max(0, o.Stamina-BiteStaminaCost*eff)
	o.AttackCooldown = BiteCooldownTicks
	if o.Energy <= 0 {
		o.Alive = false
		o.DeathCause = DeathStarvation
	}
}

// Feed adds energy from consumed food, carcass, or prey, capped at MaxEnergy, and accelerates nymph growth.
func (o *Organism) Feed(amount float64) {
	if amount <= 0 || !o.Alive {
		return
	}
	o.Energy += amount
	if o.Energy > o.MaxEnergy {
		o.Energy = o.MaxEnergy
	}
	if o.Maturity < 1.0 {
		o.Maturity = math.Min(1.0, o.Maturity+MaturityPerMeal)
	}
	o.FoodEaten++
}

func (o *Organism) effectiveReproThreshold() float64 {
	return o.Genome.ReproductionThreshold * EnergyMultiplier(o.Genome)
}

// CanReproduceAsexual reports whether an awake adult insect can divide solo.
func (o *Organism) CanReproduceAsexual() bool {
	return o.Alive && o.IsAdult() && o.Dormancy < DormancyDeepThreshold && o.Energy >= o.effectiveReproThreshold()
}

// CanInitiateMating reports whether an awake adult has enough energy to mate sexually (cheaper than solo cloning).
func (o *Organism) CanInitiateMating() bool {
	return o.Alive && o.IsAdult() && o.Dormancy < DormancyDeepThreshold && o.Energy >= o.effectiveReproThreshold()*sexualInitiatorThresholdFrac
}

// CanBeMate reports whether an awake adult insect is healthy enough to contribute to a sexual mating.
func (o *Organism) CanBeMate() bool {
	return o.Alive && o.IsAdult() && o.Dormancy < DormancyDeepThreshold && o.Energy >= o.effectiveReproThreshold()*sexualPartnerThresholdFrac
}

// Reproduce performs asexual reproduction, producing a nymph with a freshly zeroed Brain.
func (o *Organism) Reproduce(childID, childGenomeID uint64, x, y, baseMaxEnergy float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := o.Genome.Clone(childGenomeID)
	childGenome.Mutate(rng, NumInputs, NumOutputs, maxNeurons, allowRecurrent)

	childEnergy := o.Energy * asexualChildEnergyFrac
	o.Energy -= o.Energy * (asexualChildEnergyFrac + asexualOverheadFrac)
	o.Offspring++

	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*childHeadingJitterRad)
	return New(
		childID,
		o.ID,
		o.LineageID,
		o.Generation+1,
		x, y,
		childHeading,
		childEnergy,
		baseMaxEnergy,
		InitialNymphMaturity,
		childGenome,
	)
}

// ReproduceSexual recombines two compatible parents' genomes via Crossover + Mutate and spawns a nymph.
func (o *Organism) ReproduceSexual(mate *Organism, childID, childGenomeID uint64, x, y, baseMaxEnergy float64, maxNeurons int, allowRecurrent bool, rng *rand.Rand) *Organism {
	childGenome := genetics.Crossover(o.Genome, mate.Genome, childGenomeID, NumInputs, NumOutputs, allowRecurrent, rng)
	childGenome.Mutate(rng, NumInputs, NumOutputs, maxNeurons, allowRecurrent)

	energyFromA := o.Energy * sexualInitiatorChildFrac
	energyFromB := mate.Energy * sexualPartnerChildFrac
	o.Energy -= energyFromA + o.Energy*sexualInitiatorOverheadFrac
	mate.Energy -= energyFromB + mate.Energy*sexualPartnerOverheadFrac
	o.Offspring++
	mate.Offspring++

	gen := max(o.Generation, mate.Generation)
	childHeading := wrapAngle(o.Heading + (rng.Float64()*2.0-1.0)*childHeadingJitterRad)
	return New(
		childID,
		o.ID,
		o.LineageID,
		gen+1,
		x, y,
		childHeading,
		energyFromA+energyFromB,
		baseMaxEnergy,
		InitialNymphMaturity,
		childGenome,
	)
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
