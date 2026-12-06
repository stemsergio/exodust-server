# Server (Go)

> **Authorship** (marked by Claude on 2026-12-04; the first author confirmed by Sergio on 2026-12-05)
> - Original text (layout, imports, tick rate, tokens, no database): Claude, 2026-10-08, in a session
>   that is no longer on Sergio's machine. Its choices were Claude's proposals, accepted by Sergio;
>   that accounts live in the C# site was Sergio's.
> - Written by Claude: the bullets on realms and instances, the map, the coordinates and the list
>   of environment variables (2026-12-02 and 2026-12-03). The choices behind them are listed in
>   `../exodustWeb/CLAUDE.md`.
> - Edited by Claude on 2026-12-04 (plan step 1): the layout (the real folder names, `physics/`
>   instead of `Isaac/` by decision D, and the new `ARCHITECTURE.md`) and the links at the end; on
>   2026-12-05 (plan step 6), the map bullet: it comes with its prefabs; the same day (plan step
>   9), `protocol/` and `cmd/loadbot/` in the layout (Sergio's choice: the bot lives here), and the
>   load test line.

Authoritative game server. One Go module, one binary per `cmd/` folder.

```
exodust-server/
├── go.mod
├── ARCHITECTURE.md  how the pieces fit: words, entities, the tick, contracts, decision log
├── COORDINATES.md   axes and angles
├── physics/         Isaac, the generic engine: bodies, shapes, collisions. Imports nothing from the project
├── sim/             the game: entities, components, systems, world rules. Imports physics
├── protocol/        the messages between the server and its clients. Imports nothing from the project
└── cmd/
    ├── server/      main: WebSocket endpoint, instances and their tick loops, snapshots. Imports sim and protocol
    └── loadbot/     main: many fake players at once, to measure the server. Imports protocol
```

Imports flow one way: `cmd/*` → `sim` → `physics`, and `cmd/*` → `protocol`. Go forbids import
cycles, so a violation does not compile. Later binaries (replay...) go in `cmd/` too. Each package
can become its own repo later by moving the folder.

- Tick rate: 30 Hz (configurable). All gameplay durations are expressed in ticks.
- Players authenticate with the token issued by exodustWeb; the server only verifies it.
- No database access. Persistent results go to exodustWeb over HTTP.
- One process runs one realm (`REALM_ID`): accounts, the realm's open-world instance, and later
  temporary instances (dungeons, events, matches). Each instance has its own loop, state and tabs.
- The map: made in exodustWeb's map editor, with the entities it places made from prefabs (its
  prefab editor), and chosen per realm in its Server page. The server asks exodustWeb for the map
  and the prefabs it uses at startup and every 5 s (`cmd/server/mapsource.go`, `content.go`); a new
  version of either replaces the open-world instance live. Without one, it plays the built-in
  Tetris Z with the built-in prefabs.
- Coordinates and angles: `COORDINATES.md`.
- Config and secrets from environment variables (`Secrets/server.env` locally):
  `GAME_TOKEN_SECRET`, `ALLOWED_ORIGINS`, `PORT` (default 8080), `REALM_ID` (default 1),
  `EXODUST_WEB_URL` (e.g. `https://localhost:7211`) and `GAME_SERVER_API_KEY` (the same key as
  exodustWeb's `GameServer:ApiKey`).

Architecture and its decisions: `ARCHITECTURE.md`. Physics spec, costs and progress:
`physics/PHYSICS.md`.

Run tests: `go test -race ./...` (without cgo, `go test ./...`).
Load test, against a server you run: `go run ./cmd/loadbot -url ws://localhost:8080/ws -bots 50 -for 1m`,
with `GAME_TOKEN_SECRET` set as for the server (`cmd/loadbot/README.md`).
