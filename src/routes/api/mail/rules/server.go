// Package rules reads a mailbox's filters and adds one, for the native
// apps' "Create Rule"; the web edits them on the mailbox's settings page.
package rules

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

type GetIn struct {
	Account int64 `query:"account" validate:"required"`
}

type Out struct {
	Rules []mail.Rule `json:"rules"`
	// Applied: how many messages in the inbox the rule was run on.
	Applied int `json:"applied"`
	// Supported: the mailbox's server runs filters (Sieve).
	Supported bool `json:"supported"`
}

func GET(ctx *kit.Ctx, in GetIn) (Out, error) {
	if _, err := app.Current.Mail.Account(ctx, app.UserID(ctx), in.Account); err != nil {
		return Out{}, err
	}
	f, err := app.Current.Mail.Filters(ctx, app.UserID(ctx), in.Account)
	if err != nil {
		return Out{}, err
	}
	return Out{Rules: f.Rules, Supported: f.Supported}, nil
}

type In struct {
	Account int64     `json:"account" validate:"required"`
	Rule    mail.Rule `json:"rule"`
	// Apply also runs the rule on the inbox now; ApplyOnly does only that,
	// for a rule already saved or a server without filters.
	Apply     bool `json:"apply"`
	ApplyOnly bool `json:"applyOnly"`
	// Replace saves Rules as the mailbox's whole list instead (to switch
	// rules off, reorder or remove them), keeping their IDs.
	Replace bool        `json:"replace"`
	Rules   []mail.Rule `json:"rules"`
}

// POST adds a rule after the mailbox's others; they and its vacation reply
// stay as they are.
func POST(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	if _, err := app.Current.Mail.Account(ctx, user, in.Account); err != nil {
		return Out{}, err
	}
	if in.ApplyOnly {
		n, err := app.Current.Mail.ApplyRule(ctx, user, in.Account, in.Rule)
		return Out{Rules: []mail.Rule{}, Applied: n}, err
	}
	f, err := app.Current.Mail.Filters(ctx, user, in.Account)
	if err != nil {
		return Out{}, err
	}
	if !f.Supported {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("e.noSieve"))
	}
	rules := in.Rules
	if !in.Replace {
		in.Rule.ID = ""
		in.Rule.Enabled = true
		rules = append(f.Rules, in.Rule)
	} else if rules == nil {
		rules = []mail.Rule{}
	}
	if err := app.Current.Mail.SaveFilters(ctx, user, in.Account, rules, f.Vacation); err != nil {
		return Out{}, err
	}
	out := Out{Rules: rules, Supported: true}
	if in.Apply && !in.Replace {
		if out.Applied, err = app.Current.Mail.ApplyRule(ctx, user, in.Account, in.Rule); err != nil {
			return out, err
		}
	}
	return out, nil
}
