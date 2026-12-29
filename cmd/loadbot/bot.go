package main

// One fake player: it connects as a browser does, walks around like a restless
// player, and checks every snapshot it receives.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"

	"exodust/server/protocol"
)

// runBot is bot number n, from connecting until ctx ends or the server lets
// it go.
func runBot(ctx context.Context, n int, cfg config, st *stats) {
	account := fmt.Sprintf("loadbot-%d", n)
	token, err := mintToken(cfg.secret, account, time.Now())
	if err != nil {
		st.failed.Add(1)
		log.Printf("%s: %v", account, err)
		return
	}
	conn, _, err := websocket.Dial(ctx, cfg.url, nil)
	if err != nil {
		if ctx.Err() == nil {
			st.failed.Add(1)
			log.Printf("%s: %v", account, err)
		}
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 20) // a keyframe in a crowd can be large
	if err := conn.Write(ctx, websocket.MessageText, []byte(token)); err != nil {
		st.failed.Add(1)
		return
	}
	st.connect()
	defer st.connected.Add(-1)

	walking, stopWalking := context.WithCancel(ctx)
	defer stopWalking()
	go walk(walking, conn, n, cfg.walkEvery)

	var seen tracked
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			switch {
			case ctx.Err() != nil: // the run is over
			case websocket.CloseStatus(err) == websocket.StatusCode(protocol.CloseFull):
				st.full.Add(1)
			default:
				st.failed.Add(1)
				log.Printf("%s: %v", account, err)
			}
			return
		}
		st.messages.Add(1)
		st.bytes.Add(int64(len(data)))

		if kind == websocket.MessageText {
			var welcome protocol.Welcome
			if err := json.Unmarshal(data, &welcome); err == nil && welcome.Type == "you" && welcome.V == protocol.Version {
				continue // its own screen (since protocol 12): nothing for a bot to check
			}
			if err := json.Unmarshal(data, &welcome); err != nil || welcome.Type != "welcome" || welcome.V != protocol.Version {
				st.broken.Add(1)
				log.Printf("%s: not a welcome of version %d: %.200s", account, protocol.Version, data)
				return
			}
			continue
		}

		snapshot, err := protocol.ReadSnapshot(data)
		if err == nil {
			err = seen.apply(snapshot)
		}
		if err != nil {
			st.broken.Add(1)
			log.Printf("%s: %v", account, err)
			return
		}
		st.snapshots.Add(1)
		st.inView.Add(int64(len(seen.entities)))
		if snapshot.Keyframe {
			st.keyframes.Add(1)
		}
	}
}

// mintToken signs a token for account, like exodustWeb's GameController.Token:
// HS256, from protocol.TokenIssuer to protocol.TokenAudience, valid for a minute.
func mintToken(secret []byte, account string, now time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Issuer:    protocol.TokenIssuer,
		Audience:  jwt.ClaimStrings{protocol.TokenAudience},
		Subject:   account,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

// directions are what a bot may hold: nothing (it stops), or one of 8 ways,
// as the stick on a phone does.
var directions = []protocol.Input{
	{},
	{Forward: true},
	{Forward: true, Right: true},
	{Right: true},
	{Back: true, Right: true},
	{Back: true},
	{Back: true, Left: true},
	{Left: true},
	{Forward: true, Left: true},
}

// walk makes a bot wander: every half to one and a half times `every`, it
// picks a direction (or stops) and looks somewhere at random. Its randomness
// is seeded by its number, so a run walks the same way every time.
func walk(ctx context.Context, conn *websocket.Conn, n int, every time.Duration) {
	rng := rand.New(rand.NewPCG(uint64(n), 0x10adb07))
	for seq := uint64(1); ; seq++ {
		in := directions[rng.IntN(len(directions))]
		in.V, in.Type, in.Seq, in.Yaw = protocol.Version, "input", seq, rng.Uint32()
		data, err := json.Marshal(in)
		if err != nil {
			return
		}
		if conn.Write(ctx, websocket.MessageText, data) != nil {
			return // the connection or the run is over
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every/2 + time.Duration(rng.Int64N(int64(every)))):
		}
	}
}

// tracked is the world as one bot has been told it, to check that every
// snapshot adds up: a change or a departure of an entity it never heard of, or
// an arrival of one it already sees, means the server's deltas are wrong.
type tracked struct {
	entities map[uint32]protocol.Entity
	started  bool
}

func (t *tracked) apply(s protocol.Snapshot) error {
	if t.entities == nil {
		t.entities = map[uint32]protocol.Entity{}
	}
	if !t.started && !s.Keyframe {
		return errors.New("the first snapshot is not a keyframe")
	}
	t.started = true
	if s.Keyframe {
		clear(t.entities)
	}
	for _, e := range s.Entered {
		if _, already := t.entities[e.ID]; already {
			return fmt.Errorf("tick %d: entity %d entered, but it was already in view", s.Tick, e.ID)
		}
		t.entities[e.ID] = e
	}
	for _, c := range s.Changed {
		e, ok := t.entities[c.ID]
		if !ok {
			return fmt.Errorf("tick %d: entity %d changed, but it never entered", s.Tick, c.ID)
		}
		if c.Fields&protocol.ChangedXY != 0 {
			e.X, e.Y = c.X, c.Y
		}
		if c.Fields&protocol.ChangedZ != 0 {
			e.Z = c.Z
		}
		if c.Fields&protocol.ChangedHeading != 0 {
			e.Heading = c.Heading
		}
		t.entities[c.ID] = e
	}
	for _, id := range s.Left {
		if _, ok := t.entities[id]; !ok {
			return fmt.Errorf("tick %d: entity %d left, but it never entered", s.Tick, id)
		}
		delete(t.entities, id)
	}
	return nil
}
