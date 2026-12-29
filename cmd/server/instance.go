package main

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/coder/websocket"

	"exodust/server/physics"
	"exodust/server/sim"
)

// An instance is one copy of a map being played: its own world state, its own
// players, its own tick. The realm's open world is one; since 2026-12-28
// (plan step 22, part 4) the realm also opens copies of the maps players
// travel to, and each copy closes once nobody is left in it (realm.go).
//
// Each instance has one goroutine (run) that owns its world state, its tabs
// and its inputs; nothing else touches them. Tabs reach it through enter and
// exit, and the realm ends it through close.
//
// Since 2026-12-28 (plan step 22, part 2; ../../GAMEPLAY.md) it saves where
// each player's character is: when its player's last tab closes, when its
// Character is removed or travels, every saveEvery ticks while it plays, and
// for everyone before the instance closes (a map change, the server
// stopping). The realm keeps the newest state and hands it to the saver.

// instanceKind says what an instance is for.
type instanceKind uint8

const (
	openWorld instanceKind = iota + 1 // fixed: one per realm, for as long as the server runs
	temporary                         // a copy of a map players travel to: opened on demand, closed when empty
)

// saveEvery is how often a playing character's state is saved: every 10 s,
// each character on a tick of its own (Claude's default, 2026-12-28).
const saveEvery = 10 * sim.TickRate

// idleClose is how long a copy stays open with nobody in it: 5 s, for the
// player it was opened for to arrive (Claude's default).
const idleClose = 5 * sim.TickRate

type instance struct {
	id      int
	kind    instanceKind
	played  playedMap    // never changes: another map means another instance
	content *sim.Content // the map and the prefabs played; never changes either
	brains  *brainHost   // what drives its NPCs, in a goroutine of its own (brains.go); nil without any
	realm   *realm       // where it saves states and records who is in it; nil in tests
	owner   string       // the account a private copy is for; "": shared

	join  chan joinRequest
	leave chan *client
	stop  chan closeOrder
	done  chan struct{} // closed when the loop has ended; from then on nobody may wait on it
}

// joinRequest is a tab asking to enter, with where and as what its
// player's Character appears if it has none here yet. The loop answers on
// reply, which has room for one answer so the loop never waits for the asker.
type joinRequest struct {
	c     *client
	plan  joinPlan
	reply chan bool // true: in; false: no room
}

// closeOrder ends an instance, disconnecting every tab with this code.
// remap, when not 0, is the map everyone in it goes to instead, at its spawn
// points: the realm's open world now plays another map.
type closeOrder struct {
	code   websocket.StatusCode
	reason string
	remap  int64
}

// seat is a player whose Character is in this instance: who to save it as.
type seat struct {
	account string
	run     int64  // exodustWeb's run id; 0: nothing is saved (the load bot, an account with no run)
	session string // the play session of its newest tab
}

// stateKey names whose state a seat's is: a run, or an account with none.
func (s seat) stateKey() string { return stateKey(s.account, s.run) }

// newInstance starts an instance of the realm r playing m, with its loop in a
// new goroutine. owner is the account a private copy is for.
func newInstance(id int, kind instanceKind, m playedMap, r *realm, owner string) *instance {
	inst := &instance{
		id:      id,
		kind:    kind,
		played:  m,
		content: m.content, // built from exodustWeb's map and prefabs (mapsource.go), or the built-in Z
		realm:   r,
		owner:   owner,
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
	ended // the instance had already ended (its map was replaced, a copy closed): knock again
)

// enter asks to put tab c in the instance and waits for the answer. plan is
// where and as what its player's Character appears if it has none here.
//
// Every send to the loop goes through a select with done: if the loop has
// ended, nobody will ever receive, and a plain send would block this
// goroutine forever.
func (inst *instance) enter(c *client, plan joinPlan) entry {
	reply := make(chan bool, 1)
	select {
	case inst.join <- joinRequest{c: c, plan: plan, reply: reply}:
	case <-inst.done:
		return ended
	}
	// The loop answers in the same step it takes the request, so this can't hang.
	if <-reply {
		return entered
	}
	return full
}

// ended reports whether the instance's loop has ended.
func (inst *instance) ended() bool {
	select {
	case <-inst.done:
		return true
	default:
		return false
	}
}

// exit takes tab c out of the instance. If the instance has ended already,
// there is nothing to leave.
func (inst *instance) exit(c *client) {
	select {
	case inst.leave <- c:
	case <-inst.done:
	}
}

// close ends the instance: everyone in it is saved, every tab is disconnected
// with code and reason, and its world state is gone. It returns once the
// loop has ended.
func (inst *instance) close(code websocket.StatusCode, reason string) {
	inst.closeTo(code, reason, 0)
}

// closeTo is close, with everyone in it saved as going to map remap, at its
// spawn points (0: saved where they stand).
func (inst *instance) closeTo(code websocket.StatusCode, reason string, remap int64) {
	select {
	case inst.stop <- closeOrder{code: code, reason: reason, remap: remap}:
	case <-inst.done:
	}
	<-inst.done
}

// run is the instance's loop: the only goroutine that touches its world
// state, its tabs and its inputs.
func (inst *instance) run() {
	defer close(inst.done)

	state := sim.NewState(inst.content) // only this goroutine touches it: Tick changes it in place
	state.Seed = randomSeed()           // the ids of the items taken here (since 2026-12-28): never the same twice
	clients := map[*client]bool{}
	sent := map[sim.PlayerID]intent{}         // what each player asks for, as sim was last told
	seats := map[sim.PlayerID]seat{}          // whose Character is here, to save it
	var inputs []sim.Input                    // what happened since the last tick, in order
	var bonus *[sim.MaxFactions]physics.Fixed // the factions' loot bonuses sim was last given
	var views []sim.EntityView                // the visible entities, for the snapshots; reused every tick
	var seen world                            // the same, as clients see them, sorted into a grid (interest.go)
	idleSince := int64(-1)                    // a copy: the tick nobody was left; -1: someone is here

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
			// If it is still here (its player reconnects within its 60 s), sim
			// gives it back where it stands, and the plan goes unused.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{
					Kind: sim.Join, Player: c.player,
					Prefab: req.plan.prefab, Placed: req.plan.placed, At: req.plan.at, Bag: req.plan.bag,
					Faction: req.plan.faction,
				})
			}
			clients[c] = true
			seats[c.player] = seat{account: c.userID, run: c.run, session: c.session}
			if inst.realm != nil {
				inst.realm.setPresence(c.userID, req.plan.faction, inst)
			}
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
			// drops for a moment comes back right where they were. Where it is
			// gets saved now, whatever happens next.
			if connections(clients, c.player) == 0 {
				inputs = append(inputs, sim.Input{Kind: sim.Leave, Player: c.player})
				delete(sent, c.player)
				inst.saveSeat(state, c.player, seats)
			}
			inst.logf("account %s left (%d connections)", c.userID, len(clients))

		case order := <-inst.stop:
			// Everyone is saved first: they come back where they are (a map
			// change), or after the restart (the server stopping).
			for _, p := range slices.Sorted(maps.Keys(seats)) {
				if order.remap != 0 {
					inst.save(seats[p], savedState{V: savedStateVersion, Map: order.remap})
				} else {
					inst.saveSeat(state, p, seats)
				}
				if hud, ok := state.HUDOf(inst.content, p); ok && hud.HasBag && inst.realm != nil {
					inst.realm.rememberBag(seats[p], inst.content, hud.Bag) // they reconnect at once: their loot may not be saved yet
				}
				inst.leftSeat(p, seats)
			}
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
			if inst.realm != nil {
				// The factions' loot bonuses, when who is online changed (realm.balance).
				if b := inst.realm.bonus.Load(); b != bonus {
					bonus = b
					inputs = append(inputs, sim.Input{Kind: sim.Balance, Bonus: b})
				}
			}

			// 2. Advance the world exactly one tick, in place.
			sim.Tick(inst.content, state, inputs)
			inputs = inputs[:0]

			// 3. What the tick says the server must do: save Characters that
			//    left the world, send travellers on.
			inst.handleEvents(state, clients, sent, seats)
			inst.saveSome(state, seats)
			if state.Counter%3 == 0 { // ten times a second: what each player's own screen shows
				inst.sendYou(state, clients)
			}

			// 4. Show the brains where their entities are now, and send every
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

			// 5. A copy with nobody in it for idleClose closes itself; one that
			//    is knocked on meanwhile is opened again by the realm.
			if inst.kind == temporary && len(clients) == 0 && state.Players() == 0 {
				if idleSince < 0 {
					idleSince = state.Counter
				} else if state.Counter-idleSince >= idleClose {
					if inst.realm != nil {
						inst.realm.dropCopy(inst)
					}
					inst.logf("closed: nobody left")
					return
				}
			} else {
				idleSince = -1
			}
		}
	}
}

// handleEvents does what this tick's events ask of the server: a Character
// removed for good is saved where it last stood; a traveller is saved as
// going to its destination, which the realm keeps for its next connection,
// and its tabs are closed with closeTravel so the page connects again at
// once and lands there.
func (inst *instance) handleEvents(state *sim.State, clients map[*client]bool, sent map[sim.PlayerID]intent, seats map[sim.PlayerID]seat) {
	for _, ev := range state.Events {
		switch ev.Kind {
		case sim.EventRemoved:
			s, ok := seats[ev.Player]
			if !ok {
				continue
			}
			inst.save(s, stateAt(int64(inst.played.id), ev.Pos, ev.Heading))
			inst.rememberDeparted(state, s, ev.Player)
			inst.leftSeat(ev.Player, seats)

		case sim.EventGold:
			if s, ok := seats[ev.Player]; ok {
				gold, bank, warTokens := ev.Gold, ev.Bank, ev.WarTokens
				inst.fact(s, result{Kind: "gold", Gold: &gold, Bank: &bank, WarTokens: &warTokens})
			}

		case sim.EventItem:
			if s, ok := seats[ev.Player]; ok {
				name := ""
				if ev.Stack.Item != 0 {
					name = inst.content.Items[ev.Stack.Item-1].Name
				}
				inst.fact(s, result{Kind: "item", Item: &itemFact{ID: itemIDText(ev.Stack.ID), Item: name, Count: int(ev.Stack.Count), Slot: int(ev.Slot)}})
			}

		case sim.EventDied:
			if ev.Player != 0 {
				inst.logf("player %d died", ev.Player)
			}

		case sim.EventTravel:
			act := inst.content.Scripts[ev.Script].Do[ev.Action]
			to := act.Map
			if to == sim.NextStory {
				to = inst.played.nextStory
				if to == 0 { // the story has no map after this one: the open world
					inst.logf("player %d travels to the next story map, and there is none: the open world", ev.Player)
					if inst.realm != nil {
						to = inst.realm.worldMapID()
					}
				}
			}
			if s, ok := seats[ev.Player]; ok {
				inst.save(s, savedState{V: savedStateVersion, Map: to, Arrival: act.Arrival, Heading: uint32(ev.Heading)})
				inst.rememberDeparted(state, s, ev.Player)
				inst.leftSeat(ev.Player, seats)
			}
			delete(sent, ev.Player)
			for c := range clients {
				if c.player != ev.Player {
					continue
				}
				delete(clients, c)
				close(c.send)
				go c.conn.Close(closeTravel, "travel")
			}
			inst.logf("player %d travels to map %d", ev.Player, to)
		}
	}
}

// saveSome saves the state of each character whose turn it is: every
// saveEvery ticks, each on a tick of its own.
func (inst *instance) saveSome(state *sim.State, seats map[sim.PlayerID]seat) {
	for p := range seats {
		if (state.Counter+int64(p))%saveEvery == 0 {
			inst.saveSeat(state, p, seats)
		}
	}
}

// saveSeat saves where player p's Character stands now, if it is here.
func (inst *instance) saveSeat(state *sim.State, p sim.PlayerID, seats map[sim.PlayerID]seat) {
	s, ok := seats[p]
	if !ok {
		return
	}
	if v, ok := state.PlayerView(p); ok {
		inst.save(s, stateAt(int64(inst.played.id), v.Pos, v.Heading))
	}
}

// rememberDeparted hands the realm the bag player p's Character carried as it left the world this
// tick (sim's Departed), for its next appearance (realm.rememberBag).
func (inst *instance) rememberDeparted(state *sim.State, s seat, p sim.PlayerID) {
	if inst.realm == nil {
		return
	}
	for _, d := range state.Departed {
		if d.Player == p {
			inst.realm.rememberBag(s, inst.content, d.Bag)
		}
	}
}

// fact hands a fact about seat s's run to the realm to save.
func (inst *instance) fact(s seat, f result) {
	if inst.realm != nil {
		inst.realm.saveFact(s, f)
	}
}

// sendYou sends each tab what its player's own screen shows (protocol version 12), when it changed
// since the last one it got.
func (inst *instance) sendYou(state *sim.State, clients map[*client]bool) {
	for c := range clients {
		hud, ok := state.HUDOf(inst.content, c.player)
		if !ok {
			continue
		}
		msg, err := encodeYou(inst.content, hud)
		if err != nil || bytes.Equal(msg, c.lastYou) {
			continue
		}
		if trySend(c, outbound{data: msg}) {
			c.lastYou = msg
		}
	}
}

// randomSeed is 64 random bits, for an instance's item ids.
func randomSeed() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on the systems Go supports
	}
	return binary.LittleEndian.Uint64(b[:])
}

// save hands st to the realm to keep and save as seat s's state.
func (inst *instance) save(s seat, st savedState) {
	if inst.realm != nil {
		inst.realm.saveState(s, st)
	}
}

// leftSeat forgets player p's seat: its Character is no longer here.
func (inst *instance) leftSeat(p sim.PlayerID, seats map[sim.PlayerID]seat) {
	if s, ok := seats[p]; ok && inst.realm != nil {
		inst.realm.clearPresence(s.account, inst)
	}
	delete(seats, p)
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
