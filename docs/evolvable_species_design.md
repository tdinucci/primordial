# Evolvable Species & Niche Design

Primordial has **no hard-coded species or castes**. Every organism shares the same body rules, sensors, optics, and brain outputs. Ecological roles emerge purely from continuous genes.

## How Species Emerge
- **Continuous diet simplex:** Every genome carries three weights — `Herbivory`, `Carrion`, and `Carnivory` — normalized so `H + C + P = 1`.
- **Derived niches:** Labels (`herbivore`, `scavenger`, `predator`, `omnivore`) are computed purely for metrics and the UI (`>= 0.55` in one axis = specialist; otherwise `omnivore`). Nothing in the physics branches on these labels.
- **Primordial start:** Every run starts with proto-herbivores (`~0.72 H / 0.15 C / 0.13 P` plus natural standing variation). Mutations shift diet weights along zero-sum pairs while preserving `H + C + P = 1`.

## Decoupled, Continuous Trade-offs
- **Digestion & mandibles only:** Diet genes strictly control plant, corpse, and meat digestion efficiencies plus mandible bite damage — ramping smoothly from `0` above a `0.05` floor (`DietZeroFloor`). Morphology (`BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`) evolves completely independently of diet.
- **Carapace / Armor:** Continuous `Armor` (`[0, 1]`) mitigates incoming bite damage (up to `65%`) and adds modest cold insulation (`25%`), paid for by heavier structural birth biomass (`+45%`), slower top speed (`-30%`) and turning (`-20%`), and steeper locomotion burn (`+45%`).
- **Uniform raw senses:** All organisms share the same 20 physical inputs — 3 compound-eye RGB sectors (diffraction-limited optics, dimmed by darkness and cover shade down to 0 at midnight), left & right antennae sensing 4 unnamed chemical plumes (plant, decay, and 2 passive body odors blended by an evolvable `ScentProfile` gene), and 3 body sensations (`Energy`, `Temperature`, `Pain`).
- **Unscripted predation:** Mandible bites expend energy proportional to physical jaw power (`BiteDamage`) and trigger cooldown on any snap (hit or miss), strike the nearest organism within edge-to-edge reach inside the forward jaw cone, and incur physical defensive counter-injury proportional to an armed victim's `BiteDamage`, vitality, and facing angle (full head-on, zero on a pure rear ambush or against unarmed prey) — with no hardcoded palatability or kin-protection rules. Predators can finish eating fresh unspoiled carcasses, while rotting carrion remains the scavenger niche.
- **Lineage forking:** When an asexual offspring drifts far enough from its lineage founder (`DietDistance >= 0.40` or `GenomeDistance >= 0.58`), it starts a new `LineageID`.

For the full system overview and roadmap, see [project_plan.md](project_plan.md).
