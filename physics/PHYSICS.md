# Exodust — Physics spec

> **Authorship** (first marked by Claude on 2026-12-04; the first authors confirmed by Sergio on
> 2026-12-05)
> - Text: Claude, 2026-10-08, in a session that is no longer on Sergio's machine (Sergio confirmed on
>   2026-12-04 that he did not write it).
> - The list of topics it reviews: Sergio's. The text answers his list: the **Off** notes, "what you
>   called 'peso × velocidad'", "your question about trees".
> - Decisions in the tables (conventions, milestones, what to skip): Claude's proposals, accepted by
>   Sergio, except where marked.
> - Edited by Claude on 2026-12-03: the "Axes" row (Sergio's decision: Z up, X east, Y north).
> - Edited by Claude on 2026-12-04 (plan step 1), applying the decisions of that day: Claude writes
>   the engine and the milestone order is decision E (Sergio's choices); up to 1024 players per
>   instance (Sergio's number); `uint32` angles, Q30 directions and the interpolated sin/cos table
>   (Claude's proposal for Sergio's 500 m sniper, accepted); gravity switches instead of "physics
>   off" (Sergio's idea); layers and masks, hybrid walls (Claude's recommendations, accepted); the
>   broadphase grid on X/Y; the folder moved from `Isaac/` to `physics/` (decision D). Sections
>   touched: 0, 1, 2.1, 2.8, 2.10, 2.12, 2.13, 2.16, 4 and 5.
> - Edited by Claude on 2026-12-04 (plan step 2, M0 written): M0's status, and the notes on what M0
>   does about overflow and square roots in section 0. Plan step 3: the stopgap step in 2.13.
> - Edited by Claude on 2026-12-04 (plan step 4, M1, M3 and M5 written): their statuses, "How it is
>   built" in 2.9, and the static world in 2.13. Two choices in them are Sergio's, on Claude's
>   options of that day: walls stop bodies by an exact sweep of their square footprint (option A),
>   and the floor is a flat plane under the floor cells (option A).
> - Edited by Claude on 2026-12-05 (plan step 5; M4 written on 2026-12-04): M4's status and "How it
>   is built" in 2.12. The controls it serves (mouse look, WASD relative to the camera, facing where
>   you walk) are Sergio's of 2026-12-02; the numbers in it are Claude's defaults.
> - Edited by Claude on 2026-12-10: M2 moved ahead of M6 and became the committed jump, and the
>   "Jump" bullet in 2.12 (Sergio's decisions that day); later that day M2's status and how the
>   jump is built, in 2.12 (plan step 12, written by Claude).
> - Edited by Claude on 2026-12-11, writing the fixes of exodustWeb's known bugs: in 2.12, a fall is
>   as committed as a jump and air control is no longer used (Sergio's decision, bug 3; it overrules
>   Claude's reading of 2026-12-10), and a body faces where its driver looks (Claude's reading of
>   Sergio's bug 4, to confirm); in 2.13, the map's walls have no end (Sergio's decision, bug 2).
>   Later that day, in 2.13, the blocks of raised cells and the wall runs of map documents version 3
>   (Sergio chose the layered grid that day, on Claude's options in `../MAPS.md`); then, in 2.12,
>   the two landings and the brace (known bug 21: Sergio asked for both, Classic being Claude's
>   proposal and Dynamic, with the brace, his; written by Claude, the numbers Claude's defaults).
> - Edited by Claude on 2026-12-15: in 2.13, what comes next, after Sergio's decision that the map's
>   grid stays in its editor (the built map, `../MAPS.md`); later that day, once Sergio chose convex
>   solids first, 2.13 as built (solids, hulls and the sweep along the step; the ground's height
>   gone) and the M3 and M8 rows. Written by Claude, its numbers Claude's defaults. Then, in 2.13,
>   half cells played as hulls (Sergio: go on with the diagonals).

What the server simulates, in what order to build it, what it costs, and what we skip.
Lives with the engine it describes, Isaac, in `exodust-server/physics`; the game-specific parts
(ghost filter, impact damage, kill attribution) go in `exodust-server/sim`. How the two fit:
`../ARCHITECTURE.md`. Update the status column as things land.

Costs marked **measured** come from a throwaway prototype (Go 1.24, one core of an
Intel Xeon @ 2.8 GHz cloud vCPU, similar to a cheap VPS). Treat them as order of magnitude:
your machine will differ by ±2×. Costs marked **est.** are estimates.

Tags used below: **Off** = something in the original list that is not quite right.
**Missing** = not in the original list but needed. **Skip** = not worth doing (now or ever).

Last updated: 2026-12-11 (before that, 2026-12-10, 2026-12-04 and 2026-10-08)

---

## 0. Conventions — decide once, never change silently

| Item | Decision |
|---|---|
| Axes | Right-handed, **Z up**: X east, Y north (same as Blender). Gravity points to −Z. Three.js/glTF are Y-up: the browser converts when drawing. Details and angles: `../COORDINATES.md`. |
| Units in design data | SI: m, s, kg, m/s, m/s², N, N·s. Designers write "walk speed 6 m/s". |
| Units inside `sim` | Position in m. Velocity in **m per tick**. Acceleration in **m per tick²**. Time in ticks. Converted once when data loads (6 m/s → 0.2 m/tick). |
| Tick | 30 Hz fixed, dt = 1/30 s. Budget: 33.3 ms per tick for **all** systems, not only physics. |
| Numbers | Fixed point **Q48.16** in `int64`: 1 m = 65 536. Resolution 0.015 mm. |
| Directions | Unit vectors in **Q30**: 30 fraction bits, 1.0 = 2³⁰ = 1 073 741 824. A Q30 times a Q16 is a Q16 after a rounding shift by 30. |
| Angles | `uint32`, a full turn = 2³²; it wraps by itself. Compass headings, 0 = north, clockwise: `../COORDINATES.md`. |
| Sin/cos | One table of 4 096 steps per quarter turn (4 097 Q30 entries, 16 KB as `int32`), linear interpolation between entries; the other three quarters by symmetry. |
| Rounding | Toward zero, only through helper functions. Never raw `>>` or `/` on signed values in gameplay code. |
| Integrator | Semi-implicit Euler: `v += a`, then `x += v`. |

Per-tick units mean every tick is just two additions: no multiply by dt, no rounding.

### Precision for a 500 m sniper

Directions, angles and the sin/cos table: Claude's proposal of 2026-12-04, for the precision
Sergio asked for (a 500 m sniper), accepted by Sergio the same day.

| Piece | Error at 500 m with the format before | Format now | Error at 500 m |
|---|---|---|---|
| Angle | 65 536 units per turn: aim moves in 4.8 cm steps | `uint32` | 0.0007 mm steps |
| Direction | Q16: 7.6 mm | Q30 | 0.0005 mm |
| Sin/cos | — | table, interpolated (max error 1.8 × 10⁻⁸) | 0.009 mm |
| Position | Q48.16: 0.015 mm | unchanged | 0.015 mm |

Together, a 500 m shot lands within ~0.03 mm of the exact answer; a head is ~200 mm.

### Fixed-point facts (measured)

- Gravity 9.81 m/s² → 714 raw per tick² → 9.8053 m/s² (−0.05 % error). Fine.
- A 10 m drop takes 43 ticks (1.433 s) vs 1.428 s analytic. The 1-tick gap is the integrator, not fixed point.
- Velocity resolution: 1 raw unit per tick = 0.46 mm/s.
- Overflow: a product of two Q16 values must stay below 2⁶³. A dot product of **absolute** positions
  overflows beyond ~26 km. Rule: always multiply **relative** vectors (`b − a`), keep each instance within ±10 km.
  M0 (Claude, 2026-12-04) moves those limits far away: `Mul` goes through 128 bits, so only a result
  beyond ~1.4 × 10¹⁴ overflows, and `Length` is exact while every part is under 32 768 m and loses one
  part in 2³¹ beyond, never overflowing. Multiplying relative vectors is still the rule: it keeps the
  numbers small and the meaning clear.
  Maps are at most 1 km per side today (exodustWeb's `MapRules`); worlds of 10 km or more will need
  zones with their own local origin (later).
- Some values need more precision than Q16: inverse mass (1/1000 kg → 66 raw, 0.7 % error) and per-tick
  factors such as damping. Give them their own format (e.g. Q32) when it matters. Unit directions
  already have theirs: Q30 (above).

### The classic fixed-point bug (measured)

`(v * 0.98) >> 16` rounds toward −∞. Positive velocities decay to 0, but negative ones get stuck at
−49 raw units forever: every "resting" body drifts **22 mm/s toward −X/−Y** (west and south), permanently.
Rounding toward zero makes both decay to 0. That is why rounding goes through helpers.

### Square roots

Needed for lengths, normalization, quadratic drag, raycasts.

| Method | Cost (measured) | Notes |
|---|---|---|
| Integer Newton | 56 ns | Exact `floor(√n)`, zero floats. Start here. |
| Float guess + integer correction | 3 ns | `math.Sqrt` as a first guess, then fixed with integer checks. The result is still the exact integer, so determinism holds. Only allowed exception to "no floats"; input must be < 2⁶². |

Verified: both return identical results on 2 million random inputs. Switch only if profiling says so.
M0 uses integer Newton: `Isqrt` in `sqrt.go`.

---

## 1. Milestones and status

Each milestone ends with a test that proves it. Build order (decision E: Claude's recommendation,
chosen by Sergio on 2026-12-04): **M0 → M1 → M3 + M5 → M4 → M6**; M2 and M7 after those. Since 2026-12-10 (Sergio) M2 comes next,
before M6; M8 to
M10 when needed. "Plan step" ties each milestone to the plan in the code folder's `CLAUDE.md`.
Size is rough, from when Sergio meant to write the engine himself while learning Go: **S** an
evening or two, **M** a weekend, **L** a week or more. Since 2026-12-04 Claude writes it.

| # | Milestone | Includes | Done when | Size | Plan step | Status |
|---|---|---|---|---|---|---|
| M0 | Math library | Q16 type, `Mul`/`Div` with symmetric rounding, `isqrt`, vec3, length, normalize; Q30 unit vectors, `uint32` angles, interpolated sin/cos table | +v and −v both decay to 0 under damping; `isqrt` exact on 2M random values; a point 500 m away along any heading lands within 0.1 mm of the float64 answer | M | 2 | Written 2026-12-04 (Claude); tests not run yet |
| M1 | Motion | Integration, gravity (a switch plus a scale per body), damping, speed caps | 10 m drop ≈ 43 ticks; 10 000 ticks with the same inputs give the same state hash on Windows and Linux | S | 4 | Written 2026-12-04 (Claude); tests not run yet |
| M2 | Ground and the committed jump | Grounded state, standing on bodies and pieces, the committed jump (2.12), its launch speed solved on the engine's own steps; the heightmap moved to M8 | Jump height within 1 mm of what was asked; no control in the air; a run-up carries through the jump | M | 12 (Sergio, 2026-12-10: before M6, for a video) | Written 2026-12-10 (Claude); tests not run yet; standing on pieces and props is the solver's, not tested on its own yet |
| M3 | Collisions | Hashed grid on X/Y, the map's solids through `StaticWorld` (boxes, and since 2026-12-15 convex hulls at any angle, with a sweep that slides along their faces), capsule/box/sphere narrowphase, contact solver (restitution, friction, position correction) | Heavier capsule pushes lighter one in proportion to mass; 264-character crowd at rest jitters < 1 cm; no tunnelling through a slanted face, and sliding along it | L | 4 | Written 2026-12-04 (Claude), hulls 2026-12-15; tests not run yet |
| M4 | Character movement | Accelerate toward target, air control, input cap vs external cap | A 20 m/s knockback survives holding "forward" | M | 5 | Written 2026-12-04 (Claude); tests not run yet |
| M5 | Collision rules | Layers and masks (World in every mask), the pair filter hook; the ghost and immunity filter itself lives in `sim` | Ghost pair passes through each other both ways; immunity ends at exactly kill tick + 60; no data can take World out of a mask | S | 4 | Hook and layers written 2026-12-04 (Claude), tests not run yet; the ghost rule itself comes later |
| M6 | Attacks | Beam raycast with grid traversal, swept projectiles, first hit | A 300 m/s projectile never passes through a capsule; a beam hits the nearer of two aligned capsules | M | later | TODO |
| M7 | Impact damage | Δv-based damage, fall damage, wall slam, kill attribution | 3 m fall = 0 damage, 10 m fall > 0; resting contact = 0 | S | later | TODO |
| M8 | Static world | Slopes (hull floors: ramps), steps, ground snapping; terrain heights as a kind of shape of their own | Walk up 0.3 m steps; can't walk up > 45°; no "flying off" downhill | L | after the built map's step 4 (`../MAPS.md`) | TODO |
| M9 | Volumes | Drag zones (foliage, mud, water), optional buoyancy | Body inside a zone reaches the zone's terminal speed | S | later | TODO |
| M10 | Performance pass | Early-outs, sleeping, profiling | Brawl tick < 2 ms on the target VPS | M | later | TODO |
| — | Later | Rotation for props, springs/tethers, wind zones with cone shelters, moving platforms | — | — | — | — |

---

## 2. Topics

### 2.1 Velocity, acceleration, gravity

- **Velocity** is a vector (direction + magnitude) in m/s. Speed is its length `|v|`.
- **Off:** "acc = vel++". The idea is right, the notation isn't: acceleration is the rate of change of
  velocity, `a = Δv/Δt`, in m/s². In code, each tick: `v += a` (per-tick units). `++` adds exactly 1.
- **Off:** gravity is an **acceleration**, not a force. The force is weight: `m·g`. Without drag,
  a 50 kg and a 150 kg character fall exactly the same. Weight does not make things fall faster;
  heaviness shows up in collisions and knockback (2.2).
- Order matters: `v += a` first, then `x += v` (semi-implicit Euler). The other order gains energy
  every tick and makes springs explode.
- **Missing:** gravity tuned for feel. Real g makes jumps feel floaty in most games. Common trick:
  stronger gravity while falling than while rising (1.5–2.5×). To jump h meters: `v0 = √(2gh)`
  (1 m jump at 9.81 → 4.43 m/s).
- **Missing:** gravity per body: an on/off switch (off for some projectiles; beams are rays, not
  bodies) plus a scale (1 for normal bodies). Switches per aspect, never a global "physics off"
  (Sergio, 2026-12-04).

Cost (measured): **4 ns per body per tick** for gravity + damping + ground + cap check. 1 000 bodies = 4 µs.

### 2.2 Mass, momentum, impulse, knockback

- Mass `m` (kg) is not weight (N). What you called "peso × velocidad" is **momentum**: `p = m·v`.
- An **impulse** is a change of momentum: `J = Δp = F·Δt` (N·s). Knockback is an impulse:
  `Δv = J / m`. The same hit moves a 60 kg character twice as much as a 120 kg one. This is what makes
  weight matter in combat.
- **Missing:** store **inverse mass** `1/m`. Static world gets `1/m = 0` (infinite mass), so walls need no
  special case, and the solver multiplies instead of dividing.
- Pushing between characters splits automatically by inverse mass.
- Energy `E = ½ m v²` is for damage (2.10); momentum is for pushing and knockback.

### 2.3 Speed caps and the knockback trap

- **Missing:** two different caps.
  - **Input cap**: how fast your own legs take you (e.g. 6 m/s). Input accelerates toward a target
    velocity with a maximum acceleration; it never adds beyond the cap.
  - **External cap**: safety limit for everything (e.g. 40 m/s), against tunneling and absurd launches.
- **The trap:** clamping total velocity to walk speed every tick deletes knockback. Input may only add
  speed up to its cap; it never removes speed that came from outside (ground deceleration does that).
- Terminal velocity in reality comes from air drag (a human falling: ~55 m/s). The external cap does
  that job; no real air drag needed.

Cost (measured): free on the normal path; ~100 ns only for a body over the cap that tick.

### 2.4 Damping

- `v *= (1 − c)` each tick. Not a real force: a cheap stand-in for all losses. Also stabilizes the solver.
- Cost: two multiplications. Free.
- The rounding bug in section 0 lives exactly here.

### 2.5 Drag ("volumetric friction")

- **Off:** surface friction and drag are different things. Friction happens at contacts. Drag happens
  when moving through a medium (air, water, mud, bushes).
- **Linear drag** `F = −b·v`: good for mud, bushes, slow zones. Same cost as damping.
- **Quadratic drag** `F = −½ ρ C_d A |v| v`: real air and water at speed. Needs `|v|` (a square root)
  per body per tick. Gives a natural terminal speed `√(2mg / (ρ C_d A))`.
- **Your question about trees:** in reality, wind slows inside a forest because every branch and leaf
  adds drag (modeled as drag per unit volume × leaf area density). No game simulates leaves. Do it
  with **volumes**: a forest, bush, water or mud zone has a drag coefficient and, when wind arrives,
  a shelter factor. Your cone-shaped wind shelters are the same idea.
- **Skip:** air drag on characters outside special zones.

Cost (measured parts): linear 2–4 ns per body; quadratic +3 ns (fast sqrt) or +56 ns (Newton) per body
inside a volume. Only bodies inside volumes pay.

### 2.6 Surface friction and ground movement

- Coulomb friction: friction force ≤ `μ·N` (N = normal force). Static μ (to start sliding) is higher
  than kinetic μ. In an impulse solver: friction impulse clamped to `μ × normal impulse`.
- Combining two materials: `μ = √(μ1·μ2)` is the usual choice.
- **Skip:** moving characters with real friction. Use tuned ground acceleration/deceleration, and lower
  them on ice or mud. Real friction is for props, knocked-back bodies sliding, and stunned characters.

Cost: part of the contact solver (2.9).

### 2.7 Elastics — two different things

- **Restitution** `e` (bounce): 0 = no bounce (clay), 1 = perfect bounce. Characters 0–0.1, balls
  0.6–0.9. Needs a minimum impact speed below which `e = 0`, or resting bodies jitter.
- **Springs** (Hooke): `F = −k·x − c·v`. Ropes, tethers, trampolines, grapples.
  Stiff springs explode with a fixed tick. Stability for semi-implicit Euler: `ω·dt < 2` with
  `ω = √(k/m)`. At 30 Hz: `k < 3 600 × m` → for 80 kg, `k < 288 000 N/m`. Stay well below
  (10–25 % of that).

Cost (est.): springs 20–80 ns each (they need a length). Rare; free in practice.

### 2.8 Collision detection

**Shapes**

| Thing | Shape | Why |
|---|---|---|
| Characters | Vertical capsule, r 0.4 m, h 1.8 m | Smooth, cheap, no corners that snag |
| Projectiles | Sphere, swept | Cheap; sweeping prevents tunneling |
| Props | Sphere / capsule first | Boxes need rotation (2.14) |
| Terrain | Heightmap | Height under a point is one cheap lookup |
| Structures | Static boxes / capsules | Primitives, never render meshes |

**Missing:** collision shapes are not render meshes. In Blender, model simplified collision
primitives (e.g. objects named `COL_*`); export only those for the server. The server never loads
render meshes or textures.

**Broadphase** (who might touch)

- Hashed 2D grid on X/Y (the floor plane; Z is up), 2 m cells; each body checks its 3×3 neighbor cells. Characters rarely
  stack vertically, so 2D is enough to start.
- Measured candidate pairs → real contacts: typical **1 385 → 113**; brawl (264 characters packed in a
  ~7 m radius) **9 554 → 742**.
- Bodies can't overlap much, so even the worst brawl caps density at ~7–8 characters per cell.
  That is why N² never happens.

**Collision layers and masks** (Claude's proposal, accepted by Sergio on 2026-12-04)

Each collider is on one layer and has a mask of the layers it collides with. A pair is tested only
if each one's layer is in the other's mask, so the rule is symmetric by construction. **World**
(the static walls) is in every mask, and nothing can take it out. The matrix gives the default
masks:

| | Character | NPC | Projectile | Prop | World | Volume |
|---|---|---|---|---|---|---|
| Character | filter | yes | filter | yes | yes | overlap |
| NPC | | yes | filter | yes | yes | overlap |
| Projectile | | | no | yes | yes | no |
| Prop | | | | yes | yes | overlap |

"filter" = passes the layers, then goes through the pair filter (ghost, immunity, friendly fire).
"overlap" = detected, no push: a collider with its zone switch on.

**Pair filter** (ghost and immunity)

- Up to 1024 players per instance (Sergio, 2026-12-04): each player keeps a 1024-bit set
  (16 `uint64`, 128 B) of "players I don't collide with". Check = one word, one bit. Symmetric: set
  both sets. A full instance: 1024 × 128 B = 128 KB.
- Expiry ticks: relations are few (one per killer and assist of a recent kill), so they live in a
  short list sorted by expiry tick, not in a 1024 × 1024 table (8 MB).
- Projectiles carry their owner id; the filter checks the owner's relation to the target.
- Cost (measured, with 64-bit masks): **1.2 ns** with the bitmask vs **13 ns** with a Go map. A
  1024-bit set adds one index to find the word: est. the same.

**Narrowphase** (do they really touch) — measured

| Test | Cost |
|---|---|
| sphere–sphere | 2.5 ns |
| capsule–capsule (segment–segment distance) | 75 ns, 0.03 mm max error vs float64 |
| ray–sphere | 15 ns |
| capsule–box | est. 100–200 ns |

**Missing:** cheap early-outs before expensive tests. Measured: projectiles inside a brawl went from
12 989 capsule tests to 583 with a 3 ns bounding-box check, and the brawl tick from 1.7 ms to 1.2 ms.

### 2.9 Collision response (contact solver)

For each contact, in order:

1. If the bodies are approaching, apply a normal impulse
   `j = −(1 + e)·v_n / (1/m_a + 1/m_b)`, where `v_n` is relative velocity along the contact normal.
2. Friction impulse along the tangent, clamped to `μ·j`.
3. Push the bodies apart by ~80 % of the penetration, ignoring the first 1 cm ("slop") to avoid jitter.

- Repeat over all contacts N times (iterations). More iterations = less jitter in crowds, more cost.
  Measured brawl: 4 iterations 1.7 ms, 8 iterations 2.5 ms.
- **Skip:** gameplay that depends on stable stacks of boxes. Stacking is the hardest thing in rigid-body
  physics and eats iterations.

Cost (measured): **~255 ns per contact per iteration** (170 ns with fast sqrt). In a brawl the solver is
about half of the tick.

**How it is built** (plan step 4, `space.go`, `broad.go`, `narrow.go`, `solver.go`, `sweep.go`):

- Contacts are found before moving, for pairs that touch or will touch within the tick at their
  speeds ("speculative" contacts). For those still apart, the solver lets them close exactly their
  gap and no more, so a fast body can't pass through another.
- Each contact changes the two speeds along its normal by exactly what it needs, split by inverse
  mass (`split`): momentum is kept, and dividing then multiplying the impulse doesn't lose a raw
  unit per tick to rounding (that made bodies creep into what they pushed). The impulse is still
  accumulated per contact, never below zero, for the "only push, never pull" rule and for damage.
- Overlap left after the move is pushed out by position only (no velocity, so no energy added),
  80 % of what is beyond the 1 cm slop per tick, and swept against the walls.
- Settings for the game: `physicsConfig` in `sim/move.go` (gravity 714 raw per tick², 40 m/s cap,
  4 iterations, 1 cm slop, 80 % correction, 2 m grid).

### 2.10 Attacks: beams and projectiles

- **Beam = raycast.** Walk the grid cells along the ray in order (DDA, "Amanatides & Woo"; 2D over the
  X/Y grid, checking each body's height), test the bodies in each cell, stop at the first hit. Visiting
  cells in order is what implements "hit the first entity found", and it lets you stop early.
- **Sniper (500 m):** the ray crosses about 250 cells of 2 m: cheap. Its precision comes from
  section 0: `uint32` angles and Q30 directions.
- **Projectile = moving sphere.** Each tick, sweep the segment from previous to new position against
  nearby capsules. The first hit along the segment wins and the projectile ends.
- **Missing: tunneling.** Anything that moves more than its radius per tick can pass through thin
  things. A 0.4 m capsule tunnels above 12 m/s at 30 Hz. Knockback launches can exceed that: sweep fast
  characters too, or keep the external cap low.

Cost (measured): 75 ns per (projectile, nearby capsule) test after a 3 ns early-out. Brawl: 583 tests ≈ 45 µs.

### 2.11 Impact damage

Proposal:

```
Δv_i     = J / m_i                         change of velocity body i suffers in the impact
damage_i = k × max(0, Δv_i − Δv_safe)²
```

- **Why Δv and not speed:** both bodies receive the same impulse `J` (Newton's third law), but the
  lighter one changes velocity more, so it gets hurt more. A wall has infinite mass: hitting it at
  speed `v` with `e ≈ 0` gives `Δv ≈ v`.
- Only the normal component counts: glancing hits barely hurt.
- **Fall damage is the same formula** against the ground. A fall from h meters lands at `√(2gh)`.
  With `Δv_safe = 8 m/s`: safe up to 3.3 m; a 10 m fall lands at 14 m/s → damage.
- **Wall slam:** knockback into a wall gives a large `J` → damage. Positioning becomes a weapon.
- Resting contact never hurts: gravity adds 0.33 m/s per tick, far below `Δv_safe`.
- Accumulate `J` per contact over the solver iterations; compute damage once per contact per tick.
- Ghost pairs never collide → no damage. Immune pairs collide, but the immune side takes 0.
- **Missing: kill attribution.** If A knocks B into a wall and the wall kills B, who is the killer for
  the ghost rule? Proposal: the last player who damaged or knocked back B in the last 5 s.

Cost (est.): ~5 ns per contact, reusing the solver's impulse. Free.

### 2.12 Character controller

Most of the "feel" of the game lives here.

- Characters are **dynamic bodies** (mass, velocity, impulses) with **rotation locked**. Facing (yaw)
  and aim (pitch) are inputs, not physics: `uint32` angles (`../COORDINATES.md`).
- Movement: accelerate toward the input's target velocity with a max ground acceleration; reduced
  acceleration in the air (air control).
- **Grounded check:** ground within ~5 cm below, with slope ≤ max walkable (e.g. 45°).
- **Steps:** climb ledges up to ~0.3 m without jumping.
- **Ground snapping:** stick to the ground walking downhill, or characters "fly" off slopes.
- **Jump: committed** (Sergio, 2026-12-10). A speed upward, only when grounded, on top of the
  speed the body already has. From then until it lands the player has no control: no air
  control, the body does not turn, and only physics moves it (gravity, walls, hits). A jump is a
  bet: jump over a ground attack and a skillshot can't be dodged. Jumps are slightly
  unpredictable: a die, worked out from the tick and the entity (so still deterministic), bends
  each jump's height and tilts it a little; its spread is a stat per prefab (the kind of
  character), and a jump skill will narrow it later, through the effects core. In the air the
  aim turns at most a set angle from the body, a stat per prefab (30° to 90°; an owl 180°), and on
  landing the body faces halfway between the aim and itself. No coyote time and no apex tricks:
  they are the "every game" jump Sergio wants to avoid. **A fall is committed too** (Sergio,
  2026-12-11, known bug 3): a body that walks off a ledge, or is pushed off, has no control and
  the same limit on its aim until it lands; moves in the air may come later, as abilities. (Claude
  had read on 2026-12-10 that a fall kept its air control, since Sergio spoke of jumping.) A body
  that gravity doesn't pull never falls, so it walks wherever it is, as on the ground.
- **The height is exact on the engine's steps.** The textbook `v0 = √(2gh)` assumes smooth time;
  the engine steps (speed first, then position: semi-implicit Euler), and from `v0` it climbs only
  `v0²/2g − v0/2`: 10 cm short on a 1.2 m jump that takes 0.4 s at 30 ticks per second. Rather
  than change how every body moves, `JumpSpeed` (`jump.go`) searches for the smallest speed whose
  climb, tick by tick, reaches the height (about 20 tries, only when someone jumps). Claude
  first wrote "gravity integrated exactly (½·g·t²)" here; adding that term to every body would
  have made bodies resting on bodies hover a few millimetres, so it changed on writing the code.

  How it is built (plan step 12, 2026-12-10, Claude): `physics/jump.go` (the speed),
  `sim/jump.go` (the die, the aim within its limit, the landing turn) and `sim/move.go` (steer:
  Space, read once per press through the input buffer; no legs and no turning while `Airborne`,
  which a jump sets, and since 2026-12-11 also the end of any step that leaves a falling body with
  nothing under it). The aim's limit is worked out from what the player sent, never written over it
  (2026-12-11, known bug 1: a phone that never sent its direction again walked askew after landing).
  The prefab's stats: `jumpHeight` (1 m), `jumpSpread` (0.05), `jumpTilt` (5°) and `airAim` (60°),
  Claude's defaults.
- **The landing: two styles, to test** (2026-12-11, known bug 21 in exodustWeb's `KNOWN_BUGS.md`).
  A press of Space made just before landing waited in the input buffer and fired on the landing
  tick, and a jump leaves with the speed the body has: the ground never got a tick to slow it,
  nor the legs to turn it, so chained jumps kept the first one's speed. Sergio asked for both
  fixes, to switch between them per prefab (`landing`) and from exodustWeb's Options:
  - **Classic** (Claude's proposal): after landing the body stands `landingTime` on the ground
    (0.1 s: 3 ticks), its legs and the ground at work, before a waiting press jumps.
  - **Dynamic** (Sergio's): it jumps at once, but first gets, in one go, what its legs and the
    ground would have done in `landingGrip` (0.2 s: 6 ticks), less the ticks it already stood
    since landing: `Walk` run that many times. A throw against the keys is damped over a few
    land-jumps, legs that don't ignore physics. Holding the brace key (Ctrl or C; Ctrl will be
    crouching) on the ground plants the feet: no walking or jumping, and the ground takes
    `braceDecel` (60 m/s², 2 m/s a tick); snapshots say "braking" (state 2) while it still slides,
    and the browser marks the floor. Sergio's idea is that bracing costs some
    health; that waits for health (the effects core).
  - `jumpBuffer` (0.2 s), how long a press of Space waits, is a stat per prefab too; it was the
    input buffer's 6 ticks. Times round to the nearest tick. The numbers are Claude's defaults.
- Rejected alternative: kinematic "move and slide" controllers (common in shooters). They make
  mass-based pushing, knockback and impact damage much harder, which are core here.

Cost (est.): ground query against the heightmap 10–20 ns per character; steps and slopes add tests
against static boxes.

**How it is built** (plan step 5, `controller.go`; `sim/move.go` uses it):

- `Walk` changes only the speed across the floor, once per tick. The legs add speed along the
  way the player asks, at most `Accel` per tick and never past `Speed` (the input cap). They never
  take speed away, so asking to walk can't cancel a push or a knockback.
- The ground takes speed away, `Decel` per tick: all of it when the player asks for nothing, and
  otherwise the part they don't ask for (sideways, or beyond `Speed`). In the air nothing is taken
  away, and the legs push with `AirControl` (30 %) of `Accel`: the engine still offers it, but
  since 2026-12-11 the game never walks a body in the air (every fall is committed, 2.12), so the
  prefab's air control is unused.
- Grounded: a contact that pushed the body up at least as steeply as 45° in the last step
  (a hit on the ground, or a body underneath). Steps, slopes and snapping come with M8.
- The way to walk is where the player looks (the yaw, sent by the browser) plus a fixed turn per
  key (forward 0°, right 90°, back 180°, left 270°, the diagonals between), so no arctangent is
  needed. On the ground the body turns to face the yaw itself, keys or not, at most `TurnRate` per
  tick, so the camera stays behind it and A and D walk sideways (since 2026-12-11, known bug 4,
  Claude's reading to confirm; until then it turned to face where it walked). A phone sends the way
  its stick points as the yaw, so there it still faces where it walks.
- Characters (Claude's defaults): 2 m/s, full speed in 4 ticks, stopped in 3, 30 % air control
  (unused since 2026-12-11), turning 720° per second. A 20 m/s knockback takes about a second to
  wear down.

### 2.13 Static world

- Terrain as a heightmap; structures as static boxes and capsules with `1/m = 0`.
- A separate static grid built once at load; the dynamic grid is rebuilt every tick.
- Pipeline: Blender collision primitives → export → loader. Render assets never reach the server.
- Walls are hybrid (decision A: Claude's recommendation, chosen by Sergio on 2026-12-04): grid walls
  come from the map's floor and carry a wall type; special walls (doors, destructible, one-way) are
  entities; the world edge is not a wall but a rule of the instance in `sim` that nothing can switch
  off (`../ARCHITECTURE.md` section 7).
- Since 2026-12-15 the static world is the built map's solids (`../MAPS.md`, "The built map":
  Sergio's decision that the map editor's grid stays in the editor, and his choice of convex
  solids first): floors, walls, cliffs and wall runs, each a box square to the axes or a hull, a
  convex shape at any angle given by its corners and faces (`solid.go`). `physics` reaches them
  through the `StaticWorld` interface (`../ARCHITECTURE.md` section 9); sim keeps them, with the
  pieces' boxes, in an index of 4 m cells. Until that day it was the map's grid walls, kept per
  5 m cell, and a height for the ground under each point.
- The map's edges have no end (Sergio, 2026-12-11, known bug 2): they reach from below the world
  edge's floor to above its ceiling, so nothing jumps, climbs or is pushed over them. Until then
  they were 0.5 m high, and the 1 m jump cleared them. A raised floor is a slab whose sides are
  cliffs, and a wall run a 5 cm box rising its height above the higher floor beside it, or endless
  (map documents version 3, the layered grid of 2026-12-11).
- Hulls, and the sweep along the step (`sweep.go`, `slideHull`): whether a body's box touches a
  hull is told by the separating axis test, along the box's three axes, the hull's faces and the
  crosses of its edges with the axes, all worked out when the map loads. Near a hull a body moves
  straight along its step to the first face, loses the part of what is left that goes into it, and
  slides on, up to 4 faces a step, as the characters of Quake and Unreal do. Faces square to the
  axes stay exact; a body stops 8 raw units (0.12 mm) short of the others, so rounding never sinks
  it into one, and what is left of its step after one points that much away. Wherever only boxes
  are near, the sweep along the axes below does the job, as before. Since 2026-12-15 the map's
  half cells are hulls (their triangles of floor and the walls along their cuts, `../MAPS.md` step
  4); next, ramps, with slopes and steps (M8).
- Walls stop bodies by an exact sweep, axis by axis, of each body's square footprint (its
  `Bounds`): no speed tunnels through a wall, and bodies slide across the joints between wall
  pieces without catching. Against walls a capsule is square, so it stops flush at an outside
  corner instead of rounding it (Claude's option A, chosen by Sergio on 2026-12-04; the other
  option, round capsules against walls too, brings "ghost" bumps at those joints).
- The floor was a flat plane at z = 0 under the floor cells, with no seams for bodies to trip on;
  empty cells had none, and what fell in was brought back by the world edge rule (Claude's option
  A, chosen by Sergio on 2026-12-04). Since 2026-12-15 floors are solids, slabs the map's builder
  merges from cells of one level: slabs that only touch leave no seam to trip on either, by the
  same exact sweep. Slopes and steps come with M8.
- Entities that don't move (props, like the garden chair) are Static bodies, not part of the
  static world: they collide by contacts, like everything else that is an entity.

### 2.14 Rotation (deferred on purpose)

- Full rigid bodies need orientation (quaternion), angular velocity, torque, inertia tensor, and
  contacts with angular terms. **Est.** 3–5× more cost per contact and narrowphase, and that is where
  most stability bugs live.
- Characters never need it. Props stay spheres/capsules until a mechanic truly needs tumbling boxes.
- The client can fake rotation visually (a rolling barrel) without the server simulating it.

### 2.15 Volumes and triggers

- Non-solid zones detected by overlap: drag (foliage, mud, water), damage zones, future wind shelters.
- **Buoyancy** (optional): `F = ρ_water · V_submerged · g`; for a capsule, approximate the submerged
  volume from the depth.

### 2.16 Sleeping

- Bodies at rest for N ticks stop being integrated until something touches them. Saves CPU on props;
  characters rarely sleep. Do it in the performance pass.
- Static and sleeping bodies are stored apart from the awake ones, so a tick never visits them. That
  is the real saving: a gravity switch and a gravity of 0 cost the same, about 1 ns per body.

---

## 3. Excluded

| Item | Why |
|---|---|
| Atmospheric pressure | Your call; no gameplay effect |
| Temperature | Your call |
| Wind turbulence | Your call; future wind = zones + cone shelters |
| Per-branch / per-leaf drag | A volume with a coefficient gives the same gameplay |
| Cloth, hair, particles, debris, ragdolls, destruction fragments | **Cosmetic → client only.** Not authoritative, not deterministic, zero server cost |
| Fluids, soft bodies | Orders of magnitude more cost than the game needs |
| Mesh–mesh collision for moving objects | Use primitives |
| Stable stacking | Solver hell; design around it |
| Real air drag on characters | The external speed cap does the job |
| Real friction for walking | Tuned acceleration feels better |
| Floats in simulation state | Breaks determinism (only exception: the sqrt guess in section 0) |

Rule of thumb: **if it doesn't change who wins, who gets hit or where someone ends up, it runs only on the client.**

---

## 4. Cost model

### Scenario per instance

264 characters (64 players + 200 NPCs), 50 props, 300 projectiles in flight, 10 beams per tick, 30 Hz.
Measured before the cap became 1024 players (2026-12-04); see "With 1024 players" below.

### Full tick (measured)

| Scenario | 4 solver iterations | + projectile early-out | + fast sqrt |
|---|---|---|---|
| Typical: 12 groups spread over 400 × 400 m | 0.15 ms | — | 0.11 ms |
| Brawl: all 264 packed, 200 projectiles inside | 1.70 ms | 1.18 ms | 0.91 ms |
| Brawl, 8 solver iterations | 2.50 ms | — | — |

The budget is 33.3 ms per tick. The worst brawl uses **3–8 % of one core**.
Physics is not the bottleneck at this scale.

What would break the budget: full rotation on many props, mesh colliders, 20+ solver iterations,
projectiles without early-outs (+45 % measured), and N² loops instead of the grid.

**With 1024 players (est.):** about 1 200 characters, 4 to 5 times the scenario above. The grid keeps
the cost about linear in bodies and contacts: a full instance spread out ≈ 0.7 ms; four 264-character
brawls at once ≈ 7 ms, about 20 % of the budget. Measure it in M10.

### Micro-costs (measured)

| Operation | ns |
|---|---|
| `Mul` Q16 | 3.3 |
| `Div` Q16 | 10 |
| `isqrt` Newton / float guess | 56 / 3 |
| normalize (Newton) | 85 |
| integrate one body | 4 (≈100 when over the speed cap) |
| sphere–sphere | 2.5 |
| capsule–capsule | 75 |
| ray–sphere | 15 |
| contact resolve (normal + friction + correction) | 255 (170 with fast sqrt) |
| ghost check: bitmask / Go map | 1.2 / 13 |
| sin/cos table lookup (plain; interpolation adds one multiply, est. +3) | 0.8 |

### The cost that will hit first: bandwidth

Not physics, but driven by the same entity counts:

- Naive JSON snapshots: 614 entities × ~50 B ≈ 30 KB, × 30 Hz × 64 players ≈ **59 MB/s** (~470 Mbit/s).
  Impossible on a cheap VPS.
- With interest management (only ~80 relevant entities per player), binary quantized (~12 B/entity)
  and a 20 Hz send rate: ≈ 19 KB/s per player, **≈ 1.2 MB/s per full 64-player instance** (~10 Mbit/s),
  ≈ 3 TB/month if full 24/7.
- With 1024 players, the same scheme gives **≈ 20 MB/s per full instance** (~160 Mbit/s), ≈ 50 TB/month
  if full 24/7. Delta snapshots cut it further. That is why plan step 9 (interest management, deltas,
  binary) comes before any test with many players (decision F, 2026-12-04).
- Cheap plans include ~0.5–1 TB/month (DigitalOcean basic) or 20 TB (Hetzner EU). Bandwidth is a real
  line item. Details belong in `Shared/protocol`.

---

## 5. Open questions

- Kill attribution for environment kills (wall slam, fall after knockback): last attacker within 5 s?
- Do body collisions and slams between **allies** deal impact damage?
- Do ghosts block third-party projectiles? (also in `GameDesign/core-combat.md`)
- Do NPC kills create ghost relations, or only PvP kills?
- The killer's projectiles vs the victim (ghost pair): pass through, or blocked with no damage?
- Max players per instance: **decided** by Sergio on 2026-12-04: up to 1024. The ghost filter uses
  1024-bit sets (2.8).
- Character mass range: sets how strong knockback differences feel.
