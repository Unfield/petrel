package app

import (
	"context"
	"sort"
	"strings"
	"time"

	"petrel/internal/mail"
)

// PollView is how the recipients voted on a message the user sent.
type PollView struct {
	Choices []PollChoice `json:"choices"`
}

// PollChoice is one choice and who voted for it.
type PollChoice struct {
	Name   string         `json:"name"`
	Voters []mail.Address `json:"voters"`
}

// poll counts the votes for a message the user sent: the replies in the
// inbox and the archive whose subject names a choice. A recipient's last
// vote counts.
func poll(ctx context.Context, p mail.Provider, boxes []mail.Mailbox, msg *mail.Message) *PollView {
	subject := strings.TrimSpace(msg.Subject)
	var replies []mail.Summary
	for _, b := range boxes {
		if b.Role != mail.RoleInbox && b.Role != mail.RoleArchive {
			continue
		}
		page, err := p.Query(ctx, mail.Query{MailboxID: b.ID, Subject: []string{subject}, Since: msg.Date.Add(-time.Hour), Limit: 300})
		if err == nil {
			replies = append(replies, page.Messages...)
		}
	}
	sort.Slice(replies, func(i, j int) bool { return replies[i].Date.Before(replies[j].Date) })
	last := map[string]string{}
	who := map[string]mail.Address{}
	var order []string
	for _, r := range replies {
		c := mail.VoteOf(r.Subject, subject, msg.Vote)
		if c == "" || len(r.From) == 0 {
			continue
		}
		e := strings.ToLower(r.From[0].Email)
		if _, ok := last[e]; !ok {
			order = append(order, e)
		}
		last[e], who[e] = c, r.From[0]
	}
	v := &PollView{Choices: make([]PollChoice, len(msg.Vote))}
	for i, c := range msg.Vote {
		v.Choices[i] = PollChoice{Name: c, Voters: []mail.Address{}}
	}
	for _, e := range order {
		for i := range v.Choices {
			if v.Choices[i].Name == last[e] {
				v.Choices[i].Voters = append(v.Choices[i].Voters, who[e])
			}
		}
	}
	return v
}
