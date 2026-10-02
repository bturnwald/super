package access

import "testing"

// A supervisor that has never reached the cloud must not lock everyone out —
// technicians need to work on a building precisely when things are broken.
func TestFailsOpenBeforeFirstSync(t *testing.T) {
	l := NewList()
	if l.Populated() {
		t.Error("a new list should not report itself as synced")
	}
	if !l.Allow("anyone", 0) {
		t.Error("unsynced list refused a user; an offline supervisor would be unusable")
	}
}

// A nil list is how callers opt out of the check entirely.
func TestNilListAllowsEverything(t *testing.T) {
	var l *List
	if !l.Allow("anyone", 0) {
		t.Error("nil list refused a user")
	}
	if l.Populated() {
		t.Error("nil list should not report as populated")
	}
}

func TestEnforcesOnceSynced(t *testing.T) {
	l := NewList()
	l.Set(map[string]int{"alice": 2, "bob": 0})

	cases := []struct {
		name    string
		user    string
		version int
		want    bool
	}{
		{"current token", "alice", 2, true},
		{"token predating a password change", "alice", 1, false},
		{"token from before any change", "alice", 0, false},
		{"user at version zero", "bob", 0, true},
		{"user whose access was removed", "carol", 0, false},
		// The cache can lag a fresh login: a token minted after our last sync
		// is legitimately ahead and must not be refused for being too new.
		{"token newer than the cached version", "alice", 3, true},
	}

	for _, tc := range cases {
		if got := l.Allow(tc.user, tc.version); got != tc.want {
			t.Errorf("%s: Allow(%q, %d) = %v, want %v", tc.name, tc.user, tc.version, got, tc.want)
		}
	}
}

// Once the list is known, a removed user must be refused rather than falling
// back to the permissive pre-sync behaviour.
func TestRevocationTakesEffect(t *testing.T) {
	l := NewList()
	l.Set(map[string]int{"alice": 0, "bob": 0})
	if !l.Allow("bob", 0) {
		t.Fatal("bob should have access before removal")
	}

	l.Set(map[string]int{"alice": 0}) // bob removed in the cloud console
	if l.Allow("bob", 0) {
		t.Error("bob still allowed after his access was revoked")
	}
	if !l.Allow("alice", 0) {
		t.Error("alice lost access when bob was removed")
	}
}

func TestConcurrentUse(t *testing.T) {
	l := NewList()
	l.Set(map[string]int{"alice": 1})

	done := make(chan struct{})
	go func() {
		for i := 0; i < 500; i++ {
			l.Set(map[string]int{"alice": 1, "bob": i})
		}
		close(done)
	}()
	for i := 0; i < 500; i++ {
		l.Allow("alice", 1)
		l.Populated()
	}
	<-done
}
