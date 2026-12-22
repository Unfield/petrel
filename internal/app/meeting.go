package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Video calls for events come from keel Chat (keel's POST /v1/chat/meetings,
// design-office.md §21.9): one room per event, the same room on every call.

// MeetingInput asks for the video call of an event.
type MeetingInput struct {
	Calendar  string    `json:"calendar" validate:"required"`
	UID       string    `json:"uid" validate:"required,max=255"`
	Title     string    `json:"title" validate:"max=200"`
	Start     time.Time `json:"start" validate:"required"`
	End       time.Time `json:"end" validate:"required"`
	Attendees []string  `json:"attendees" validate:"max=200,dive,max=320"`
	// Room is an existing chat room to use (the event was planned from it).
	Room string `json:"room" validate:"max=255"`
}

// Meeting is an event's video call.
type Meeting struct {
	RoomID  string `json:"roomId"`
	ChatURL string `json:"chatUrl"`
	CallURL string `json:"callUrl"`
}

// meetings reports whether an account's events can get a keel video call:
// a keel mailbox, unless keel said lately that its workspace has no keel
// Chat. That's asked again after noChatFor, in case Chat was added since.
func (m *MailAccounts) meetings(s *stored) bool {
	if m.keel == nil || !isKeel(s.creds) {
		return false
	}
	noChat.Lock()
	defer noChat.Unlock()
	at, ok := noChat.m[s.ID]
	return !ok || time.Since(at) > noChatFor
}

const noChatFor = 6 * time.Hour

// noChat holds when keel said a mailbox's workspace has no keel Chat.
var noChat = struct {
	sync.Mutex
	m map[int64]time.Time
}{m: map[int64]time.Time{}}

// Meeting makes (or finds) the video call of an event and invites the
// attendees of the mailbox's workspace to it.
func (m *MailAccounts) Meeting(ctx context.Context, userID int64, in MeetingInput) (Meeting, error) {
	var out Meeting
	account, _, ok := SplitID(in.Calendar)
	if !ok {
		return out, kit.NotFound()
	}
	s, err := m.get(ctx, userID, account)
	if err != nil {
		return out, err
	}
	if !m.meetings(s) {
		return out, kit.Error(http.StatusConflict, tr(ctx, "e.calNoMeeting"))
	}
	creds := s.creds
	if err := m.keelCreds(ctx, s.owner, &creds); err != nil {
		return out, err
	}
	opts := m.opts
	opts.Refresh = m.keelRefresher(s.owner)
	tok, err := mail.AccessToken(ctx, &creds, opts)
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = tr(ctx, "cal.untitled")
	}
	if !in.End.After(in.Start) {
		in.End = in.Start.Add(time.Hour)
	}
	ask := map[string]any{"mailbox": s.Email, "uid": in.UID, "title": in.Title,
		"starts_at": in.Start.UTC().Format(time.RFC3339), "ends_at": in.End.UTC().Format(time.RFC3339), "attendees": in.Attendees}
	if in.Room != "" {
		ask["room_id"] = in.Room
	}
	body, _ := json.Marshal(ask)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.keel.issuer+"/v1/chat/meetings", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	res, err := mail.HTTPClient(m.opts, 20*time.Second).Do(req)
	if err != nil {
		return out, kit.Error(http.StatusBadGateway, tr(ctx, "e.calMeeting"))
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == http.StatusNotFound:
		noChat.Lock()
		noChat.m[s.ID] = time.Now()
		noChat.Unlock()
		return out, kit.Error(http.StatusConflict, tr(ctx, "e.calNoMeeting"))
	case res.StatusCode >= 300:
		return out, kit.Error(http.StatusBadGateway, tr(ctx, "e.calMeeting"))
	}
	var got struct {
		RoomID  string `json:"room_id"`
		ChatURL string `json:"chat_url"`
		CallURL string `json:"call_url"`
	}
	if err := json.Unmarshal(b, &got); err != nil || !strings.HasPrefix(got.CallURL, "https://") {
		return out, kit.Error(http.StatusBadGateway, tr(ctx, "e.calMeeting"))
	}
	return Meeting{RoomID: got.RoomID, ChatURL: got.ChatURL, CallURL: got.CallURL}, nil
}
