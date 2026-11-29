package mail

import "testing"

// One keel login reaches several accounts; a mailbox only reloads for
// changes to its own.
func TestStateChangeFor(t *testing.T) {
	for _, c := range []struct {
		data, account string
		want          bool
	}{
		{` {"@type":"StateChange","changed":{"mbx_a":{"Email":"2"}}}`, "mbx_a", true},
		{`{"@type":"StateChange","changed":{"mbx_b":{"Email":"2"}}}`, "mbx_a", false},
		{`not json`, "mbx_a", true},
		{`{"@type":"StateChange"}`, "mbx_a", true},
	} {
		if got := stateChangeFor(c.data, c.account); got != c.want {
			t.Errorf("%s for %s: %v", c.data, c.account, got)
		}
	}
}
