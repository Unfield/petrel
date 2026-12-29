package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRoom(t *testing.T) {
	old := roomWait
	roomWait = 30 * time.Millisecond
	defer func() { roomWait = old }()
	ctx := context.Background()
	r := newRoom(10 << 20)
	a, err := r.take(ctx, 6<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.take(ctx, 6<<20); !errors.Is(err, ErrBusy) {
		t.Errorf("no room left: %v", err)
	}
	small, err := r.take(ctx, 1000)
	if err != nil {
		t.Errorf("small ones don't wait: %v", err)
	}
	small()
	time.AfterFunc(5*time.Millisecond, a)
	// Larger than the room, it gets all of it, once it's free.
	all, err := r.take(ctx, 50<<20)
	if err != nil {
		t.Fatalf("its turn: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.take(gone, 2<<20); !errors.Is(err, context.Canceled) {
		t.Errorf("who asked is gone: %v", err)
	}
	all()
	if b, err := r.take(ctx, 10<<20); err != nil {
		t.Errorf("all given back: %v", err)
	} else {
		b()
	}
}
