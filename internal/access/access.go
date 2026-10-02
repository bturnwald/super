// Package access holds the supervisor's cached view of who may use it.
//
// Session tokens are verified offline against the embedded public key, which is
// what lets a supervisor keep working when the WAN is down. The cost is that a
// signature alone cannot tell us a user's access was revoked or their password
// changed — the token stays cryptographically valid until it expires. This
// cache is the missing half: the cloud is polled for the current member list,
// and the auth middleware checks tokens against it.
package access

import "sync"

// List is the last known set of users with access to this supervisor, keyed by
// user ID, holding the token version each one is currently on. Safe for
// concurrent use.
type List struct {
	mu        sync.RWMutex
	entries   map[string]int
	populated bool
}

func NewList() *List {
	return &List{entries: map[string]int{}}
}

// Set replaces the cached list with a fresh one from the cloud.
func (l *List) Set(entries map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = entries
	l.populated = true
}

// Populated reports whether the list has ever been fetched.
func (l *List) Populated() bool {
	if l == nil {
		return false
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.populated
}

// Allow reports whether a token for userID stamped with tokenVersion is still
// good.
//
// It deliberately fails OPEN when the list has never been fetched — a
// supervisor that booted without a working uplink would otherwise refuse every
// login, locking technicians out of a building precisely when something is
// already wrong. A nil List behaves the same way, so callers that do not sync
// (tests, offline builds) keep working.
//
// Once the list has been fetched it fails CLOSED: a user missing from it has
// had their access removed. A stale list is still the last known truth and is
// enforced as such — revocations that happened during an outage cannot be known
// until the uplink returns.
func (l *List) Allow(userID string, tokenVersion int) bool {
	if l == nil {
		return true
	}
	l.mu.RLock()
	defer l.mu.RUnlock()

	if !l.populated {
		return true
	}
	current, ok := l.entries[userID]
	if !ok {
		return false
	}
	// Not "==": a token minted after our last sync is legitimately ahead of the
	// cached version, and must not be rejected for being too new.
	return tokenVersion >= current
}
