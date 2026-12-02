// Command server runs the authoritative fixed-tick loop around sim.
package main

import (
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"exodust/server/sim"
)

func main() {
	secret, err := loadSecret()
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// The map, before anyone can connect: every player is welcomed with it.
	played := loadMap()

	s := &server{
		secret:  secret,
		origins: strings.Split(os.Getenv("ALLOWED_ORIGINS"), ","),
		join:    make(chan *client),
		leave:   make(chan *client),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	go func() {
		log.Printf("listening on :%s", port)
		log.Fatal(http.ListenAndServe(":"+port, mux))
	}()

	s.run(played)
}

// run is the only goroutine that touches the world state, the list of
// connections and the table of players. Connections reach it through the join
// and leave channels, and through each client's keys (see ws.go). The map
// (played) never changes while it runs.
func (s *server) run(played playedMap) {
	state := sim.State{}
	clients := map[*client]bool{}
	players := map[string]sim.PlayerID{} // account (user id from the token) -> player number
	held := map[sim.PlayerID]sim.Keys{}  // arrows each player holds, as sim was last told
	var lastPlayer sim.PlayerID          // the last player number handed out
	var inputs []sim.Input               // what happened since the last tick, in order

	ticker := time.NewTicker(time.Second / sim.TickRate)
	defer ticker.Stop()

	for {
		select {
		case c := <-s.join:
			// One chair per account: all the tabs of an account share one number.
			id, known := players[c.userID]
			if !known {
				lastPlayer++
				id = lastPlayer
				players[c.userID] = id
			}
			c.player = id
			if connections(clients, id) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Join, Player: id})
			}
			// One tab per player: the newest tab wins and the older ones are
			// disconnected. The chair stays (it belongs to the account, not to
			// the tab). Each old tab then leaves through the normal path: its
			// reader fails, and its handler sends it to s.leave.
			// Close runs in its own goroutine because it waits for the browser
			// to answer, and the loop must never wait.
			for old := range clients {
				if old.player == id {
					go old.conn.Close(closeReplaced, "replaced by a newer tab")
				}
			}
			clients[c] = true
			if msg, err := encodeWelcome(id, played); err != nil {
				log.Printf("welcome for player %d: %v", id, err)
			} else {
				trySend(c, msg) // queued before any snapshot, so the browser gets it first
			}
			log.Printf("account %s connected as player %d (%d connections)", c.userID, id, len(clients))

		case c := <-s.leave:
			delete(clients, c)
			close(c.send) // only the sender closes a channel
			// When the account's last tab closes, sim keeps the chair still in
			// the world for sim.ReconnectTicks (60 s): a player whose internet
			// drops for a moment comes back right where they were. If another
			// tab stays (it replaced this one), nothing changes for the chair.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Leave, Player: c.player})
				delete(held, c.player)
			}
			log.Printf("account %s left (%d connections)", c.userID, len(clients))

		case <-ticker.C:
			// 1. Read every tab's arrows; tell sim about each player whose arrows changed.
			inputs = appendHeldChanges(inputs, clients, held)

			// 2. Advance the world exactly one tick.
			state = sim.Tick(played.level, state, inputs)
			inputs = inputs[:0]

			// 3. Send the new world to every tab.
			msg, err := encodeSnapshot(state)
			if err != nil {
				log.Printf("snapshot: %v", err)
				continue
			}
			for c := range clients {
				trySend(c, msg)
			}

			if state.Counter%(10*sim.TickRate) == 0 { // every 10 seconds
				log.Printf("tick %d: %d chairs, %d connections", state.Counter, len(state.Chairs), len(clients))
			}
		}
	}
}

// appendHeldChanges adds a Hold input for every player whose keys changed
// since sim was last told, or who pressed a key since the last tick. A
// player's keys are those of all their tabs together: a key counts if any of
// the tabs has it (OR of the bits).
//
// A key pressed at any moment since the last tick also counts as held for
// this tick, even if already released (the latch, see client.pressed). Swap
// reads the latch and empties it in one atomic step, so a press that arrives
// right in between is never lost: it lands in this tick or in the next one.
func appendHeldChanges(inputs []sim.Input, clients map[*client]bool, held map[sim.PlayerID]sim.Keys) []sim.Input {
	type keys struct{ held, pressed sim.Keys }
	now := map[sim.PlayerID]keys{}
	for c := range clients {
		pressed := sim.Keys(c.pressed.Swap(0))
		k := now[c.player]
		k.pressed |= pressed
		k.held |= pressed | sim.Keys(c.keys.Load())
		now[c.player] = k
	}
	// Go visits a map in random order. Sorting the players makes the inputs
	// come out in the same order every time, so a recorded game replays exactly.
	for _, id := range slices.Sorted(maps.Keys(now)) {
		k := now[id]
		if k.held != held[id] || k.pressed != 0 {
			held[id] = k.held
			inputs = append(inputs, sim.Input{Kind: sim.Hold, Player: id, Keys: k.held, Pressed: k.pressed})
		}
	}
	return inputs
}

// connections counts the open tabs of player id.
func connections(clients map[*client]bool, id sim.PlayerID) int {
	n := 0
	for c := range clients {
		if c.player == id {
			n++
		}
	}
	return n
}

// trySend queues msg for c without ever blocking the loop. If c's queue is
// full (a slow connection), the message is dropped: the next snapshot
// replaces it anyway, and the world never waits for one slow player.
func trySend(c *client, msg string) {
	select {
	case c.send <- msg:
	default:
	}
}
