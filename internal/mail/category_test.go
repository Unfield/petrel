package mail

import (
	"testing"
	"time"
)

func TestCategoryOf(t *testing.T) {
	a := func(e string) []Address { return []Address{{Email: e}} }
	for _, c := range []struct {
		name                    string
		from                    []Address
		unsub, prec, autoSubmit string
		want                    string
	}{
		{"person", a("lena@mailbox.test"), "", "", "", ""},
		{"person says no", a("lena@mailbox.test"), "", "", "no", ""},
		{"newsletter", a("news@shop.test"), "<https://shop.test/u>", "", "", CategoryNewsletters},
		{"bulk", a("team@shop.test"), "", "bulk", "", CategoryNewsletters},
		{"noreply", a("no-reply@bank.test"), "", "", "", CategoryNotifications},
		{"noreply with list", a("noreply@github.test"), "<mailto:u@github.test>", "", "", CategoryNotifications},
		{"word in the domain", a("info@notify.shop.test"), "", "", "", CategoryNotifications},
		{"word in the name", []Address{{Name: "Weather Alerts", Email: "info@w.test"}}, "<https://w.test/u>", "", "", CategoryNotifications},
		{"auto", a("billing@host.test"), "", "", "auto-generated", CategoryNotifications},
		{"bounce", a("MAILER-DAEMON@mail.host.test"), "", "bulk", "auto-replied", ""},
		{"name only", []Address{{Name: "Notifications", Email: "anna@mailbox.test"}}, "", "", "", CategoryNotifications}, // the server's search finds it there
	} {
		if got := categoryOf(c.from, c.unsub, c.prec, c.autoSubmit); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSearchCategory(t *testing.T) {
	var q Query
	ParseSearch("category:promotions rechnung", time.Now()).Apply(&q)
	if q.Category != CategoryNewsletters || q.Search != "rechnung" {
		t.Fatalf("got %+v", q)
	}
	q = Query{}
	ParseSearch("kategorie:allgemein", time.Now()).Apply(&q)
	if q.Category != CategoryPrimary {
		t.Fatalf("got %q", q.Category)
	}
	if !(Summary{}).InCategory(CategoryPrimary) || (Summary{Category: CategoryNewsletters}).InCategory(CategoryPrimary) {
		t.Fatal("primary is the messages with no category")
	}
	if ParseSearch("category:nonsense", time.Now()).Category != "" {
		t.Fatal("unknown categories are words")
	}
}
