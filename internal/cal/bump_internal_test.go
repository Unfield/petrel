package cal

import (
	"testing"

	"github.com/emersion/go-ical"
)

func TestBump(t *testing.T) {
	for was, want := range map[string]string{"": "1", "0": "1", "3": "4", "x": "1", "-2": "1"} {
		for _, kind := range []ical.ValueType{ical.ValueDefault, ical.ValueText} {
			e := ical.NewComponent(ical.CompEvent)
			if was != "" {
				p := ical.NewProp(ical.PropSequence)
				p.SetValueType(kind)
				p.Value = was
				e.Props.Set(p)
			}
			bump(e)
			p := e.Props.Get(ical.PropSequence)
			if n, err := p.Int(); err != nil || p.Value != want {
				t.Errorf("%q as %q: %q (%d, %v), not %s", was, kind, p.Value, n, err, want)
			}
		}
	}
}
