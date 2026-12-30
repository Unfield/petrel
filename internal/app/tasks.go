package app

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/cal"
)

// TaskView is a to-do with global IDs.
type TaskView struct {
	cal.Task
	ID       string `json:"id"`       // account~href
	Calendar string `json:"calendar"` // account~path
	Account  int64  `json:"account"`
	// Message is the message it was made from, when it links to one here.
	Message string `json:"message,omitempty"`
}

// Tasks lists the to-dos in all the user's own calendars, open ones first.
func (m *MailAccounts) Tasks(ctx context.Context, userID int64) ([]TaskView, error) {
	cals, err := m.Calendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := []TaskView{}
	for _, c := range cals {
		if c.Shared {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			client, _, err := m.calClient(ctx, userID, c.Account)
			if err != nil {
				return
			}
			_, path, _ := SplitID(c.ID)
			tasks, err := client.Tasks(ctx, path)
			if err != nil {
				return
			}
			mu.Lock()
			for _, t := range tasks {
				out = append(out, TaskView{Task: t, ID: GlobalID(c.Account, t.Href), Calendar: c.ID, Account: c.Account, Message: messageOf(t.URL)})
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Done != out[j].Done {
			return !out[i].Done
		}
		di, dj := out[i].Due, out[j].Due
		if (di == nil) != (dj == nil) {
			return di != nil
		}
		if di != nil && !di.Equal(*dj) {
			return di.Before(*dj)
		}
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.After(out[j].Created)
		}
		// Made in the same second: any order will do, but always the same.
		return out[i].UID < out[j].UID
	})
	return out, nil
}

// taskLink is the address of a message in Petrel, kept in its task.
func taskLink(message string) string {
	base := strings.TrimSuffix(os.Getenv("BASE_URL"), "/")
	return base + "/mail?open=" + url.QueryEscape(message)
}

// messageOf is the message a task's link opens, if it is one of Petrel's.
func messageOf(link string) string {
	base := strings.TrimSuffix(os.Getenv("BASE_URL"), "/")
	if link == "" || base == "" || !strings.HasPrefix(link, base+"/mail?") {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Query().Get("open")
}

// TaskInput is a to-do to save, with global IDs.
type TaskInput struct {
	// Back is how many seconds ago a new task counts as made.
	Back     int        `json:"back" validate:"min=0,max=100"`
	ID       string     `json:"id"`                        // "" for a new one
	Calendar string     `json:"calendar"`                  // for a new one: "" for the account's first calendar
	Account  int64      `json:"account"`                   // for a new one without Calendar
	Parent   string     `json:"parent" validate:"max=500"` // for a step of a task: its UID
	Title    string     `json:"title" validate:"max=500"`
	Note     string     `json:"note" validate:"max=10000"`
	Due      *time.Time `json:"due"`
	Done     bool       `json:"done"`
	// Repeat brings a done task back for its next day; left out, it stays
	// as it is. Today is the user's own day, as 2027-01-31.
	Repeat  *string `json:"repeat" validate:"omitempty,oneof=daily|weekdays|weekly|monthly|yearly|custom"`
	Today   string  `json:"today" validate:"max=10"`
	Message string  `json:"message" validate:"max=500"` // the message it is about
}

// SaveTask creates or changes a to-do.
func (m *MailAccounts) SaveTask(ctx context.Context, userID int64, in TaskInput) (string, error) {
	var account int64
	var href, path string
	if in.ID != "" {
		a, h, ok := SplitID(in.ID)
		if !ok {
			return "", kit.NotFound()
		}
		account, href = a, h
	} else if in.Calendar != "" {
		a, p, ok := SplitID(in.Calendar)
		if !ok {
			return "", kit.NotFound()
		}
		account, path = a, p
	} else {
		account = in.Account
	}
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return "", calError(ctx, err)
	}
	if href == "" && path == "" {
		for _, c := range cals {
			if !cal.IsShared(c.ID) {
				path = c.ID
				break
			}
		}
		if path == "" {
			return "", calError(ctx, cal.ErrNoCalendar)
		}
	}
	if strings.TrimSpace(in.Title) == "" {
		return "", kit.Error(http.StatusBadRequest, tr(ctx, "e.taskTitle"))
	}
	ti := cal.TaskInput{Back: in.Back, Href: href, Calendar: path, Parent: in.Parent, Title: strings.TrimSpace(in.Title), Note: in.Note, Due: in.Due, Done: in.Done, Repeat: in.Repeat}
	ti.Today, _ = time.Parse(time.DateOnly, in.Today)
	if in.Message != "" {
		ti.URL = taskLink(in.Message)
	}
	h, err := client.SaveTask(ctx, ti)
	if err != nil {
		return "", calError(ctx, err)
	}
	return GlobalID(account, h), nil
}
