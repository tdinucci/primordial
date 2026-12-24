# Primordial — Project Plan

## 1. Goal
Primordial is a pure-Go artificial-life lab modeled roughly on an **insect/arthropod ecosystem** for exploring open-ended evolution, evolvable neural networks, lifetime learning, and emergent ecological strategies (foraging, sheltering, ambush/pursuit predation, scavenging, social clustering, and seasonal winter diapause).

It starts on a laptop for quick iteration and is designed to eventually run unattended on Raspberry Pi workers with local checkpoints and remote backups.

## 2. Hard Constraints
- **Pure Go standard library only** — zero external Go dependencies for the engine, persistence, and HTTP server.
- **Lightweight web UI** — served directly via Go's `net/http`; frontend JS libraries are allowed where they improve visualization/UX.
- **Evolvable brains from day one** — topologies, weights, and neuron biases evolve through mutation and crossover.
- **Strict inheritance separation** — offspring inherit the parent genome (topology, base weights, biases, learning/forgetting rates), never live neuron activations or lifetime-learned weight changes.
- **Deterministic replay** — identical config + seed (or `Save` + `Load`) produces identical trajectories.

## 3. Architecture
The codebase is split into three layers:
1. **Simulation core** (`internal/world`, `organism`, `brain`, `genetics`, `evolution`, `simulation`, `experiment`): pure deterministic engine with no networking or I/O.
2. **Observer server & UI** (`cmd/observer`, `web/`): HTTP/JSON API for live snapshots, playback controls, and organism/brain inspection.
3. **Persistence & migration** (`internal/persistence`, `internal/migration`): planned Phase 2–5 checkpoint scheduler, Google Drive backup queue, and cross-worker transfer.

Core engine contract:
```go
type Simulation interface {
    Step()
    Snapshot() WorldSnapshot
    Save(path string) error
    Load(path string) error
}
```

## 4. How the Simulation Works Today

### World & Climate (`internal/world`, `internal/simulation`)
- **520×320 toroidal map** (widescreen 13:8 aspect ratio) with all zones represented as rotated ellipses (soft 25% edge ramp for shelter and hazards).
- **8 pulsing oases** (`FoodZones`): fertility rotates on a seasonal bloom wave (floor `0.25`), recovers with daylight/season/rain, and zone radius expands or contracts with fertility.
- **36 cover zones** (`SafeZones`): varied sizes (leaf litter/bark/burrows); block line of sight across boundaries (insects inside the same zone can still see each other); muffle scent by `85%`, shield from cold, calm metabolism (`0.60×`), and unlock ramping dormancy; plants rarely sprout inside (`12%`).
- **10 rock barriers** (`Obstacles`): block movement and line of sight.
- **5 ephemeral hazards** (`DangerZones`): fade in over 80 ticks, drain energy, fade out, and respawn elsewhere.
- **5-channel chemical plumes** (`scent.go`): `104×64` toroidal grids for non-overlapping physical volatiles — **Chem A** (living plants), **Chem B** (decaying carcasses), **Chem C** (active hazards), and **Chem D & E** (genome-blended insect cuticular odor from an evolvable `ScentProfile` gene, so sum encodes distance and ratio encodes lineage identity) — sensed directly by Left and Right antennae.
- **Logistic plant regrowth:** regrowth slows when plants are overgrazed and pauses at night. Dead organisms leave carcasses that scavengers can eat or that decompose into soil nutrients and new sprouts.
- **Day/night, seasons & weather:**
  - `400` ticks per day; `32,000` ticks per year (`8,000` ticks / 20 days per season).
  - Summer growth peaks at `1.50×`; deep Winter drops to `0.30×` (with a `0.22×` combined Winter+Drought floor).
  - Ambient temperature (`temp` input in `[-1, +1]`) combines season (`65%`) and night (`35%`), so Winter days stay freezing (`-0.30` at Winter noon, `-1.00` at Winter midnight). Exposed organisms pay cold drain on both cold nights and freezing Winter days.
  - Weather shifts smoothly with season between `Mild` (`1.0×`), `Rain` (`1.65×`), and `Drought` (`0.42×`).

### Organisms & Lifecycle (`internal/organism`)
- **Primordial start:** All runs start from proto-herbivores with small natural variation so lineages can radiate into herbivores, scavengers, omnivores, and predators on their own.
- **Smooth continuous mechanics (no cliffs):**
  - Digestion efficiencies and bite damage ramp smoothly from `0` above a `0.05` diet floor.
  - Sprint boost, energy cost, stamina drain, and bite effort all scale smoothly with motor outputs and available stamina.
  - **Insect dormancy (summer quiescence → winter diapause):** slowing below `50%` speed inside cover gradually ramps `Dormancy` up (`+0.015/t`) toward `0.35` in warm Summer (shallow ambush rest) or `1.0` in freezing Winter (deep diapause: `0.072×` basal metabolism, `0.25×` brain/eye upkeep, `0.15×` aging drip), and arouses over ~25 ticks (`-0.04/t`) when moving or leaving cover. Deeply dormant insects move slower, deal reduced bite damage, take extra damage if attacked, and pause reproduction (`Dormancy ≥ 0.50`) until aroused.
  - **Ectotherm chill & social clustering:** exposed freezing cold slows movement by up to `30%` and adds chill drain (stronger for smaller bodies); shelter or clustering within `6u` of neighbors cuts both by up to `45%`.
  - Asexual cloning smoothly tapers from `100%` (at niche pop `≤ 60`) to `0%` (at `≥ 140`); sexual crossover is cheaper and preferred whenever a compatible mate is nearby.
- **Rate-of-living lifespan (no hard age cap):**
  - Every organism has a `BioAge` budget (`9,500 × BodySize^0.55`) depleted by energy spent plus a small time drip (`0.08`/tick, slowed in diapause).
  - An energy-wise insect (calm daytime foraging + resting in cover at night) lives **~1 full year (~32,000 ticks / 80 days)**; an always-active one wears out proportionally sooner.
  - A well-fed adult (`250/280` energy) can survive an entire 8,000-tick Winter unfed in deep winter diapause, while an under-fed adult must forage.
  - Unified lifecycle scaling: nymphs start smaller and weaker (`Maturity` `0.45 → 1.0`), and elders taper down after `70%` `BioAge` (`Vitality` `1.0 → 0.40`).

### Neural Brains (`internal/brain`, `internal/genetics`)
- **31 raw physical sensory inputs** (no pre-classified "plant", "cover", or "predator threat" labels): 5 compound-eye sectors × 3 spectral bands (`Red`, `Green`, `Blue`) with nearest-object occlusion; 10 Left & Right antennae receptors across 5 raw chemical plumes (`Chem A..E`: plant, decay, hazard, and 2 genome-blended cuticular odors); and 6 body sensations (`Energy`, `Stamina`, `Light`, `Temperature`, `Touch`, `Pain`). **4 motor outputs:** `Thrust`, `Turn`, `Sprint`, `Bite`.
- **Evolvable topology & biases:** starts with `0` hidden neurons (`initial_neurons: 35`), recurrent connections enabled, residual hidden-neuron insertion, and evolvable per-neuron biases.
- **Hebbian lifetime plasticity:** adjusts live weights around inherited `BaseWeights` based on energy change (calm resting inside cover does not penalize resting circuits).

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 13`) supporting plain `.json` and gzipped `.json.gz`, covered by round-trip unit tests.
- Automatic per-run recording in `data/runs/<exp>-<timestamp>/` (`meta.json`, `telemetry.jsonl` every 200 ticks with windowed death/birth deltas and torpor counts, `events.jsonl` for extinctions/bottlenecks/niches/torpor/new years, and a rolling ring of 10 gzipped checkpoints every 5,000 ticks). Recording halts automatically on total extinction so pre-extinction checkpoints stay frozen for replay.
- `POST /api/dump` triggers an immediate on-demand telemetry row + gzipped checkpoint.
- Live Canvas dashboard with zoom/pan, vision cones, clickable Species Overview cards, Diet Space ternary plot, population/death-cause charts, Top Lineages by `(LineageID, Niche)`, and a live Organism & Brain Inspector.
- `./start.sh` compiles and launches the observer detached from the shell on `:8080`, stopping any pre-existing instance first.

## 5. Default Config (`configs/baseline.json`)
- World: `520×320`, `food_density: 0.12`, `food_regrowth_rate: 0.012` (defaults: `food_energy: 12`, `day_cycle_ticks: 400`, `season_cycle_ticks: 32000`)
- Population: `initial_size: 800`, unlimited by default (`maximum_size: 0`; defaults: `initial_energy: 120`, `max_energy: 280`, `repro_threshold: 130`, `vision_range: 28`, `max_speed: 2.0`)
- Brain & Evolution: `mutation_rate: 0.02`, `initial_neurons: 35`, `max_neurons: 64`, recurrent + plasticity enabled

## 6. Roadmap

- **Phase 1 — Core Engine & Observer:** Complete.
- **Phase 2 — Durability & Backups (In Progress):**
  - Done: full deterministic `Save`/`Load` (`FormatVersion: 13`, `.json` and `.json.gz`), automatic run telemetry/events/rolling gzipped checkpoints in `cmd/observer` and `cmd/primordial`, automatic freeze on extinction, and `POST /api/dump`.
  - Next: auto-resume on startup from newest valid checkpoint, SHA-256 manifest, and background Google Drive upload queue.
- **Phase 3 — Memory, Plasticity & Ecology Experiments (In Progress):**
  - Done: recurrent state, Hebbian plasticity, evolvable biases, organism/brain inspector, Winter/torpor mechanics, smooth gradients.
  - Next: repeatable test harness comparing reactive vs. recurrent vs. plastic populations; long multi-year runs checking emergent hibernation and niche radiation.
- **Phase 4 — Raspberry Pi Workers (Planned):**
  - ARM cross-compilation, `systemd` services, per-worker configs/credentials, multi-worker status dashboard.
- **Phase 5 — Cross-Environment Migration (Planned):**
  - Rare queued organism transfer between independent ecosystems with audit logs and matched-pair controls.
