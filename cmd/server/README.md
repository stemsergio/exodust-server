# cmd/server

Entry point (`main.go`). Wraps `sim`:
- At startup, loads the map to play from exodustWeb (`mapsource.go`): one HTTP request with the
  shared key, then it stays in memory. Falls back to the built-in Tetris Z if that fails.
- HTTP server with a WebSocket endpoint (`ws.go`). The first message must be the token from
  exodustWeb (`auth.go`).
- One goroutine reads each connection and keeps the arrows that tab holds: an atomic value,
  latest wins. A held arrow is a state, not an event, so there is no input queue.
- A single loop goroutine owns the world state. Every tick it combines the arrows of each
  account's tabs (one chair per account), calls `sim.Tick`, and broadcasts a snapshot.
- Message formats: `protocol.go`. The browser side is `wwwroot/game/net.js` in exodustWeb.

Only the loop goroutine touches world state. That is the main defense against race conditions.
