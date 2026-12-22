package cal

import (
	"strings"
	"testing"

	"github.com/emersion/go-ical"
)

func TestReminder(t *testing.T) {
	comp := ical.NewComponent(ical.CompEvent)
	if Reminder(comp) != nil {
		t.Fatal("a new event has a reminder")
	}
	SetReminder(comp, 15, "Standup")
	if r := Reminder(comp); r == nil || *r != 15 {
		t.Fatalf("reminder = %v, want 15", r)
	}
	SetReminder(comp, 1440, "Standup")
	if len(comp.Children) != 1 {
		t.Fatalf("%d alarms, want 1", len(comp.Children))
	}
	if r := Reminder(comp); r == nil || *r != 1440 {
		t.Fatalf("reminder = %v, want 1440", r)
	}
	SetReminder(comp, 0, "Standup")
	if r := Reminder(comp); r == nil || *r != 0 {
		t.Fatalf("reminder = %v, want 0", r)
	}
	SetReminder(comp, NoReminder, "Standup")
	if Reminder(comp) != nil || len(comp.Children) != 0 {
		t.Fatal("NoReminder kept an alarm")
	}

	// As other apps write them.
	data := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:a\r\nDTSTAMP:20261222T100000Z\r\nDTSTART:20261223T100000Z\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER;RELATED=END:-PT5M\r\nEND:VALARM\r\n" +
		"BEGIN:VALARM\r\nACTION:AUDIO\r\nTRIGGER:-PT30M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	c, err := Decode([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	ev := c.Children[0]
	if r := Reminder(ev); r == nil || *r != 30 {
		t.Fatalf("reminder = %v, want 30 (the END one doesn't count)", r)
	}
	if e := read(ev); e.Reminder == nil || *e.Reminder != 30 {
		t.Fatalf("read reminder = %v", e.Reminder)
	}
	SetReminder(ev, 10, "Hi")
	out, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "TRIGGER:-PT10M") || strings.Contains(string(out), "AUDIO") {
		t.Fatalf("encoded:\n%s", out)
	}
}
