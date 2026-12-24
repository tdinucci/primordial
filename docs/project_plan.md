# Primordial — Project Plan

## 1. Goal
Primordial is a pure-Go artificial-life lab built from **minimal biological ingredients** for exploring open-ended evolution, evolvable recurrent neural networks, lifetime learning, and emergent ecological strategies (foraging, sheltering, predation, scavenging, and social clustering).

It starts on a laptop for quick iteration and is designed to eventually run unattended on Raspberry Pi workers with local checkpoints and remote backups.

## 2. Hard Constraints
- **Pure Go standard library only** — zero external Go dependencies for the engine, persistence, and HTTP server.
- **Lightweight web UI** — served directly via Go's `net/http`.
- **Evolvable brains from day one** — topologies, weights, and neuron biases evolve through mutation.
- **Strict inheritance separation** — offspring inherit the parent genome (topology, base weights, biases, learning/forgetting rates), never live neuron activations or lifetime-learned weight changes.
- **Deterministic replay** — identical config + seed (or `Save` + `Load`) produces identical trajectories.

## 3. Architecture
1. **Simulation core** (`internal/world`, `organism`, `brain`, `genetics`, `evolution`, `simulation`, `experiment`): pure deterministic engine with no networking or I/O.
2. **Observer server & UI** (`cmd/observer`, `web/`): HTTP/JSON API for live snapshots, playback controls, run reports, and organism/brain inspection.
3. **Persistence** (`internal/persistence`): telemetry/event logs, rolling gzipped checkpoints, and unattended auto-restart.

## 4. How the Simulation Works Today

### World & Climate (`internal/world`, `internal/simulation`)
- **520×320 toroidal map** with circular terrain zones (soft 25% rim ramp for cover and hazards).
- **8 pulsing oases** (`FoodZones`): fertility rotates on a seasonal bloom wave (`0.08–1.00`) and overgrazed patches dry up, forcing migration as radius expands/contracts with fertility.
- **36 cover zones** (`SafeZones`): block line of sight across boundaries (organisms inside the same zone can see each other), muffle scent by `85%`, shield from cold, and calm metabolism (`0.60×`).
- **10 rock barriers** (`Obstacles`): block movement and line of sight.
- **5 ephemeral hazards** (`DangerZones`): fade in over 80 ticks, drain energy (`3.0/t` at core), fade out, and respawn elsewhere.
- **4-channel chemical plumes** (`scent.go`): `104×64` toroidal grids for **Chem A** (living plants), **Chem B** (decaying carcasses), and **Phero 1 & 2 (`Chem C & D`)** (passive body odors blended by an evolvable `ScentProfile` gene so sum encodes proximity and ratio encodes lineage identity), sensed directly by Left and Right antennae.
- **Day/night & seasons:** `400` ticks/day, `32,000` ticks/year (`8,000` ticks/season). Summer growth peaks mid-Summer at `1.50×`; Winter bottoms mid-Winter at `0.48×`. Ambient cold combines season (`65%`) and night (`35%`).

### Minimal Organisms (`internal/organism`)
- **Decoupled traits:** Diet genes (`Herbivory`, `Carrion`, `Carnivory`) strictly control digestion efficiencies and mandible bite damage — with no hidden speed, size, energy, vision, or night-vision bonuses. `BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`, `ReproductionThreshold`, `MutationRate`, `LearningRate`, and `ForgetRate` evolve independently.
- **Convex movement cost:** `OutputMove` (`-1..+1`) maps smoothly to `0%..100%` speed with a convex `speed^2.5` energy cost (no separate stamina or sprint state).
- **Stateless shelter conservation:** Slowing down inside cover smoothly cuts basal metabolism, neural upkeep, and aging drip — allowing well-fed organisms to survive winter unfed without a separate dormancy state machine.
- **Rate-of-living lifespan:** Every organism has a `BioAge` budget (`9,500 × BodySize^0.55`) depleted by energy spent plus a small time drip (`0.08`/tick).
- **Asexual division & unscripted predation:** Organisms divide asexually when `Energy >= effectiveReproThreshold()`, and mandible bites strike the nearest neighbor in reach with no hardcoded palatability or kin-protection rules.

### Neural Brains (`internal/brain`, `internal/genetics`)
- **20 raw physical sensory inputs:** 3 compound-eye sectors (`left`, `ahead`, `right`) × 3 RGB bands dimmed directly by darkness and cover shade (9); Left & Right antennae across 4 chemical plumes (8); and 3 body sensations (`Energy`, `Temperature`, `Pain`). **3 motor outputs:** `Move`, `Turn`, `Bite`.
- **Synchronous discrete-time RNN (`initial_neurons: 23`):** Sensory synapses read current-tick inputs for immediate reflexes, while internal synapses (`From >= NumInputs`) read `PreviousState` (`t-1`), giving natural 1-tick synaptic delay and working memory without graph cycle sorting.
- **Evolvable topology & Hebbian plasticity:** Mutation adds/removes connections and hidden neurons, prunes unreachable hidden neurons (`PruneDeadHidden`), and updates live weights via reward-modulated Hebbian learning around inherited `BaseWeights`.

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 17`, `.json` and `.json.gz`).
- Per-run recording in `data/runs/<exp>-<timestamp>/` (`config.json`, `meta.json`, `telemetry.jsonl`, `events.jsonl`, rolling gzipped checkpoints) and streamlined auto-restart on extinction or 3-year single-niche stagnation.
- Live Canvas observer & Report dashboard with zoom/pan, diet space plot, 4-cause death breakdown, and interactive Live Brain Inspector.

## 5. Default Config (`configs/baseline.json`)
- World: `520×320`, `food_density: 0.12`, `food_regrowth_rate: 0.012`
- Population: `initial_size: 800`, unlimited by default (`maximum_size: 0`)
- Brain & Evolution: `mutation_rate: 0.02`, `initial_neurons: 23`, recurrent + plasticity enabled
