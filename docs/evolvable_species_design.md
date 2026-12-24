# Evolvable Species & Niche Design

Primordial has **no hard-coded species or castes**. Every organism shares the same body rules, sensors, optics, and brain outputs. Ecological roles emerge purely from continuous genes.

## How Species Emerge
- **Continuous diet simplex:** Every genome carries three weights — `Herbivory`, `Carrion`, and `Carnivory` — normalized so `H + C + P = 1`.
- **Derived niches:** Labels (`herbivore`, `scavenger`, `predator`, `omnivore`) are computed purely for metrics and the UI (`>= 0.55` in one axis = specialist; otherwise `omnivore`). Nothing in the physics branches on these labels.
- **Primordial start:** Every run starts with proto-herbivores (`~0.78 H / 0.12 C / 0.10 P` plus small random variation). Mutations shift diet weights along zero-sum pairs while preserving `H + C + P = 1`.

## Decoupled, Continuous Trade-offs
- **Digestion & mandibles only:** Diet genes strictly control plant, corpse, and meat digestion efficiencies plus mandible bite damage — ramping smoothly from `0` above a `0.05` floor (`DietZeroFloor`). Morphology (`BodySize`, `Metabolism`, `VisionAngle`) evolves completely independently of diet.
- **Uniform raw senses:** All organisms share the same 20 physical inputs — 3 compound-eye RGB sectors (diffraction-limited optics, dimmed by darkness and cover shade down to 0 at midnight), left & right antennae sensing 4 unnamed chemical plumes (plant, decay, and 2 passive body odors blended by an evolvable `ScentProfile` gene), and 3 body sensations (`Energy`, `Temperature`, `Pain`).
- **Unscripted predation:** Mandible bites strike the nearest organism in reach with no hardcoded palatability or kin-protection rules; prey preference and kin avoidance must evolve in the brain.
- **Lineage forking:** When an asexual offspring drifts far enough from its lineage founder (`DietDistance >= 0.40` or `GenomeDistance >= 0.58`), it starts a new `LineageID`.

For the full system overview and roadmap, see [project_plan.md](project_plan.md).
