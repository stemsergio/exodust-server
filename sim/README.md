# sim

> **Authorship** (first marked by Claude on 2026-12-04; the first author confirmed by Sergio on
> 2026-12-05)
> - Original text (the rules, what sim owns): Claude, 2026-10-08, in a session that is no longer on
>   Sergio's machine; the rules were Claude's proposals, accepted by Sergio.
> - Rewritten by Claude on 2026-12-04 (plan step 3), when the chairs became entities: "Files" and
>   "Today". The choices behind them: entities, prefabs, one array per component, the tick in place
>   with phases, brains outside the tick, prefabs built into Go until step 6 (Sergio, on Claude's
>   options, 2026-12-03 and 04); one Character per account and the 60 s reconnect window (Sergio);
>   grid maps from the editor (Sergio); ids with generations, and the garden chair standing in the
>   last floor cell (Claude's defaults, listed in `../ARCHITECTURE.md` section 13).
> - Updated by Claude on 2026-12-04 (plan step 4): "Files" and "Today", for physics M1, M3 and M5
>   and the world edge. Walls swept and the flat floor: Sergio chose option A both times.
> - Updated by Claude on 2026-12-05 (plan step 5): the character controller, keys relative to
>   where the player looks, and facing where you walk (Sergio's controls of 2026-12-02).
> - Updated by Claude on 2026-12-05 (plan step 6): `spec.go`, design data from exodustWeb, and the
>   collisions switch gone (both in the plan Sergio accepted); the players' prefab named
>   `character`, design numbers as whole thousandths, boxes turned by quarter turns and the limits
>   in `spec.go` (Claude's defaults, listed in `../ARCHITECTURE.md` section 13).
> - Updated by Claude on 2026-12-05 (plan step 7): brains' inputs addressed to the entity they
>   drive (Sergio's choice that day, on Claude's options), `View` and `PlacedEntity`.
> - Updated by Claude on 2026-12-06: `pieces.go`, the map's pieces baked into the static world
>   (Sergio's choices that day, on Claude's options: baked, and a piece is a kind of prefab); their
>   limits are Claude's defaults (`../ARCHITECTURE.md` section 13).
> - Updated by Claude on 2026-12-11, writing the fixes of exodustWeb's known bugs: "Today"'s
>   movement and walls. Endless walls and committed falls are Sergio's decisions; facing where the
>   player looks is Claude's reading of Sergio's bug 4, to confirm. Later that day: `world.go`'s
>   levels and wall runs and the new `areas.go` (map documents version 3, the layered grid Sergio
>   chose that day on Claude's options in `../MAPS.md`); `jump.go`, missing from "Files" since
>   2026-12-10; and the landing styles in "Today" (known bug 21: Sergio asked for both, Classic,
>   Claude's, and Dynamic, his, to test).
> - Updated by Claude on 2026-12-15, with the built map (`../MAPS.md`: Sergio's decision that the
>   map editor's grid stays in the editor, and his choice of convex solids first): `world.go`,
>   `pieces.go`, `spec.go` and the test grids of `grid_test.go`, in "Files" and "Today".

The game: entities made from prefabs, their components, and the systems that run on them one
tick at a time. `Tick(content, state, inputs)` changes the state in place. The design is in
`../ARCHITECTURE.md`.

Rules:
- Imports only the standard library and `physics`. Never network, DB or `cmd/`.
- Fixed-point integer math, from `physics`. No floats in simulation state.
- Deterministic: no randomness without a seed in state, no time.Now(), no unsorted map iteration.
- ECS: entity = id, component = flat data in its own array, system = function.

Owns everything that is Exodust-specific:
- Input → movement intent, skills, attacks.
- Ghost and immunity rules, given to `physics` as its pair filter.
- Impact damage, computed from the contacts and impulses `physics` reports.
- Kill attribution, health, death, respawn.

Files:
- `sim.go`: `Tick` and its phases (1 inputs → Control, 2 intent → velocity, 3 physics, 4 contacts →
  rules, 5 world rules, 6 life cycle); the inputs `Join`, `Leave`, `Hold`. A player's `Hold` names
  the player; a brain's names the entity it drives (`Input.Entity`), and is refused for anything a
  player drives.
- `entity.go`: the `State`: one array per component, slots with generations (`EntityID`), `spawn`,
  `despawn`, `Clone`, and what the server may read (`AppendVisible`, `View`, `HasPlayer`,
  `Players`). `PlacedEntity(i)` is the id `NewState` gives the map's i-th placed entity: the
  server hands it to that entity's brain.
- `components.go`: `Transform`, `Body`, `Collider` (with its layer and mask), `Control`, `Visual`,
  `Mover`; the layers' names in design data.
- `prefab.go`: `Prefab`, `Content` (the level, the prefabs, the prefab players spawn as, the spawn
  points, the placed entities and what each changes of its prefab, the pieces, and the static
  world), and the built-in content (`DefaultContent`: the Z, the two first prefabs and a garden
  chair).
- `pieces.go`: the map's pieces, static props baked into the static world (`staticWorld`: the
  level's solids that collide plus the pieces' boxes, indexed by cells of 4 m of its own). It is
  the `physics.StaticWorld`. Which prefabs can be pieces (`canBePiece`). `Content.Over`: whether
  a body could stand over a point, for brains.
- `spec.go`: design data as exodustWeb makes it (`PrefabSpec`, `SpawnSpec`, `PlacementSpec`,
  `ContentSpec`, in whole thousandths: mm, g, thousandths of a degree) and `NewContent`, which
  checks it against sim's own limits and turns it into a `Content`; `facing`, which turns a box
  collider to face its entity's heading.
- `move.go`: phases 2 and 3: held keys and yaw → the way to walk → `physics.Walk` (the character
  controller), and the heading turned toward the yaw; then every body → `physics.Space.Step` →
  positions and velocities back, who stands on something, and who is in the air;
  `physicsConfig`, the engine's settings for the game.
- `rules.go`: phase 5, the world rules: today the world edge.
- `world.go`: the `Level`, the map as built (since 2026-12-15): its bounds and its solids, boxes or
  hulls, each colliding, drawn (a look), or both, checked (a hull must close a convex solid with
  volume); `DefaultLevel`, the built Z. It knows no cells: exodustWeb's builder does
  (`../MAPS.md`, "The built map").
- `grid_test.go`: tests only. A test's grid built the way exodustWeb's builder builds one, cell by
  cell, so that the tests written on grids keep them.
- `areas.go`: the map's areas (version 3): checked and kept in the `Content`; nothing uses them yet.
- `jump.go`: the committed jump (plan step 12): its die, and the aim kept within its limit in the
  air. The landing that leads to the next jump is `steer`'s, in `move.go`.
- `events.go` (since 2026-12-28, plan step 22): phase 4's events: who entered and left each
  area and zone entity (membership kept in the state, known bug 9's first option), and who
  interacted with what (E); the server reads `State.Events` after each tick.
- `scripts.go` (since 2026-12-28): scripts, world rules from data on areas, placed entities and
  prefabs ("when, who, do"): a travel to this map (a teleport) or to another (EventTravel).
- `buffer.go`: the input buffer (`takePress`; `takePressWithin`, for the jump's buffer of its
  prefab).

Today (plan step 6, 2026-12-05; none of it run yet):
- Prefabs and maps come from exodustWeb's game maker as design data, which `NewContent` checks:
  prefabs by name, players as the one called `character` (it must have a Control), at least one
  spawn point (the builder puts one in the middle of every floor cell of a map without any),
  spawn points and placed entities inside the map's bounds, each entity able to switch its
  prefab's `visible`, `active` and `gravity`; every height as the built map gives it (since
  2026-12-15). A box collider turns by the quarter turn nearest to its entity's heading: physics
  boxes never turn.
- Built in, for when exodustWeb has no map (`DefaultContent`): `character`, a 60 kg dynamic
  capsule drawn with keshin-chibi, and `garden-chair`, a static prop standing in the middle of the
  Z's last floor cell. exodustWeb seeds the same two.
- One Character per player. Disconnecting (`Leave`) does not remove it: it stays still and
  vulnerable for `ReconnectTicks` (60 s). A `Join` in time takes it back where it is; after that it
  is removed. Only in memory: restarting the server still loses everything (persistence =
  exodustWeb, later).
- Movement: forward, back, left and right are relative to where the player looks (their yaw).
  The character controller (`Mover` + `physics.Walk`) gets a Character to 2 m/s in 4 ticks and
  stops it in 3; it never cancels a push. On the ground Characters turn to face where their player
  looks, 720° per second, keys or not (since 2026-12-11; until then they faced where they walked).
  In the air, jumping or falling, they have no control until they land (`Mover.Airborne`; falls
  since 2026-12-11). Gravity holds them on the floor, a solid like the walls (since 2026-12-15);
  walls stop them by an exact sweep, and they block each other and the chair, pushing by mass.
- Landing (since 2026-12-11, known bug 21; not run yet): two styles per prefab, for Sergio to
  test. Classic stands a moment on the ground before the next jump; Dynamic jumps at once after a
  burst of what the legs and the ground would have done, and braces on `KeyBrace` (feet planted,
  braking hard, `Mover.Braking` while it still slides). How long a press of Space
  waits is the prefab's (`Jump.Buffer`).
- The map's walls have no end (since 2026-12-11): nothing that collides leaves the map. The world
  edge still brings a Character that is outside it (or 10 m under the floor) back to a spawn
  point, and removes anything else.
- Solid walls always block: the per-map collisions switch went away in step 6.
- NPCs (step 7) are placed entities with a Control that no player drives: brains in the server
  (`../cmd/server/brains.go`) send them the same `Hold` inputs players send, addressed to the
  entity. sim cannot run a brain, and doesn't need to know one is there.
- Layers and masks work; the pair filter is empty until the ghost rule. `Life` comes with damage.
- Pieces (2026-12-06; not run yet): a map's static props, prefabs that can't change (no Control or
  Mover, static, boxes on the world layer). Their boxes join the walls in the static world when
  the content is built; they are never entities, and cost nothing per tick. A piece faces a
  quarter turn; its collider may be several boxes (from its model, by exodustWeb).
