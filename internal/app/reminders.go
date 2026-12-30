package app

import (
	"context"
	"fmt"
	"time"
)

// Event reminders by Web Push, so they come with Petrel closed, as a
// calendar app's do. While a user has a device subscribed, the next day's
// events are read every ten minutes and checked each minute.
const (
	remindRefresh = 10 * time.Minute
	// remindLate: a reminder missed by more than this (the server was
	// down) isn't sent any more.
	remindLate = 15 * time.Minute
)

func (p *Push) reminders(ctx context.Context, userID int64) {
	var events []EventView
	var read time.Time
	seen := map[string]time.Time{}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		now := time.Now()
		if now.Sub(read) >= remindRefresh {
			if list, err := p.mail.Events(ctx, userID, now.Add(-time.Hour), now.Add(8*24*time.Hour), nil); err == nil {
				events = list
			}
			read = now
		}
		for k, at := range seen {
			if now.Sub(at) > 24*time.Hour {
				delete(seen, k)
			}
		}
		if due := p.unsent(ctx, userID, dueReminders(events, now, seen), now); len(due) > 0 {
			p.deliver(ctx, userID, func(lang string) []PushMessage { return reminderMessages(due, now, lang) })
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func reminderKey(e EventView) string { return e.UID + "@" + e.Start.UTC().Format(time.RFC3339) }

// unsent leaves out reminders sent before the server started again, and
// marks the others sent.
func (p *Push) unsent(ctx context.Context, userID int64, due []EventView, now time.Time) []EventView {
	if len(due) == 0 {
		return nil
	}
	_, _ = p.db.ExecContext(ctx, `DELETE FROM push_reminded WHERE at < ?`, now.Add(-24*time.Hour).UnixMilli())
	var out []EventView
	for _, e := range due {
		res, err := p.db.ExecContext(ctx, `INSERT INTO push_reminded (user_id, event, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, userID, reminderKey(e), now.UnixMilli())
		if err != nil {
			out = append(out, e) // rather twice than not at all
		} else if n, _ := res.RowsAffected(); n > 0 {
			out = append(out, e)
		}
	}
	return out
}

// dueReminders picks the events whose reminder is due and wasn't sent yet,
// and marks them sent.
func dueReminders(events []EventView, now time.Time, seen map[string]time.Time) []EventView {
	var due []EventView
	for _, e := range events {
		if e.Reminder == nil || e.Cancelled {
			continue
		}
		at := e.Start.Add(-time.Duration(*e.Reminder) * time.Minute)
		key := reminderKey(e)
		if now.Before(at) || now.Sub(at) > remindLate || now.After(e.Start.Add(remindLate)) {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = now
		due = append(due, e)
	}
	return due
}

var reminderWords = map[string]map[string]string{
	"en": {"untitled": "(no title)", "now": "Starting now", "in": "In %d min", "inHours": "In %d h", "today": "Today", "tomorrow": "Tomorrow", "days": "In %d days"},
	"de": {"untitled": "(ohne Titel)", "now": "Beginnt jetzt", "in": "In %d Min.", "inHours": "In %d Std.", "today": "Heute", "tomorrow": "Morgen", "days": "In %d Tagen"},
}

// reminderMessages says when each event starts, from now: the server
// doesn't know the device's time zone, so no clock time.
func reminderMessages(due []EventView, now time.Time, lang string) []PushMessage {
	w := reminderWords[lang]
	if w == nil {
		w = reminderWords["en"]
	}
	var out []PushMessage
	for _, e := range due {
		title := e.Title
		if title == "" {
			title = w["untitled"]
		}
		left := e.Start.Sub(now)
		var when string
		switch {
		case e.AllDay && left < 24*time.Hour:
			when = w["today"]
		case left <= 30*time.Second:
			when = w["now"]
		case left < 90*time.Minute:
			when = fmt.Sprintf(w["in"], int((left+30*time.Second)/time.Minute))
		case left < 24*time.Hour:
			when = fmt.Sprintf(w["inHours"], int((left+30*time.Minute)/time.Hour))
		case left < 48*time.Hour:
			when = w["tomorrow"]
		default:
			when = fmt.Sprintf(w["days"], int(left/(24*time.Hour)))
		}
		body := when
		if e.Location != "" {
			body += " · " + e.Location
		}
		// The day it is on, in the browser's own zone.
		at := e.Start.UTC().Format("2006-01-02T15:04:05Z")
		if e.AllDay {
			at = e.Start.Format("2006-01-02")
		}
		// The tag is the open tab's for the same reminder, so a browser
		// that gets both shows one.
		out = append(out, PushMessage{Title: title, Body: body, URL: "/mail?view=calendar&date=" + at, Tag: "petrel-reminder-" + e.UID + "@" + e.Start.Format(time.RFC3339Nano)})
	}
	return out
}
