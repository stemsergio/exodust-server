# cmd/loadbot

> **Authorship**: text by Claude, 2026-12-05 (plan step 9). That it lives here, in the server's
> module, is Sergio's choice that day, on Claude's options; how bots walk and what they measure are
> Claude's defaults.

Many fake players at once, to measure the game server. Each bot connects as a browser does (with
its own token, signed with `GAME_TOKEN_SECRET`, as account `loadbot-N`), wanders in one of 8
directions, changing every 1 to 3 seconds, and reads every snapshot with package `protocol`,
checking that each delta adds up.

```
go run ./cmd/loadbot -url ws://localhost:8080/ws -bots 50 -for 1m -walk 2s
```

`GAME_TOKEN_SECRET` must be set as for the server (the Base64 key in `Secrets/server.env`, never
committed). Every second it prints a line: bots connected, bytes received in total and per bot,
messages, how many entities a bot sees on average, keyframes, and problems; at the end, a summary.
Bots take seats like any player: beyond the map's cap the server answers 4002 ("full").

- `main.go`: the flags, starting the bots (50 a second), the reports.
- `bot.go`: one bot: its token, its walk, and checking its snapshots.
