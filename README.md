# Server (Go)

> **Authorship** (marked by Claude on 2026-12-04; "Alguien" = not known yet, to ask Sergio)
> - Original text (layout, imports, tick rate, tokens, no database): Alguien.
> - Written by Claude: the bullets on realms and instances, the map, the coordinates and the list
>   of environment variables (2026-12-02 and 2026-12-03). The choices behind them are listed in
>   `../exodustWeb/CLAUDE.md`.

Authoritative game server. One Go module, one binary per `cmd/` folder.

```
Server/
├── go.mod
├── physics/      generic engine: bodies, shapes, collisions. Imports nothing from the project
├── sim/          the game: ECS, combat, ghost rule. Imports physics
└── cmd/
    └── server/   main: WebSocket endpoint, fixed-tick loop, snapshot broadcast. Imports sim
```

Imports flow one way: `cmd/*` → `sim` → `physics`. Go forbids import cycles, so a
violation does not compile. Later binaries (bot, replay) go in `cmd/` next to `server/`.
Each package can become its own repo later by moving the folder.

- Tick rate: 30 Hz (configurable). All gameplay durations are expressed in ticks.
- Players authenticate with the token issued by exodustWeb; the server only verifies it.
- No database access. Persistent results go to exodustWeb over HTTP.
- One process runs one realm (`REALM_ID`): accounts, the realm's open-world instance, and later
  temporary instances (dungeons, events, matches). Each instance has its own loop, state and tabs.
- The map: made in exodustWeb's map editor and chosen per realm in its Server page. The server asks
  exodustWeb for it at startup and every 5 s (`cmd/server/mapsource.go`); a new version replaces
  the open-world instance live. Without one, it plays the built-in Tetris Z.
- Coordinates and angles: `COORDINATES.md`.
- Config and secrets from environment variables (`Secrets/server.env` locally):
  `GAME_TOKEN_SECRET`, `ALLOWED_ORIGINS`, `PORT` (default 8080), `REALM_ID` (default 1),
  `EXODUST_WEB_URL` (e.g. `https://localhost:7211`) and `GAME_SERVER_API_KEY` (the same key as
  exodustWeb's `GameServer:ApiKey`).

Physics spec, costs and progress: `PHYSICS.md`.

Run tests: `go test -race ./...`
