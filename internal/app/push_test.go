package app

import (
	"strings"
	"testing"
	"time"

	"petrel/internal/mail"
)

func TestPushHostAllowed(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":                 true,
		"https://web.push.apple.com/QGx":                          true,
		"https://api.push.apple.com/3/device/x":                   true,
		"https://updates.push.services.mozilla.com/wpush/v2/gAAA": true,
		"https://wns2-db5p.notify.windows.com/w/?token=x":         true,
		"http://fcm.googleapis.com/fcm/send/abc":                  false, // not https
		"https://fcm.googleapis.com:8443/x":                       false,
		"https://user@fcm.googleapis.com/x":                       false,
		"https://evilpush.apple.com/x":                            false,
		"https://push.apple.com.evil.test/x":                      false,
		"https://127.0.0.1/x":                                     false,
		"https://localhost/x":                                     false,
		"not a url":                                               false,
	} {
		if got := pushHostAllowed(endpoint); got != want {
			t.Errorf("pushHostAllowed(%q) = %v, want %v", endpoint, got, want)
		}
	}
}

func summary(id, name, email, subject string) SummaryView {
	return SummaryView{ID: id, Summary: mail.Summary{From: []mail.Address{{Name: name, Email: email}}, Subject: subject, Date: time.Now()}}
}

func TestOnlyVIPs(t *testing.T) {
	from := func(e string) SummaryView {
		return SummaryView{Summary: mail.Summary{From: []mail.Address{{Email: e}}}}
	}
	list := []SummaryView{from("Lena@firma.de"), from("shop@example.com"), {}}
	for prefs, want := range map[string]int{
		"": 3, `{"vips":[{"email":"lena@firma.de"}]}`: 3, `{"vipOnly":true}`: 3,
		`{"vipOnly":true,"vips":[{"email":"lena@firma.de"}]}`: 1, `{"vipOnly":true,"vips":[{"email":"x@y.de"}]}`: 0,
	} {
		if got := onlyVIPs(list, prefs); len(got) != want {
			t.Errorf("%s: %d messages, want %d", prefs, len(got), want)
		}
	}
}

func TestPushMessages(t *testing.T) {
	one := pushMessages([]SummaryView{summary("1:a", "Ada", "ada@example.com", "Hello")}, "de")
	if len(one) != 1 || one[0].Title != "Ada" || one[0].Body != "Hello" || one[0].URL != "/mail?open=1%3Aa" {
		t.Fatalf("one message: %+v", one)
	}
	none := pushMessages([]SummaryView{summary("2:b", "", "bob@example.com", "")}, "de")
	if none[0].Title != "bob@example.com" || none[0].Body != "(kein Betreff)" {
		t.Fatalf("no name, no subject: %+v", none)
	}
	var many []SummaryView
	for _, n := range []string{"A", "B", "A", "C", "D", "E"} {
		many = append(many, summary(n, n, n+"@example.com", "s"))
	}
	sum := pushMessages(many, "en")
	if len(sum) != 1 || sum[0].Title != "6 new messages" || sum[0].Body != "A, B, C, D" || sum[0].URL != "/mail" {
		t.Fatalf("many: %+v", sum)
	}
	long := pushMessages([]SummaryView{summary("3", "X", "x@example.com", strings.Repeat("ü", 200))}, "en")
	if !strings.HasSuffix(long[0].Body, "…") || !strings.Contains(long[0].Body, "ü") || strings.ContainsRune(long[0].Body, '�') {
		t.Fatalf("long body not cut cleanly: %q", long[0].Body)
	}
}
