package cal

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestWindowsZones(t *testing.T) {
	for name, place := range windowsZones {
		if _, err := time.LoadLocation(place); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
