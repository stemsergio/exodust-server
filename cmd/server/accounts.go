package main

import (
	"sync"

	"exodust/server/sim"
)

// accounts knows every account that has connected since the server started:
// its player number, and which tab is its current one.
//
// It lives above the instances because both rules are server-wide: an account
// keeps the same number in every instance, and it plays in one tab at most in
// the whole server (in a dungeon or in the open world, never both).
//
// Many connection goroutines use it at once, so a mutex guards it. It holds no
// world state: that stays inside each instance's loop goroutine.
type accounts struct {
	mu         sync.Mutex
	players    map[string]sim.PlayerID // account (user id from the token) -> player number
	tabs       map[string]*client      // account -> its current tab
	lastPlayer sim.PlayerID            // the last number handed out
}

func newAccounts() *accounts {
	return &accounts{players: map[string]sim.PlayerID{}, tabs: map[string]*client{}}
}

// connect makes c its account's current tab, and gives the account a player
// number the first time it is seen. It returns the tab c replaces, if any:
// the caller disconnects that one (one tab per player).
func (a *accounts) connect(c *client) (replaced *client) {
	a.mu.Lock()
	defer a.mu.Unlock()

	id, known := a.players[c.userID]
	if !known {
		a.lastPlayer++
		id = a.lastPlayer
		a.players[c.userID] = id
	}
	c.player = id // set before the tab enters an instance, never changed after

	replaced = a.tabs[c.userID]
	a.tabs[c.userID] = c
	return replaced
}

// closeSession closes the tab still playing run in play session session, if
// there is one: exodustWeb refused that session's saves, since a newer one
// plays the run elsewhere (another realm, another tab; plan step 22's play
// sessions, saver.go). The saver calls it, from its own goroutine.
func (a *accounts) closeSession(run int64, session string) {
	a.mu.Lock()
	var gone []*client
	for _, c := range a.tabs {
		if c.run == run && c.session == session {
			gone = append(gone, c)
		}
	}
	a.mu.Unlock()
	for _, c := range gone {
		go c.conn.Close(closeReplaced, "your run was opened elsewhere")
	}
}

// disconnect forgets c as its account's current tab, unless a newer tab has
// already taken its place (then the newer one stays).
func (a *accounts) disconnect(c *client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tabs[c.userID] == c {
		delete(a.tabs, c.userID)
	}
}
