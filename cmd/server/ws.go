package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"exodust/server/sim"
)

// client is one connected browser tab.
type client struct {
	conn   *websocket.Conn // the connection, so the loop can close it (one tab per player)
	userID string       // the account, from the token
	player sim.PlayerID // the account's number in the game; only the loop goroutine touches it
	send   chan string  // messages for this tab; only the loop goroutine sends into it and closes it

	// keys are the arrows this tab holds (a sim.Keys), written by this tab's
	// reader goroutine and read by the loop goroutine on every tick. Atomic,
	// so both can touch it at the same time safely. A held arrow is a state,
	// not an event: the loop only ever needs its latest value, so there is no
	// queue to fill up, and a message that arrives twice changes nothing.
	keys atomic.Uint32

	// pressed is the "latch": every key that went down (was up, now down)
	// since the last tick, even if it was already released. The reader only adds bits (Or); the loop
	// reads and empties it in one step (Swap) every tick. Without it, a tap
	// shorter than one tick (press and release both between two ticks) would
	// be lost: being fast must never cost you the input.
	pressed atomic.Uint32
}

// server holds what every connection needs to reach the loop.
type server struct {
	secret  []byte
	origins []string
	join    chan *client
	leave   chan *client
}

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
	userID, err := verifyToken(string(data), s.secret)
	if err != nil {
		log.Printf("rejected connection: %v", err)
		conn.Close(websocket.StatusPolicyViolation, "invalid token")
		return
	}

	c := &client{conn: conn, userID: userID, send: make(chan string, 16)}
	s.join <- c
	defer func() { s.leave <- c }()

	// 2. Writer goroutine: loop -> browser.
	go func() {
		for line := range c.send {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(line)); err != nil {
				return
			}
		}
	}()

	// 3. Reader (this goroutine): browser -> the arrows this tab holds.
	var before uint32 // keys in this tab's previous message; only this goroutine uses it
	for {
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var msg inputMsg
		if err := json.Unmarshal(data, &msg); err != nil || msg.Type != "input" {
			log.Printf("account %s: ignored message %q", userID, data)
			continue
		}
		k := uint32(msg.keys())
		c.keys.Store(k) // what is held now
		// A press is a key that is down now and was up before: k AND NOT before
		// (&^ in Go). Holding right and then adding up marks only up as pressed.
		c.pressed.Or(k &^ before)
		before = k
	}
}
