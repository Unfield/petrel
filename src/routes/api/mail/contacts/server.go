// Package contacts suggests addresses while writing: contact groups whose
// name matches first, then people.
package contacts

import (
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
	for _, p := range people {
		out = append(out, Suggestion{Name: p.Name, Email: p.Email})
	}
	return out, nil
}
