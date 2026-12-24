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
