package cal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emersion/go-vcard"
	"github.com/emersion/go-webdav/carddav"
)

// books is a CardDAV server with one address book of the given cards.
type books struct{ cards []vcard.Card }

func (b *books) CurrentUserPrincipal(context.Context) (string, error) { return "/card/a/", nil }
func (b *books) AddressBookHomeSetPath(context.Context) (string, error) {
	return "/card/a/books/", nil
}
func (b *books) ListAddressBooks(context.Context) ([]carddav.AddressBook, error) {
	return []carddav.AddressBook{{Path: "/card/a/books/team/", Name: "Team"}}, nil
}
func (b *books) GetAddressBook(context.Context, string) (*carddav.AddressBook, error) {
	return &carddav.AddressBook{Path: "/card/a/books/team/", Name: "Team"}, nil
}
func (b *books) CreateAddressBook(context.Context, *carddav.AddressBook) error { return nil }
func (b *books) DeleteAddressBook(context.Context, string) error               { return nil }
func (b *books) GetAddressObject(context.Context, string, *carddav.AddressDataRequest) (*carddav.AddressObject, error) {
	return nil, nil
}
func (b *books) ListAddressObjects(context.Context, string, *carddav.AddressDataRequest) ([]carddav.AddressObject, error) {
	out := []carddav.AddressObject{}
	for i, c := range b.cards {
		out = append(out, carddav.AddressObject{Path: "/card/a/books/team/" + string(rune('a'+i)) + ".vcf", Card: c})
	}
	return out, nil
}
func (b *books) QueryAddressObjects(ctx context.Context, p string, q *carddav.AddressBookQuery) ([]carddav.AddressObject, error) {
	all, _ := b.ListAddressObjects(ctx, p, nil)
	return carddav.Filter(q, all)
}
func (b *books) PutAddressObject(context.Context, string, vcard.Card, *carddav.PutAddressObjectOptions) (*carddav.AddressObject, error) {
	return nil, nil
}
func (b *books) DeleteAddressObject(context.Context, string) error { return nil }

func card(fields ...string) vcard.Card {
	c := vcard.Card{}
	c.SetValue(vcard.FieldVersion, "3.0")
	for i := 0; i+1 < len(fields); i += 2 {
		c.Add(fields[i], &vcard.Field{Value: fields[i+1]})
	}
	return c
}

func TestPeople(t *testing.T) {
	srv := httptest.NewServer(&carddav.Handler{Prefix: "/card", Backend: &books{cards: []vcard.Card{
		card(vcard.FieldFormattedName, "Lena Fischer", vcard.FieldEmail, "Lena@Team.test", vcard.FieldEmail, "lena@home.test"),
		card(vcard.FieldFormattedName, "Raum Elbe", vcard.FieldKind, "location", vcard.FieldEmail, "elbe@team.test"),
		card(vcard.FieldFormattedName, "Omar Haddad", vcard.FieldEmail, "omar@team.test"),
		card(vcard.FieldFormattedName, "No Mail"),
		card(vcard.FieldFormattedName, "Twice", vcard.FieldEmail, "omar@team.test"),
	}}})
	defer srv.Close()
	c := &Client{raw: authed{srv.Client(), func(*http.Request) error { return nil }}, base: srv.URL, principal: "/card/a/"}
	got, err := c.People(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, p := range got {
		s = append(s, p.Name+" <"+p.Email+">")
	}
	want := "Lena Fischer <lena@team.test>, Lena Fischer <lena@home.test>, Omar Haddad <omar@team.test>"
	if strings.Join(s, ", ") != want {
		t.Fatalf("got %q, want %q", strings.Join(s, ", "), want)
	}
}
