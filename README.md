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
│   ├── persistence/            # Run telemetry/event logs, rolling gzipped checkpoints, auto-restart
│   └── migration/              # Planned Phase 5 cross-worker organism transfer
├── web/                        # Vanilla HTML/CSS/JS Canvas observer & report UI
├── configs/baseline.json       # Default experiment configuration
├── docs/                       # Project plan and species design notes
└── data/                       # Runtime logs & checkpoints (gitignored)
```

## Quick Start
```bash
# Build and test
go build ./...
go test ./...

# Build and run the live browser observer in the background (http://localhost:8080)
./start.sh

# Or run the observer in the foreground
go run ./cmd/observer -config configs/baseline.json -addr :8080

# Run a headless simulation (optionally recording telemetry & checkpoints)
go run ./cmd/primordial -config configs/baseline.json -ticks 5000 -report 500 -record data/runs
```

See [docs/project_plan.md](docs/project_plan.md) for the full design and roadmap, [docs/evolvable_species_design.md](docs/evolvable_species_design.md) for how species and niches work, and [docs/discoveries.md](docs/discoveries.md) for evolutionary discoveries and case studies from past runs.
