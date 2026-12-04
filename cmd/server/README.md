# cmd/server

> **Authorship**: text by Claude (2026-11-26, rewritten 2026-12-03); it replaced an earlier version
> by Alguien. Design: one tab per player, one instance per map, 1024-player cap (Sergio); atomic
> latest keys, press latch, polling with ETag, per-instance loops (Claude).

Runs one realm. Wraps `sim`; the overview is at the top of `main.go`.

- `accounts.go`: player numbers and "one tab per player", server-wide (a mutex; no world state).
- `realm.go`: the realm's open-world instance, and swapping it when its map changes
  (new instance first, then the old one closes with code 4001).
- `instance.go`: one copy of a map being played. Its loop goroutine is the only one that touches
  its world state, its tabs and its inputs. Per tick: combine each account's keys, `sim.Tick`,
  broadcast a snapshot. Admission: one seat per chair, up to the map's player cap (close 4002).
- `mapsource.go`: asks exodustWeb for the realm's map at startup and every 5 s (ETag / 304).
  exodustWeb down: keep playing. No map: the built-in Z.
- `ws.go`, `auth.go`: one goroutine per tab. Token first; then keys in (an atomic value, latest
  wins, plus the press latch) and snapshots out (a writer goroutine).
- `protocol.go`: message formats and closing codes. The browser side is `wwwroot/game/net.js`.

Every send to an instance's loop goes through a `select` with its `done` channel, so a tab never
waits forever on an instance that has ended.
