# sim

> **Authorship** (marked by Claude on 2026-12-04; "Alguien" = not known yet, to ask Sergio)
> - Original text (rules, what sim owns, order per tick): Alguien.
> - "Today, before `physics` exists": Claude, 2026-11-26 to 2026-12-03. The choices in it are
>   Claude's unless marked: one chair per account and auto-reconnect window (Sergio), grid maps from
>   the editor (Sergio), stopgap movement and collisions (Claude, to be replaced by Isaac).

The game as a pure function: `Tick(level, state, inputs) -> state`.

Rules:
- Imports only the standard library and `physics`. Never network, DB or `cmd/`.
- Fixed-point integer math. No floats in simulation state.
- Deterministic: no randomness without a seed in state, no time.Now(), no unsorted map iteration.
- ECS: entity = id, component = flat data, system = function.

Owns everything that is Exodust-specific:
- Input → movement intent, skills, attacks.
- Ghost and immunity rules, given to `physics` as its pair filter.
- Impact damage, computed from the contacts and impulses `physics` reports.
- Kill attribution, health, death, respawn.

Order per tick:
1. Apply inputs (movement intent, skill casts)
2. `physics.Step` (integrate, collide, resolve, sweep projectiles, raycasts)
3. Read contacts and hits → damage, deaths, ghost relations

Today, before `physics` exists:
- One chair per player. Inputs: `Join`, `Leave`, `Hold` (keys held now + keys pressed since
  the last tick).
- Disconnecting (`Leave`) does not remove the chair: it stays still and vulnerable for
  `ReconnectTicks` (60 s). A `Join` in time takes it back where it is; after that it is removed.
  Only in memory: restarting the server still loses everything (persistence = exodustWeb, later).
- `buffer.go`: a press waits up to `BufferTicks` (200 ms) for an action to use it, once.
  Held = state (walk, block); press = event (attack, jump). Nothing uses presses yet.
- `move.go`: held arrows → 2 m/s, no acceleration; rectangle (AABB) walls, axis by axis, so
  chairs slide along walls. Swept (continuous): each axis looks ahead for the nearest wall, so no
  speed tunnels through one. Chairs pass through each other: whether players collide is the
  ghost rule's call (physics M5).
- `world.go`: the `Level`, built by `NewLevel(LevelConfig{...})` from a grid of rows (`"#"` floor,
  `"."` empty) made in exodustWeb's map editor; up to 1 km per side. `NoCollisions` makes chairs
  pass through walls, stopped only by the edge of the grid. Walls and spawn points are derived from the
  grid, and walls are kept per cell so `wallsNear` (the broadphase) only looks at the cells around
  a chair. `DefaultLevel` is the Tetris Z, for when there is no map. Plus the chair's size.
  The level is static: it lives outside `State`, and `Tick` only reads it.
- `fixed.go`: only the fixed-point helpers the chair needs. The real math library is physics M0.
