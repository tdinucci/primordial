# Primordial — Project Plan

## 1. Goal
Primordial is a pure-Go artificial-life lab built from **minimal, realistic biological laws** that a human can hold in their head — exploring open-ended evolution, evolvable recurrent neural networks, lifetime learning, and emergent ecological strategies (foraging, sheltering, predation, scavenging, and social clustering).

It starts on a laptop for quick iteration and is designed to run unattended on Raspberry Pi workers with local checkpoints and remote backups.

## 2. Hard Constraints
- **Pure Go standard library only** — zero external Go dependencies for the engine, persistence, and HTTP server.
- **Lightweight web UI** — served directly via Go's `net/http`.
- **Evolvable brains from day one** — topologies, weights, and neuron biases evolve through mutation.
- **Strict inheritance separation** — offspring inherit the parent genome (topology, base weights, biases, learning/forgetting rates), never live neuron activations or lifetime-learned weight changes.
- **Strict energy conservation** — structural body tissue is paid up front at birth and every trophic transfer is strictly `<= 1.0`, so cannibalism or corpse-farming can never create free energy.
- **Deterministic replay** — identical config + seed (or `Save` + `Load`) produces identical trajectories, including deterministically shuffled per-tick update order.

## 3. Architecture
1. **Simulation core** (`internal/world`, `organism`, `brain`, `genetics`, `evolution`, `simulation`, `experiment`): pure deterministic engine with no networking or I/O.
2. **Observer server & UI** (`cmd/observer`, `web/`): HTTP/JSON API for live snapshots, playback controls, run reports, and interactive organism/brain inspection.
3. **Persistence** (`internal/persistence`): telemetry/event logs, rolling gzipped checkpoints, and unattended auto-restart.

## 4. Core Physical & Biological Laws

### World & Climate (`internal/world`, `internal/simulation`)
- **Toroidal 2D world** (`520×320` default) with configurable terrain zone counts (`food_zone_count`, `safe_zone_count`, `obstacle_count`, `ridge_share`) and optional ecological knobs (`summer_growth_bonus`, `winter_growth_drop`, `corpse_full_rot_ticks`, `corpse_decay_ticks`).
- **Pulsing oases** (`FoodZones`): fertility rotates on a seasonal bloom wave and overgrazed patches recover gradually, rewarding migration across open ground.
- **Size-graded burrows & caves** (`SafeZones`): 360° low-clearance shelters that block line of sight across boundaries (organisms inside the same zone can see each other), muffle emitted scent (`85%`), dim interior visibility (`65%`), shield from ambient cold (`85%`), emit localized damp-earth volatiles (`Chem E`), calm basal metabolism plus sensory and neural upkeep (`0.55×` moving → `0.20×` resting torpor), and physically exclude bodies whose radius exceeds `0.16 × zone radius`.
- **Rock barriers & capsule ridges** (`Obstacles`): circular boulders and elongated capsule ridges (`ridge_share`, default `0.40`) that block movement, visual line of sight, and chemical scent diffusion (impermeable reflecting walls + antenna occlusion). Running into solid rock at speed causes speed-scaled directional pain, a light kinetic energy bruise, and inelastic slowdown (`ApplyRockImpact`).
- **5-channel chemical plumes** (`scent.go`): toroidal diffusion grids (obstructed by solid rocks) for **Chem A** (living plants), **Chem B** (rotting carcasses), **Chem C & D** (passive body odors blended by an evolvable `ScentProfile` gene so sum encodes proximity and ratio encodes lineage identity), and **Chem E** (localized damp subterranean earth/mineral burrow volatiles), sampled by Left and Right antennae scaled by evolvable `SmellGain`.
- **Day/night, seasons & configurable biomes:** smooth daylight cycle (`25%` moonlight floor, optionally scaled by `ambient_light_scale` for twilight worlds) and seasonal growth/temperature wave (`Spring`, `Summer`, `Autumn`, `Winter`), plus optional `thermal_gradient` (`[0..1]`) creating a toroidal equator-to-pole gradient in temperature, plant growth, carcass freezing, and ground RGB reflectance.

### Minimal Organisms (`internal/organism`)
- **Decoupled continuous traits:** Diet weights (`Herbivory`, `Carrion`, `Carnivory` summing to `1`) control symmetric digestion efficiencies (all strictly `< 1.0`, capped at `0.95`). Physical weapons (`JawPower`), thermal coat (`Insulation` — shields cold at the cost of Summer/sprinting overheating), chemoreception (`SmellGain` — super-linear upkeep symmetric with eyes), morphology (`BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`), and appearance (`ColorR/G/B`, `ScentProfile`) all evolve independently of diet.
- **Two-eye binocular optics:** Each organism has two independent eyes (`VisionAngle` cone width, `EyeAngle` outward spread). Converged eyes create a forward binocular stereo zone with extended range (`+30%`); wide-set eyes sacrifice frontal vision for flank awareness. Eyes sense raw lit RGB against warm brown Summer earth → frosty Winter terrain (and latitude snow/soil bands when `thermal_gradient > 0`).
- **Unified active biting, grazing drag & continuous carcass decay:** Grazing plants, eating carcasses, and striking prey all use the shared forward jaw cone (`inForwardJawCone`) and active `Bite` output (`> 0.05`), paying a light jaw-muscle cost (`GrazeBiteEnergyCost`) and `25%` biting speed drag (`biteSpeedPenalty`) so cruising with jaws permanently open wastes energy and speed. Every death drops 100% conserved structural biomass as a fresh carcass inheriting the dead organism's cuticle RGB, then smoothly decaying (`Decay ∈ [0..1]` over `corpse_full_rot_ticks`) toward bruised violet while blending edibility from fresh-meat (`Carnivory`) to carrion (`Carrion`) and emitting `Chem B` decay plumes. Dense `Chem B` plumes (`> 0.25`) inflict stateless toxin energy drain and uniform pain, mitigated concavely (`exponent 0.45`) to `0` by `Carrion` specialization.
- **Convex movement cost & shelter:** Speed maps smoothly from `0%..100%` with mass-scaled convex energy burn (`BodySize^1.20 * speed^2.5`) and mild size speed drag (`BodySize^-0.20`). Moving slower naturally saves energy; entering a burrow shields from cold, muffles scent, and excludes larger predators.
- **Honest combat & conserved biomass:** Unarmed grazing mouths deal only a gentle nip (`baseBiteDamage = 2.0`, starter `JawPower ∈ [0.00, 0.05]`) so dense herds can graze together without accidental friendly-fire slaughter, while evolving `JawPower → 1.0` unlocks heavy mandible strikes (up to `102` base damage) for predation or active self-defense — mitigated only by concave target `Armor` (up to `55%`), with no hardcoded palatability, kin-protection, or free passive retaliation.
- **Maturity, rate-of-living lifespan, and 3 natural causes of death:** Organisms mature briefly before asexual division, age by pure metabolic wear (`BioAge += energyCost` against a `BodySize^0.55`-scaled budget with no hard chronological age cap — so energy-wise behavior earns >1-year lifespans), and die only of **Starvation**, **Predation**, or **Old Age**.

### Neural Brains (`internal/brain`, `internal/genetics`)
- **28 raw physical sensory inputs:** 4 compound-eye sectors (2 per eye: `L-outer`, `L-inner`, `R-inner`, `R-outer`) × 3 RGB bands dimmed by darkness and cover shade (12); Left & Right antennae across 5 chemical plumes (10); `Energy` and `Temperature` (2); and **4-quadrant directional pain** (`Front-L`, `Front-R`, `Rear-L`, `Rear-R`, decaying at `0.85/tick` for ~12–15 tick persistence) driven by rock impact surface normals, bite angles, and uniform carcass toxins (4).
- **3 continuous motor outputs:** `Move`, `Turn`, `Bite`.
- **Synchronous discrete-time RNN (`initial_neurons: 31`):** Sensory synapses read current-tick inputs for immediate reflexes, while internal synapses read `PreviousState` (`t-1`), giving natural 1-tick synaptic delay and working memory.
- **Evolvable topology & dopamine + nociceptive Hebbian plasticity:** Mutation adds/removes connections and hidden neurons, prunes unreachable hidden neurons (`PruneDeadHidden`), and updates live weights around inherited `BaseWeights` via baseline-centered energy reward prediction error (RPE) minus phasic `AcutePain` punishment (`painPlasticityPenalty = 0.60`), teaching visual/scent avoidance of rocks, rotting carcasses, and predators.

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 23`, `.json` and `.json.gz`).
- Per-run recording in `data/runs/<exp>-<timestamp>/` (`config.json`, `meta.json`, `telemetry.jsonl`, `events.jsonl`, rolling gzipped checkpoints).
- Live Canvas observer & Report dashboard with cached run listing, run filtering/sorting, side-by-side 2-run comparison (including full brain complexity & plasticity diffs), interactive Era Breakdown Table (with dedicated Brain Complexity column & per-niche cognitive metrics), full-resolution zoom (`from_tick`/`to_tick`), per-niche behavioral & cognitive-split insights, ternary diet plot, 3-cause death breakdown, and an educational Live Brain Inspector showing live weights, learned habits, and exact Step 1→2→3 `Σ → tanh → Action` calculation receipts.
