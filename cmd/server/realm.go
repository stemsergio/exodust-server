package main

import (
	"sync"
	"sync/atomic"
)

// A realm is one game world, like a realm in WoW: its own players and one
// fixed open-world instance, which plays the map chosen for the realm in
// exodustWeb's Server page. This server runs one realm (REALM_ID); later it
// will also open temporary instances (dungeons, events, matches) for it.
type realm struct {
	id int

	// world is the open-world instance that new tabs enter. An atomic
	// pointer: many connection goroutines read it while replace swaps it.
	world atomic.Pointer[instance]

	mu           sync.Mutex // one replace at a time
	lastInstance int        // the last instance number handed out; guarded by mu
}

// newRealm starts realm id with its open world playing m.
func newRealm(id int, m playedMap) *realm {
	r := &realm{id: id}
	r.mu.Lock()
	r.world.Store(r.openInstance(openWorld, m))
	r.mu.Unlock()
	return r
}

// openInstance starts a new instance for the realm. The caller holds r.mu.
func (r *realm) openInstance(kind instanceKind, m playedMap) *instance {
	r.lastInstance++
	return newInstance(r.lastInstance, kind, m)
}

// enter puts tab c in the realm's open world. It returns false if there is
// no room.
func (r *realm) enter(c *client) (*instance, bool) {
	for {
		inst := r.world.Load()
		switch inst.enter(c) {
		case entered:
			return inst, true
		case full:
			return nil, false
		case ended:
			// The open world was replaced while we knocked: the new one is
			// already in r.world (replace stores it before closing the old).
		}
	}
}

// replace swaps the open world for a new instance playing m. The new instance
// starts first and becomes the one new tabs enter; then the old one closes,
// disconnecting everyone in it with closeMapChanged. Their browsers reconnect
// and land in the new map. Positions start over: the old world state goes
// with the old instance.
func (r *realm) replace(m playedMap) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.world.Swap(r.openInstance(openWorld, m))
	old.close(closeMapChanged, "the map changed")
}
