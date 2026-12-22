package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"petrel/internal/cal"
	"petrel/internal/mail"
)

// The address books of an account (keel's team directory and the user's
// own), kept a while so suggestions while typing stay quick.
var dirCache = struct {
	sync.Mutex
	m map[int64]*dirEntry
}{m: map[int64]*dirEntry{}}

type dirEntry struct {
	at     time.Time
	people []cal.Person
	done   chan struct{}
}

const dirFresh = 5 * time.Minute

// directory returns an account's people, loading them in the background
// when they are old: a slow address book never holds up typing.
func (m *MailAccounts) directory(ctx context.Context, userID, account int64, wait time.Duration) []cal.Person {
	dirCache.Lock()
	e := dirCache.m[account]
	if e == nil || (time.Since(e.at) > dirFresh && isClosed(e.done)) {
		old := e
		e = &dirEntry{at: time.Now(), done: make(chan struct{})}
		if old != nil {
			e.people = old.people
		}
		dirCache.m[account] = e
		go func() {
			lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			var people []cal.Person
			if client, _, err := m.calClient(lctx, userID, account); err == nil {
				people, _ = client.People(lctx)
			}
			dirCache.Lock()
			if people != nil {
				e.people = people
			}
			e.at = time.Now()
			dirCache.Unlock()
			close(e.done)
		}()
	}
	dirCache.Unlock()
	select {
	case <-e.done:
	case <-time.After(wait):
	case <-ctx.Done():
	}
	dirCache.Lock()
	defer dirCache.Unlock()
	return e.people
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// DirectoryOthers finds people in the address books whose name or address
// contains q and who aren't among the contacts already listed.
func (m *MailAccounts) DirectoryOthers(ctx context.Context, userID int64, q string, listed ...[]Contact) []mail.Address {
	if strings.TrimSpace(q) == "" {
		return []mail.Address{}
	}
	have := map[string]bool{}
	for _, l := range listed {
		for _, c := range l {
			have[strings.ToLower(c.Email)] = true
		}
	}
	out := []mail.Address{}
	for _, p := range m.DirectorySuggest(ctx, userID, q, 50) {
		if !have[p.Email] {
			out = append(out, p)
		}
	}
	return out
}

// DirectorySuggest finds people in the address books of all the user's
// accounts whose name or address contains q.
func (m *MailAccounts) DirectorySuggest(ctx context.Context, userID int64, q string, limit int) []mail.Address {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" || limit <= 0 {
		return nil
	}
	list, err := m.List(ctx, userID)
	if err != nil {
		return nil
	}
	found := make([][]cal.Person, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found[i] = m.directory(ctx, userID, a.ID, 1500*time.Millisecond)
		}()
	}
	wg.Wait()
	return matchPeople(found, q, limit)
}

// matchPeople picks the people whose name or address contains q (lower
// case), each address once. Names and addresses that start with q, or a
// word in the name that does, come first, as in Outlook.
func matchPeople(found [][]cal.Person, q string, limit int) []mail.Address {
	var first, rest []mail.Address
	seen := map[string]bool{}
	for _, people := range found {
		for _, p := range people {
			name := strings.ToLower(p.Name)
			if seen[p.Email] || !(strings.Contains(p.Email, q) || strings.Contains(name, q)) {
				continue
			}
			seen[p.Email] = true
			a := mail.Address{Name: p.Name, Email: p.Email}
			if strings.HasPrefix(name, q) || strings.HasPrefix(p.Email, q) || strings.Contains(name, " "+q) {
				first = append(first, a)
			} else {
				rest = append(rest, a)
			}
		}
	}
	out := append(first, rest...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
