package cal

import (
	"testing"

	"github.com/emersion/go-ical"
)

func TestAway(t *testing.T) {
	comp := ical.NewComponent(ical.CompEvent)
	if IsAway(comp) {
		t.Fatal("empty event is away")
	}
	SetAway(comp, true)
	if !IsAway(comp) {
		t.Fatal("not away after SetAway")
	}
	SetAway(comp, false)
	if IsAway(comp) || comp.Props.Get(PropBusyStatus) != nil {
		t.Fatal("still away")
	}
	p := ical.NewProp(ical.PropCategories)
	p.Value = "Projekt,Abwesend"
	comp.Props.Add(p)
	if !IsAway(comp) {
		t.Fatal("category not read")
	}
	SetAway(comp, false)
	if IsAway(comp) {
		t.Fatal("category kept")
	}
	if v := comp.Props.Get(ical.PropCategories); v == nil || v.Value != "Projekt" {
		t.Fatalf("other category lost: %+v", v)
	}
}
