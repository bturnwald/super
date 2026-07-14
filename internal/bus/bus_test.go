package bus

import (
	"bas-supervisor/internal/model"
	"testing"
	"time"
)

// TestPublishAllPreservesPathOnWildcard guards against a regression where
// wildcard ("*") subscribers — the WebSocket hub's "subscribe to everything"
// mode and the history recorder — received every event with Path clobbered
// to the literal "*" instead of the real point path, because "*" was both
// the internal routing key for wildcard subscribers and (by reuse of
// Publish) the value written into the delivered Event itself.
func TestPublishAllPreservesPathOnWildcard(t *testing.T) {
	b := New()
	ch, unsub := b.SubscribeAll()
	defer unsub()

	const path = "/net/x/dev/pt1"
	b.PublishAll(path, model.NewValue(42.0))

	select {
	case ev := <-ch:
		if ev.Path != path {
			t.Fatalf("wildcard subscriber got Path %q, want %q", ev.Path, path)
		}
		if ev.Value.Raw != 42.0 {
			t.Fatalf("wildcard subscriber got Value.Raw %v, want 42.0", ev.Value.Raw)
		}
	case <-time.After(time.Second):
		t.Fatal("wildcard subscriber received no event")
	}
}

// TestPublishAllDeliversToBothPathAndWildcardSubscribers confirms a single
// PublishAll call reaches both an exact-path subscriber and a wildcard
// subscriber, each with the correct path.
func TestPublishAllDeliversToBothPathAndWildcardSubscribers(t *testing.T) {
	b := New()
	const path = "/net/x/dev/pt1"

	pathCh, unsubPath := b.Subscribe(path)
	defer unsubPath()
	allCh, unsubAll := b.SubscribeAll()
	defer unsubAll()

	b.PublishAll(path, model.NewValue(true))

	select {
	case ev := <-pathCh:
		if ev.Path != path {
			t.Fatalf("path subscriber got Path %q, want %q", ev.Path, path)
		}
	case <-time.After(time.Second):
		t.Fatal("path subscriber received no event")
	}

	select {
	case ev := <-allCh:
		if ev.Path != path {
			t.Fatalf("wildcard subscriber got Path %q, want %q", ev.Path, path)
		}
	case <-time.After(time.Second):
		t.Fatal("wildcard subscriber received no event")
	}
}
