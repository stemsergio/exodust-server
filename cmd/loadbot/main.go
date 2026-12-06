// Command loadbot connects many fake players to a game server at once, makes
// them walk, and measures what they receive (plan step 9, 2026-12-05).
//
// It lives in the server's Go module (Sergio's choice that day, on Claude's
// options) so that it reads snapshots with package protocol, the same code the
// server writes them with, and checks that every delta adds up: a broken
// snapshot shows up here as an error, not as a glitch on someone's screen.
//
// It signs its own tokens, as accounts loadbot-1, loadbot-2..., with the key
// the server and exodustWeb share: GAME_TOKEN_SECRET, the same Base64 value
// the server reads (Secrets/server.env; never commit it). Run it on your
// machine, against your own server:
//
//	go run ./cmd/loadbot -url ws://localhost:8080/ws -bots 50 -for 1m
//
// Every second it prints a line: bots connected, what they receive in total
// and per bot, how many entities each one sees on average, keyframes, and
// problems; at the end, a summary. Ctrl+C ends it early.
//
// Bots take seats like any player: a map holds 100 unless it says otherwise,
// and the server turns the rest away with code 4002 ("full").
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"
)

// config is what every bot needs.
type config struct {
	url       string
	secret    []byte
	walkEvery time.Duration
}

func main() {
	url := flag.String("url", "ws://localhost:8080/ws", "the game server's WebSocket address")
	bots := flag.Int("bots", 10, "how many fake players")
	duration := flag.Duration("for", time.Minute, "how long the test lasts")
	walkEvery := flag.Duration("walk", 2*time.Second, "about how often each bot changes direction")
	flag.Parse()
	if *bots < 1 || *walkEvery <= 0 || *duration <= 0 {
		log.Fatal("loadbot: -bots must be at least 1, and -for and -walk above 0")
	}
	secret, err := loadSecret()
	if err != nil {
		log.Fatalf("loadbot: %v (set it to the server's key, from Secrets/server.env)", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt) // Ctrl+C ends it early
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()

	cfg := config{url: *url, secret: secret, walkEvery: *walkEvery}
	var st stats
	fmt.Printf("loadbot: %d bots against %s for %s\n", *bots, *url, *duration)
	start := time.Now()
	go report(ctx, &st, *bots, start)

	var wg sync.WaitGroup
	for n := 1; n <= *bots && ctx.Err() == nil; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runBot(ctx, n, cfg, &st)
		}()
		// Not everyone in the same instant, as real players wouldn't: 50 a second.
		select {
		case <-ctx.Done():
		case <-time.After(20 * time.Millisecond):
		}
	}
	wg.Wait()
	summarize(&st, time.Since(start))
}

// loadSecret reads the key the server shares with exodustWeb, as the server
// does (cmd/server/auth.go).
func loadSecret() ([]byte, error) {
	b64 := os.Getenv("GAME_TOKEN_SECRET")
	if b64 == "" {
		return nil, errors.New("GAME_TOKEN_SECRET is not set")
	}
	return base64.StdEncoding.DecodeString(b64)
}

// ----------------------------------------------------------------- what the bots measure

// stats are counters every bot adds to as it goes.
type stats struct {
	connected     atomic.Int64 // bots connected right now
	mostConnected atomic.Int64 // the most at once
	messages      atomic.Int64 // messages received
	bytes         atomic.Int64 // bytes received
	snapshots     atomic.Int64 // snapshots received
	inView        atomic.Int64 // entities in view, added up after every snapshot: / snapshots = the average
	keyframes     atomic.Int64 // snapshots that started over
	full          atomic.Int64 // bots the server turned away: no room
	failed        atomic.Int64 // bots that couldn't connect, or were cut off
	broken        atomic.Int64 // messages that didn't read, or deltas that didn't add up
}

// connect counts a bot in, keeping the most at once.
func (s *stats) connect() {
	now := s.connected.Add(1)
	for {
		most := s.mostConnected.Load()
		if now <= most || s.mostConnected.CompareAndSwap(most, now) {
			return
		}
	}
}

// totals is a reading of the counters that grow.
type totals struct{ messages, bytes, snapshots, inView, keyframes int64 }

func (s *stats) totals() totals {
	return totals{s.messages.Load(), s.bytes.Load(), s.snapshots.Load(), s.inView.Load(), s.keyframes.Load()}
}

// report prints a line every second until ctx ends.
func report(ctx context.Context, st *stats, bots int, start time.Time) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var last totals
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		now := st.totals()
		connected := st.connected.Load()
		perBot := int64(0)
		if connected > 0 {
			perBot = (now.bytes - last.bytes) / connected
		}
		fmt.Printf("%6s  connected %d/%d  in %s/s (%s/s each)  %d msg/s  view %.1f  keyframes %d  full %d  failed %d  broken %d\n",
			time.Since(start).Round(time.Second), connected, bots,
			size(now.bytes-last.bytes), size(perBot), now.messages-last.messages,
			average(now.inView-last.inView, now.snapshots-last.snapshots),
			now.keyframes-last.keyframes, st.full.Load(), st.failed.Load(), st.broken.Load())
		last = now
	}
}

// summarize prints the whole run.
func summarize(st *stats, took time.Duration) {
	t := st.totals()
	seconds := took.Seconds()
	most := st.mostConnected.Load()
	perBot := 0.0
	if most > 0 && seconds > 0 {
		perBot = float64(t.bytes) / float64(most) / seconds
	}
	fmt.Printf("\nsummary: %s, at most %d bots connected\n", took.Round(time.Second), most)
	fmt.Printf("  received %s in %d messages: %s/s, about %s/s per bot\n",
		size(t.bytes), t.messages, size(int64(float64(t.bytes)/seconds)), size(int64(perBot)))
	fmt.Printf("  %d snapshots, %.1f entities in view on average, %d keyframes\n",
		t.snapshots, average(t.inView, t.snapshots), t.keyframes)
	fmt.Printf("  turned away (full) %d, failed %d, broken %d\n", st.full.Load(), st.failed.Load(), st.broken.Load())
}

func average(sum, count int64) float64 {
	if count == 0 {
		return 0
	}
	return float64(sum) / float64(count)
}

// size writes a number of bytes for people: 512 B, 3.4 KB, 1.2 MB.
func size(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}
