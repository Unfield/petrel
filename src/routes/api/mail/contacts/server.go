// Package contacts suggests addresses while writing: contact groups whose
// name matches first, then people, then the accounts' address books.
package contacts

import (
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

type In struct {
	Q string `query:"q"`
}

// Suggestion is a person, or a group with its members.
type Suggestion struct {
	Name    string         `json:"name"`
	Email   string         `json:"email"`
	Members []mail.Address `json:"members,omitempty"`
	// Learned is someone known only from messages: they can be forgotten.
	Learned bool `json:"learned,omitempty"`
}

// Add is someone to save to the address book from a message.
type Add struct {
	Email   string `json:"email" validate:"required,email,max=254"`
	Name    string `json:"name" validate:"max=200"`
	Company string `json:"company" validate:"max=200"`
	Phone   string `json:"phone" validate:"max=50"`
}

func POST(ctx *kit.Ctx, in Add) (struct{}, error) {
	return struct{}{}, app.Current.Mail.AddContact(ctx, app.UserID(ctx), app.Contact{Email: in.Email, Name: in.Name, Company: in.Company, Phone: in.Phone})
}

func GET(ctx *kit.Ctx, in In) ([]Suggestion, error) {
	user := app.UserID(ctx)
	out := []Suggestion{}
	groups, err := app.Current.Mail.Groups(ctx, user, in.Q)
	if err != nil {
		return nil, err
	}
	for i, g := range groups {
		if i == 3 {
			break
		}
		out = append(out, Suggestion{Name: g.Name, Members: g.Members})
	}
	people, err := app.Current.Mail.Suggest(ctx, user, in.Q, 8)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, p := range people {
		have[strings.ToLower(p.Email)] = true
		out = append(out, Suggestion{Name: p.Name, Email: p.Email, Learned: !p.Saved})
	}
	// Then colleagues and contacts from the accounts' address books (keel's
	// team directory), as Outlook suggests from the global address list.
	for _, p := range app.Current.Mail.DirectorySuggest(ctx, user, in.Q, 8-len(people)) {
		if !have[p.Email] {
			out = append(out, Suggestion{Name: p.Name, Email: p.Email})
		}
	}
	return out, nil
}
