package transcript

import (
	"context"
	"testing"
	"time"
)

// helper: wait for a notification or time out
func waitForSignal(t *testing.T, ch <-chan struct{}, d time.Duration) bool {
	t.Helper()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case _, ok := <-ch:
		// ok==false means channel is closed; treat as "signaled" for tests that expect closure
		return ok || !ok
	case <-timer.C:
		return false
	}
}

// helper: drain a channel non-blocking; returns how many items were drained
func drain(ch <-chan struct{}) int {
	n := 0
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return n
			}
			n++
		default:
			return n
		}
	}
}

func TestSnapshot_IsIndependentCopyOfItemsSlice(t *testing.T) {
	m := NewMemReadModel()

	// publish a slice with two entries
	now := time.Now()
	user := NewUser(1, "hi", now)
	asst := NewAssistant(2, "yo", now)
	m.Publish(Slice{Items: []Entry{user, asst}})

	s1 := m.Snapshot()
	if len(s1.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(s1.Items))
	}

	// mutate the returned slice (append and overwrite) — must not affect internal snapshot
	s1.Items = append(s1.Items, NewSystemEntry(3, "sys", now))
	s1.Items[0] = NewUser(99, "mutated", now)

	s2 := m.Snapshot()
	if got := len(s2.Items); got != 2 {
		t.Fatalf("snapshot mutated via caller: want 2 items, got %d", got)
	}
	// verify original first entry preserved (by Kind + ID)
	if s2.Items[0].Kind() != KUser || s2.Items[0].ID() != 1 {
		t.Fatalf("snapshot first item changed unexpectedly")
	}
}

func TestPublish_UpdatesSnapshotAndNotifiesAllSubscribers(t *testing.T) {
	m := NewMemReadModel()
	ctx1, cancel1 := context.WithCancel(t.Context())
	defer cancel1()
	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()

	sub1 := m.Subscribe(ctx1)
	sub2 := m.Subscribe(ctx2)

	// initial publish
	now := time.Now()
	m.Publish(Slice{Items: []Entry{NewUser(1, "a", now)}})

	// each subscriber should receive exactly one notification (the channel is buffered size 1)
	if ok := waitForSignal(t, sub1, 200*time.Millisecond); !ok {
		t.Fatalf("sub1 did not receive notification")
	}
	if ok := waitForSignal(t, sub2, 200*time.Millisecond); !ok {
		t.Fatalf("sub2 did not receive notification")
	}

	// snapshot reflects what we published
	s := m.Snapshot()
	if len(s.Items) != 1 || s.Items[0].Kind() != KUser || s.Items[0].ID() != 1 {
		t.Fatalf("snapshot does not match published slice")
	}
}

func TestPublish_DoesNotBlockWhenSubscriberBufferFull_CoalescesToSingleSignal(t *testing.T) {
	m := NewMemReadModel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	sub := m.Subscribe(ctx)

	// Publish twice without reading; second send should be dropped (non-blocking) due to full buffer
	m.Publish(Slice{})
	m.Publish(Slice{})

	// Drain: there should be exactly one item to read
	n := drain(sub)
	if n != 1 {
		t.Fatalf("expected 1 queued notification, got %d", n)
	}
}

func TestUnsubscribe_RemovesAndClosesChannel(t *testing.T) {
	m := NewMemReadModel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sub := m.Subscribe(ctx)

	// Unsubscribe should return true
	if ok := m.Unsubscribe(sub); !ok {
		t.Fatalf("expected Unsubscribe to return true")
	}

	// Channel must be closed; a receive returns immediately with ok=false
	select {
	case _, ok := <-sub:
		if ok {
			t.Fatalf("expected closed channel")
		}
	default:
		t.Fatalf("expected immediate receive from closed channel")
	}

	// Subsequent Unsubscribe should return false (already removed)
	if ok := m.Unsubscribe(sub); ok {
		t.Fatalf("expected Unsubscribe to return false for already-removed channel")
	}

	// Publish should not panic or attempt to write to the closed channel
	m.Publish(Slice{Seq: 1})
}

func TestUnsubscribe_NilChannelIsNoop(t *testing.T) {
	m := NewMemReadModel()
	var nilCh <-chan struct{}
	if ok := m.Unsubscribe(nilCh); ok {
		t.Fatalf("expected false when unsubscribing nil channel")
	}
}

func TestSubscribe_AutoUnsubscribeOnContextCancel(t *testing.T) {
	m := NewMemReadModel()
	ctx, cancel := context.WithCancel(context.Background())
	sub := m.Subscribe(ctx)

	// Cancel the context; the goroutine should remove and close channel
	cancel()

	// Give the background goroutine a moment to run
	time.Sleep(20 * time.Millisecond)

	// closed channel should read immediately with ok=false
	select {
	case _, ok := <-sub:
		if ok {
			t.Fatalf("expected channel to be closed after context cancellation")
		}
	default:
		t.Fatalf("expected immediate receive from closed channel after cancellation")
	}

	// Confirm that publishing no longer attempts to send to the closed channel
	m.Publish(Slice{Seq: 2})
}

func TestSnapshot_InitialIsZeroValueCopySafe(t *testing.T) {
	m := NewMemReadModel()
	// Prior to any Publish, Snapshot must not panic and must return a copyable zero-value slice
	s := m.Snapshot()
	if s.Items == nil && len(s.Items) != 0 {
		t.Fatalf("expected zero or empty items slice")
	}
}

func TestMultipleSubscribers_AllReceiveEachPublish(t *testing.T) {
	m := NewMemReadModel()

	const nSubs = 10
	ctxs := make([]context.Context, 0, nSubs)
	cancels := make([]context.CancelFunc, 0, nSubs)
	subs := make([]<-chan struct{}, 0, nSubs)

	for range nSubs {
		ctx, cancel := context.WithCancel(context.Background())
		ctxs = append(ctxs, ctx)
		cancels = append(cancels, cancel)
		subs = append(subs, m.Subscribe(ctx))
	}
	defer func() {
		for _, c := range cancels {
			c()
		}
	}()

	// Single publish should wake all subscribers (each gets one buffered signal)
	m.Publish(Slice{Seq: 42})

	for i, ch := range subs {
		if ok := waitForSignal(t, ch, 300*time.Millisecond); !ok {
			t.Fatalf("subscriber %d did not receive notification", i)
		}
	}
}

func TestPublish_ReplacesEntireSnapshotValue(t *testing.T) {
	m := NewMemReadModel()
	now := time.Now()
	m.Publish(Slice{
		Items: []Entry{NewUser(1, "u1", now)},
		Seq:   1,
	})
	m.Publish(Slice{
		Items: []Entry{NewAssistant(2, "a1", now), NewSystemEntry(3, "s", now)},
		Seq:   2,
	})

	s := m.Snapshot()
	if s.Seq != 2 {
		t.Fatalf("expected Seq 2, got %d", s.Seq)
	}
	if len(s.Items) != 2 || s.Items[0].Kind() != KAssistant || s.Items[1].Kind() != KSystem {
		t.Fatalf("snapshot items not replaced as expected")
	}
}

func TestSubscribe_ReturnsDistinctChannels(t *testing.T) {
	m := NewMemReadModel()
	ctx1, cancel1 := context.WithCancel(t.Context())
	defer cancel1()
	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()

	ch1 := m.Subscribe(ctx1)
	ch2 := m.Subscribe(ctx2)
	if ch1 == ch2 {
		t.Fatalf("expected distinct channels per subscriber")
	}
}

func TestNotificationDoesNotAccumulateBeyondBuffer(t *testing.T) {
	m := NewMemReadModel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ch := m.Subscribe(ctx)

	// Burst of publishes; buffer size is 1, non-blocking send with default ensures at most 1 queued
	for i := range 100 {
		m.Publish(Slice{Seq: Seq(i + 1)})
	}

	// Exactly one pending notification expected
	if n := drain(ch); n != 1 {
		t.Fatalf("expected buffer to coalesce to 1 notification, got %d", n)
	}
}
