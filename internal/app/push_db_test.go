package app

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/Unfield/Tern/sealed"
	_ "modernc.org/sqlite"
)

func pushDB(t *testing.T) *sql.DB {
	t.Helper()
	if err := sealed.SetKeys("push-test-key-that-is-long-enough-0123456789"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	for _, name := range []string{"0009_push.sql", "0010_scheduled_send.sql", "0019_handover.sql"} {
		up, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(strings.Split(string(up), "-- +down")[0]); err != nil {
			t.Fatal(name, err)
		}
	}
	return db
}

func TestPushKeysAndSubscriptions(t *testing.T) {
	ctx := context.Background()
	db := pushDB(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	p := NewPush(db, nil, logger)
	if err := p.loadKeys(ctx); err != nil {
		t.Fatal(err)
	}
	var stored string
	db.QueryRow(`SELECT private_key FROM push_keys`).Scan(&stored)
	if stored == p.private || p.private == "" || p.Public == "" {
		t.Fatal("the private key must be stored sealed")
	}
	again := NewPush(db, nil, logger)
	if err := again.loadKeys(ctx); err != nil || again.Public != p.Public || again.private != p.private {
		t.Fatalf("keys must stay the same across starts: %v", err)
	}

	var s PushSubscription
	s.Endpoint, s.Keys.P256dh, s.Keys.Auth = "https://127.0.0.1/x", "k", "a"
	if err := p.Subscribe(ctx, 1, s, "de"); !errors.Is(err, ErrPushEndpoint) {
		t.Fatalf("a local endpoint must be refused: %v", err)
	}
	// Watching needs mail accounts; this test only checks what's stored.
	p.users[1] = func() {}
	s.Endpoint = "https://fcm.googleapis.com/fcm/send/abc"
	if err := p.Subscribe(ctx, 1, s, "fr"); err != nil {
		t.Fatal(err)
	}
	var lang string
	db.QueryRow(`SELECT lang FROM push_subscriptions WHERE endpoint = ?`, s.Endpoint).Scan(&lang)
	if lang != "en" {
		t.Fatalf("unknown languages fall back to en, got %q", lang)
	}
	// Another user can't remove it.
	p.Unsubscribe(ctx, 2, s.Endpoint)
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM push_subscriptions`).Scan(&n)
	if n != 1 {
		t.Fatalf("subscriptions = %d, want 1", n)
	}
	p.Unsubscribe(ctx, 1, s.Endpoint)
	db.QueryRow(`SELECT COUNT(*) FROM push_subscriptions`).Scan(&n)
	if _, watching := p.users[1]; n != 0 || watching {
		t.Fatalf("unsubscribing the last device must stop watching (rows %d, watching %v)", n, watching)
	}
}

func TestPushSendEncryptsAndForgetsGone(t *testing.T) {
	ctx := context.Background()
	db := pushDB(t)
	p := NewPush(db, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := p.loadKeys(ctx); err != nil {
		t.Fatal(err)
	}
	status := http.StatusCreated
	var got *http.Request
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(status)
	}))
	defer srv.Close()
	p.client = srv.Client()

	priv, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	b64 := base64.RawURLEncoding.EncodeToString
	target := pushTarget{id: 1, sub: webpush.Subscription{Endpoint: srv.URL + "/push", Keys: webpush.Keys{P256dh: b64(priv.PublicKey().Bytes()), Auth: b64(auth)}}}

	if gone := p.send(ctx, target, []byte(`{"title":"x"}`)); gone {
		t.Fatal("a delivered message doesn't mean the subscription is gone")
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(got.Header.Get("Authorization"), "vapid t=") {
		t.Fatalf("not an encrypted VAPID request: %v", got.Header)
	}
	status = http.StatusGone
	if !p.send(ctx, target, []byte(`{}`)) {
		t.Fatal("410 must report the subscription gone")
	}
}
