package app

import (
	"fmt"
	"testing"

	"petrel/internal/cal"
)

func TestMatchPeople(t *testing.T) {
	books := [][]cal.Person{
		{{Name: "Omar Haddad", Email: "omar@team.test"}, {Name: "Lena Fischer", Email: "lena@team.test"}},
		{{Name: "Marlene Ott", Email: "m.ott@x.test"}, {Name: "Lena Fischer", Email: "lena@team.test"}, {Name: "", Email: "lenny@y.test"}},
	}
	for _, c := range []struct {
		q     string
		limit int
		want  string
	}{
		{"len", 8, "[lena@team.test lenny@y.test m.ott@x.test]"}, // Marlene matches inside a word: last
		{"fisch", 8, "[lena@team.test]"},
		{"team.test", 1, "[omar@team.test]"},
		{"zzz", 8, "[]"},
	} {
		var got []string
		for _, a := range matchPeople(books, c.q, c.limit) {
			got = append(got, a.Email)
		}
		if s := fmt.Sprint(got); s != c.want && !(c.want == "[]" && got == nil) {
			t.Errorf("%q: got %s, want %s", c.q, s, c.want)
		}
	}
}
