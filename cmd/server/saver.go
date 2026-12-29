package main

// Saving the game almost at once, for everyone (plan step 22, part 2,
// 2026-12-28; ../../GAMEPLAY.md, "F" and "G"). Sergio asked for it to be
// modelled on what AAA MMOs do, or better. Claude's design, which he chose:
//
//   - Results. The game produces results: facts (an item taken, gold, growth,
//     a story map reached; parts 5 to 7), which always count, in order, once;
//     and states (where a character is, later its bars and effects), the
//     newest winning. Every result has an id of its own.
//   - The journal. Each tick's results are appended to a journal on this
//     server's disk and flushed to it before anything else happens to them:
//     a few milliseconds after the tick, they survive a crash (the "log" of
//     the research on MMO persistence; WoW-style servers lose minutes, EVE
//     waits on its database).
//   - The sender. Then they go to exodustWeb, one batch at a time, which
//     applies each in one transaction and keeps the ids it applied, so a
//     batch sent twice (after a crash or a timeout) changes nothing the
//     second time. Only then do they leave the journal. If exodustWeb is down,
//     they wait on the disk and the game goes on; on start, the journal's
//     unconfirmed results go first.
//   - Play sessions. Each token opens a new session for its character, and
//     the newest wins: exodustWeb refuses states from an older one, and says
//     so; this server then closes the tab still playing it there ("opened
//     elsewhere"). Facts always count.
//
// The journal is one file per realm, lines of JSON, one result each, in
// JOURNAL_DIR (by default %LOCALAPPDATA%\Exodust\journal, as the model store's
// default folder), never in the repo or OneDrive. An "ack" file beside it
// keeps the last result exodustWeb confirmed; once everything is confirmed
// and the file has grown, it starts again empty.
//
//	POST {EXODUST_WEB_URL}/internal/results
//	X-Game-Server-Key: {GAME_SERVER_API_KEY}
//	{"realm":1,"results":[{"id":"9f0c…","run":12,"session":"…","kind":"state",
//	                       "at":"2026-12-28T18:04:05Z","state":{...savedState...}}]}
//
// exodustWeb (InternalResultsController) answers 200 with the sessions it
// refused, if any: {"refused":[{"run":12,"session":"…"}]}.

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// result is one thing to save, as exodustWeb reads it.
type result struct {
	Seq     uint64      `json:"seq"`     // its place in this server's journal; exodustWeb ignores it
	ID      string      `json:"id"`      // 32 hex digits: exodustWeb applies each id once
	Run     int64       `json:"run"`     // exodustWeb's run id (since 2026-12-28 accounts have runs)
	Session string      `json:"session"` // the play session it happened in
	Kind    string      `json:"kind"`    // "state": the newest wins, from the run's current session only; "gold" and "item": facts, always
	At      time.Time   `json:"at"`      // when, in UTC: for people reading it, never for the game
	State   *savedState `json:"state,omitempty"`

	// Facts (since 2026-12-28, plan step 22, part 7): "gold" changes the run's carried gold, bank
	// and WarTokens by Gold, Bank and WarTokens; "item" says what one stack of its bag is now
	// (Count 0: gone).
	Gold      *int64    `json:"gold,omitempty"`
	Bank      *int64    `json:"bank,omitempty"`
	WarTokens *int64    `json:"warTokens,omitempty"`
	Item      *itemFact `json:"item,omitempty"`
}

// itemFact is one stack of a run's bag as it is now: its id (32 hex digits, the game's ItemID),
// its item's name, how many, and its slot.
type itemFact struct {
	ID    string `json:"id"`
	Item  string `json:"item"`
	Count int    `json:"count"`
	Slot  int    `json:"slot"`
}

// The saver's settings (Claude's defaults, 2026-12-28).
const (
	saveBatch       = 256              // results per request to exodustWeb
	saveRetryFirst  = time.Second      // the first wait after a failed request...
	saveRetryLast   = 10 * time.Second // ...doubling up to this
	journalRestart  = 4 << 20          // once all is confirmed, a journal past 4 MB starts again empty
	journalLineSize = 64 << 10         // the longest line the journal reads back
)

// saver writes results to the journal and sends them to exodustWeb, from two
// goroutines of its own; instances hand results over with submit, which
// never waits.
type saver struct {
	src     mapSource
	realmID int
	path    string // the journal
	ackPath string // the last sequence number exodustWeb confirmed

	// ended is told of every session exodustWeb refused: the tab still
	// playing it here is closed. Set before start; called from the sender.
	ended func(run int64, session string)

	mu    sync.Mutex
	queue []result      // submitted, not yet in the journal
	wake  chan struct{} // the writer has something to do
	stop  chan struct{} // closed by close: write what is left and end

	pmu     sync.Mutex
	pending []result      // in the journal, not yet confirmed by exodustWeb, in order
	pwake   chan struct{} // the sender has something to do
	seq     uint64        // the last sequence number given (writer only, after start)

	file      *os.File // the writer's
	written   chan struct{}
	sent      chan struct{}
	confirmed uint64 // the last sequence number confirmed (sender only)
}

// newSaver opens realm realmID's journal in dir and reads back what
// exodustWeb never confirmed. It returns nil (saving off, with a log line) if
// exodustWeb isn't configured, and an error if the journal can't be used:
// playing without saving would lose what players earn.
func newSaver(src mapSource, realmID int, dir string) (*saver, error) {
	if !src.configured() {
		log.Print("saving: EXODUST_WEB_URL or GAME_SERVER_API_KEY is not set; nothing will be saved")
		return nil, nil
	}
	if dir == "" {
		base, err := os.UserCacheDir() // %LOCALAPPDATA% on Windows
		if err != nil {
			return nil, fmt.Errorf("saving: no JOURNAL_DIR, and no folder for it: %w", err)
		}
		dir = filepath.Join(base, "Exodust", "journal")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("saving: the journal's folder: %w", err)
	}
	sv := &saver{
		src:     src,
		realmID: realmID,
		path:    filepath.Join(dir, fmt.Sprintf("realm-%d.jsonl", realmID)),
		ackPath: filepath.Join(dir, fmt.Sprintf("realm-%d.ack", realmID)),
		wake:    make(chan struct{}, 1),
		stop:    make(chan struct{}),
		pwake:   make(chan struct{}, 1),
		written: make(chan struct{}),
		sent:    make(chan struct{}),
	}
	if err := sv.readBack(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(sv.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("saving: opening the journal: %w", err)
	}
	sv.file = f
	log.Printf("saving: journal %s; %d results waiting for exodustWeb", sv.path, len(sv.pending))
	return sv, nil
}

// readBack reads the journal: every result after the last one exodustWeb
// confirmed is pending again, in order. A last line cut short by a crash was
// never flushed, so never confirmed to anyone: it is dropped.
func (sv *saver) readBack() error {
	if b, err := os.ReadFile(sv.ackPath); err == nil {
		sv.confirmed, _ = strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	}
	sv.seq = sv.confirmed
	f, err := os.Open(sv.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("saving: reading the journal: %w", err)
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 0, 4096), journalLineSize)
	for lines.Scan() {
		var r result
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil || r.ID == "" {
			log.Printf("saving: a broken line in the journal, skipped (%v)", err)
			continue
		}
		sv.seq = max(sv.seq, r.Seq)
		if r.Seq > sv.confirmed {
			sv.pending = append(sv.pending, r)
		}
	}
	return lines.Err()
}

// start runs the writer and the sender. Call once.
func (sv *saver) start() {
	go sv.writer()
	go sv.sender()
	if len(sv.pending) > 0 {
		sv.signal(sv.pwake)
	}
}

// submit hands results over to be saved. It never waits, so an instance's
// loop can call it from the tick. A nil saver saves nothing.
func (sv *saver) submit(rs ...result) {
	if sv == nil || len(rs) == 0 {
		return
	}
	now := time.Now().UTC()
	sv.mu.Lock()
	for _, r := range rs {
		r.ID = newResultID()
		r.At = now
		sv.queue = append(sv.queue, r)
	}
	sv.mu.Unlock()
	sv.signal(sv.wake)
}

// signal wakes a goroutine waiting on ch, without ever waiting itself.
func (sv *saver) signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// writer appends what was submitted to the journal and flushes it to disk,
// then hands it to the sender. When the journal holds nothing unconfirmed and
// has grown, it starts it again empty.
func (sv *saver) writer() {
	defer close(sv.written)
	for {
		stopping := false
		select {
		case <-sv.wake:
		case <-sv.stop:
			stopping = true
		}
		sv.mu.Lock()
		batch := sv.queue
		sv.queue = nil
		sv.mu.Unlock()

		if len(batch) > 0 {
			var buf bytes.Buffer
			for i := range batch {
				sv.seq++
				batch[i].Seq = sv.seq
				line, _ := json.Marshal(batch[i]) // plain fields: it can't fail
				buf.Write(line)
				buf.WriteByte('\n')
			}
			if _, err := sv.file.Write(buf.Bytes()); err != nil {
				log.Printf("saving: writing the journal: %v", err)
			}
			if err := sv.file.Sync(); err != nil {
				log.Printf("saving: flushing the journal: %v", err)
			}
			sv.pmu.Lock()
			sv.pending = append(sv.pending, batch...)
			sv.pmu.Unlock()
			sv.signal(sv.pwake)
		}
		sv.restartIfDone()
		if stopping {
			return
		}
	}
}

// restartIfDone empties the journal once exodustWeb confirmed all of it and it
// has grown past journalRestart. The writer's own: it alone writes the file.
func (sv *saver) restartIfDone() {
	sv.pmu.Lock()
	idle := len(sv.pending) == 0
	sv.pmu.Unlock()
	if !idle {
		return
	}
	if info, err := sv.file.Stat(); err != nil || info.Size() < journalRestart {
		return
	}
	if err := sv.file.Truncate(0); err != nil {
		log.Printf("saving: starting the journal again: %v", err)
	}
}

// sender sends what is in the journal to exodustWeb, one batch at a time, in
// order, until it is confirmed; it waits longer after each failure. It ends
// once close has asked it to and nothing is left, or the time is up.
func (sv *saver) sender() {
	defer close(sv.sent)
	retry := saveRetryFirst
	lastProblem := ""
	for {
		// Whether the writer is done, asked before looking at pending: all it
		// ever added is in pending by then.
		writerDone := false
		select {
		case <-sv.written:
			writerDone = true
		default:
		}
		sv.pmu.Lock()
		batch := sv.pending[:min(len(sv.pending), saveBatch)]
		batch = append([]result(nil), batch...) // our own copy: the writer appends to pending meanwhile
		waiting := len(sv.pending)
		sv.pmu.Unlock()

		if len(batch) == 0 {
			if writerDone {
				return // closing, and nothing more will come
			}
			select {
			case <-sv.pwake:
			case <-sv.written:
			}
			continue
		}

		refused, err := sv.post(batch)
		if err != nil {
			if err.Error() != lastProblem {
				log.Printf("saving: %v; %d results wait in the journal, trying again", err, waiting)
				lastProblem = err.Error()
			}
			time.Sleep(retry) // even while closing: close stops waiting for us when its time is up
			retry = min(2*retry, saveRetryLast)
			continue
		}
		if lastProblem != "" {
			log.Print("saving: exodustWeb confirms again")
			lastProblem = ""
		}
		retry = saveRetryFirst

		last := batch[len(batch)-1].Seq
		sv.pmu.Lock()
		sv.pending = sv.pending[len(batch):]
		sv.pmu.Unlock()
		sv.confirmed = last
		if err := os.WriteFile(sv.ackPath, []byte(strconv.FormatUint(last, 10)), 0o600); err != nil {
			log.Printf("saving: writing what is confirmed: %v", err)
		}
		for _, r := range refused {
			if sv.ended != nil {
				sv.ended(r.Run, r.Session)
			}
		}
		sv.signal(sv.wake) // the writer may start the journal again
	}
}

// refusal is a session exodustWeb refused a state from.
type refusal struct {
	Run     int64  `json:"run"`
	Session string `json:"session"`
}

// post sends one batch to exodustWeb and returns the sessions it refused.
func (sv *saver) post(batch []result) ([]refusal, error) {
	body, err := json.Marshal(struct {
		Realm   int      `json:"realm"`
		Results []result `json:"results"`
	}{sv.realmID, batch})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, sv.src.baseURL+"/internal/results", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Game-Server-Key", sv.src.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := sv.src.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending results to exodustWeb: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("exodustWeb answered %s to the results: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	var answer struct {
		Refused []refusal `json:"refused"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("reading exodustWeb's answer to the results: %w", err)
	}
	return answer.Refused, nil
}

// close writes what is left to the journal, then waits up to wait for
// exodustWeb to confirm it all: the server is stopping. What isn't confirmed
// by then stays in the journal for the next start.
func (sv *saver) close(wait time.Duration) {
	if sv == nil {
		return
	}
	close(sv.stop)
	<-sv.written
	select {
	case <-sv.sent:
	case <-time.After(wait):
		sv.pmu.Lock()
		left := len(sv.pending)
		sv.pmu.Unlock()
		log.Printf("saving: stopping with %d results still in the journal; they go first next time", left)
	}
	sv.file.Close()
}

// newResultID returns 32 random hex digits.
func newResultID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on the systems Go supports
	}
	return hex.EncodeToString(b[:])
}
