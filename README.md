# Primordial

**Primordial** is a pure-Go, zero-dependency artificial-life laboratory designed to explore open-ended evolution, evolvable neural architectures, emergent memory and synaptic plasticity, and rare cross-environment migration.

## Philosophy
- **Pure Go standard library only:** Zero external Go dependencies and a vanilla HTML/CSS/JS Canvas frontend served via `net/http`.
- **Laptop-first, distributed-ready:** Iterate rapidly on a laptop, then cross-compile and deploy to autonomous Raspberry Pi workers running independent ecosystems.
- **Experiment-driven & reproducible:** Every run is defined by a JSON config, unique experiment ID, deterministic PRNG seed, and tick-based simulation clock.

## Repository Layout
```text
primordial/
├── cmd/
│   ├── primordial/     # Main simulation executable (laptop or autonomous Pi)
│   └── observer/       # Web API & dashboard server
├── internal/
│   ├── world/          # 2D continuous environment, food/resources, physics
│   ├── organism/       # Organism struct, metabolism, energy, asexual reproduction
│   ├── brain/          # Neurons, connections, activations, recurrent state, plasticity
│   ├── genetics/       # Genome representation and mutation operators
│   ├── evolution/      # Selection, lineage tracking, speciation metrics
│   ├── simulation/     # Simulation interface, engine loop, deterministic tick & PRNG
│   ├── experiment/     # Experiment ID, config loading, matched-pair definitions
│   ├── persistence/    # Local snapshots, SHA-256 checksums, manifest, Drive uploader
│   └── migration/      # Queued cross-environment organism transfer
├── web/                # Vanilla HTML/CSS/JS Canvas observer UI
├── configs/            # Experiment configuration files (e.g. baseline.json)
├── experiments/        # Saved experiment definitions
├── docs/               # Project plan and architecture notes
└── data/               # Local runtime data & checkpoint queue (gitignored)
```

## Getting Started
```bash
go build ./...
go test ./...

# Run the live browser observer (http://localhost:8080)
go run ./cmd/observer -config configs/baseline.json -addr :8080

# Run a headless deterministic simulation
go run ./cmd/primordial -config configs/baseline.json -ticks 1500 -report 150
```

See [docs/project_plan.md](docs/project_plan.md) for the full architecture, technical design, and phased roadmap.
