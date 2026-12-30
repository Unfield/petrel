package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Unfield/Tern/kit/kittest"

	"petrel/internal/app"
)

// These tests run the whole app, as a browser would use it, against a
// database made for each test: npm test, or go tool tern build && go test ./...

func newClient(t *testing.T) *kittest.Client {
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "test.db"))
	server, err := newServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return kittest.NewClient(t, server)
}

func TestHomePage(t *testing.T) {
	client := newClient(t)
	if page := client.Get("/"); page.Status != 200 || !strings.Contains(page.Body, "open-source webmail") {
		t.Fatalf("home: %d", page.Status)
	}
}

func TestSignUpAndMail(t *testing.T) {
	client := newClient(t)
	if page := client.Get("/mail"); page.Status/100 != 3 || !strings.HasPrefix(page.Location(), "/login") {
		t.Fatalf("mail isn't protected: %d %s", page.Status, page.Location())
	}
	page := client.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@example.com"}, "password": {"a long enough password"}})
	if page.Status != 303 {
		t.Fatalf("sign-up: %d", page.Status)
	}
	if page := client.Get("/mail"); page.Status != 200 || !strings.Contains(page.Body, "Your inbox lives here") {
		t.Fatalf("mail after sign-up: %d", page.Status)
	}
}

// TestNativePick: the app asks for a pick, the browser page (signed out,
// with the token) keeps the picked file as the user's upload and ends the
// picking, the app takes the upload once; nobody else can.
func TestNativePick(t *testing.T) {
	t.Setenv("PETREL_FILES", "keel Office=https://office.example/picker")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "test.db"))
	server, err := newServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	c, other := kittest.NewClient(t, server), kittest.NewClient(t, server)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@example.com"}, "password": {"a long enough password"}})
	var out struct{ Path, Token string }
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"mode": "open"}, &out); s != 200 || out.Token == "" || !strings.Contains(out.Path, out.Token) {
		t.Fatalf("handoff: %d %+v", s, out)
	}
	if page := c.Get("/" + out.Path); page.Status != 200 {
		t.Fatalf("page: %d", page.Status)
	}
	var got struct {
		Done  bool
		Files []struct{ ID, Name, Type string }
		Links []struct{ Name, URL string }
	}
	base := "/api/native/picked?t=" + url.QueryEscape(out.Token)
	if api(t, c, "GET", base, nil, &got); got.Done {
		t.Fatalf("done before picking: %+v", got)
	}
	req, _ := http.NewRequest("POST", c.URL(base+"&name="+url.QueryEscape("Budget 2027.xlsx")), strings.NewReader("PK fake sheet"))
	req.Header.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	if page := c.Do(req); page.Status != 200 {
		t.Fatalf("upload: %d %s", page.Status, page.Body)
	}
	if s := api(t, c, "POST", base+"&done=1", map[string]any{"links": []map[string]string{{"name": "Plan", "url": "https://office.example/d/1"}, {"name": "Bad", "url": "javascript:alert(1)"}}}, nil); s != 200 {
		t.Fatalf("done: %d", s)
	}
	other.PostForm("/signup", url.Values{"name": {"Eve"}, "email": {"eve@example.com"}, "password": {"a long enough password"}})
	if s := api(t, other, "GET", base, nil, nil); s != 404 {
		t.Errorf("another user took the pick: %d", s)
	}
	api(t, c, "GET", base, nil, &got)
	if !got.Done || len(got.Files) != 1 || got.Files[0].Name != "Budget 2027.xlsx" || got.Files[0].ID == "" || len(got.Links) != 1 || got.Links[0].URL != "https://office.example/d/1" {
		t.Fatalf("picked: %+v", got)
	}
	if s := api(t, c, "GET", base, nil, nil); s != 404 {
		t.Errorf("taken twice: %d", s)
	}
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"mode": "save"}, nil); s != 400 {
		t.Errorf("save without a file: %d", s)
	}
}

// TestDeleteUserLeavesNothing: every table with rows of a user is emptied of
// them when the account goes, also those added later; others keep theirs.
func TestDeleteUserLeavesNothing(t *testing.T) {
	newClient(t)
	db, ctx := app.Current.DB, t.Context()
	for _, user := range []int64{71, 72} {
		for _, q := range []string{
			`INSERT INTO signatures (user_id, name, html, created_at) VALUES (?, 'A', '', 0)`,
			`INSERT INTO booking_pages (user_id, slug, data, created_at) VALUES (?, 'slug' || ?1, '{}', 0)`,
			`INSERT INTO calendar_feeds (user_id, url, name, color, created_at) VALUES (?, 'https://x.test', 'X', '#000', 0)`,
			`INSERT INTO user_prefs (user_id, prefs, updated_at) VALUES (?, '{}', 0)`,
		} {
			if _, err := db.Exec(q, user); err != nil {
				t.Fatal(q, err)
			}
		}
	}
	if err := app.Current.Mail.DeleteUser(ctx, 71); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"signatures", "booking_pages", "calendar_feeds", "user_prefs"} {
		var gone, kept int
		if err := db.QueryRow(`SELECT COALESCE(SUM(user_id = 71), 0), COALESCE(SUM(user_id = 72), 0) FROM `+table).Scan(&gone, &kept); err != nil {
			t.Fatal(err)
		}
		if gone != 0 || kept != 1 {
			t.Errorf("%s: %d left, %d of the other's", table, gone, kept)
		}
	}
}
