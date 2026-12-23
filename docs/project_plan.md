# Primordial — Project Plan

## 1. Goal
Primordial is a pure-Go artificial-life lab for exploring open-ended evolution, evolvable neural networks, lifetime learning, and emergent ecological strategies (foraging, sheltering, predation, scavenging, and seasonal hibernation).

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
- **8 pulsing oases** (`FoodZones`): fertility drains slightly under grazing (floor `0.30`), recovers with daylight/season/rain, and zone radius expands or contracts with fertility.
- **36 cover zones** (`SafeZones`): varied sizes; block line of sight across boundaries (organisms inside the same zone can still see each other); provide shelter from cold, resting metabolism discount (`0.22×`), and smooth torpor; combat still deals full damage inside; plants rarely sprout inside (`12%`).
- **10 rock barriers** (`Obstacles`): block movement and line of sight.
- **5 ephemeral hazards** (`DangerZones`): fade in over 80 ticks, drain energy, fade out, and respawn elsewhere.
- **3-channel scent trails** (`scent.go`): `104×64` toroidal herbivore/carrion/carnivore odor grids that decay each tick and are sensed left, right, and ahead.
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
  - Cover shelter and torpor ramp smoothly: slowing below `50%` speed inside cover gradually drops upkeep down to `0.15×` and aging drip to `0.15×` at `≤ 5%` speed.
  - Predator threat vision blends smoothly from `+proximity` (harmless) to `-proximity` (dangerous).
  - Asexual cloning smoothly tapers from `100%` (at niche pop `≤ 60`) to `0%` (at `≥ 140`); sexual crossover is cheaper and preferred whenever a compatible mate is nearby.
- **Rate-of-living lifespan (no hard age cap):**
  - Every organism has a `BioAge` budget (`8,200 × BodySize^0.55`) depleted by energy spent plus a small time drip (`0.08`/tick, slowed in torpor).
  - An energy-wise organism (calm daytime foraging + resting in cover at night) lives **~1 full year (~32,000 ticks / 80 days)**; an always-active organism lives ~2 seasons; a reckless sprinter lives ~1.4 seasons.
  - A moderate-energy adult (`150/280` energy) can survive an entire 8,000-tick Winter unfed in deep torpor.
  - Unified lifecycle scaling: juveniles start smaller and weaker (`Maturity` `0.45 → 1.0`), and elders taper down after `70%` `BioAge` (`Vitality` `1.0 → 0.40`).

### Neural Brains (`internal/brain`, `internal/genetics`)
- **31 neutral sensory inputs** (5 sectors each for plants, corpses, organisms, and cover/hazards; energy, stamina, daylight, zone feel; 6 H/C/P scent channels; ambient temperature) and **4 motor outputs** (`thrust`, `turn`, `sprint`, `bite`).
- **Evolvable topology & biases:** starts with `0` hidden neurons (`initial_neurons: 35`), recurrent connections enabled, residual hidden-neuron insertion, and evolvable per-neuron biases.
- **Hebbian lifetime plasticity:** adjusts live weights around inherited `BaseWeights` based on energy change (calm resting inside cover does not penalize resting circuits).

### Persistence & Observer (`internal/simulation/state.go`, `internal/persistence`, `cmd/observer`, `web/`)
- Exact deterministic `Save`/`Load` (`FormatVersion: 11`) supporting plain `.json` and gzipped `.json.gz`, covered by round-trip unit tests.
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
  - Done: full deterministic `Save`/`Load` (`FormatVersion: 11`, `.json` and `.json.gz`), automatic run telemetry/events/rolling gzipped checkpoints in `cmd/observer` and `cmd/primordial`, automatic freeze on extinction, and `POST /api/dump`.
  - Next: auto-resume on startup from newest valid checkpoint, SHA-256 manifest, and background Google Drive upload queue.
- **Phase 3 — Memory, Plasticity & Ecology Experiments (In Progress):**
  - Done: recurrent state, Hebbian plasticity, evolvable biases, organism/brain inspector, Winter/torpor mechanics, smooth gradients.
  - Next: repeatable test harness comparing reactive vs. recurrent vs. plastic populations; long multi-year runs checking emergent hibernation and niche radiation.
- **Phase 4 — Raspberry Pi Workers (Planned):**
  - ARM cross-compilation, `systemd` services, per-worker configs/credentials, multi-worker status dashboard.
- **Phase 5 — Cross-Environment Migration (Planned):**
  - Rare queued organism transfer between independent ecosystems with audit logs and matched-pair controls.
