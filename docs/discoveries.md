# Evolutionary Discoveries & Case Studies

A running lab notebook of emergent exploits, failure modes, and surprising evolutionary strategies observed in **Primordial** runs.

Whenever evolution finds an unexpected loophole or equilibrium — especially one that exposes a subtle flaw in the underlying physics — record it here so we preserve the lesson and keep fixing root causes with **physical constraints** rather than hardcoded guardrails.

---

## Case Study 1: Cannibalistic Perpetual-Motion Predator Explosion

- **Date:** 2026-12-24
- **Run:** `exp-001-20261224-122031` (ticks `105,000 → 110,300`)
- **Commit context:** First long run after commit `8eeba37` removed hardcoded `kinProtectionMinCarnivory` and `targetPalatability` rules.

### Symptom & Telemetry
Around tick `109,000`, a single predator lineage (`lineage_id = 27624`, representing **1,304 of 1,329** predators at tick `110,000`) evolved `Carnivory → 1.00`. Instead of being bounded by herbivore prey availability, predators entered an exponential population and energy explosion even as herbivores went nearly extinct:

| Tick | Herbivores | Predators | Births (200t) | Predation Deaths (200t) | Avg Energy | Avg BodySize | Avg Age | Total Pred Energy |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 105,000 | 370 | 39 | 110 | 17 | 88.1 | 1.14 | 1,372 | 3,808 |
| 109,500 | 62 | 266 | 829 | 633 | 112.2 | 1.18 | 230 | — |
| 110,000 | 39 | 1,329 | — | — | ~140 | 1.30 | 20 | **168,494** |
| 110,100 | 25 | 2,133 | 9,881 | 7,764 | 134.8 | 1.35 | 36 | — |
| 110,300 | **7** | **7,303** | **34,387** | **26,558** | **141.2** | **1.41** | **26** | — |

At tick `110,000`, **83% of living predators (1,083 / 1,304)** were on bite cooldown despite only 39 herbivores remaining, and total predator energy had reached **3.5× the entire ecosystem's energy** five thousand ticks earlier.

### Root Cause: Thermodynamic Free-Energy Glitch
Predation violated conservation of energy in two compounding ways (plus a latent third loophole for scavengers):
1. **Super-unitary bite transfer (`1.08×`):** `biteDrainYieldFrac (0.80) × meatEfficiencyMax (1.35) = 1.08`. Every unit of energy drained from a victim yielded `+8%` free energy even without a kill (**1,155 / 1,329** predators exceeded `1.0×` at tick `110,000`).
2. **Unbacked flat `killBonus` (`+35.1 × BodySize`):** Killing any victim conjured `26.0 × BodySize × MeatEfficiency()` out of thin air. For a median tick-`110,000` predator (`BodySize = 1.30`, `effReproThreshold = 245`), dividing cost `122.5` energy to spawn a `110.25`-energy newborn, `BiteDamage` (`150.8`) one-shot killed it (**1,307 / 1,329** predators could one-shot their own newborns), and eating it returned `(110.25 × 0.80 + 26.0 × 1.30) × 1.35 = 164.7` energy — a **`+39.8` median (up to `+54.3`) net free-energy profit** per reproduce-and-cannibalize cycle. Because `killBonus` scaled with `BodySize`, selection rapidly drove `avg_body_size` up (`1.14 → 1.41`).
3. **Unbacked corpse drops:** On top of the predator's kill bonus, `reapDeadOrganisms` also dropped a fixed carcass (`24 + 14 × BodySize` predated, `30 + 24 × BodySize` natural) with `corpseEfficiencyMax = 1.45`, creating a parallel corpse-farming loophole if `ReproductionThreshold` drifted low.

Previously, hardcoded kin-protection and carnivore palatability (`0.60×` multiplier) had accidentally kept cannibalism net-negative (`0.80 × 1.35 × 0.60 = 0.648×`). Removing those rules let evolution immediately exploit the underlying energy leak.

### Resolution & Verification
Enforced strict **conservation of biomass and energy** in `internal/organism/biology.go` and `internal/simulation/simulation.go` without re-adding any behavioral guardrails:
- Introduced structural tissue (`BodyBiomass = 36.0 × BodySize^1.30`) **paid up front at birth** out of parent energy before splitting the remaining energy reserve (`CanReproduce` physically requires `>= 2× BodyBiomass`).
- Capped trophic transfer strictly below `1.0`: `meatEfficiencyMax = 1.00`, `biteDrainYieldFrac = 0.85` (max `0.85×` transfer), and `corpseEfficiencyMax = 0.95`.
- Replaced unbacked `killBonusPerBodySize` with `PredationKillBiomass()` (`50%` of the victim's paid structural tissue), while `CorpseEnergy(true)` drops only the remaining unconsumed `50%` (and natural deaths drop `100%` of structural tissue plus `50%` of any unspent reserve).
- **Verified replay from `tick-000110000.json.gz`:** Under the conserved physics, the `1,329`-predator cannibal swarm immediately bled energy (`P: 1,329 → 216 → 96 → 45` over 600 ticks) while herbivores rebounded (`H: 39 → 55`), re-balancing the ecosystem with zero hardcoded rules. Covered by `TestTrophicEnergyConservation` and `TestCannibalismCannotGenerateFreeEnergy`.

### Principle Learned
> Never rely on behavioral guardrails (like kin-protection or palatability hacks) to paper over a violation of conservation laws. If any birth → eat cycle has `> 100%` energy recovery, open-ended evolution will find it and turn it into an infinite-energy farm.

---

## Case Study 2: Runaway Brain Bloat & The Hidden-Neuron Ceiling

- **Date:** 2026-12-24
- **Runs:** `exp-001-20261224-024638`, `030746`, `060305`, `063658`, `071523`, `080506`, `091319`

### Symptom & Telemetry
Across long runs before `8eeba37`, brains grew relentlessly until pinning at the hard ceiling of `30` hidden neurons (`max_neurons = 64` minus I/O) and accumulating hundreds of synapses per organism:
- `exp-001-20261224-080506` (`157k` ticks): `avg_hidden = 30.0`, **`avg_conns = 700.6`**
- `exp-001-20261224-071523` (`218k` ticks): `avg_hidden = 30.0`, **`avg_conns = 683.9`**
- `exp-001-20261224-030746` (`768,100` ticks / 25 years): pinned at `avg_hidden = 30.0`, `avg_conns = 433.0`, ending in a 3-year stagnant monoculture.

### Root Cause
1. **Asymmetric structural mutation:** `addHiddenRateScale = 1.0` vs `removeHiddenRateScale = 0.35`, with flat removal probabilities independent of brain size, created a one-way ratchet toward maximum topology size.
2. **Negligible linear upkeep:** `hiddenNeuronCost = 0.0006` and `connectionCost = 0.0005` were tiny compared to basal metabolism (`0.24`), so carrying dozens of useless or disconnected neurons imposed almost no fitness penalty.
3. **Dead hidden nodes:** Neurons with no path to any motor output accumulated as neutral junk.

### Resolution
Commit `8eeba37` removed `max_neurons` and replaced it with natural biological constraints:
- Super-linear wiring & volume upkeep (`hidden^1.20`, `conns^1.15`), activity-dependent firing cost (`firingCostPerNeuron * ActiveNeuralLoad()`), and Haller's-rule body-size allometry (`BodySize^-0.75`).
- Size-proportional structural pruning (`removeConnPerEdgeScale`, `removeHiddenPerNeuronScale`) plus automatic `PruneDeadHidden` compaction.
- Post-fix runs organically stabilized around `0.5–2.2` hidden neurons and `17–32` connections with no artificial ceiling.

### Principle Learned
> Artificial parameter ceilings hide runaway drift without fixing its cause. Size-proportional mutation pressure plus super-linear metabolic cost naturally bounds brain complexity.

---

## Case Study 3: Race to the Floor on `BodySize` & `Metabolism`

- **Date:** 2026-12-23 – 2026-12-24
- **Runs:** Nearly every multi-year run prior to `8eeba37` (e.g. `20261223-134700`, `154118`, `204553`, `20261224-030746`, `071523`, `080506`)

### Symptom & Telemetry
In run after run, population means converged directly onto the exact hardcoded lower bounds and stayed pinned there for hundreds of thousands of ticks:
- `avg_body_size → 0.75` (`minBodySize`)
- `avg_metabolism → 0.150` (`minMetabolism`)

### Root Cause
Lowering `Metabolism` and `BodySize` directly reduced energy burn every tick, while carrying too little physical penalty:
- `Metabolism` had no pace-of-life coupling to speed, bite power, or cold resistance — so lower was strictly better.
- Tiny `BodySize` had only mild cold/allometry disadvantages relative to its energy savings.

### Resolution
Commit `8eeba37` removed the hard clamps and coupled both traits to real physical trade-offs:
- Pace-of-life metabolism exponents (`metabSpeedExponent = 0.35`, `metabBiteExponent = 0.25`, `metabWarmthExponent = 0.35`) so low metabolism genuinely slows movement, weakens bites, and increases cold vulnerability.
- Surface-area-to-volume heat loss (`BodySize^-0.80`) and Haller's-rule brain cost (`BodySize^-0.75`) penalizing excessively tiny bodies.
- Post-fix runs (`20261224-122031`) equilibrated naturally in the interior (`BodySize ≈ 1.14–1.19`, `Metabolism ≈ 0.21–0.24`).

### Principle Learned
> Whenever a trait pins against an artificial min/max clamp across runs, a physical trade-off is missing. Add the missing opposing cost instead of tightening the clamp.

---

## Case Study 4: Laser-Beam "Tunnel-Vision" Eye Collapse (`20°` FOV)

- **Date:** 2026-12-24
- **Runs:** `exp-001-20261224-071523` (`20.1°`), `063658` (`30°`), `080506` (`45.9°`)

### Symptom & Telemetry
Organisms repeatedly evolved extreme tunnel-vision eyes, collapsing all the way to the `0.35 rad` (`20.1°`) minimum clamp in `exp-001-20261224-071523` (tick `183,700`).

### Root Cause
The old optics formula (`visionFOVExponent = 0.58`, capped at `2.20×` range) gave a **double win** to narrowing `VisionAngle`: narrower cones saw much farther *and* paid less eye upkeep (`eyeCostFactor * fovFrac`), with no diffraction/aperture roll-off near `0°`.

### Resolution
Commit `8eeba37` replaced the clamped power law with diffraction-limited compound-eye optics (`aperture * acuity`, smoothly falling to `0` range at `0°` blindness). Narrow cones still peak at greater range than `180°` or `360°`, while ultra-narrow slits lose aperture and go blind, eliminating any need for a hard angle floor.

---

## Case Study 5: Classic Predator Overshoot & Trophic Cascade Extinction

- **Date:** 2026-12-23
- **Run:** `exp-001-20261223-204553` (ticks `0 → 371,491`, 12 years)

### Symptom & Telemetry
One of the richest multi-niche runs observed (`peak_S = 1,112` at tick `105k`, `peak_O = 229`, `peak_P = 761` at tick `366.7k`) suffered a textbook Lotka-Volterra predator overshoot in Summer of Year 12:
- `t = 365,100`: `H = 274`, `P = 581` (`468` predation deaths in 200 ticks)
- `t = 366,900`: `H = 20`, `P = 451`
- `t = 367,100`: **`H = 0`**, `P = 220`
- `t = 371,491`: **`pop = 0`** (the remaining 220 predators starved over 4,391 ticks while `2,259` plants sat untouched).

### Significance
A clean contrast to Case Study #1: when trophic transfer is properly lossy, predators that over-harvest their prey base starve rather than exploding infinitely. Long-term predator-prey coexistence therefore depends on genuine spatial/behavioral refuges (cover scent-muffling, line-of-sight occlusion, evasion) rather than energy shortcuts.

---

## Case Study 6: Prey Miniaturization & The 10-Year Predator–Prey Arms Race

- **Date:** 2026-12-25
- **Run:** `exp-001-20261225-160042` (ticks `37,300 → 482,500`, Years 2–16)
- **Context:** First long run after rebalancing per-tick metabolic burn (`DefaultMetabolism = 0.12`, `BaseBioAge = 4500`, `bodyBiomassBase = 70`), adding synaptic eligibility traces (`e = 0.90·e + 0.20·pre·post`), and fixing the `eff²` foraging cliff.

### Symptom & Telemetry
Predators emerged in Spring of Year 2 (`t = 37,300`) and coexisted with herbivores for **nearly 10 consecutive years** (surviving 9 straight Winters, peaking at `194` predators and `23,204` predation deaths/year), before gradually declining over Years 7–11 and going extinct in Winter of Year 11 (`t = 348,500`) despite `350–570` living herbivores on the map:

| Year | Avg H | Avg P (min–max) | Avg BodySize | Avg Metab | Avg Speed | Avg EyeAngle | Avg Hidden | Max Gen | Starve / Pred Deaths |
|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 2 | 295 | 77.9 (0–175) | `1.04×` | `0.118` | `1.25` | `±29°` | `0.93` | 119 | 6,833 / 13,996 |
| 3 | 275 | 115.3 (37–192) | `0.97×` | `0.131` | `1.46` | `±30°` | `1.25` | 202 | 7,478 / 22,796 |
| 4 | 367 | 77.9 (33–160) | `0.85×` | `0.138` | `1.40` | `±42°` | `1.24` | 296 | 10,179 / 19,261 |
| 6 | 375 | 112.6 (54–194) | `0.74×` | `0.153` | `1.29` | `±38°` | `0.87` | 495 | 13,366 / 23,204 |
| 8 | 417 | 85.3 (27–162) | `0.68×` | `0.168` | `1.36` | `±34°` | `0.29` | 679 | 13,864 / 22,463 |
| 10 | 472 | 60.5 (11–119) | `0.69×` | `0.184` | `1.36` | `±33°` | `0.34` | 862 | 13,109 / 14,076 |
| 11 | 510 | 47.4 (**0**–110) | `0.69×` | `0.188` | `1.28` | `±34°` | `0.35` | **950** | 11,483 / 14,067 |
| 12 | 657 | 0.0 (0–2) | `0.66×` | `0.177` | `1.07` | `±34°` | `0.06` | **557** | 12,405 / 0 |
| 15 | 658 | 0.0 (0–0) | `0.71×` | `0.177` | `1.03` | `±35°` | `0.03` | 596 | 8,705 / 0 |

### Root Cause: Unscripted Prey Counter-Evolution ("Anti-Predator Miniaturization")
This was **not** a bug or prey extinction — herbivores actively out-evolved predators via three coupled allometric adaptations:
1. **Body-size miniaturization (`1.04× → 0.65×`):** Shrinking gave prey a triple advantage under intense predation: faster turning (`BodySize^-0.35`), ~43% cheaper/faster asexual division (`BodySize^1.30`), and **~43% less biomass & energy per kill** (`0.65^1.30 = 0.57×`) — slashing the caloric payoff of hunting.
2. **Metabolic speed race (`0.118 → 0.188`, +60%) & flank-watching eyes (`±29° → ±42°`):** Prey evolved higher metabolism to outrun pursuit and wider eye placement to spot flank approaches.
3. **Predator energetic squeeze:** Predators raced their own metabolism upward to keep up (they were the `gen 950` lineage — `max_gen` dropped directly from `950 → 557` the moment predators died out). By Autumn/Winter of Year 11 (`t = 336k → 348.5k`), the energy burned chasing fast, agile `0.67×` prey in Winter cold exceeded the shrunken calories per kill, and the predator Winter floor slid steadily (`54 → 34 → 27 → 33 → 11 → 0`).

### Post-Extinction Relaxation & Emergent Pheromone Herding (Years 12–17)
Immediately after predators disappeared, selection reversed on the herbivore population and triggered a sharp behavioral shift from dispersed evasion to tight social herding:
- Herbivore population surged (`510 → 681` avg, `923` in Summer) while average speed dropped (`1.28 → 0.86`).
- `avg_hidden` collapsed (`0.35 → 0.03`) without evasion pressure, and `avg_body_size` began rebounding (`0.65× → 0.72×`), gradually recreating a slower, higher-calorie prey base.
- **Swarm Index & Huddling jumped dramatically:** Without predators raiding dense clusters, `cluster_index` rose from **`3.08×` (Yr 11) → `4.29×` (Yr 12) → `4.93×` (Yr 16, peak `6.8×`)**, while `avg_huddle_warmth` jumped from **`13.8% → 21.8%`** (`24.5%` in Summer).
- **Direct brain verification (`tick-000510000.json.gz`):** **319 of 408 organisms (78%)** were packed into blooming oases (`90` in Oasis 3 at `100%` fertility and `86` in Oasis 2 at `95%`, vs. only `3–8` in dormant `15%` oases), driven by evolved symmetric conspecific pheromone attraction (`Phero Left → Turn: −0.18`, `Phero Right → Turn: +0.17`) — using neighbor body odor both as social information to locate blooming oases and for thermal huddling once clumping no longer invited predator ambushes.

### Principle Learned
> Under conserved allometric physics, prey can drive predators extinct *without* crashing themselves — simply by evolving into fast, agile, low-calorie micro-prey whose energy return falls below the predator's Winter pursuit cost.

---

## Case Study 7: The "Cavefish Effect" — Vestigial Eyes & Giant Olfactory Foragers

- **Date:** 2026-12-24 – 2026-12-25
- **Runs:** `exp-001-20261225-132037` (`0 → 569,300` ticks, 17.8 years) and `exp-001-20261224-214521` (`0 → 170,700` ticks, 5.3 years)

### Symptom & Telemetry
In two independent runs, populations shed expensive visual cones down toward near-blindness (`10.3°` and `13.4°` per eye) while opening massive frontal blind spots (`137.2°` and `130.2°`), navigating primarily via antennae chemical gradients instead of sight. In `132037`, this coincided with sustained body-size gigantism (`1.55×` avg, peak `1.62×`) and long lifespans (`oldest = 25,707` ticks):

| Run / Year | Avg Pop | Avg P | Avg BodySize | Avg Vision Cone | Avg EyeAngle | Avg Blind Spot | Avg Hidden | Oldest Age |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `132037` Yr 1 | 172 | 0.0 | `1.05×` | `94°` | `±30°` | `2°` | `0.13` | 9,488 |
| `132037` Yr 7 | 271 | 0.0 | `1.49×` | `61°` | `±27°` | `18°` | `0.92` | 19,173 |
| `132037` Yr 11 | 258 | 14.0 | `1.46×` | `42°` | `±44°` | `47°` | `0.53` | 16,578 |
| `132037` Yr 13 | 264 | 11.3 | `1.51×` | `50°` | `±74°` | `99°` | `0.80` | 14,939 |
| `132037` Yr 15 | 282 | 0.0 | `1.53×` | **`22°`** | `±69°` | **`116°`** | `0.65` | 20,569 |
| `132037` Yr 17–18 | 269 | 39.3 | **`1.55×`** | **`19°`** (min `10.3°`) | `±47°` | `76°` (max `137.2°`) | `0.69` | **25,707** |
| `214521` Yr 1 → 6 | 195 → 226 | 0.0 | `0.95× → 0.85×` | **`91° → 14°`** (min `13.4°`) | `±59° → ±39°` | `29° → 107° → 65°` | `0.16 → 0.41` | 12,593 |

### Mechanism
Under diffraction-limited eye optics (`eyeCostFactor * VisionAngle / π`), eyes carry a continuous per-tick metabolic cost while antennae (`ChemA` plant plumes) are metabolically free and work in total darkness and cover shade (`214521` averaged `11%` in cover). Once a lineage wired reliable `ChemA` chemotaxis, shrinking `VisionAngle` cut energy burn every tick with little foraging loss — mirroring real-world regressive eye evolution in cavefish and burrowing insects. Notably, during Years 11–13 of `132037` when predators emerged (`max P = 129`), `EyeAngle` swung dramatically outward (`±15° → ±74°`) to watch flanks despite narrow cones.

### Principle Learned
> Paying continuous metabolic upkeep for sensory organs naturally reproduces regressive evolution (vestigial eyes) whenever cheaper modalities like chemoreception suffice — without hardcoding blindness or scent-specialist castes.

---

## Case Study 8: Cyclopean Binocular Convergence (`±1°`) & Peak Lifetime Plasticity

- **Date:** 2026-12-24
- **Run:** `exp-001-20261224-183149` (`0 → 718,300` ticks, 22.4 years)

### Symptom & Telemetry
In stark contrast to Case Study #7, this 22-year predator-free run drove the two-eye optics engine to the **exact opposite extreme**: eyes converged from `±33°` straight forward to **`±1°`** (`0°` frontal blind spot, full `+30%` binocular stereo range across `118–133°` cones), while lifetime Hebbian learning surged to the highest average weight delta recorded across all runs (**`0.179`**) and individuals reached **`28,025` ticks** of age:

| Year | Avg Pop | Avg BodySize | Avg Vision Cone | Avg EyeAngle | Avg Blind Spot | Avg Plastic Δ | Avg Hidden | Oldest Age |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 190 | `1.02×` | `104°` | `±33°` | `3°` | `0.009` | `0.46` | 7,794 |
| 5 | 275 | `1.30×` | `132°` | `±36°` | `0°` | `0.012` | `0.59` | 15,316 |
| 9 | 351 | `1.28×` | `109°` | **`±3°`** | `0°` | **`0.116`** (peak `0.179`) | `0.23` | 22,157 |
| 11 | 355 | `1.35×` | `132°` | **`±2°`** | `0°` | `0.099` | `0.23` | 25,325 |
| 15 | 470 | `1.20×` | `118°` | **`±1°`** | `0°` | `0.077` | `1.76` | 25,534 |
| 21 | 472 | `1.11×` | `104°` | **`±1°`** | `0°` | `0.035` | `0.97` | **28,025** |

### Significance
With zero flank-ambush pressure from predators, forward binocular convergence maximized plant detection distance across the entire forward hemisphere (`+30%` stereo range bonus). Viewed alongside Case Study #7 (`19° @ ±74°` wide-set vestigial eyes), this confirms that a single smooth two-eye optical model spontaneously radiates to *both* evolutionary poles depending on ecological context.

### Principle Learned
> Smooth, continuous geometric parameters (`VisionAngle`, `EyeAngle`) can diverge into radically different sensory body plans across runs — from nearly blind olfactory giants to wide-cone cyclopean stereo foragers.

---

## Case Study 9: Adaptive Carapace (Armor) Surge & Post-Predator Shedding

- **Date:** 2026-12-24
- **Run:** `exp-001-20261224-222922` (`0 → 397,100` ticks, 12.4 years)

### Symptom & Telemetry
This run demonstrated clean **reversible defense investment** in `Armor` (`0–100%` carapace) and neural complexity (`avg_hidden`) tightly coupled to predation waves:

| Year | Avg H | Avg P (max) | Avg O | Avg Armor (peak) | Avg Hidden (peak) | Avg Huddle Warmth |
|---:|---:|---|---:|---:|---:|---:|
| 2 | 410 | 0.0 | 0.1 | `3.9%` | `0.32` | `11%` |
| 3 | 331 | 1.3 | 7.0 | **`14.3%`** | `0.33` | `11%` |
| 4 | 333 | **14.8** (`103`) | 5.8 | **`15.1%`** (`19.3%`) | **`1.23`** | `10%` |
| 5–6 | 372 | 1.1 → 0.0 | 2.0 → 0.3 | `9.7% → 6.8%` | **`1.94 → 2.16`** (`3.18`) | `11–12%` |
| 8 | 371 | 0.5 | 0.4 | `1.8%` | `1.24` | `11%` |
| 12–13 | 436 → 587 | 0.0 | 0.1 → 1.6 | **`0.6% → 0.7%`** | `1.23 → 1.47` | **`13% → 16%`** (peak `31.3%`) |

### Mechanism
During Years 3–4, predator/omnivore bites (`max P = 103`, `max O = 62`) rewarded prey carrying thicker carapace (`armorDamageReductionMax = 65%` damage mitigation), quadrupling `avg_armor` (`3.9% → 15.1%`, peak `19.3%`) and driving a 6× jump in hidden neurons (`0.33 → 2.16`). Once predators went extinct in Year 6, the continuous physical costs of armor (`+45%` birth biomass, `−30%` speed, `+45%` locomotion burn) selected cleanly against carrying an unused shell, shedding armor all the way down to `0.6%` while retaining low-cost social huddling (peak `31.3%` chill reduction).

### Principle Learned
> Honest trade-off costs make defensive traits genuinely plastic over evolutionary time: armor ramps up rapidly under predation pressure and is cleanly shed once the threat disappears.

---

## Case Study 10: Full 4-Niche Ecological Succession & The Cover-Refuge Arms Race

- **Date:** 2026-12-23 *(pre-rewrite physics — historical benchmark)*
- **Run:** `exp-001-20261223-222420` (`0 → 169,946` ticks, 5.3 years, `max_gen = 1,195`)

### Symptom & Telemetry
One of the richest multi-niche successions recorded in the lab — progressing cleanly from a single herbivore guild through a massive scavenger bloom into simultaneous **4-niche coexistence**, and finally a predator-dominated cover-refuge regime:

| Year | Avg Pop | Avg H | Avg S (peak) | Avg P (peak) | Avg O (peak) | % In Cover | Avg Hidden | Oldest Age |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 370 | 364 | 2.6 | 0.1 | 3.3 | `7.5%` | `0.79` | 6,783 |
| 2 | 624 | 500 | **122.1** (`596`) | 0.5 | 1.4 | `18.2%` | `1.14` | 17,875 |
| 3 | 538 | **316** | **96.1** | **49.2** | **77.1** (`457`) | `29.0%` | `1.33` | **26,675** |
| 4 | 404 | 179 | 6.0 | **217.9** | 1.5 | `36.3%` | `1.36` | 25,100 |
| 5 | 397 | 155 | 1.2 | **240.7** (`816`) | 0.1 | `39.1%` | **`2.54`** (`6.14`) | 19,566 |
| 6 | 302 | 94 | 0.0 | 207.9 | 0.1 | **`49.8%`** (peak `100%`) | `2.06` | 11,337 |

### Significance
Under the older (higher-yield) carcass & predation physics, all four niches coexisted in Year 3 (`316 H / 96 S / 49 P / 77 O`). As predators came to outnumber herbivores in Years 4–6, herbivore cover-seeking escalated monotonically every single year (`7.5% → 18.2% → 29.0% → 36.3% → 39.1% → 49.8%`), proving that spatial refuges (line-of-sight blocking + scent muffling) enable prey survival even under extreme predation pressure. Serves as a useful historical baseline when tuning scavengers under the newer conserved-biomass physics.

---

## Case Study 11: The 42-Year Punctuated Equilibrium Epic

- **Date:** 2026-12-25
- **Run:** `exp-001-20261225-084754` (`0 → 1,344,100` ticks, 42.0 years, `max_gen = 638`)

### Symptom & Telemetry
The longest recorded run in the dataset (`6,722` telemetry samples, `53` niche/bottleneck turnover events, `32,453` predation deaths, **`134` old-age deaths** — the highest old-age tally of any run). Rather than settling into a single static equilibrium, the ecosystem oscillated through **14 distinct predator waves** (`max P = 115`, `max O = 74`, longest wave lasting `5.4` seasons / `43,000` ticks) alongside dramatic multi-year swings in brain complexity and body size:

| Year | Avg Pop | Avg H | Avg P | Avg O | Avg BodySize | Avg Vision | Avg Hidden | Avg Plastic Δ | Oldest Age |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 86 | 86 | 0.0 | 0.1 | `1.08×` | `93°` | `0.22` | `0.010` | 10,063 |
| 6 | 270 | 270 | 0.0 | 0.2 | `1.14×` | `42°` | **`3.26`** (`4.15`) | `0.038` | 18,391 |
| 11 | 293 | 293 | 0.0 | 0.0 | `1.36×` | `55°` | `0.29` | `0.025` | 19,390 |
| 16 | 313 | 313 | 0.5 | 0.5 | `1.29×` | `85°` | `0.92` | **`0.083`** (`0.105`) | 18,184 |
| 21 | 174 | 138 | 4.5 | **30.8** | **`1.45×`** (`1.49×`) | `60°` | `0.89` | `0.041` | 17,378 |
| 31 | 214 | 195 | 5.7 | 13.2 | `1.32×` | `73°` | `0.47` | `0.030` | 21,165 |
| 36 | 281 | 273 | 7.1 | 0.0 | `1.37×` | `75°` | `0.57` | `0.024` | 20,743 |
| 41–43 | 321 → 186 | 321 → 186 | 0.0 | 0.0 | `1.28×` | `66°` | **`2.82 → 3.20`** | `0.048` | **23,138** |

### Root Cause of Periodic Predator Crashes (Diagnostic Takeaway)
Across all 14 predator episodes in `084754`, **10 of 14 ended specifically in Winter** (3 in Spring, 1 in Autumn). Because `auto_tweak` had pushed `food_density` down to `0.079` on this run, Winter herbivore density repeatedly dropped to `~90–120` scattered across `520×320`, starving out small Winter predator cohorts before Spring recovery — a direct empirical clue that motivated both the **metabolic burn rebalance** (`DefaultMetabolism 0.24 → 0.12`) and reversing `auto_tweak`'s monoculture rule (`FoodDensity *= 1.06` instead of `0.92`), which immediately yielded the 10-year continuous predator coexistence in Case Study #6.

### Principle Learned
> Even without permanent trophic coexistence, open-ended evolutionary runs exhibit genuine punctuated equilibrium — repeatedly cycling through gigantism, complex hidden-layer blooms (`3.2+` hidden neurons), and recurring predator radiations over dozens of simulated years.

---

## Case Study 12: Pocket Armadillos vs. Goliath Predators — A 97-Year Coevolutionary Arms Race

- **Date:** 2026-12-26
- **Run:** `exp-001-20261226-113248` (`0 → 3,328,100` ticks, 104.0 years, Seed `43`, `max_gen = 1,256`)
- **Context:** First century-scale run after rebalancing `DefaultMetabolism = 0.030`, `BaseBioAge = 1900`, `bodyBiomassBase = 140`, and continuous `Armor` (`0–100%`) with `armorDamageReductionMax = 0.65`.

### Symptom & Telemetry
Descending from a single common ancestor (`Seed #656`), herbivores and predators coexisted continuously for **97.2 consecutive years** (`t = 55,900 → 3,165,500`, `415,300` births, `348,782` predation deaths, `1,038` established lineage forks) while diverging into two extreme morphologies before predators finally went extinct in Winter of Year 99 (`t = 3,165,500`):

| Era (Years) | Avg H / Avg P | H Size vs. P Size | H Armor vs. P Armor | H Metab vs. P Metab | H Eye vs. P Eye | H Hidden vs. P Hidden |
|---|---:|---:|---:|---:|---:|---:|
| 3–7 | 157 / 197 | `0.91×` vs. `0.98×` | `7%` vs. `8%` | `0.026` vs. `0.045` | `±37°` vs. `±24°` | `0.0` vs. `0.9` |
| 18–22 | 181 / 84 | `0.78×` vs. `1.40×` | `40%` vs. `7%` | `0.065` vs. `0.140` | `±40°` vs. `±22°` | `1.3` vs. `4.0` |
| 33–37 | 317 / 48 | `0.72×` vs. `1.90×` | `99%` vs. `8%` | `0.073` vs. `0.130` | `±32°` vs. `±19°` | `1.0` vs. `5.2` |
| 58–62 | 270 / 45 | `0.66×` vs. `2.46×` | `99%` vs. `25%` | `0.075` vs. `0.122` | `±47°` vs. `±17°` | `0.6` vs. `6.8` |
| 73–77 | 250 / 42 | `0.62×` vs. `2.81×` | `99%` vs. `31%` | `0.053` vs. `0.123` | `±42°` vs. `~0°` | `1.6` vs. `7.3` |
| 93–97 | 297 / 20 | `0.77×` vs. `3.72×` | `99%` vs. `1%` | `0.053` vs. `0.149` | `±47°` vs. `±36°` | `2.0` vs. `7.6` |
| Climax (`3.15–3.17M`) | 335 / 11→0 | **`0.71×`** vs. **`3.57×`** | **`99.0%`** vs. **`7.4%`** | **`0.0528`** vs. **`0.1604`** | **`±50.3°`** vs. **`±12.8°`** | **`1.86`** vs. **`8.69`** |
| Post-Predator (Yr 100–105) | 683 → 407 / `0` | `0.68×` / — | `98.2% → 93.1%` | `0.0528` / — | `±48°` / — | `1.77 → 2.28` |

*(Niche means deconvolved via OLS on `P / pop` within each window; $R^2 = 0.95\text{–}0.999$ from Year 33 onward, corroborated by predator forks reaching `Size = 3.64×` in `L=396524`.)*

### Root Cause & Emergent Mechanisms
1. **Armored Pocket-Tank Prey (`L=103157 → L=260179`):** By Year 33, herbivores maxed out carapace (`99%`, cutting incoming bite damage by `65%`) while shrinking to `0.62–0.71×` (agile `18.1°/tick` turning, small biomass per kill) and wiring strong visual predator avoidance (`EyeR_Ri → Turn: −3.27` in `97.6%` of survivors at `tick-003325000`).
2. **Shell-Cracking & Intraguild Gigantism (`L=4843 → L=149903`):**
   - Against `99%` armor, a `1.0×` predator dealt only `51.9` effective damage (requiring 3–6 bites), whereas a `3.57×` predator dealt `519` raw / `185.1` effective damage (one-shotting average prey) at `~4.95 u/tick` top speed and extended jaw reach.
   - Compounding this, **`75.8%` of all predator deaths (`75,671 / 99,868`) were intraguild predation (cannibalism)** — larger predators consistently won encounters over smaller conspecifics, transiently even driving `25–31%` predator armor in Years 55–78 before density fell too low to justify carapace biomass.
   - Because neural upkeep scales by Haller's rule (`BodySize^-0.75`), giant predators also evolved **`~8.7` hidden neurons** (vs. `1.86` in herbivores) alongside binocular forward-facing telephoto eyes (`±12.8°`, `57.7°` FOV) vs. herbivores' lateral wide-angle eyes (`±50.3°`, `90.7°` FOV).
3. **The Goliath Carrying-Capacity Trap (Year 99 Extinction):** At `3.57×` size and `0.160` metabolism, each predator required `BodyBiomass = 749` (`ReproFloor = 1,497` energy) and burned `0.894/tick` basal (`27×` herbivore burn) — needing **~12–13 armored-prey kills** (`~146` energy each) to produce a single daughter. Predator carrying capacity contracted from `248` avg (Yr 4) to `15–16` avg (Yrs 96–99), causing stochastic Winter extinction at `t = 3,165,500` despite `340+` living herbivores.
4. **Neural Exaptation & Scavenger Suppression (`tick-003325000.json.gz`):**
   - **Free recurrent interneuron:** `99.7%` of herbivores carried `Bite → Turn (−0.23)` with heavy sensory inputs into `Bite`. Because `applyBiteCost` charges zero energy when `Carnivory ≤ 0.05` and output neurons pay no `hiddenNeuronCost`, evolution repurposed the vestigial `Bite` output as a zero-cost recurrent hidden unit.
   - **RGB red-avoidance blocked scavenging:** Even with `3,100–5,800` energy of untouched corpses on the map (`20–28×` plant energy in Summer), scavengers had only `76` total births because yellow-amber corpses reflect `R = 0.90` — triggering the herbivores' `EyeR_Ri → Turn (−3.27)` anti-predator reflex (predators reflect `R = 0.95`). In Year 104, proto-scavenger fork `L=414027` (`n = 6`, `C = 52%`, `Armor = 85.7%`) finally **deleted `EyeR_Ri → Turn`** and inverted `ChemB_R → Move (−0.82)` to brake on decay scent, reaching `scavengers = 4` right before the 5-year monoculture guard stopped the run at Year 105 (`t = 3,328,100`).
   - **Plasticity atrophy:** `avg_plastic_delta` peaked at `0.131` (`LR ≈ 0.022`) during early coevolution (Yrs 18–50) before drifting down to `0.0004` (`LR = 0.0018`, `FR = 0.0040`) once reflexes hardwired into `37` synapses.

### Principle Learned
> Open-ended coevolution under conserved physics can sustain century-scale arms races and textbook predator–prey sensory/morphological divergence, yet unchecked individual selection for size (shell-cracking + intraguild dominance) can shrink apex predator carrying capacity into a stochastic extinction trap — while deeply conserved anti-predator color reflexes (`Red` avoidance) can cross-inhibit scavenging when carcasses share the predator's visual channel.

---

## Case Study 13: Aggressive Plant Mimicry ("Blind Venus Flytraps"), the Burrow Flypaper Paradox & Scavenger Lock-Out

- **Date:** 2026-12-27 – 2026-12-29
- **Runs:** `exp-001-20261227-123612` (`0 → 1,901,700+` ticks, 59.4+ years, Seed `42`, `max_gen = 710`, `547` lineage forks, live on `e137d4a`) compared against `0ecf2b8` baseline runs `exp-001-20261227-000335` (`82.0y`), `061437` (`40.0y`), and `091719` (`41.4y`)
- **Context:** First multi-decade A/B test after introducing evolvable cuticle RGB (`ColorR/G/B`, `0ecf2b8`) and physical caps on Case Study #12's failure modes (`e137d4a`: `BodySize^1.20` move cost, `BodySize^-0.20` speed drag, interior burrow constriction drag, `armorDamageReductionMax 65% → 55%`, `armorMetabWeight 18% → 28%`, blocking motor-output interneurons, `predationBiomassFrac 50% → 35%`, and delaying `ChemDecay` until rot after `CorpseFreshTicks = 150`).

### Symptom & Telemetry
First, the `e137d4a` physical trade-offs cleanly fixed both runaways observed in the three `0ecf2b8` runs (`000335`, `061437`, `091719`), where predators ballooned to `4.14–5.14×` and herbivores pinned at `94–99%` armor (driving predators extinct in 2 of 3 runs). In `123612`, predator size plateaued at **`2.84–3.10×`** for 35+ years and herbivore armor equilibrated in the interior at **`35–40%`** (`48%` in predators, where `77.0%` of all predator deaths — `36,168 / 46,970` — remain intraguild cannibalism):

| Era (Years) | Avg H / P | H Size / Arm / Hid / Cov% | H RGB | P Size / Arm / FOV / Hid / Cov% | P RGB |
|---|---:|---|---|---|---:|
| 6–10 | 164 / 168 | `1.08×` / `9.8%` / `0.19` / `9.4%` | `(0.51, 0.84, 0.59)` | `1.17×` / `7.3%` / `65°` / `0.34` / `12.4%` | `(0.50, 0.65, 0.49)` |
| 16–20 | 136 / 75 | `0.94×` / `24.0%` / `1.07` / `7.0%` | `(0.57, 0.59, 0.92)` | `2.51×` / `19.7%` / `30°` / `2.41` / `16.9%` | `(0.59, 0.57, 0.55)` |
| 26–30 | 154 / 67 | `0.79×` / `51.3%` / `1.56` / `7.1%` | `(0.49, 0.19, 0.72)` | `3.09×` / `27.1%` / `15°` / `2.00` / `13.9%` | `(0.53, 0.66, 0.43)` |
| 36–40 | 228 / 54 | `0.59×` / `36.1%` / `1.13` / `5.0%` | `(0.50, 0.28, 0.62)` | `2.94×` / `42.8%` / `13°` / `1.07` / `21.4%` | `(0.51, 0.73, 0.24)` |
| 46–50 | 382 / 30 | `0.55×` / `39.2%` / `2.16` / `4.2%` | `(0.61, 0.25, 0.62)` | `2.84×` / `45.5%` / `28°` / `1.14` / `14.9%` | `(0.54, 0.87, 0.26)` |
| 51–55 | 383 / 32 | `0.57×` / `37.8%` / `3.71` / `4.1%` | `(0.69, 0.29, 0.57)` | `2.98×` / `46.9%` / `23°` / `0.05` / `20.0%` | `(0.53, 0.91, 0.30)` |
| 56–58 | 266 / 41 | **`0.60×` / `36.8%` / `4.33` / `3.8%`** | `(0.70, 0.42, 0.55)` | **`3.00×` / `47.7%` / `14°` / `0.10` / `21.5%`** | **`(0.48, 0.90, 0.31)`** |

### Emergent Phenomena & Root Causes
1. **Aggressive Plant Mimicry ("Blind Venus Flytraps"):**
   - Across **3 of the 4** evolvable-RGB runs (`000335`: `(0.09, 0.96, 0.57)`, `061437`: `(0.38, 0.91, 0.57)`, `123612`: `(0.48, 0.91, 0.25)`), predators independently evolved bright green cuticles mimicking living plants `(0.14, 0.92, 0.22)`.
   - Direct brain inspection at `tick-001840000.json.gz` confirms the lure: herbivores (`n = 200`) carry `EyeG_Ri → Turn: +5.37` (100%) and `EyeR_Ri → Turn: −3.90` (100%). Against sunlit Summer ground `(0.46, 0.43, 0.35)` at `70%` proximity, a plant produces `+2.93` right-turn attraction, while an average `123612` predator `(0.48, 0.91, 0.25)` still generates **`+1.92` net approach** — pulling fast (`2.02` daytime speed) herbivores directly into the jaws of slow (`1.44` speed) predators.
   - Once predator `ColorG` swept from `0.76 → 0.97` in Years 47–49, predators **shed both hidden neurons (`1.85 → 0.02`) and eyes (`33° → 4°`, median `0.0°` completely blind at `t = 1.84M`)** to save upkeep, parking inside blooming oases (`52.7%` in oases via `ChemA_R → Move: −2.41`), snapping continuously (`Bite bias = +3.05`), and suppressing cannibalism via `ChemC_R → Bite: −2.46` (which helped lower cannibalism's share of total kills from `51.4%` in Yrs 1–10 to `5.5%` in Yrs 41–58).
   - Herbivores counter-evolved `EyeR` rejection (`−3.90`), **`~5.0` genuine hidden neurons** (after `e137d4a` closed the `Bite → Turn` interneuron hack), and pinkish-red bodies `(0.65, 0.47, 0.47)` triggering mutual repulsion (`−0.76` avoid), while predators' `ColorR` kept drifting downward (`0.57 → 0.46`) toward plant red (`0.14`).
2. **Temporal Niche Partitioning (Diurnal Prey vs. Nocturnal-Advantage Predators):**
   - Over ticks `1.82M–1.86M`, herbivores evolved diurnal activity (`Day = 2.02`, `Night = 1.04`, via `Temp → Move: +2.21`) to conserve energy in the cold dark when no plants grow. Predators evolved the opposite sign (`Temp → Move: −1.10`), cruising relentlessly (`Day = 1.44`, `Night = 1.42`) — flipping the speed advantage to predators after dark.
3. **The Burrow-Drag "Flypaper" Paradox:**
   - Safe zones occupy `10.4%` of the map. Pre-drag (`091719`), predators spent `7–9%` of their time in cover (`spd_in = 3.36` vs `spd_out = 3.40`). In `123612`, interior burrow constriction drag slowed `3.0×` predators by `45%` (`0.90` inside vs `1.63` outside) *once inside* — mechanically multiplying their **residence time** inside burrows and trapping predators in cover **`16.2–26.2%`** of the time (`26.2%` in Summer), while driving herbivores *out* of burrows (`10.1% → 3.8%`, `3.0%` at `t = 1.84M`).
4. **Persistent Scavenger Lock-Out (`14–24` births across 221 years / `614k` births):**
   - Despite huge untouched rotting carrion reserves (`123612`: `59` rotting corpses = `8,589` energy, `3.4×` total plant energy; `000335`: `109` rotting corpses = `13,611` energy, `9.0×` plant energy), scavengers failed to establish in all four Dec 27 runs due to three compounding barriers:
     1. *Early Summer famine (Years 1–4):* Before predators exist, Spring/Summer corpses drop to `13–18` map-wide, purging `diet_c` from `0.24 → 0.01`.
     2. *Spatial & plume asymmetry:* Once predators create steady carrion, corpses are `8.2×` sparser than plants (`22.9u` vs `2.8u` median spacing) and mostly outside oases, while high `ChemB` persistence (`decay = 0.985`, `diffuse = 0.18`) floods **`52.9%` of the map** with overlapping decay fog already co-opted by `H`/`P` brains.
     3. *Mutant valley + predation tax:* Proto-scavenger `H` mutants lose plant efficiency immediately, face throttled bites (`corpseBiteRampExponent = 1.50`), and `75–82%` of rare `C ≥ 0.55` mutants are predated before wiring `ChemB` chemotaxis; `P` mutants won't drift to `C` because `P` already eats fresh kills at `0.85` efficiency (`freshMeatEff`) and cannot sacrifice bite damage in cannibal duels.

### Principle Learned
> Decoupling cuticle RGB from diet unlocks genuine visual deception (aggressive plant mimicry + sensory regression into blind ambush hunters), while interior drag without boundary exclusion backfires via residence-time physics ("flypaper effect") — and carrion abundance alone cannot bootstrap scavengers across a sparse-resource, predator-patrolled fitness valley once early seasons purge standing `Carrion` variation.

---

## Case Study 14: Dual Seasonal Crypsis, Olfactory Kin Separation & Outgrowing Every Cave

- **Date:** 2026-12-29
- **Run:** `exp-001-20261229-174037` (`0 → 1,788,300+` ticks, 55.9+ years, Seed `42`, `max_gen = 586`, `345` lineage forks)
- **Context:** First long run after replacing interior burrow drag with size-graded physical burrow apertures (`radius > 0.16 × z.Radius`), smoothing the proto-scavenger bite ramp (`corpseBiteRampFullEff = 0.25`, linear), giving rotting carcasses a distinct bruised-violet color `(0.34, 0.26, 0.58)`, and shifting Summer earth to warm brown `(0.48, 0.33, 0.20)`.

### Symptom & Telemetry
Unlike `123612`'s blind plant-mimic predators vs. miniaturized `0.55×` prey, `174037` sustained 51+ years of continuous predator–prey coexistence through two distinct regimes — first a deep-brain burrow-refuge regime (Years 16–37), then an armored heavyweight arms race where predators eventually outgrew every cave on the map (Years 38–56):

| Era | Avg H / P | H Size / Arm / Met / Eye / Hid / Cov | H RGB | P Size / Arm / Met / Eye / Hid / Cov | P RGB |
|---|---:|---|---|---|---|
| Y26–30 | 85 / 85 | `0.99×` / `48%` / `0.030` / `±27°` / `4.5` / `5.7%` | `(0.48, 0.61, 0.76)` | `3.07×` / `23%` / `0.027` / `±1°` / `2.5` / `10.1%` | `(0.43, 0.62, 0.07)` |
| Y36 | 108 / 71 | `1.00×` / `57%` / `0.031` / `±31°` / **`6.1`** / **`9.6%`** | `(0.37, 0.52, 0.93)` | `3.22×` / `28%` / `0.025` / **`±1°`** / `2.8` / `8.7%` | `(0.33, 0.66, 0.04)` |
| Y44 | 87 / 58 | `1.08×` / `64%` / `0.035` / `±37°` / `2.2` / `10.6%` | `(0.70, 0.50, 0.92)` | `4.03×` / `22%` / `0.026` / `±18°` / `1.3` / `2.6%` | **`(0.40, 0.30, 0.10)`** |
| Y54–56 | 96 / 38 | **`1.36×` / `76%` / `0.048` / `±55°` / `0.7` / `4.5%`** | **`(0.72, 0.63, 0.80)`** | **`4.44×` / `21%` / `0.025` / `±3°` / `3.5` / `0.0%`** | **`(0.43, 0.21, 0.29)`** |

### Emergent Mechanisms
1. **Clean Burrow-Aperture Segregation (`tick-001155000.json.gz`):** With interior flypaper drag removed, **`0` predators** entered the 31 small burrows or medium dens, while `1.00×` herbivores were `2×` over-represented in the tiny small burrows (`3.1%` of `H` in `1.6%` of map area) and `3.22×` predators legitimately sheltered in the 5 large caves (`11.1%` of `P` in `5.7%` area). When predators later scaled past `4.4×` (Years 54–56), they physically outgrew even the largest cave (`P_cov = 0.0%` for 3 straight years).
2. **Deep Recurrent Brains & Low-Metabolism Binocular Stalkers:** At Year 36, herbivores reached **`6.24` hidden neurons** and **`3.34` recurrent hidden-to-hidden synapses/brain** (`63.4%` recurrent share), while predators converged to **cyclopean binocular stereo vision (`±0.2°`, `65–85°` cone)** and **dropped metabolism below baseline (`0.0250`)** — becoming slow, energy-thrifty ambush stalkers capable of sustaining `4.44×` size without the `0.160`-metabolism crash seen in Case Study #12.
3. **Olfactory Kin Separation:** Predators pushed `ScentProfile` from `0.89` (Yr 36) all the way to **`0.99`** (`99% ChemD`, vs. `0.63` in herbivores) while wiring `ChemC_R → Bite (+2.51)` and `ChemC_R → Move (+1.87)` to target herbivore scent, bringing intraguild cannibalism down from `38%` early on to `18–20%`.
4. **Dual Seasonal Crypsis:** On the new warm brown Summer earth `(0.48, 0.33, 0.20)`, predators evolved **Summer-earth brown** `(0.40, 0.30, 0.10) → (0.43, 0.21, 0.29)`, while herbivores shifted from cobalt blue to **Winter-frost pale blue-grey** `(0.72, 0.63, 0.80)` (matching Winter ground `(0.62, 0.67, 0.74)`).
5. **Scavengers Still Absent (`9` births in 56 years):** Even with linear `corpseBiteRamp` and bruised-violet rotting corpses, slow `0.69`-speed predators lingered on fresh kills through `CorpseFreshTicks = 150`, and Year 1–4 Summer still purged standing `Carrion` genes to `0.01` — motivating spatial climate-gradient worlds (`thermal_gradient`) where cold polar zones preserve frozen carcasses alongside scarce plants.

### Principle Learned
> Size-graded physical burrow apertures eliminate the flypaper trap cleanly and create genuine multi-tier habitat partitioning — even visibly excluding `4.4×` apex giants from every cave — while richer ground color contrast unlocks simultaneous dual-season crypsis and olfactory kin separation (`ScentProfile → 0.99`).

---

## Case Study 15: Canyon-Maze Balance & Why Brain Function Peaks Then Degrades

- **Date:** 2026-12-30
- **Runs:** `canyon-maze-20261229-221822` (`0 → 886,700+` ticks, 27.7+ years, Seed `42`, `max_gen = 322`, `85` established forks) plus cross-run telemetry survey across `25` multi-year runs (`174037`, `123612`, `091719`, `061437`, `000335`, `113248`, `025826`, `160042`, etc.)
- **Context:** First long run on the `canyon-maze` terrain preset (`40` rock obstacles covering `19.2%` of the map, `28` size-graded burrows covering `8.1%`, `6` oases), investigated alongside a systematic pattern noticed across runs where neural complexity and lifetime plasticity peak mid-run and then steadily erode.

### Symptom & Telemetry

First, `canyon-maze` itself sustained a remarkably well-balanced **24+ year predator–prey arms race** without the Goliath size runaway seen in open maps (`174037` reached `4.44×` predators):
- **Herbivores (`L#32711`, `n = 141` at `t = 885k`):** Compact (`0.87×` size, `28.6%` armor, `0.0295` metabolism, `66°` cones @ `±40°`, fitting into `21/28` burrows). Between ticks `780k → 885k`, herbivores evolved **anti-red plant crypsis** (`RGB (0.41, 0.81, 0.22) → (0.14, 0.78, 0.25)`, matching plants `(0.14, 0.92, 0.22)`) directly countering predator red-triggered biting (`EyeR_Lo → Bite: +2.17`, `EyeR_Lo → H3 → Bite`).
- **Predators (`L#30426`, `n = 88`):** Mid-sized pursuit hunters (`1.81×` size, `18.0%` armor, `0.057` metabolism → `2.19` daytime speed vs. herbivore `1.69`), cyclopean binocular wide-cone vision (`133°` @ `±1°`), still fitting into `9/28` large caves, with **cannibalism dropping from `59.0%` (Yr 8) → `26.6%` (Yr 28)** via blue-teal coloration `(0.27, 0.58, 0.60)` paired with `EyeB_Li → Turn (−1.52)`.

However, inspecting brain metrics across `canyon-maze` and 25 historical long runs revealed a consistent **peak-and-degrade** trajectory across both structural complexity and lifetime learning:

| Run | Duration | Hidden (peak@Yr → end) | Conns (peak → end) | Recurrent (peak → end) | Plastic Δ (peak@Yr → end) | LearningRate (peak → end) |
|---|---:|---:|---:|---:|---:|---:|
| `canyon-maze-221822` | 27.7y | `4.19@26.8y → 2.78` (`H: 1.39 → 0.18`) | `26.6 → 22.1` | `1.72 → 1.04` | `0.059@20.0y → 0.010` | `0.0145 → 0.0044` |
| `exp-001-174037` | 59.5y | `5.47@36.1y → 1.90` | `28.2 → 17.2` | `2.20 → 0.00` | `0.043@29.3y → 0.027` | `0.0212 → 0.0180` |
| `exp-001-091719` | 41.4y | `2.11@19.0y → 1.47` | `24.7 → 19.9` | `0.77 → 0.13` | `0.127@10.4y → 0.001` | `0.0147 → 0.0019` |
| `exp-001-061437` | 40.0y | `3.34@35.2y → 2.88` | `27.7 → 23.8` | `0.72 → 0.02` | `0.131@32.8y → 0.000` | `0.0166 → 0.0004` |
| `exp-001-000335` | 82.0y | `4.74@57.2y → 1.99` | `28.3 → 23.0` | `1.94 → 0.00` | `0.097@43.4y → 0.020` | `0.0311 → 0.0194` |
| `exp-001-113248` | 104.0y | `2.99@26.7y → 2.24` | `38.8 → 36.9` | `2.40 → 1.02` | `0.122@20.5y → 0.001` | `0.0238 → 0.0030` |

### Root Causes
Direct checkpoint circuit inspection (`tick-000885000.json.gz`) and code audit exposed five compounding causes:

1. **Chronic negative-reward bias & invisible bite damage in `applyLifetimePlasticity`:**
   - Feeding raw `delta = o.Energy - o.PrevEnergy` into three-factor Hebbian learning meant **~95%+ of ticks** (normal cruising, chasing prey, or foraging while full) broadcast a negative reward (metabolic burn) that eroded active synapses. In `canyon-maze` predators, **55.9% of synapses were actively weakened** below inherited `BaseWeights` (mean signed alignment `−0.0022`).
   - Worse, because `o.PrevEnergy = o.Energy` was snapshotted at the *start* of each organism's turn right before `o.Step`, **bite damage inflicted by other organisms between turns was completely erased** before `applyLifetimePlasticity` computed `delta` — so victims never received a negative dopamine spike from getting bitten!
   - Once evolution hardwired good `BaseWeights` (Baldwin assimilation), high `LearningRate` became net harmful, driving `LR` down toward the additive-mutation hard clamp at `0` (`canyon-maze` herbivore `LR = 0.0021`, down to `0.0000`).
2. **Fragile 1-in / 1-out hidden bypasses & asymmetric structural drift:**
   - `addHiddenNeuron` split an edge while leaving the direct skip edge intact, creating single-input / single-output bypasses (**93% (`594/637`)** of `canyon-maze` predator hidden neurons had `out_deg = 1`, **66%** had `in_deg = 1`, and **24%** had near-zero output drive).
   - Deleting that one outgoing edge immediately triggered `PruneDeadHidden`, while `addRandomConnection` spent **50%** of mutations wiring unwired *sensory inputs* rather than internal or recurrent synapses — making deleted hidden integrators and recurrent loops hard to re-form.
3. **Steep Haller's-rule squeeze on small prey (`BodySize^-0.75`):**
   - Combined with `BodySize^1.35` basal metabolism, relative brain upkeep scaled as **`BodySize^-2.10`**. At `tick-000885000`, a 7-hidden / 36-synapse brain cost only **`3.6%`** of a `1.81×` predator's basal burn (`0.0047/t`), but **`32.0%`** of a `0.87×` herbivore's basal burn (`0.0082/t`) — forcing shrinking prey to shed hidden layers (`1.39 → 0.18`) and revert to direct reflexes (`84%` of herbivore `Turn` drive).
4. **Mostly Markovian sensory cues:** Continuous, always-on resting body odor (`scentDepositBase = 0.018`) let organisms hill-climb instantaneously instead of needing recurrent working memory behind obstacles.

### Resolution & Verification
Implemented targeted, physically grounded fixes without adding artificial complexity floors:
- **Dopamine-style RPE plasticity (`internal/simulation/simulation.go`, `internal/organism/organism.go`, `internal/simulation/state.go`):** Snapshot `o.PrevEnergy = o.Energy` *after* reproduction (so incoming predator bites between turns are captured in `delta`, while self-reproduction is excluded), track a slow running baseline `o.AvgEnergyDelta` ($\alpha = 0.02$), and feed the baseline-centered **reward prediction error** (`delta - o.AvgEnergyDelta`) into `ApplyPlasticity` so routine cruising settles to `~0` surprise while meals/kills reinforce and bites/shocks suppress.
- **Log-normal plasticity evolution (`internal/genetics/genome.go`):** Switched `LearningRate` and `ForgetRate` from additive Gaussian steps with a `0` absorbing wall to multiplicative log-normal mutation above tiny biological floors (`1e-4` / `1e-5`).
- **Integrator-friendly structural mutation (`internal/genetics/genome.go`):** Attached a gentle secondary incoming synapse (or recurrent self-loop) when `addHiddenNeuron` creates a hidden unit so it can combine signals immediately; rebalanced `addRandomConnection` (`25%` unwired sensors, `25%` internal/recurrent wiring, `50%` uniform); lowered `removeHiddenBaseScale` (`0.50 → 0.35`, keeping size-proportional `0.05·H` scaling).
- **Softened Haller's-rule exponent (`internal/organism/biology.go`):** Reduced `brainBodySizeExponent` from `0.75 → 0.35` (relative brain burden scales as `BodySize^-1.70`, still honoring Haller's rule without forcing small prey to lobotomize).
- **Motion-coupled freeze-stealth (`internal/simulation/simulation.go`):** Lowered resting odor emission (`scentDepositBase 0.018 → 0.005`) while keeping speed-scaled trails (`0.055`), letting motionless prey behind rocks vanish from both sight and scent and rewarding recurrent tracking/state-holding.

### Principle Learned
> Three-factor Hebbian plasticity requires a **baseline-centered prediction error** (not raw energy balance) and must observe external damage between turns — otherwise routine metabolic burn acts as chronic anti-Hebbian punishment, teaching evolution to switch lifetime learning off.

---

## Case Study 16: Friendly-Fire Grazing Slaughter, Directional Pain Wiring & Proto-Scavenger Toxin Cliff

- **Date:** 2026-12-30
- **Run(s):** `exp-001-20261230-120649` (4.8y), `exp-001-20261230-123043` (9.5y), `exp-001-20261230-131502` (9.1y) vs. pre-unification `exp-001-20261230-011502` (91.0y)

### Symptom & Telemetry
After unifying active grazing (`OutputBite > 0.05`), decoupling `JawPower` from `Carnivory`, adding stateless `ChemDecay` carcass toxicity + rock-impact bruises, and introducing 4-quadrant directional pain (`Front-L`, `Front-R`, `Rear-L`, `Rear-R`) with phasic nociceptive plasticity:
- **Positive cognitive result (`exp-001-20261230-131502`, `tick-295000`):** Directional pain went from nearly 0% wired to **`99.1%` (`Pain-FL`), `100.0%` (`Pain-FR`), and `100.0%` (`Pain-RR`)** wired across the living population, and **`100%`** of brains evolved recurrent synapses (`1.08` avg).
- **Ecological stagnation:** Both 9-year runs (`123043`, `131502`) stayed stuck in a low-population herbivore monoculture (`pop ~250`, `predators = 0`, `scavengers = 0`, `food = 400–1,000` uneaten plants, `corpses = 90–111`, eyes collapsed forward to `0°–6°`, `hidden = 0.08–0.20`), yet logged **`4,931` and `7,390` lethal bite deaths (`prd`) — more than double starvation** despite zero predators!

### Root Cause
1. **Armed default grazing jaws caused accidental herbivore slaughter:** Herbivores evolved a constant positive `Bite` bias (`+0.57` avg) to graze plants continuously. With `baseBiteDamage = 12.0` and starter `JawPower = 0.05–0.25`, every grazing herbivore inflicted `25–46` damage whenever it brushed past a neighbor at a plant patch (`handleBite` strikes whichever cone target is closest), and killing rivals even freed up local plants (selecting `JawPower` up to `0.32` in pure herbivores in `123043`). That self-inflicted slaughter capped population at `~250` and left `400–1,000` surplus plants, eliminating the scarcity and prey density needed for predators to emerge.
2. **Linear carcass-toxin vulnerability blocked proto-scavengers:** With linear toxin immunity (`1 - CorpseEfficiency/max`), a proto-scavenger (`Carrion = 25%`) still absorbed ~`79%` of the `ChemDecay` drain, pain, and `-0.60` nociceptive Hebbian punishment, training early scavengers *away* from the `90–110` rotting carcasses before `Carrion` could climb to `55%+`.

### Resolution & Verification
- **Gentle unarmed grazing mouths (`internal/organism/biology.go`, `internal/genetics/genome.go`):** Lowered `baseBiteDamage` (`12.0 → 2.0`), raised `jawPowerBiteDamage` (`90.0 → 100.0`, preserving `102.0` peak weapon damage at `JawPower = 1.0`), and lowered starter `JawPower` (`0.05–0.25 → 0.00–0.05`) so dense herds can graze side-by-side without accidental friendly-fire slaughter while predators and armed defenders still evolve heavy jaws when selected for.
- **Concave carcass-toxin resistance (`internal/organism/biology.go`):** Raised `decayToxinStart` (`0.15 → 0.25`) and applied concave resistance `immunity = (CorpseEfficiency / dietEfficiencyMax)^0.45` so pure herbivores (`Carrion ≤ 5%`) still feel full rot toxicity while proto-scavengers (`Carrion = 25%`) immediately gain `>50%` resistance as a stepping stone.
- Verified with expanded unit tests (`TestDecayToxicityAndRockImpact`, `TestRockCollisionPainInSimulation`, `TestForwardJawConeRearSpawnAndFreshCarcassFeeding`); `go test -count=1 ./...` passes across all packages.

### Principle Learned
> Decoupling physical weapons (`JawPower`) from diet requires unarmed mouths to be genuinely non-lethal (`baseBiteDamage` small) when grazing uses the same bite motor — otherwise crowded herbivores accidentally slaughter each other, suppressing carrying capacity and preventing higher trophic levels from bootstrapping.

---

## Entry Template (for Future Discoveries)

```markdown
## Case Study N: <Short Descriptive Title>

- **Date:** YYYY-MM-DD
- **Run(s):** `exp-001-...` (ticks `...`)

### Symptom & Telemetry
<What happened, with key numbers.>

### Root Cause
<Exact mechanism / equation / mutation dynamic.>

### Resolution & Verification
<Physical constraint added, tests, and replay verification.>

### Principle Learned
> <One-sentence takeaway.>
```
