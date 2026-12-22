# Project Plan: `Primordial`

## 1. Overview & Vision
**`Primordial`** is a pure-Go, zero-dependency artificial-life laboratory designed to explore open-ended evolution, evolvable neural architectures, emergent memory/plasticity, and rare cross-environment migration.

- **Development philosophy:** Laptop-first, distributed-ready. Iterate rapidly on a single machine, then cross-compile and deploy to autonomous Raspberry Pi workers (mixed models) that run continuously for months/years without needing the laptop turned on.
- **Scientific philosophy:** Experiment-driven and reproducible. Every run is defined by a configuration file, unique experiment ID, deterministic PRNG seed, and tick-based simulation clock (decoupled from wall-clock time).

---

## 2. Explicit Scope & Non-Goals (Discarded Ideas)
Agents working on this repository **MUST** adhere to the following constraints:
- **Pure Go standard library only:** No Python, NumPy, PyTorch, TensorFlow, NEAT libraries, external physics engines, or frontend frameworks. No SQLite/PostgreSQL dependencies for the core engine.
- **Vanilla web frontend:** Plain HTML, CSS, and JavaScript Canvas served via Go's `net/http`.
- **Evolvable neural topology from day one:** Do not build a throwaway fixed-topology starter brain.
- **Autonomous workers, not a split-world cluster:** Do not split a single world across Pis or require an always-on laptop coordinator. Each Pi runs independent ecosystem(s) and manages its own recovery and backups.
- **No live Google Drive sync of active state:** Always write immutable, complete snapshots locally first; upload asynchronously in the background.

---

## 3. System Architecture

### 3.1 Three-Layer Separation
Keep the codebase cleanly decoupled into three independent layers:
1. **Simulation Engine (`internal/simulation`, `world`, `organism`, `brain`, `genetics`, `evolution`):** Creates artificial life. Has zero knowledge of networking, Raspberry Pis, or Google Drive.
2. **Persistence & Backup Service (`internal/persistence`):** Writes local gzipped checkpoints with SHA-256 checksums, maintains an upload queue, and syncs to Google Drive via standard-library `net/http` + OAuth.
3. **Observer & Control Service (`cmd/observer`, `web/`):** Exposes an HTTP/JSON API for live snapshots, statistics, organism/brain inspection, experiment controls, and backup status.

### 3.2 Core `Simulation` Interface
```go
type Simulation interface {
    Step()
    Snapshot() WorldSnapshot
    Save(path string) error
    Load(path string) error
}
```

### 3.3 Repository Layout
```text
primordial/
├── cmd/
│   ├── primordial/     # Main simulation executable (runs on laptop or autonomous Pi)
│   └── observer/       # Web API & dashboard server (optional standalone mode)
├── internal/
│   ├── world/          # 2D continuous environment, food/resources, physics
│   ├── organism/       # Organism struct, metabolism, energy, asexual reproduction
│   ├── brain/          # Neurons, connections, activations, recurrent state, plasticity
│   ├── genetics/       # Genome representation, mutation operators (nodes, edges, weights, rates)
│   ├── evolution/      # Selection, lineage tracking, speciation metrics
│   ├── simulation/     # Simulation interface, engine loop, deterministic tick & PRNG
│   ├── experiment/     # Experiment ID, config loading, matched-pair definitions
│   ├── persistence/    # Local snapshots, SHA-256 checksums, manifest, Google Drive uploader
│   └── migration/      # Queued cross-environment organism transfer (later phase)
├── web/
│   ├── index.html      # Live world canvas, controls, inspector panels
│   ├── app.js          # Polling/WebSocket client, Canvas rendering, charts
│   └── style.css
├── configs/
│   └── baseline.json   # Default experiment configuration
├── experiments/        # Saved experiment definitions (baseline, memory, plasticity, migration)
├── data/               # Local runtime data & checkpoint queue (gitignored)
├── go.mod
└── README.md
```

---

## 4. Technical Design Details

### 4.1 Brain, Memory & Inheritance Separation
- **Neural representation:** Flat slices and indexed connections for performance and minimal GC pressure. Support configurable activations (tanh, sigmoid, ReLU).
- **Recurrent execution semantics:** Explicitly define and unit-test synchronous vs. one-step-delayed recurrent updates before running memory experiments.
- **Memory layers:**
  1. *Recurrent internal state* (short-term/working memory across ticks without changing weights).
  2. *Synaptic plasticity* (simplified Hebbian learning: $w_{\text{new}} = w_{\text{old}} + \eta x y$, with genetically determined learning rate $\eta$ and forgetting rate).
  3. *Evolvable architecture* (mutations can add/remove neurons, add/remove connections, alter weights, learning/forgetting rates, metabolism, and sensory sensitivity).
- **Strict inheritance rule:** Offspring inherit the **genome** (initial architecture, initial weights, learning/forgetting rates). They do **NOT** inherit a parent's live internal state or lifetime-learned weight modifications.

### 4.2 Configuration Schema (`configs/baseline.json`)
Every experiment must be reproducible from its JSON config and seed:
```json
{
  "experiment_id": "exp-001",
  "seed": 42,
  "world": {
    "width": 200,
    "height": 200,
    "food_density": 0.15
  },
  "population": {
    "initial_size": 500,
    "maximum_size": 2000
  },
  "evolution": {
    "mutation_rate": 0.02
  },
  "brain": {
    "initial_neurons": 12,
    "recurrent_connections": true,
    "plasticity_enabled": false
  },
  "persistence": {
    "checkpoint_interval_seconds": 300,
    "drive_backup_enabled": false
  }
}
```

### 4.3 Checkpointing & Google Drive Backup
- **Snapshot contents:** Format version, experiment ID, simulation tick, generation counter, timestamp, full PRNG state, experiment config, all food/environment state, all organisms (positions, energy, age), genomes/neural topology, live internal states, and learned weights.
- **Upload workflow:**
  1. Write complete snapshot locally as gzipped file (`tick-0000100000.gz`).
  2. Compute SHA-256 checksum.
  3. Enqueue for background upload to Google Drive (`primordial/experiments/<experiment-id>/checkpoints/`).
  4. Use resumable uploads via `net/http` + OAuth (token stored outside source control).
  5. Verify uploaded size/checksum and update manifest.
- **Failure handling:**
  - Internet down / Drive unavailable $\rightarrow$ simulation continues; uploads queue locally and retry.
  - Process crash / reboot $\rightarrow$ auto-restart, compare local vs. Drive checkpoints, validate newest good snapshot, and resume at exact tick and PRNG state.
  - Retention policy $\rightarrow$ keep recent rolling checkpoints plus sparser long-term milestone snapshots.

---

## 5. Phased Execution Plan

### Phase 1: Laptop Core (`0.1` – `0.2`)
- **Goal:** Working, deterministic 2D ecosystem with evolvable neural topology and live browser viewer.
- **Tasks:**
  - Scaffold Go module (`go.mod`) and directory layout.
  - Implement `Simulation` interface, continuous 2D world, renewable food, organism metabolism, and asexual reproduction.
  - Implement NEAT-inspired evolvable brain (nodes, edges, weights, mutations, recurrent state).
  - Build `cmd/observer` + `web/` Canvas viewer showing organisms, food, basic stats, and play/pause/step controls.
- **Exit Criteria:** Two runs with the same `config.json` and `seed` produce identical snapshots at tick $N$.

### Phase 2: Durability First (`0.3` – `0.5`)
- **Goal:** Bulletproof local checkpointing and asynchronous Google Drive backup before attempting long runs.
- **Tasks:**
  - Implement full-state serialization (`Save`/`Load`) with format versioning, gzip compression, and SHA-256 checksums.
  - Add periodic checkpoint scheduler (default every 5 minutes) + event-triggered saves (manual pause, milestone ticks).
  - Implement background Google Drive uploader/verifier with offline retry queue and manifest tracking.
- **Exit Criteria:** Kill-and-restart test resumes at the exact tick with identical subsequent trajectory; simulated offline period queues snapshots and uploads cleanly on reconnect.

### Phase 3: Memory, Plasticity & Inspector (`0.6`)
- **Goal:** Enable rigorous scientific experiments on whether memory evolves.
- **Tasks:**
  - Finalize and unit-test recurrent update semantics.
  - Add Hebbian synaptic plasticity with evolvable learning and forgetting rates.
  - Add organism inspector & live brain viewer in `web/` (architecture, firing activations, internal state, weight deltas, ancestry).
  - Implement memory test harness (e.g., hidden-food test, internal-state-reset control, reactive vs. recurrent vs. plastic population comparisons).
- **Exit Criteria:** Repeatable experiment configs comparing fixed/reactive, recurrent, and plastic populations across reactive, predictable, dangerous, and changing environments.

### Phase 4: Autonomous Raspberry Pi Deployment (`0.7` – `0.8`)
- **Goal:** Unattended long-term operation across mixed Raspberry Pi models.
- **Tasks:**
  - Cross-compile `primordial` binary for target ARM architectures.
  - Add `systemd` service templates for auto-restart on crash/reboot.
  - Configure each Pi with its own independent experiment ID, local queue, and Google Drive OAuth credentials.
  - Update `web/` dashboard to monitor multiple remote Pis when the laptop is opened (health, tick rate, last Drive backup time, pause/resume).
- **Exit Criteria:** Pis run unattended with the laptop powered off; wiping a Pi's local state cleanly restores its experiment from Google Drive.

### Phase 5: Cross-Environment Migration & Culture
- **Goal:** Enable gene flow and study emergent migration/social learning across distinct ecosystems.
- **Tasks:**
  - Implement rare migration events transferring full organism state (genome, neural architecture, inherited weights, learned weights, internal state, energy, age) between environments.
  - Use Google Drive as the initial asynchronous migration queue between autonomous Pis (direct HTTP later if desired).
  - Record full migration logs and lineage histories.
  - Run matched-pair experiments (isolated vs. migrating ecosystems).
- **Exit Criteria:** Verified migration transfer with full audit log and zero duplicate organism/experiment ownership collisions.

---

## 6. Agent Implementation Guidelines
- Start with **Phase 1**. Do not build Google Drive networking or Pi deployment tooling until the core `Simulation` interface, deterministic PRNG, and evolvable brain engine are compiling and passing unit tests.
- Prefer reusable buffers and flat slices in hot loops (`Step()`), and verify performance with Go's built-in `pprof` when scaling population counts.
- Write unit tests early for: deterministic replay, recurrent state updates, mutation validity (no dangling node/edge indices), and `Save`/`Load` round-trip fidelity.
