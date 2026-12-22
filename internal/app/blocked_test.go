package app

import (
	"testing"

	"petrel/internal/mail"
)

func TestIsBlock(t *testing.T) {
	block := mail.Rule{Enabled: true, If: []mail.Condition{{Field: "from", Op: "contains", Value: "Spam@X.test "}}, Then: []mail.Action{{Type: "delete"}, {Type: "stop"}}}
	if e, ok := isBlock(block); !ok || e != "spam@x.test" {
		t.Fatalf("block: %q %v", e, ok)
	}
	for name, r := range map[string]mail.Rule{
		"disabled":       {If: block.If, Then: block.Then},
		"two conditions": {Enabled: true, If: append(block.If, mail.Condition{Field: "subject", Op: "contains", Value: "x"}), Then: block.Then},
		"moves":          {Enabled: true, If: block.If, Then: []mail.Action{{Type: "move", Value: "News"}}},
		"to":             {Enabled: true, If: []mail.Condition{{Field: "to", Op: "contains", Value: "a@b"}}, Then: block.Then},
	} {
		if _, ok := isBlock(r); ok {
			t.Errorf("%s counted as a block", name)
		}
	}
}
