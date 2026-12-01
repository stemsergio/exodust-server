# sim

The game as a pure function: `Tick(state, inputs) -> state`.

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
  chairs slide along walls. Chairs pass through each other: whether players collide is the
  ghost rule's call (physics M5).
- `world.go`: the level as a grid of 3 m cells (today the Tetris Z: `"##."`, `".##"`). Walls
  and spawn points are derived from the grid; the Blender script
  (`Assets/source/levels/tetromino-z`) builds the model from the same grid. Plus the chair's size.
- `fixed.go`: only the fixed-point helpers the chair needs. The real math library is physics M0.
