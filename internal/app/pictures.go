package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Profile pictures: the members of a keel mailbox's workspace who put one
// up (GET /v1/mail/people/pictures and /picture). The browser gets them
// from Petrel, so the access token stays here.

const maxPicture = 128 << 10

var (
	pictureUser    = regexp.MustCompile(`^usr_[A-Za-z0-9_-]{1,100}$`)
	pictureVersion = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

// Picture says where the picture of the person with these addresses is.
type Picture struct {
	URL       string   `json:"url"`
	Addresses []string `json:"addresses"`
}

// keelGet asks keel about the workspace of an account's mailbox. It returns
// nil, without an error, for an account that isn't keel's.
func (m *MailAccounts) keelGet(ctx context.Context, userID, account int64, path string, q url.Values) (*http.Response, error) {
	s, err := m.get(ctx, userID, account)
	if err != nil {
		return nil, err
	}
	if m.keel == nil || !isKeel(s.creds) {
		return nil, nil
	}
	creds := s.creds
	if err := m.keelCreds(ctx, s.owner, &creds); err != nil {
		return nil, err
	}
	opts := m.opts
	opts.Refresh = m.keelRefresher(s.owner)
	tok, err := mail.AccessToken(ctx, &creds, opts)
	if err != nil {
		return nil, err
	}
	q.Set("mailbox", s.Email)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.keel.issuer+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := mail.HTTPClient(m.opts, 10*time.Second).Do(req)
	if err != nil {
		return nil, kit.Error(http.StatusBadGateway, tr(ctx, "e.people"))
	}
	return res, nil
}

// Pictures lists the profile pictures the user's keel accounts can see. One
// that can't be asked, such as at a keel without pictures, adds none.
func (m *MailAccounts) Pictures(ctx context.Context, userID int64) ([]Picture, error) {
	accounts, err := m.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	lists := make([][]Picture, len(accounts))
	var wg sync.WaitGroup
	for i, a := range accounts {
		wg.Go(func() { lists[i] = m.picturesOf(ctx, userID, a.ID) })
	}
	wg.Wait()
	out := []Picture{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out, nil
}

func (m *MailAccounts) picturesOf(ctx context.Context, userID, account int64) []Picture {
	res, err := m.keelGet(ctx, userID, account, "/v1/mail/people/pictures", url.Values{})
	if err != nil || res == nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	var got struct {
		Pictures []struct {
			UserID    string   `json:"user_id"`
			Version   string   `json:"version"`
			Addresses []string `json:"addresses"`
		} `json:"pictures"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&got) != nil {
		return nil
	}
	var out []Picture
	for _, p := range got.Pictures {
		if !pictureUser.MatchString(p.UserID) || !pictureVersion.MatchString(p.Version) || len(p.Addresses) == 0 {
			continue
		}
		q := url.Values{"account": {strconv.FormatInt(account, 10)}, "user": {p.UserID}, "v": {p.Version}}
		out = append(out, Picture{URL: "/api/people/picture?" + q.Encode(), Addresses: p.Addresses})
	}
	return out
}

// PersonPicture is one picture, a JPEG.
func (m *MailAccounts) PersonPicture(ctx context.Context, userID, account int64, user, version string) ([]byte, error) {
	none := kit.Error(http.StatusNotFound, http.StatusText(http.StatusNotFound))
	if !pictureUser.MatchString(user) || !pictureVersion.MatchString(version) {
		return nil, none
	}
	res, err := m.keelGet(ctx, userID, account, "/v1/mail/people/picture", url.Values{"user": {user}, "v": {version}})
	if errors.Is(err, ErrNoAccount) {
		return nil, none
	}
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, none
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "image/jpeg") {
		return nil, none
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxPicture+1))
	if err != nil || len(b) > maxPicture || !bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
		return nil, none
	}
	return b, nil
}
