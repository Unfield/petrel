package mail

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A server that refuses logins for a while (429) is a readable error, not
// the raw problem JSON, and the session and API calls stop there.
func TestJMAPThrottled(t *testing.T) {
	hits := 0
	rt := roundTrip(func(r *http.Request) (*http.Response, error) {
		hits++
		body := `{"type":"urn:ietf:params:jmap:error:limit","status":429,"detail":"too many failed logins; try again later","limit":"authentication"}`
		return &http.Response{StatusCode: http.StatusTooManyRequests, Status: "429 Too Many Requests",
			Header: http.Header{"Retry-After": {"60"}, "Content-Type": {"application/problem+json"}},
			Body:   io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	p, err := Open(Settings{Protocol: JMAP, JMAPURL: "https://jmap.example.test/.well-known/jmap"},
		Credentials{Username: "u", Password: "p"}, Options{AllowPrivate: true, Transport: rt})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	_, err = p.Mailboxes(context.Background())
	if !errors.Is(err, ErrThrottled) {
		t.Fatalf("Mailboxes: %v", err)
	}
	if strings.Contains(err.Error(), "{") {
		t.Fatalf("raw body in the error: %v", err)
	}
	if hits != 1 {
		t.Fatalf("%d requests, want 1 (no retry)", hits)
	}
}

func TestRetryAfter(t *testing.T) {
	for h, want := range map[string]time.Duration{"": time.Minute, "x": time.Minute, "0": time.Minute, "120": 2 * time.Minute, "99999": 15 * time.Minute} {
		if got := retryAfter(h, time.Minute); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", h, got, want)
		}
	}
}
