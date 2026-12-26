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
- **Toroidal 2D world** (`520×320` default) with circular terrain zones.
- **Pulsing oases** (`FoodZones`): fertility rotates on a seasonal bloom wave and overgrazed patches recover gradually, rewarding migration across open ground.
- **Cover zones** (`SafeZones`): block line of sight across boundaries (organisms inside the same zone can see each other), muffle emitted scent, shield from ambient cold, and calm basal metabolism.
- **Rock barriers** (`Obstacles`): block movement and line of sight.
- **4-channel chemical plumes** (`scent.go`): toroidal diffusion grids for **Chem A** (living plants), **Chem B** (carcasses), and **Chem C & D** (passive body odors blended by an evolvable `ScentProfile` gene so sum encodes proximity and ratio encodes lineage identity), sampled by Left and Right antennae.
- **Day/night & seasons:** smooth daylight cycle and seasonal growth/temperature wave (`Spring`, `Summer`, `Autumn`, `Winter`). Warm weather decomposes carcasses faster; freezing Winter preserves them longer.

### Minimal Organisms (`internal/organism`)
- **Decoupled continuous traits:** Diet weights (`Herbivory`, `Carrion`, `Carnivory` summing to `1`) control digestion efficiencies and mandible bite damage. Morphology (`BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`, `ScentProfile`) and life/learning traits evolve independently.
- **Two-eye binocular optics:** Each organism has two independent eyes (`VisionAngle` cone width, `EyeAngle` outward spread). Converged eyes create a forward binocular stereo zone with extended range; wide-set eyes sacrifice frontal vision for flank awareness. Ambient darkness dims retinal light intensity directly.
- **Bite-sized foraging:** Organisms eat a mouthful per tick scaled by body size and digestive affinity, and never waste food past `MaxEnergy`. Carcasses persist across ticks (decaying slowly in energy as they rot) so scavengers can converge on decay plumes and share or contest them.
- **Convex movement cost & shelter:** Speed maps smoothly from `0%..100%` with a steep convex energy cost. Moving slower naturally saves energy; entering cover shields from cold, muffles scent, and hides from predators.
- **Honest combat & conserved biomass:** Mandible bites strike the nearest target inside the forward jaw cone, spend jaw-scaled energy and cooldown, and are mitigated by target `Armor` — with no hardcoded palatability, kin-protection, or free passive retaliation. Predators can finish fresh kills; aged carcasses feed scavengers.
- **Maturity, rate-of-living lifespan, and 3 natural causes of death:** Organisms mature briefly before asexual division, age by pure metabolic wear (`BioAge += energyCost` against a `BodySize^0.55`-scaled budget with no hard chronological age cap — so energy-wise behavior earns >1-year lifespans), and die only of **Starvation**, **Predation**, or **Old Age**.

### Neural Brains (`internal/brain`, `internal/genetics`)
- **23 raw physical sensory inputs:** 4 compound-eye sectors (2 per eye: `L-outer`, `L-inner`, `R-inner`, `R-outer`) × 3 RGB bands dimmed by darkness and cover shade (12); Left & Right antennae across 4 chemical plumes (8); and 3 body sensations (`Energy`, `Temperature`, `Pain`).
- **3 continuous motor outputs:** `Move`, `Turn`, `Bite`.
- **Synchronous discrete-time RNN (`initial_neurons: 26`):** Sensory synapses read current-tick inputs for immediate reflexes, while internal synapses read `PreviousState` (`t-1`), giving natural 1-tick synaptic delay and working memory.
- **Evolvable topology & unbiased Hebbian plasticity:** Mutation adds/removes connections and hidden neurons, prunes unreachable hidden neurons (`PruneDeadHidden`), and updates live weights around inherited `BaseWeights` driven purely by energy change (no hardcoded behavioral bonuses).

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 20`, `.json` and `.json.gz`).
- Per-run recording in `data/runs/<exp>-<timestamp>/` (`config.json`, `meta.json`, `telemetry.jsonl`, `events.jsonl`, rolling gzipped checkpoints).
- Live Canvas observer & Report dashboard with zoom/pan, ternary diet plot, 3-cause death breakdown, and interactive Live Brain Inspector.
