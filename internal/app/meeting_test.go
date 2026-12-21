package app

import (
	"testing"
	"time"

	"petrel/internal/mail"
)

// A mailbox whose workspace has no keel Chat stops offering video calls,
// until noChatFor has passed.
func TestMeetingsNoChat(t *testing.T) {
	m := &MailAccounts{keel: &Keel{}}
	s := &stored{MailAccount: MailAccount{ID: 991}, creds: mail.Credentials{OAuth: &mail.OAuth{Provider: KeelProvider}}}
	if !m.meetings(s) {
		t.Fatal("a keel mailbox offers calls")
	}
	if (&MailAccounts{}).meetings(s) || m.meetings(&stored{MailAccount: MailAccount{ID: 992}}) {
		t.Fatal("calls without keel")
	}
	noChat.Lock()
	noChat.m[991] = time.Now()
	noChat.Unlock()
	if m.meetings(s) {
		t.Fatal("still offered after keel said no Chat")
	}
	noChat.Lock()
	noChat.m[991] = time.Now().Add(-noChatFor - time.Minute)
	noChat.Unlock()
	if !m.meetings(s) {
		t.Fatal("not asked again later")
	}
}
