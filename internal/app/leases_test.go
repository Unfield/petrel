package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestLeases(t *testing.T) {
	ctx := t.Context()
	db := pushDB(t)
	one, two := NewLeases(db), NewLeases(db)
	take := func(l *Leases, ttl time.Duration, want bool) {
		t.Helper()
		if ok, err := l.Take(ctx, "x", ttl); err != nil || ok != want {
			t.Fatalf("take: %v %v, want %v", ok, err, want)
		}
	}
	take(one, time.Minute, true)
	take(one, time.Minute, true) // renewed
	take(two, time.Minute, false)
	two.Drop(ctx, "x") // not two's to give back
	take(two, time.Minute, false)
	short, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if err := two.Wait(short, "x", time.Minute); err == nil {
		t.Fatal("two got what one holds")
	}
	one.Drop(ctx, "x")
	take(two, 30*time.Millisecond, true)
	// Two died: one takes over when the lease runs out.
	if err := one.Wait(ctx, "x", time.Minute); err != nil {
		t.Fatal(err)
	}
	take(two, time.Minute, false)
}

// TestPushHandover: of two processes only one watches, and the other takes
// over as soon as that one stops.
func TestPushHandover(t *testing.T) {
	ctx := t.Context()
	db := pushDB(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	leads := func(p *Push) bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.leading
	}
	old, next := NewPush(db, nil, logger), NewPush(db, nil, logger)
	if err := old.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := next.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if !leads(old) || leads(next) {
		t.Fatalf("both started: old %v, next %v", leads(old), leads(next))
	}
	next.watch(7)
	if len(next.users) != 0 {
		t.Fatal("the one that waits watches")
	}
	_ = old.Stop(ctx)
	for end := time.Now().Add(5 * time.Second); !leads(next); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nobody took over")
		}
	}
	if leads(old) {
		t.Fatal("the stopped one still leads")
	}
	_ = next.Stop(ctx)
}

// TestPushRemembers: a restart neither repeats a reminder nor forgets which
// messages were there before.
func TestPushRemembers(t *testing.T) {
	ctx := t.Context()
	db := pushDB(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now()
	due := make([]EventView, 2)
	due[0].UID, due[0].Start = "a", now
	due[1].UID, due[1].Start = "b", now
	if got := NewPush(db, nil, logger).unsent(ctx, 1, due[:1], now); len(got) != 1 {
		t.Fatalf("first: %+v", got)
	}
	again := NewPush(db, nil, logger)
	if got := again.unsent(ctx, 1, due, now); len(got) != 1 || got[0].UID != "b" {
		t.Fatalf("after a restart: %+v", got)
	}
	if got := again.unsent(ctx, 2, due, now); len(got) != 2 {
		t.Fatalf("another user: %+v", got)
	}
	if again.loadKnown(ctx, 1) != nil {
		t.Fatal("known before anything was")
	}
	again.saveKnown(ctx, 1, map[string]bool{})
	if k := again.loadKnown(ctx, 1); k == nil || len(k) != 0 {
		t.Fatalf("an empty inbox: %v", k)
	}
	again.saveKnown(ctx, 1, map[string]bool{"1.x": true})
	if k := NewPush(db, nil, logger).loadKnown(ctx, 1); !k["1.x"] || len(k) != 1 {
		t.Fatalf("known: %v", k)
	}
}
