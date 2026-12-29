# protocol

> **Authorship**: text by Claude, 2026-12-05 (plan step 9). The package exists so that the load bot
> reads snapshots with the same code the server writes them with: Sergio's choice that day, on
> Claude's options. Deltas against the last snapshot sent, a binary format of our own and 30
> snapshots a second are Sergio's choices too; the layout of the bytes is Claude's. The version
> below brought up to date by Claude on 2026-12-15 (it still said 4), and on 2026-12-28 (to 12).

The messages between the game server and its clients: the browser game (exodustWeb's
`wwwroot/game/net.js` and `snapshot.js`) and the load bot (`../cmd/loadbot`). Defined once, here;
the browser mirrors them by hand. Change every reader together, and `Version` with them.

- `protocol.go`: the whole conversation, in its doc comment: the token, `Input`, `Welcome` (since
  version 10 its map is the map as built: bounds and the solids to draw), the closing codes and the
  version (12 since 2026-12-28: the interact key, prompts, the travel and "try again" closing
  codes, the stats and items in the welcome, the "you" message and the state dead; each one's
  history is in the doc comment).
- `snapshot.go`: the binary snapshot: what changed near a player's Character since the snapshot
  before. `AppendSnapshot` writes one, `ReadSnapshot` reads one and refuses anything malformed.
- `snapshot_test.go`: what is written reads back the same, its sizes, and that cut or broken
  messages are errors.

Imports nothing from the project, so any client can use it.
