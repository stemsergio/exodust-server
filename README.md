# Server (Go)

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
- The map: made in exodustWeb's map editor. At startup the server asks exodustWeb for the active
  one (`cmd/server/mapsource.go`); if that fails, it plays the built-in Tetris Z.
- Config and secrets from environment variables (`Secrets/server.env` locally):
  `GAME_TOKEN_SECRET`, `ALLOWED_ORIGINS`, `PORT` (default 8080), `EXODUST_WEB_URL` (e.g.
  `https://localhost:7211`) and `GAME_SERVER_API_KEY` (the same key as exodustWeb's
  `GameServer:ApiKey`).

Physics spec, costs and progress: `PHYSICS.md`.

Run tests: `go test -race ./...`
