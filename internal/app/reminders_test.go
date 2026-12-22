package app

import (
	"strings"
	"testing"
	"time"

	"petrel/internal/cal"
)

func TestDueReminders(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 50, 0, 0, time.UTC)
	min := func(n int) *int { return &n }
	ev := func(uid string, start time.Time, r *int) EventView {
		return EventView{Event: cal.Event{UID: uid, Title: uid, Start: start, Reminder: r, Location: "Raum 2"}, ID: "3~/c/" + uid}
	}
	events := []EventView{
		ev("standup", now.Add(10*time.Minute), min(15)),             // due 5 min ago
		ev("lunch", now.Add(3*time.Hour), min(15)),                  // later
		ev("none", now.Add(5*time.Minute), nil),                     // no reminder
		ev("old", now.Add(-40*time.Minute), min(10)),                // long past
		ev("trip", now.Add(24*time.Hour-5*time.Minute), min(24*60)), // a day before: due
	}
	seen := map[string]time.Time{}
	due := dueReminders(events, now, seen)
	if len(due) != 2 || due[0].UID != "standup" || due[1].UID != "trip" {
		t.Fatalf("due = %v", due)
	}
	if again := dueReminders(events, now.Add(time.Minute), seen); len(again) != 0 {
		t.Fatalf("sent twice: %v", again)
	}
	msgs := reminderMessages(due, now, "de")
	if msgs[0].Title != "standup" || msgs[0].Body != "In 10 Min. · Raum 2" || msgs[1].Body != "In 24 Std. · Raum 2" {
		t.Fatalf("messages = %+v", msgs)
	}
	if msgs[0].URL != "/mail?view=calendar" || msgs[0].Tag != "petrel-reminder-standup@2026-12-22T10:00:00Z" {
		t.Fatalf("url = %s, tag = %s", msgs[0].URL, msgs[0].Tag)
	}
	// The same event next week (a repeating one) is due again then.
	next := []EventView{ev("standup", now.Add(7*24*time.Hour+10*time.Minute), min(15))}
	if d := dueReminders(next, now.Add(7*24*time.Hour), seen); len(d) != 1 {
		t.Fatalf("next week's occurrence: %v", d)
	}
}

func TestToMe(t *testing.T) {
	got := toMe([]string{"me", "lena@example.com", "Mich"}, true, "sam@petrel.test")
	want := []string{"sam@petrel.test", "lena@example.com", "sam@petrel.test", "sam@petrel.test"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("toMe: %v", got)
	}
	if got := toMe(nil, false, "sam@petrel.test"); len(got) != 0 {
		t.Fatalf("no filter: %v", got)
	}
}
