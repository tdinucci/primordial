# Evolvable Species & Equal-Species UI Design

Status: **Implemented** (as of 2026-12-22) — default `start_mode: "primordial"` (switchable to `"seeded"` in `configs/baseline.json`).

## Implemented Highlights
- `internal/experiment/config.go` & `configs/baseline.json`: added `start_mode` (`"primordial"` default, `"seeded"` optional) and bumped `initial_neurons` to `34` (`24` neutral inputs + `4` outputs + `6` hidden).
- `internal/genetics/genome.go`: added zero-sum diet simplex (`Herbivory + Carrion + Carnivory = 1.0`), `NormalizeDiet()` (idempotent within `1e-12` for exact Save/Load), `DietDistance()`, blended `Crossover`, and zero-sum simplex `Mutate`.
- `internal/organism/organism.go`: replaced fixed `Role` enum with derived `Niche` (`herbivore`, `scavenger`, `predator`, `omnivore`), continuous diet-driven digestion yields, night-proof `ScentRange`, `BiteDamage`, physical `RefugeBulk`, `dietUpkeep`, and `coldSens`.
- `internal/simulation/simulation.go`: `FormatVersion: 2` with role-neutral 24-input sensing, 4-output `bite` actuator, genetic-distance mating (`MateDietDistance = 0.28`), carrion palatability defense, cave warmth for everyone, and per-niche birth/death counters (`nicheCounters`).
- `internal/evolution/metrics.go`: symmetric `SpeciesStats` for all 4 niches, per-niche `DeathsByCause`, and `TopByNiche` (guaranteeing up to 4 top lineages per niche).
- `web/index.html`, `web/style.css`, `web/app.js`: diet-blended map colors, distinct niche shapes & diet-colored cones, dashed carrion scent ring, live **Diet Space** ternary plot, equal 2×2 **Species Overview** cards, equal per-species **Causes of Death** bars, filterable **Top Lineages** tabs, true-scale chart (`Abs | Norm % | Log | Lin`), and **Organism Inspector** with live H/C/P bar + 24-in/4-out neural topology.

## Baseline 20,000-Tick Results (`mode=primordial`, `seed=42`, food pressures + 0 hidden)
- Config: `food_density: 0.10`, `food_regrowth_rate: 0.008`, `initial_neurons: 28` (`0` hidden), seasonal growth `0.35×–1.45×`, zone depletion `0.0038`, `CorpseDecayTicks: 450`.
- **Speed:** `802.0 ticks/sec` (`20,000` ticks / `87` generations in `24.9s`).
- **Hidden neuron evolution:** Grew organically from `0.00` → `0.53` (tick 10k, Autumn), pruned down to `0.08` (tick 12k, Winter), then rose back to `0.16–0.20` (Spring/Summer).
- **Scavenger emergence:** First specialist scavenger (`C >= 55%`) appeared after Winter at tick `16,000` (`S=1`), growing to `S=3` (tick 18k) and `S=6` (tick 20k, `food=60`, `corpses=263`).
- **Predators:** Still `0` at tick 20k (`diet=90/8/2`), as predation requires jointly drifting `Carnivory >= 0.12` and wiring `org_L2..R2 → bite` (can watch longer runs or gently soften the early predation hurdle if desired).

## Open Next Steps (When Ready)
- Tune/experiment with stronger adaptive pressure if you want primordial ancestors to branch all the way into dedicated specialists (`S >= 55%` / `P >= 55%`) within 10k ticks (e.g., sharper plant scarcity, slightly stronger specialist yields, or lower scavenging floor for high-`H` grazers).
- Compare `"primordial"` vs. `"seeded"` over longer runs (`25k–50k` ticks).
- Commit and push checkpoint to GitHub when ready.

## Current Repo State
- **HEAD:** `3521102` (`Phase 1 core: 3-species ecosystem, eyes, caves, refuges, day/night`), ahead of `origin/main` (`cb6e66a`).
- **Uncommitted changes (13 files):** Realism overhaul + UI clarity updates, all passing `go test ./...`:
  - Depleting/relocating fertile zones, seasons (`SeasonCycleTicks = 16000`, 10 days/season), corpse decomposition into soil fertility.
  - Stamina + `sprint` actuator (3rd output), juvenile `Maturity`, evolvable `BodySize`, sexual `genetics.Crossover` with asexual fallback.
  - 5-sector spatial vision (`19` inputs total).
  - Shrunk food dots / enlarged organisms, `1200x1200` zoomable/pannable observer canvas.

## Diagnosed Problems
1. **Hard-coded scavenger caste is fragile:**
   - Predators hunt all `!other.IsPredator()`, including scavengers converging on corpses/kill scraps (`internal/simulation/simulation.go`).
   - Tick 0 spawns `0` corpses (`internal/world/world.go`), so initial scavengers start with no food.
   - Vision drops to `8%` at night (`internal/organism/organism.go`) with no carcass scent/olfaction.
   - `ScavengerEnergyMultiplier = 1.30` raises scavenger `reproThreshold` to `169` (vs `130` for prey) on a boom-bust food source.
   - **10,000-tick baseline (`seed=42`):** Scavengers dipped to `20` when predators peaked at `142` (tick `6000`); total lineages collapsed from `22` → `5` (`#411` at `74.9%`).
   - `ReproduceSexual` always assigns child `LineageID = o.LineageID` (parent A), drifting lineage labels toward fixation even while genomes recombine.
2. **UI asymmetry:**
   - Causes of Death shows All + Predator Deaths only (no Scavenger/Prey breakdown).
   - Top Lineages ranks top 8 globally, crowding out minority species.
   - Population chart uses hidden `Pred×5` / `Scav×3` scaling multipliers.
   - Map vision cones color predators pink, but scavengers fall through to generic lineage colors and white eyes.
   - Telemetry lumps `Lineages`, `Max Gen`, `Oldest Age`, `Avg Neurons`, `Avg Conns`, `Sexual Births`, and `Food / Corpse` together.

## Agreed Design Direction: Continuous Evolvable Species
Replace hard-coded `RolePrey` / `RolePredator` / `RoleScavenger` enums with continuous heritable traits so organisms can gradually evolve between niches (and empty niches can be re-evolved instead of staying extinct forever).

### 1. Diet Simplex on `Genome` (`H + C + P = 1.0`)
Add three coupled heritable weights constrained to sum to `1.0`:
- **`Herbivory` (`H`)** — plant digestion efficiency.
- **`Carrion` (`C`)** — corpse digestion efficiency + night-proof carrion scent range.
- **`Carnivory` (`P`)** — bite/weapon damage + live-meat digestion.

### 2. Super-Linear Trade-offs (Avoid Boring Grey-Soup Omnivores)
- Use a convex specialization curve: `energyYield = baseEnergy * pow(affinity, 1.5)` (or higher).
  - Pure specialist (`0.90`) → `~85%` yield.
  - Opportunist (`0.40`) → `~25%` yield (evolutionary bridge during famines, weak long-term).
  - Non-specialist (`0.15`) → `~6%` yield.
- Anatomical upkeep & physics:
  - `Carnivory` adds metabolic upkeep for jaws/muscles, scales bite damage with `Carnivory * BodySize`, and constrains refuge access.
  - `Carrion` unlocks night-proof corpse scent scaling with `Carrion`, with modest metabolic/speed trade-off.
  - `Herbivory` stays lightweight and cheap, thriving in fertile patches and hiding spots.

### 3. Role-Neutral Sensory & Action Channels
- Replace role-dependent `target_L2..R2` swapping in `internal/simulation/simulation.go` with consistent sensory channels so brains can evolve to switch diets:
  - Plant proximity (5 sectors)
  - Corpse / scent proximity (5 sectors)
  - Other-organism proximity / threat / size signal (5 sectors)
- Gate live attacks on `Carnivory` threshold + brain output (or size/strength-scaled contact attack).

### 4. Emergent Speciation via Genetic-Distance Mating
- Replace `other.Role == self.Role` in `findCompatibleMate` with diet/morphology distance (e.g., `|ΔH| + |ΔC| + |ΔP| < 0.45`).
- Allows hybrids to mate while diverging, then reproductively isolates distinct clusters so they stop blending back into one average species.

### 5. Equal-Importance Observer UI
- **Color by Diet Triangle:** Blend Herbivory (green/cyan), Carrion (amber), and Carnivory (pink/magenta) smoothly on the canvas.
- **Equal Species Cards:** Classify dynamically (**Herbivores · Omnivores · Scavengers · Carnivores**, e.g. `>= 0.55` dominant weight for specialists) and display the exact same metrics for every group: count, juveniles, lineages, max gen, avg age, avg energy, avg FOV, avg size, avg brain (N/E), births (sex %), and total deaths.
- **Per-Species Causes of Death:** Equal breakdowns for every group (starvation, danger, old age, predation).
- **Lineages Tab / Per-Group Top Lineages:** Guarantee minority niches stay visible and highlightable.
- **True-Scale Chart:** Remove `×5` / `×3` multipliers; add Absolute / Normalized (%) / Log scale toggle (plus Lineages-by-Species).
- **Bonus Diet Ternary Plot:** Live triangle plotting every organism between Herbivore / Scavenger / Predator corners so speciation, drift, and re-emergence are visible in real time.
- **Consistent Inspector & Legend:** Show exact `H / C / P` diet bar, colored role pills, and add `Prey` / `Herbivore` to the map legend.

## Open Decision Before Implementing
At tick `0`, should the simulation start with:
1. **Seeded specialists (recommended):** 3 starter clusters (mostly herbivore, carnivore, carrion) + small noise — immediate 3-way dynamics on tick 1 while still allowing drift, hybridization, and niche switching.
2. **Pure primordial ancestors:** All organisms start near generalist/herbivore and evolve predation and scavenging from scratch (slower, needs higher diet mutation rate).

*(Also remember: initial corpses at tick 0 if starting with carrion specialists, and commit/push `3521102` + uncommitted work when ready.)*
