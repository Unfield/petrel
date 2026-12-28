package mail

import (
	"strings"

	"github.com/emersion/go-imap/v2"
)

// Categories sort the inbox as Gmail's tabs do: what people wrote, the
// lists one is on, and what machines send. Primary is "" on a Summary.
const (
	CategoryPrimary       = "primary"
	CategoryNewsletters   = "newsletters"
	CategoryNotifications = "notifications"
)

// noReply are the words in a sender's address that a machine sends from:
// shop orders, alerts, sign-in codes.
var noReply = []string{"noreply", "no-reply", "no_reply", "donotreply", "do-not-reply", "do_not_reply", "notification", "notify", "alerts"}

// daemons are who says that a message wasn't delivered. That matters as
// much as an answer, so it stands among what people wrote, as in Gmail.
var daemons = []string{"mailer-daemon", "postmaster"}

// categoryOf sorts a message by its headers: sent by a machine
// (Auto-Submitted, RFC 3834, or a no-reply address), from a list
// (List-Unsubscribe, RFC 2369, or Precedence: bulk/list), or else
// written by someone.
func categoryOf(from []Address, listUnsubscribe, precedence, autoSubmitted string) string {
	for _, f := range from {
		local, _, _ := strings.Cut(strings.ToLower(f.Email), "@")
		for _, w := range daemons {
			if strings.Contains(local, w) {
				return ""
			}
		}
	}
	if a := strings.ToLower(strings.TrimSpace(autoSubmitted)); a != "" && a != "no" {
		return CategoryNotifications
	}
	for _, f := range from {
		local, _, _ := strings.Cut(strings.ToLower(f.Email), "@")
		for _, w := range noReply {
			if strings.Contains(local, w) {
				return CategoryNotifications
			}
		}
	}
	p := strings.ToLower(strings.TrimSpace(precedence))
	if strings.TrimSpace(listUnsubscribe) != "" || p == "bulk" || p == "list" {
		return CategoryNewsletters
	}
	return ""
}

// categoryName reads a category as the search box takes it, with Gmail's
// names and German ones too.
func CategoryName(s string) string {
	switch strings.ToLower(s) {
	case "primary", "personal", "allgemein", "hauptsächlich", "persönlich":
		return CategoryPrimary
	case "newsletters", "newsletter", "promotions", "promotion", "forums", "werbung", "foren":
		return CategoryNewsletters
	case "notifications", "notification", "updates", "social", "benachrichtigungen", "benachrichtigung":
		return CategoryNotifications
	}
	return ""
}

// InCategory says whether a message is in a category; "" is any.
func (s Summary) InCategory(c string) bool {
	switch c {
	case "":
		return true
	case CategoryPrimary:
		return s.Category == ""
	}
	return s.Category == c
}

// imapCategory is a category as IMAP SEARCH criteria: the same tests as
// categoryOf, on the server, so a tab's pages fill up.
func imapCategory(c string) *imap.SearchCriteria {
	var machine []imap.SearchCriteria
	machine = append(machine, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Auto-Submitted", Value: "auto"}}})
	for _, w := range noReply {
		machine = append(machine, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "From", Value: w}}})
	}
	var bounce []imap.SearchCriteria
	for _, w := range daemons {
		bounce = append(bounce, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "From", Value: w}}})
	}
	list := []imap.SearchCriteria{
		{Header: []imap.SearchCriteriaHeaderField{{Key: "List-Unsubscribe", Value: ""}}},
		{Header: []imap.SearchCriteriaHeaderField{{Key: "Precedence", Value: "bulk"}}},
		{Header: []imap.SearchCriteriaHeaderField{{Key: "Precedence", Value: "list"}}},
	}
	switch c {
	case CategoryNotifications:
		out := imapAny(machine)
		out.Not = append(out.Not, *imapAny(bounce))
		return out
	case CategoryNewsletters:
		out := imapAny(list)
		out.Not = append(out.Not, *imapAny(machine), *imapAny(bounce))
		return out
	case CategoryPrimary:
		return imapAny(append(bounce, imap.SearchCriteria{Not: []imap.SearchCriteria{*imapAny(machine), *imapAny(list)}}))
	}
	return nil
}

// imapAny is criteria that match when any of cs does: a chain of ORs.
func imapAny(cs []imap.SearchCriteria) *imap.SearchCriteria {
	if len(cs) == 1 {
		c := cs[0]
		return &c
	}
	return &imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{cs[0], *imapAny(cs[1:])}}}
}

// jmapCategory is a category as a JMAP Email/query filter.
func jmapCategory(c string) map[string]any {
	machine := []any{map[string]any{"header": []string{"Auto-Submitted", "auto"}}}
	for _, w := range noReply {
		machine = append(machine, map[string]any{"from": w})
	}
	bounce := []any{}
	for _, w := range daemons {
		bounce = append(bounce, map[string]any{"from": w})
	}
	list := []any{
		map[string]any{"header": []string{"List-Unsubscribe"}},
		map[string]any{"header": []string{"Precedence", "bulk"}},
		map[string]any{"header": []string{"Precedence", "list"}},
	}
	anyOf := func(cs []any) map[string]any { return map[string]any{"operator": "OR", "conditions": cs} }
	switch c {
	case CategoryNotifications:
		return map[string]any{"operator": "AND", "conditions": []any{anyOf(machine), map[string]any{"operator": "NOT", "conditions": bounce}}}
	case CategoryNewsletters:
		return map[string]any{"operator": "AND", "conditions": []any{anyOf(list), map[string]any{"operator": "NOT", "conditions": append(append([]any{}, machine...), bounce...)}}}
	case CategoryPrimary:
		return anyOf(append(bounce, map[string]any{"operator": "NOT", "conditions": append(append([]any{}, machine...), list...)}))
	}
	return nil
}
