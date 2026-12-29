# cmd/server

> **Authorship**: text by Claude (2026-11-26, rewritten 2026-12-03, protocol and content updated
> 2026-12-04 in plan step 3); it replaced an earlier version by Claude (2026-10-08, in a session that
> is no longer on Sergio's machine). Design: one tab per player, one instance per map, 1024-player
> cap (Sergio); atomic latest keys, press latch, polling with ETag, per-instance loops (Claude);
> protocol v2 with version and sequence numbers (asked for by the Shared/protocol notes, Claude's
> proposal of 2026-10-08, accepted by Sergio; built by Claude, in the plan Sergio accepted);
> protocol v3 with keys relative to
> where the player looks (Sergio's controls of 2026-12-02; built by Claude, updated here 2026-12-05).
> Prefabs read with the map, in one answer whose label covers every prefab, and design numbers read
> as exact thousandths: Claude, 2026-12-05 (plan step 6, in the plan Sergio accepted; the details
> are Claude's defaults, listed in `../../ARCHITECTURE.md` section 13). Brains (plan step 7, the
> same day): one host goroutine per instance and inputs addressed by entity are Sergio's choices,
> on Claude's options; how wander and patrol walk are Claude's defaults. Network at scale (plan
> step 9, the same day): deltas against the last snapshot sent, a binary format of our own, 30
> snapshots a second and the messages in package `protocol` are Sergio's choices, on Claude's
> options; the 100 m / 110 m view and its grid are Claude's defaults. Pieces (2026-12-06): read
> with the map and listed in the welcome, encoded once per map, protocol v5: Claude, on Sergio's
> choice that day to bake them into the map. The jump (2026-12-10, plan step 12, Sergio's
> committed jump): the jump key, entity states and each prefab's aim in the air, protocol v6, by
> Claude. Protocol v7 (2026-12-11, Claude, writing the fixes of exodustWeb's known bugs 3 and 4):
> the same messages, with state 1 meaning airborne and the yaw being what the body faces. Map
> documents version 3 and protocol v8 (later that day, Claude, on the layered grid Sergio chose in
> `../../MAPS.md`): levels, wall runs and areas read, and levels and walls in the welcome.
> Protocol v9 (the same day, Claude, for the landing styles Sergio asked to test, known bug 21):
> the brace key, the braking state, and which prefabs brace in the welcome; the mover's landing
> fields read. The built map and protocol v10 (2026-12-15, Claude, on Sergio's decision that the
> map editor's grid stays in the editor and his choice of convex solids first, `../../MAPS.md`):
> the server reads maps built, never documents, and sends the solids browsers draw.

Runs one realm. Wraps `sim`; the overview is at the top of `main.go`.

Since 2026-12-28 (plan step 22, `../../GAMEPLAY.md`; written by Claude on Sergio's choices that
day): `runs.go` reads the run a token names (its sheet: party, saved state, gold, bag); `saver.go`
saves: results journaled on disk every tick (`JOURNAL_DIR`), then sent to exodustWeb and applied
once, with play sessions; `realm.go` opens copies of the maps players travel to, by the map's kind,
and sends each connecting tab where its Character is, was saved, or travelled to; instances save
every character every 10 s and whenever it leaves, travels or the instance closes; Ctrl+C saves
everyone before the server stops. The realm keeps each run's newest state and the bag its
Character left an instance with for 2 minutes, and reads them before the sheet, which may not have
caught up (final check, 2026-12-28).

- `accounts.go`: player numbers and "one tab per player", server-wide (a mutex; no world state).
- `realm.go`: the realm's open-world instance, and swapping it when its map changes
  (new instance first, then the old one closes with code 4001).
- `instance.go`: one copy of a map being played, with its `sim.Content` (the map, its prefabs,
  spawn points and placed entities). Its loop goroutine is the only one that touches its world
  state, its tabs and its inputs. Per tick: combine each account's keys and read what each brain
  asks for, `sim.Tick` (in place), show the brains the result, and send every tab its own
  snapshot. Admission: one seat per Character, up to the map's player cap (close 4002); NPCs take
  none.
- `interest.go`: what each tab hears about. The visible entities go into a grid of 110 m cells
  once per snapshot; each tab gets what is within 100 m of its Character (it loses sight of
  things beyond 110 m), and only what changed since its last snapshot. A snapshot the tab's queue
  had no room for makes the next one a keyframe.
- `brains.go`: what drives the NPCs, outside the tick. Each instance with brains has a brain host,
  a goroutine that gets a frame after every tick (where each brain's entity stands), lets every
  brain think, and leaves what each asks for in an atomic value; the loop turns changes into
  `Hold` inputs addressed to the entity. Two brains: `wander` (random points within a radius of
  home, over the floor) and `patrol` (a route, in a circle or back and forth), each standing still
  a while at every point. A brain that panics stops; the world doesn't.
- `mapsource.go`: asks exodustWeb for the realm's map, with the prefabs it uses, at startup and
  every 5 s (ETag / 304). The label changes with any prefab, so a new one reloads the world only
  when the map or one of its prefabs has a new revision. exodustWeb down: keep playing. No map:
  the built-in Z.
- `content.go`: the built map (version 1 since 2026-12-15, `../../MAPS.md`, "The built map": its
  bounds, its solids, boxes or hulls, and its spawn points, entities with their brains, pieces and
  areas, every height as it is; the editor's documents, with their grid, never reach this server)
  and prefab documents (version 1; a piece's collider may be several boxes; since
  2026-12-10 a mover's jump, its four fields optional: no height, no jump; since 2026-12-11 its
  jump buffer and landing, optional too, though exodustWeb always sends them) as exodustWeb
  sends them, read into `sim`'s design data. Numbers in metres,
  kilograms and degrees are read exactly as whole thousandths from their text, never through a
  float; `sim.NewContent` then checks it all.
- `ws.go`, `auth.go`: one goroutine per tab. Token first; then keys and yaw in (atomic values,
  latest wins, plus the press latch; an input of another protocol version closes the tab with
  4003, one with an old "seq" is dropped) and messages out (a writer goroutine: the welcome as
  text, snapshots as binary). If a player has two tabs for a moment, their keys are combined and
  the yaw comes from the newest tab.
- `protocol.go`: the server's side of the messages, which are defined in package `protocol`
  (`../../protocol`, version 10): the welcome, with the map (its bounds and the solids browsers
  draw, since version 10) and its pieces encoded once per map (`encodeMap`), each jumping prefab's aim in the air and whether it braces, an entity as clients
  see it (millimetres, 16-bit headings, its state: airborne, braking or neither), keys from an
  input (Space and the brace included),
  and the closing codes for the WebSocket library. The browser side is `wwwroot/game/net.js`,
  `snapshot.js`, `main.js` and `pieces.js`.

Every send to an instance's loop goes through a `select` with its `done` channel, so a tab never
waits forever on an instance that has ended.
