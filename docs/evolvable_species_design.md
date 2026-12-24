# Evolvable Species & Niche Design

Primordial has **no hard-coded species or castes**. Every organism shares the same body rules, sensors, and brain outputs. Ecological roles emerge from continuous genes.

## How Species Emerge
- **Continuous diet simplex:** Every genome carries three weights — `Herbivory`, `Carrion`, and `Carnivory` — normalized so `H + C + P = 1`.
- **Derived niches:** Labels (`herbivore`, `scavenger`, `predator`, `omnivore`) are computed purely for metrics and the UI (`>= 0.55` in one axis = specialist; otherwise `omnivore`). Nothing in the physics branches on these labels.
- **Primordial start:** Every run starts with proto-herbivores (`~0.78 H / 0.12 C / 0.10 P` plus small random variation). From there, mutations shift diet weights along zero-sum pairs while preserving `H + C + P = 1`.

## Continuous Trade-offs (No Cliffs)
- **Digestion & mandibles:** Plant, corpse, and meat digestion efficiencies — plus bite damage — all ramp smoothly from `0` above a `0.05` floor (`DietZeroFloor`). Specialization pays off super-linearly (`pow(x, 1.38)` for digestion, `pow(x, 1.35)` for bite damage).
- **Senses:** All insects receive raw physical signals — compound-eye RGB light across 5 sectors (narrower vision cones see farther), true Left & Right antennae sensing 5 unnamed chemical plumes (plant, decay, hazard, and 2 genome-blended cuticular odors controlled by an evolvable `ScentProfile` gene; higher `Carrion` boosts night-proof decay sensitivity), and body sensations (`Energy`, `Stamina`, `Light`, `Temperature`, `Touch`, `Pain`). Evolution and lifetime learning must discover what colors, chemicals, and sensations correspond to food, shelter, mates, and threats.
- **Palatability:** Grazers are more energy-rich prey than scavengers or rival carnivores (`targetPalatability`), naturally steering predators toward herbivores instead of wiping out scavengers.
- **Speciation & lineage forking:** Sexual mating requires two adults to be within `MateGenomeDistance = 0.36` (combining diet, body size, and vision angle). When an offspring drifts far enough from its lineage founder, it starts a new `LineageID`.

## Why We Replaced Fixed Castes
Early prototypes used hard-coded `Prey`, `Predator`, and `Scavenger` enums, which caused recurring problems:
1. Predators camped on corpses and hunted scavengers instead of grazers.
2. Scavengers went blind at night and had an unfairly high reproduction threshold.
3. Sexual offspring always kept one parent's `LineageID`, hiding real evolutionary divergence.
4. UI charts scaled minority species artificially instead of showing equal metrics.

Moving to the continuous diet simplex, night-proof carrion scent, palatability, lineage forking, and equal per-niche metrics resolved those issues cleanly.

For the full system overview and roadmap, see [project_plan.md](project_plan.md).
