package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"exodust/server/protocol"
	"exodust/server/sim"
)

// client is one connected browser tab.
type client struct {
	conn   *websocket.Conn // the connection; closing it from any goroutine is safe
	userID string          // the account, from the token
	player sim.PlayerID    // the account's number: set by accounts.connect before the tab enters an instance, never changed after
	send   chan outbound   // messages for this tab; only its instance's loop sends into it and closes it
	tab    uint64          // this connection's number, server-wide: a newer tab has a higher one
	view   tabView         // what this tab was told, for the next snapshot's deltas (interest.go); only its instance's loop touches it

	// The run it plays, from its token and exodustWeb's sheet (since
	// 2026-12-28, plan step 22, runs.go): 0 and nil for the load bot and an
	// account with none, which play the players' prefab and are never saved.
	// session is the play session its token opened.
	run     int64
	session string
	sheet   *runSheet

	// lastYou is the last "you" message this tab got (protocol 12): only its instance's loop
	// touches it.
	lastYou []byte

	// keys are the keys this tab holds (a sim.Keys: moving, and jump), and yaw where
	// it looks (a physics.Angle), written by this tab's reader goroutine and
	// read by its instance's loop on every tick. Atomic, so both can touch
	// them at the same time safely. Held keys and a yaw are states, not
	// events: the loop only ever needs their latest values, so there is no
	// queue to fill up, and a message that arrives twice changes nothing.
	keys atomic.Uint32
	yaw  atomic.Uint32

	// pressed is the "latch": every key that went down (was up, now down)
	// since the last tick, even if it was already released. The reader only
	// adds bits (Or); the loop reads and empties it in one step (Swap) every
	// tick. Without it, a tap shorter than one tick (press and release both
	// between two ticks) would be lost: being fast must never cost you the input.
	pressed atomic.Uint32
}

// stateKey names whose state this tab's player's is (realm.go): its run, or
// its account when it has none.
func (c *client) stateKey() string { return stateKey(c.userID, c.run) }

// stateKey names the state of run (0: none) of account.
func stateKey(account string, run int64) string {
	if run == 0 {
		return "account " + account
	}
	return "run " + strconv.FormatInt(run, 10)
}

// outbound is one message for a tab: JSON text (the welcome) or binary (a
// snapshot).
type outbound struct {
	data   []byte
	binary bool
}

// nextTab numbers connections, 1, 2, 3…, server-wide.
var nextTab atomic.Uint64

// server holds what every connection needs.
type server struct {
	secret   []byte
	origins  []string
	accounts *accounts
	realm    *realm
}

// handleWS runs for as long as one tab is connected, in its own goroutine
// (net/http starts one per request).
func (s *server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.origins})
	if err != nil {
		return // Accept already answered with an HTTP error
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1024)

	// 1. The first message must be the token, within 5 seconds.
	authCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	_, data, err := conn.Read(authCtx)
	cancel()
	if err != nil {
		return
	}
	claims, err := verifyToken(string(data), s.secret)
	if err != nil {
		log.Printf("rejected connection: %v", err)
		conn.Close(websocket.StatusPolicyViolation, "invalid token")
		return
	}
	userID := claims.account

	c := &client{conn: conn, userID: userID, send: make(chan outbound, 16), tab: nextTab.Add(1),
		run: claims.run, session: claims.session}

	// The run it plays (since 2026-12-28): its sheet, from exodustWeb.
	// Without it the tab can't play: a run that couldn't be saved must not
	// play (Claude's default). The page tries again in a few seconds.
	if c.run != 0 {
		sheet, err := s.realm.src.sheet(c.run)
		if err != nil {
			log.Printf("account %s: run %d: %v", userID, c.run, err)
			conn.Close(closeUnavailable, "your run can't be loaded right now")
			return
		}
		if sheet.Account != userID {
			log.Printf("account %s: its token names run %d, which belongs to another account", userID, c.run)
			conn.Close(websocket.StatusPolicyViolation, "that run is not yours")
			return
		}
		c.sheet = &sheet
	}

	// 2. One tab per player, server-wide: this tab becomes the account's tab,
	//    and the one it replaces is disconnected, whatever instance it is in.
	//    That tab then leaves its instance through the normal path below.
	if old := s.accounts.connect(c); old != nil {
		go old.conn.Close(closeReplaced, "replaced by a newer tab")
	}
	defer s.accounts.disconnect(c)

	// 3. Into the realm's open world, if there is room.
	inst, result := s.realm.enter(c)
	switch result {
	case full:
		conn.Close(closeFull, "the instance is full")
		return
	case ended:
		conn.Close(websocket.StatusGoingAway, "the server is stopping")
		return
	}
	defer inst.exit(c)

	// 4. Writer goroutine: instance -> browser. It ends when the instance
	//    closes c.send (this tab left, or the instance ended).
	go func() {
		for msg := range c.send {
			kind := websocket.MessageText
			if msg.binary {
				kind = websocket.MessageBinary
			}
			if err := conn.Write(r.Context(), kind, msg.data); err != nil {
				return
			}
		}
	}()

	// 5. Reader (this goroutine): browser -> the keys this tab holds and where
	//    it looks. It ends when the connection does: the browser closed it, or
	//    the instance or a newer tab did.
	var before uint32  // keys in this tab's previous message; only this goroutine uses it
	var lastSeq uint64 // the highest input number seen on this connection
	for {
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var msg protocol.Input
		if err := json.Unmarshal(data, &msg); err != nil || msg.Type != "input" {
			log.Printf("account %s: ignored message %q", userID, data)
			continue
		}
		if msg.V != protocol.Version {
			// A page from before an update: it must reload to speak our version.
			conn.Close(closeOldVersion, "the game was updated: reload the page")
			return
		}
		if msg.Seq != 0 {
			if msg.Seq <= lastSeq {
				continue // an old or repeated input: a newer one already counted
			}
			lastSeq = msg.Seq
		}
		c.yaw.Store(msg.Yaw) // where it looks now
		k := uint32(keysOf(msg))
		c.keys.Store(k) // what is held now
		// A press is a key that is down now and was up before: k AND NOT before
		// (&^ in Go). Holding right and then adding up marks only up as pressed.
		c.pressed.Or(k &^ before)
		before = k
	}
}
