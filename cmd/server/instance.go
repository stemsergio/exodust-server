package main

import (
	"log"
	"maps"
	"slices"
	"time"

	"github.com/coder/websocket"

	"exodust/server/sim"
)

// An instance is one copy of a map being played: its own world state, its own
// players, its own tick. Today the server runs one, the realm's open world.
// Later, dungeons, events and matches will be instances too, created when
// needed and closed when done, all in this same process.
//
// Each instance has one goroutine (run) that owns its world state, its tabs
// and its inputs; nothing else touches them. Tabs reach it through enter and
// exit, and the realm ends it through close.

// instanceKind says what an instance is for.
type instanceKind uint8

const (
	openWorld instanceKind = iota + 1 // fixed: one per realm, for as long as the server runs
	temporary                         // dungeons, events, matches: opened and closed on demand (not used yet)
)

type instance struct {
	id     int
	kind   instanceKind
	played playedMap // never changes: another map means another instance

	join  chan joinRequest
	leave chan *client
	stop  chan closeOrder
	done  chan struct{} // closed when the loop has ended; from then on nobody may wait on it
}

// joinRequest is a tab asking to enter. The loop answers on reply, which has
// room for one answer so the loop never waits for the asker.
type joinRequest struct {
	c     *client
	reply chan bool // true: in; false: no room
}

// closeOrder ends an instance, disconnecting every tab with this code.
type closeOrder struct {
	code   websocket.StatusCode
	reason string
}

// newInstance starts an instance playing m, with its loop in a new goroutine.
func newInstance(id int, kind instanceKind, m playedMap) *instance {
	inst := &instance{
		id:     id,
		kind:   kind,
		played: m,
		join:   make(chan joinRequest),
		leave:  make(chan *client),
		stop:   make(chan closeOrder),
		done:   make(chan struct{}),
	}
	go inst.run()
	inst.logf("open, up to %d players", m.maxPlayers)
	return inst
}

// entry is how a knock on an instance went.
type entry uint8

const (
	entered entry = iota + 1
	full
	ended // the instance had already ended (its map was replaced): knock on the new one
)

// enter asks to put tab c in the instance and waits for the answer.
//
// Every send to the loop goes through a select with done: if the loop has
// ended, nobody will ever receive, and a plain send would block this
// goroutine forever.
func (inst *instance) enter(c *client) entry {
	reply := make(chan bool, 1)
	select {
	case inst.join <- joinRequest{c: c, reply: reply}:
	case <-inst.done:
		return ended
	}
	// The loop answers in the same step it takes the request, so this can't hang.
	if <-reply {
		return entered
	}
	return full
}

// exit takes tab c out of the instance. If the instance has ended already,
// there is nothing to leave.
func (inst *instance) exit(c *client) {
	select {
	case inst.leave <- c:
	case <-inst.done:
	}
}

// close ends the instance: every tab in it is disconnected with code and
// reason, and its world state is gone. It returns once the loop has ended.
func (inst *instance) close(code websocket.StatusCode, reason string) {
	select {
	case inst.stop <- closeOrder{code: code, reason: reason}:
	case <-inst.done:
	}
	<-inst.done
}

// run is the instance's loop: the only goroutine that touches its world
// state, its tabs and its inputs.
func (inst *instance) run() {
	defer close(inst.done)

	state := sim.State{}
	clients := map[*client]bool{}
	held := map[sim.PlayerID]sim.Keys{} // keys each player holds, as sim was last told
	var inputs []sim.Input              // what happened since the last tick, in order

	ticker := time.NewTicker(time.Second / sim.TickRate)
	defer ticker.Stop()

	for {
		select {
		case req := <-inst.join:
			c := req.c
			if !hasRoom(state, inputs, c.player, inst.played.maxPlayers) {
				req.reply <- false
				continue
			}
			// A chair per account: the first tab of an account brings it in.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Join, Player: c.player})
			}
			clients[c] = true
			req.reply <- true
			if msg, err := encodeWelcome(c.player, inst.played); err != nil {
				inst.logf("welcome for player %d: %v", c.player, err)
			} else {
				trySend(c, msg) // queued before any snapshot, so the browser gets it first
			}
			inst.logf("account %s entered as player %d (%d connections)", c.userID, c.player, len(clients))

		case c := <-inst.leave:
			if !clients[c] {
				continue // not one of ours
			}
			delete(clients, c)
			close(c.send) // only the sender closes a channel
			// When the account's last tab closes, sim keeps the chair still in
			// the world for sim.ReconnectTicks (60 s): a player whose internet
			// drops for a moment comes back right where they were.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Leave, Player: c.player})
				delete(held, c.player)
			}
			inst.logf("account %s left (%d connections)", c.userID, len(clients))

		case order := <-inst.stop:
			for c := range clients {
				close(c.send) // its writer goroutine ends
				// Close waits for the browser to answer: in its own goroutine,
				// because the loop never waits for anyone.
				go c.conn.Close(order.code, order.reason)
			}
			inst.logf("closed (%s): %d connections dropped", order.reason, len(clients))
			return

		case <-ticker.C:
			// 1. Read every tab's keys; tell sim about each player whose keys changed.
			inputs = appendHeldChanges(inputs, clients, held)

			// 2. Advance the world exactly one tick.
			state = sim.Tick(inst.played.level, state, inputs)
			inputs = inputs[:0]

			// 3. Send the new world to every tab.
			msg, err := encodeSnapshot(state)
			if err != nil {
				inst.logf("snapshot: %v", err)
				continue
			}
			for c := range clients {
				trySend(c, msg)
			}

			if state.Counter%(10*sim.TickRate) == 0 { // every 10 seconds
				inst.logf("tick %d: %d chairs, %d connections", state.Counter, len(state.Chairs), len(clients))
			}
		}
	}
}

// logf logs a line that says which instance it is about.
func (inst *instance) logf(format string, args ...any) {
	log.Printf("instance %d (%s): "+format, append([]any{inst.id, inst.played.name}, args...)...)
}

// hasRoom reports whether player id may enter an instance holding at most
// maxPlayers players, whose world is state with inputs still waiting for the
// next tick.
//
// Every player with a chair takes a seat: connected, or disconnected and
// still waiting the 60 s for its player. So a player whose chair is still
// there always gets back in (the seat is theirs), and a player who just left
// doesn't free a seat until their chair is gone.
func hasRoom(state sim.State, pending []sim.Input, id sim.PlayerID, maxPlayers int) bool {
	seated := map[sim.PlayerID]bool{}
	for _, chair := range state.Chairs {
		seated[chair.Player] = true
	}
	for _, in := range pending {
		if in.Kind == sim.Join { // a join waiting for the next tick already counts
			seated[in.Player] = true
		}
	}
	return seated[id] || len(seated) < maxPlayers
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
