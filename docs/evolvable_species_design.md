# Evolvable Species & Niche Design

Primordial has **no hard-coded species or castes**. Every organism shares the same body rules, sensors, optics, and brain outputs. Ecological roles emerge purely from continuous genes.

## How Species Emerge
- **Continuous diet simplex:** Every genome carries three weights — `Herbivory`, `Carrion`, and `Carnivory` — normalized so `H + C + P = 1`.
- **Derived niches:** Labels (`herbivore`, `scavenger`, `predator`, `omnivore`) are computed purely for metrics and the UI (`>= 0.55` in one axis = specialist; otherwise `omnivore`). Nothing in the physics branches on these labels.
- **Primordial start:** Every run starts with proto-herbivores with standing variation. Mutations shift diet weights along zero-sum pairs while preserving `H + C + P = 1`.

## Decoupled, Continuous Trade-offs
- **Digestion & mandibles only:** Diet genes strictly control plant, carcass, and fresh-meat digestion efficiencies (all strictly `<= 1.0`) plus mandible bite damage, ramping smoothly from `0` above a small floor. Morphology (`BodySize`, `Armor`, `Metabolism`, `VisionAngle`, `EyeAngle`) and appearance (`ColorR`, `ColorG`, `ColorB`, `ScentProfile`) evolve independently of diet.
- **Two-eye binocular optics:** `VisionAngle` controls per-eye cone width and `EyeAngle` controls outward eye spread. Wide-set eyes watch the flanks (prey adaptation) at the cost of a frontal blind spot; forward-converged eyes create a longer-range binocular stereo zone (predator adaptation). Eyes sense raw RGB light against sunlit seasonal ground (warm Summer earth → frosty Winter terrain, dimming at night and inside shaded burrows), so dark caves appear as genuine dark shadows and organism coloration evolves freely without free `(0,0,0)` invisibility.
- **Carapace / Armor:** Continuous `Armor` (`[0, 1]`) gives concave bite mitigation (diminishing returns near `1.0`) and minimal cold shielding (`5%`), paid for by convex structural birth biomass, ongoing basal weight maintenance, slower speed/turning, and convex locomotion burn.
- **Bite-sized foraging & scavenging:** Organisms eat a mouthful per tick proportional to body size and digestive affinity, never wasting food past `MaxEnergy`. Carcasses stay on the map across ticks, losing energy gradually as they rot (slower in freezing Winter, faster in Summer) before enriching nearby soil. Predators can finish fresh kills; aged carcasses are the scavenger niche.
- **Uniform raw senses:** All organisms share the same 23 physical inputs — 4 compound-eye RGB sectors (2 per eye, dimmed once by ambient darkness and cover shade), left & right antennae sensing 4 unnamed chemical plumes (plant, decay, and 2 passive body odors blended by `ScentProfile`), and 3 body sensations (`Energy`, `Temperature`, `Pain`).
- **Honest predation:** Mandible bites expend jaw-scaled energy and cooldown on any snap (lighter on empty-air whiffs), strike the nearest organism inside the forward jaw cone, and are mitigated only by physical `Armor` or the defender actively biting back on its own turn — with no hardcoded palatability, kin-protection, or free passive retaliation. Tick update order is deterministically shuffled each tick so older organisms have no first-strike advantage.
- **Lineage forking:** When an asexual offspring drifts far enough from its lineage founder in diet or morphology, it starts a new `LineageID`.

For the full system overview, see [project_plan.md](project_plan.md).
