package app

import (
	"reflect"
	"testing"
	"time"

	"petrel/internal/mail"
)

func TestSwept(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	msg := func(id, from string, days int) mail.Summary {
		return mail.Summary{ID: id, From: []mail.Address{{Email: from}}, Date: now.AddDate(0, 0, -days)}
	}
	star, pin, undated := msg("star", "Shop@x.test", 50), msg("pin", "shop@x.test", 60), msg("undated", "shop@x.test", 0)
	star.Flagged, pin.Pinned, undated.Date = true, true, time.Time{}
	// By arrival, not by date, and with a sender whose address only ends alike.
	list := []mail.Summary{msg("b", "shop@x.test", 12), msg("a", "SHOP@x.test", 1), msg("other", "my-shop@x.test", 90), star, pin, undated, msg("c", "shop@x.test", 40), msg("day10", "shop@x.test", 10)}
	for _, c := range []struct {
		s    Sweep
		want []string
	}{
		{Sweep{Email: "shop@x.test", Keep: "newest"}, []string{"day10", "b", "c"}},
		{Sweep{Email: "shop@x.test", Keep: "old", Days: 10}, []string{"b", "c"}},
		{Sweep{Email: "shop@x.test", Keep: "old", Days: 41}, nil},
		{Sweep{Email: "no@x.test", Keep: "newest"}, nil},
	} {
		if got := swept(c.s, list, now); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %d: %v, want %v", c.s.Keep, c.s.Days, got, c.want)
		}
	}
}
