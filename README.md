# Primordial

**Primordial** is a pure-Go, zero-dependency artificial-life simulation built from minimal biological ingredients for studying open-ended evolution, evolvable neural networks, memory/plasticity, and emergent ecological behaviors.

## Core Principles
- **Minimal ingredients:** No hard-coded species castes, stamina/sprint splits, stateful dormancy machines, pathogen subsystems, or predation guardrails — ecological roles and survival behaviors emerge from simple continuous physics and evolvable brains.
- **Zero Go dependencies:** Pure Go standard library for the engine and server.
- **Deterministic & reproducible:** Every run is driven by a JSON config, a PRNG seed, and a tick clock (independent of wall-clock speed).
- **Laptop-first, Pi-ready:** Fast to iterate locally, designed to run headless on Raspberry Pi workers later.

## Layout
```text
primordial/
├── start.sh                    # Build and launch the observer detached (stops any previous instance)
├── cmd/
│   ├── primordial/             # Headless CLI runner
│   └── observer/               # Live HTTP API & browser dashboard
├── internal/
│   ├── brain/                  # Synchronous discrete-time RNN with biases & Hebbian plasticity
│   ├── genetics/               # Genome, diet simplex, weight/bias/structural mutation
│   ├── organism/               # Minimal body physics, optics, convex speed cost, BioAge lifespan
│   ├── world/                  # Toroidal world: spatial grid, circular zones, LOS, 4 chemical plumes
│   ├── simulation/             # Tick loop, snapshots, and deterministic JSON Save/Load
│   ├── evolution/              # Equal per-niche metrics, death causes, lineage rankings
│   ├── experiment/             # Config loading, defaults, and validation
│   └── persistence/            # Run telemetry/event logs, rolling gzipped checkpoints, auto-restart
├── web/                        # Vanilla HTML/CSS/JS Canvas observer & report UI
├── configs/
│   ├── baseline.json           # Default temperate steppe world
│   ├── tundra_gradient.json    # Warm equator ↔ frozen polar wastes (thermal_gradient)
│   ├── canyon.json             # Dense 40-rock LOS maze
│   ├── twilight.json           # Permanent dim twilight / subterranean world
│   └── desert.json             # Large sparse boom-bust oasis world
├── docs/                       # Project plan, species design, and evolutionary discoveries
└── data/                       # Runtime logs & checkpoints (gitignored)
```

## Quick Start
```bash
# Build and test
go build ./...
go test ./...

# Build and run the live browser observer with the default world (http://localhost:8080)
./start.sh

# Launch a specific environment preset (optional 2nd arg sets port, e.g. :8081)
./start.sh configs/tundra_gradient.json
./start.sh configs/canyon.json
./start.sh configs/twilight.json
./start.sh configs/desert.json

# Return to the original baseline world anytime (config-only)
./start.sh configs/baseline.json

# Or run the observer in the foreground
go run ./cmd/observer -config configs/baseline.json -addr :8080

# Run a headless simulation (optionally recording telemetry & checkpoints)
go run ./cmd/primordial -config configs/baseline.json -ticks 5000 -report 500 -record data/runs
```

## Environment Presets
All environments share the **exact same organism genome and 26-input / 3-output brain contract**, controlled purely by optional `world` config fields (`food_zone_count`, `safe_zone_count`, `obstacle_count`, `ridge_share`, `thermal_gradient`, `ambient_light_scale`, `summer_growth_bonus`, `winter_growth_drop`, `corpse_full_rot_ticks`, `corpse_decay_ticks`) so worlds can run independently across devices and return to the original baseline via config alone:

- **`configs/baseline.json`:** Original `520×320` temperate steppe (8 oases, 36 size-graded burrows/caves, 10 boulders & capsule rock ridges, uniform seasonal climate).
- **`configs/tundra_gradient.json`:** `600×360` world with `thermal_gradient: 0.75` — warm brown equatorial belt (`y = H/2`) transitioning smoothly to freezing snowy poles (`y = 0, H`) with sparser polar plants and long-frozen carcasses.
- **`configs/canyon.json`:** Rocky canyon maze with `40` line-of-sight- and scent-blocking rock ridges (`ridge_share: 0.65`), `28` burrows, and `6` oases favoring recurrent memory and agile navigation.
- **`configs/twilight.json`:** Permanent dim twilight (`ambient_light_scale: 0.30`) with `44` burrows and `22` rocks/ridges (`ridge_share: 0.50`), shifting selection toward 4-channel chemoreception and scent deception.
- **`configs/desert.json`:** Large `680×420` boom-bust desert with `4` distant high-energy oases (`food_energy: 20`), `800`-tick days, and sparse barren gaps rewarding migration and lifetime plasticity.

See [docs/project_plan.md](docs/project_plan.md) for the full design and roadmap, [docs/evolvable_species_design.md](docs/evolvable_species_design.md) for how species and niches work, and [docs/discoveries.md](docs/discoveries.md) for evolutionary discoveries and case studies from past runs.
