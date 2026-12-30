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
- **Toroidal 2D world** (`520×320` default) with configurable circular terrain zone counts (`food_zone_count`, `safe_zone_count`, `obstacle_count`).
- **Pulsing oases** (`FoodZones`): fertility rotates on a seasonal bloom wave and overgrazed patches recover gradually, rewarding migration across open ground.
- **Size-graded burrows & caves** (`SafeZones`): 360° low-clearance shelters that block line of sight across boundaries (organisms inside the same zone can see each other), muffle emitted scent (`85%`), dim interior visibility (`65%`), shield from ambient cold (`85%`), calm basal metabolism (`0.55×` moving → `0.20×` resting torpor), and physically exclude bodies whose radius exceeds `0.16 × zone radius`.
- **Rock barriers** (`Obstacles`): block movement and line of sight.
- **4-channel chemical plumes** (`scent.go`): toroidal diffusion grids for **Chem A** (living plants), **Chem B** (rotting carcasses), and **Chem C & D** (passive body odors blended by an evolvable `ScentProfile` gene so sum encodes proximity and ratio encodes lineage identity), sampled by Left and Right antennae.
- **Day/night, seasons & configurable biomes:** smooth daylight cycle (`25%` moonlight floor, optionally scaled by `ambient_light_scale` for twilight worlds) and seasonal growth/temperature wave (`Spring`, `Summer`, `Autumn`, `Winter`), plus optional `thermal_gradient` (`[0..1]`) creating a toroidal equator-to-pole gradient in temperature, plant growth, carcass freezing, and ground RGB reflectance.

### Minimal Organisms (`internal/organism`)
- **Decoupled continuous traits:** Diet weights (`Herbivory`, `Carrion`, `Carnivory` summing to `1`) control digestion efficiencies (all `<= 1.0`) and mandible bite damage. Morphology (`BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`) and appearance (`ColorR/G/B`, `ScentProfile`) evolve independently.
- **Two-eye binocular optics:** Each organism has two independent eyes (`VisionAngle` cone width, `EyeAngle` outward spread). Converged eyes create a forward binocular stereo zone with extended range (`+30%`); wide-set eyes sacrifice frontal vision for flank awareness. Eyes sense raw lit RGB against warm brown Summer earth → frosty Winter terrain (and latitude snow/soil bands when `thermal_gradient > 0`).
- **Active bite-sized foraging & scavenging:** Grazing plants, eating carcasses, and striking prey all require active `Bite` output (`> 0.05`), scaling bite size with effort, body size, and digestive affinity (with a smooth linear proto-scavenger ramp for carrion and a light per-tick jaw-muscle cost that penalizes chomping empty air), never wasting food past `MaxEnergy`. Fresh kills remain warm amber briefly before turning bruised violet, emitting `Chem B` decay plumes, and slowly losing energy as they rot (slower in freezing cold, faster in warmth).
- **Convex movement cost & shelter:** Speed maps smoothly from `0%..100%` with mass-scaled convex energy burn (`BodySize^1.20 * speed^2.5`) and mild size speed drag (`BodySize^-0.20`). Moving slower naturally saves energy; entering a burrow shields from cold, muffles scent, and excludes larger predators.
- **Honest combat & conserved biomass:** Mandible bites strike the nearest target inside the forward jaw cone, spend jaw-scaled energy and cooldown (`30t` contact / `10t` whiff), and are mitigated by concave target `Armor` (up to `55%`) — with no hardcoded palatability, kin-protection, or free passive retaliation. Predators take a conserved share on kill and can finish fresh kills; aged rotting carcasses feed scavengers.
- **Maturity, rate-of-living lifespan, and 3 natural causes of death:** Organisms mature briefly before asexual division, age by pure metabolic wear (`BioAge += energyCost` against a `BodySize^0.55`-scaled budget with no hard chronological age cap — so energy-wise behavior earns >1-year lifespans), and die only of **Starvation**, **Predation**, or **Old Age**.

### Neural Brains (`internal/brain`, `internal/genetics`)
- **23 raw physical sensory inputs:** 4 compound-eye sectors (2 per eye: `L-outer`, `L-inner`, `R-inner`, `R-outer`) × 3 RGB bands dimmed by darkness and cover shade (12); Left & Right antennae across 4 chemical plumes (8); and 3 body sensations (`Energy`, `Temperature`, `Pain`).
- **3 continuous motor outputs:** `Move`, `Turn`, `Bite`.
- **Synchronous discrete-time RNN (`initial_neurons: 26`):** Sensory synapses read current-tick inputs for immediate reflexes, while internal synapses read `PreviousState` (`t-1`), giving natural 1-tick synaptic delay and working memory.
- **Evolvable topology & unbiased Hebbian plasticity:** Mutation adds/removes connections and hidden neurons, prunes unreachable hidden neurons (`PruneDeadHidden`), and updates live weights around inherited `BaseWeights` driven purely by energy change (no hardcoded behavioral bonuses).

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 21`, `.json` and `.json.gz`).
- Per-run recording in `data/runs/<exp>-<timestamp>/` (`config.json`, `meta.json`, `telemetry.jsonl`, `events.jsonl`, rolling gzipped checkpoints).
- Live Canvas observer & Report dashboard with cached run listing, run filtering/sorting, side-by-side 2-run comparison, interactive Era Breakdown Table, full-resolution zoom (`from_tick`/`to_tick`), per-niche behavioral insights, ternary diet plot, 3-cause death breakdown, and interactive Live Brain Inspector.
