# physics (Isaac)

> **Authorship** (the first author confirmed by Sergio on 2026-12-05)
> - Original text and rules: Claude, 2026-10-08, in a session that is no longer on Sergio's machine;
>   the rules were Claude's proposals, accepted by Sergio. The name Isaac: Sergio, 2026-10-09.
> - Edited by Claude on 2026-12-04 (plan step 1), applying the decisions of that day: the name
>   (folder and package `physics`, "Isaac" as the engine's name: decision D, Claude's
>   recommendation, chosen by Sergio; the folder was `Isaac/` until then); Claude writes the engine
>   (Sergio's decision); the number formats, the `StaticWorld` hook and the layers in the pipeline
>   (Claude's proposals, accepted by Sergio).
> - "Files" written by Claude on 2026-12-04 with the code: M0 (plan step 2), the contract (plan
>   step 3), and M1, M3 and M5 (plan step 4). Walls swept by the square footprint and the flat
>   floor: Sergio's choices of option A that day, on Claude's options.
> - The `StaticWorld` line updated by Claude on 2026-12-06: the map's pieces (Sergio's choice to
>   bake them, that day). Physics itself did not change.
> - Updated by Claude on 2026-12-15 with the built map (`../MAPS.md`: Sergio's decision that the
>   map editor's grid stays in the editor, and his choice of convex solids first): `solid.go`,
>   the static world as solids, and the two sweeps.

Isaac is the game server's physics engine: generic, deterministic 3D physics. **It knows nothing
about Exodust**: no players, no damage, no ghosts. It could be reused in another game or published
as-is. Claude writes it. Written so far (none of it run yet): M0, the math library (plan step 2);
M1, motion; M3, collisions; and M5, collision rules (plan step 4); M4, the character controller
(plan step 5).

Rules:
- Imports only the standard library. Never `sim`, `cmd/`, network or DB.
- Fixed-point integers, rounding toward zero: Q48.16 for positions and most values, Q30 for unit
  directions, `uint32` for angles. No floats in state.
- Deterministic: same bodies and same inputs give the same result on any machine. No Go map is
  walked: the broadphase grid is a sorted list.

Files:
- `fixed.go`, `unit.go`, `sqrt.go`, `vec.go`, `angle.go`: M0. `Fixed` (Q48.16), `Unit` (Q30),
  `Isqrt`, `Vec3` and `Dir3`, `Angle` (`uint32`, a full turn = 2³²) with `Sin`, `Cos`,
  `HeadingDir` and `AimDir` from a sine table built at start-up with integers only.
- `box.go`, `shape.go`: `Box`, and `Shape` (a standing capsule or a box) with its `Bounds`.
- `body.go`: the contract with the game: `Body` (static, kinematic or dynamic), `Config`,
  `StaticWorld` (the map's solids), `Contact`, `PairFilter`.
- `solid.go`: `Solid`, a convex piece of the static world: a box, or a hull at any angle with the
  directions the separating axis test needs, worked out once (since 2026-12-15).
- `space.go`: `Space.Step`, the five steps of a tick, and the position correction.
- `controller.go`: M4, the character controller: `Walker` and `Walk`, how legs change a body's
  speed across the floor without cancelling pushes.
- `broad.go`: the broadphase grid. `narrow.go`: how two shapes face each other (capsule–capsule,
  capsule–box, box–box). `solver.go`: contacts and impulses. `sweep.go`: bodies against the static
  world, along the axes where only boxes are near, else along the step, sliding along faces.
- `*_test.go`: the milestones' "done when" (damping decays both signs to 0, `Isqrt` exact on 2
  million values, a 500 m shot within 0.1 mm, a 10 m drop in 43 ticks, the heavier pushes the
  lighter, a crowd of 264 at rest doesn't jitter, layers and the pair filter), plus the rest.

Hooks the game provides (`sim/move.go` today):
- `StaticWorld` — the map's solids (floors and walls alike, since 2026-12-15), and since
  2026-12-06 its pieces' boxes. `sim` implements it (`sim/pieces.go`: the built map's solids and
  the pieces' boxes, in an index of 4 m cells).
- `PairFilter(a, b) bool` — whether two bodies may collide, once their layers agree; symmetric.
  `sim` passes none yet; the ghost rule and immunity go there.
- The contacts each step returns — `sim` will turn impulses into damage (M7).

A step (`Space.Step`):
1. Forces: gravity (each body's scale of it), damping, the speed cap
2. Broadphase (a 2 m grid on X/Y), then layers and masks and the pair filter → pairs
3. Narrowphase → contacts, including those about to touch; the solver's impulses, split by mass
4. The move: dynamic bodies swept against the static world's solids
5. Position correction for what still overlaps
6. Later: swept projectiles and raycasts, first hit (M6)

Spec, measured costs and milestones: `PHYSICS.md`. How it fits with `sim`:
`../ARCHITECTURE.md`, section 9.
