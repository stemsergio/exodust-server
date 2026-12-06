package main

import (
	"log"
	"maps"
	"slices"
	"time"

	"github.com/coder/websocket"

	"exodust/server/physics"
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
	id      int
	kind    instanceKind
	played  playedMap    // never changes: another map means another instance
	content *sim.Content // the map and the prefabs played; never changes either
	brains  *brainHost   // what drives its NPCs, in a goroutine of its own (brains.go); nil without any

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
		id:      id,
		kind:    kind,
		played:  m,
		content: m.content, // built from exodustWeb's map and prefabs (mapsource.go), or the built-in Z
		join:    make(chan joinRequest),
		leave:   make(chan *client),
		stop:    make(chan closeOrder),
		done:    make(chan struct{}),
	}
	inst.brains = newBrainHost(m, inst.done)
	if inst.brains != nil {
		go inst.brains.run() // ends when the instance does (done)
	}
	go inst.run()
	inst.logf("open, up to %d players, %d brains", m.maxPlayers, len(m.brains))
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

	state := sim.NewState(inst.content) // only this goroutine touches it: Tick changes it in place
	clients := map[*client]bool{}
	sent := map[sim.PlayerID]intent{} // what each player asks for, as sim was last told
	var inputs []sim.Input            // what happened since the last tick, in order
	var views []sim.EntityView        // the visible entities, for the snapshots; reused every tick
	var seen world                    // the same, as clients see them, sorted into a grid (interest.go)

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
			// A Character per account: the first tab of an account brings it in.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Join, Player: c.player})
			}
			clients[c] = true
			req.reply <- true
			if msg, err := encodeWelcome(c.player, inst.played); err != nil {
				inst.logf("welcome for player %d: %v", c.player, err)
			} else {
				trySend(c, outbound{data: msg}) // queued before any snapshot, so the browser gets it first
			}
			inst.logf("account %s entered as player %d (%d connections)", c.userID, c.player, len(clients))

		case c := <-inst.leave:
			if !clients[c] {
				continue // not one of ours
			}
			delete(clients, c)
			close(c.send) // only the sender closes a channel
			// When the account's last tab closes, sim keeps the Character still
			// in the world for sim.ReconnectTicks (60 s): a player whose internet
			// drops for a moment comes back right where they were.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Leave, Player: c.player})
				delete(sent, c.player)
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
			// 1. Read every tab's keys and yaw, and what every brain asks
			//    for; tell sim about each one that changed.
			inputs = appendHeldChanges(inputs, clients, sent)
			inputs = inst.brains.appendInputs(inputs)

			// 2. Advance the world exactly one tick, in place.
			sim.Tick(inst.content, state, inputs)
			inputs = inputs[:0]

			// 3. Show the brains where their entities are now, and send every
			//    tab what changed near its Character (interest.go).
			inst.brains.see(state)
			if state.Counter%snapshotEvery == 0 && len(clients) > 0 {
				views = state.AppendVisible(views[:0])
				seen.build(views)
				for c := range clients {
					msg, err := c.view.next(&seen, c.player, uint32(state.Counter))
					if err != nil {
						inst.logf("snapshot for player %d: %v", c.player, err)
						continue
					}
					if !trySend(c, outbound{data: msg, binary: true}) {
						c.view.forget() // it missed what this one said: the next one starts over
					}
				}
			}

			if state.Counter%(10*sim.TickRate) == 0 { // every 10 seconds
				inst.logf("tick %d: %d players, %d entities, %d connections",
					state.Counter, state.Players(), state.Entities(), len(clients))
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
// Every player with a Character takes a seat: connected, or disconnected and
// still waiting the 60 s for its player. So a player whose Character is still
// there always gets back in (the seat is theirs), and a player who just left
// doesn't free a seat until their Character is gone.
func hasRoom(state *sim.State, pending []sim.Input, id sim.PlayerID, maxPlayers int) bool {
	if state.HasPlayer(id) {
		return true
	}
	seated := state.Players()
	waiting := map[sim.PlayerID]bool{} // joins waiting for the next tick already take a seat
	for _, in := range pending {
		if in.Kind == sim.Join && !state.HasPlayer(in.Player) && !waiting[in.Player] {
			waiting[in.Player] = true
			seated++
		}
	}
	return waiting[id] || seated < maxPlayers
}

// intent is what a player asks for: the keys held, and where they look.
type intent struct {
	keys sim.Keys
	yaw  physics.Angle
}

// appendHeldChanges adds a Hold input for every player whose keys or yaw
// changed since sim was last told (in sent), or who pressed a key since the
// last tick. A player's keys are those of all their tabs together: a key
// counts if any of the tabs has it (OR of the bits). Their yaw is their
// newest tab's: with one tab per player, two only overlap while the older one
// is closing.
//
// A key pressed at any moment since the last tick also counts as held for
// this tick, even if already released (the latch, see client.pressed). Swap
// reads the latch and empties it in one atomic step, so a press that arrives
// right in between is never lost: it lands in this tick or in the next one.
func appendHeldChanges(inputs []sim.Input, clients map[*client]bool, sent map[sim.PlayerID]intent) []sim.Input {
	type now struct {
		intent
		pressed sim.Keys
		tab     uint64 // the tab the yaw came from
	}
	players := map[sim.PlayerID]now{}
	for c := range clients {
		pressed := sim.Keys(c.pressed.Swap(0))
		p := players[c.player]
		p.pressed |= pressed
		p.keys |= pressed | sim.Keys(c.keys.Load())
		if c.tab > p.tab { // the newest tab wins, whatever order Go visits them in
			p.tab, p.yaw = c.tab, physics.Angle(c.yaw.Load())
		}
		players[c.player] = p
	}
	// Go visits a map in random order. Sorting the players makes the inputs
	// come out in the same order every time, so a recorded game replays exactly.
	for _, id := range slices.Sorted(maps.Keys(players)) {
		p := players[id]
		if p.intent != sent[id] || p.pressed != 0 {
			sent[id] = p.intent
			inputs = append(inputs, sim.Input{Kind: sim.Hold, Player: id, Keys: p.keys, Pressed: p.pressed, Yaw: p.yaw})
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

// trySend queues msg for c without ever blocking the loop, and reports
// whether it did. If c's queue is full (a slow connection), the message is
// dropped: the world never waits for one slow player. Snapshots carry only
// changes, so after a dropped one the loop makes the tab start over.
func trySend(c *client, msg outbound) bool {
	select {
	case c.send <- msg:
		return true
	default:
		return false
	}
}
