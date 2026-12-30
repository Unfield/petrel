// Package app holds what the routes share: the database, user accounts,
// connected mail accounts, email and background jobs.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/jobs"
	"github.com/Unfield/Tern/mail"
	"github.com/Unfield/Tern/plugins/oauth"

	pmail "petrel/internal/mail"
)

// App is the running app's shared parts.
type App struct {
	DB       *sql.DB
	Accounts *accounts.Accounts
	Jobs     *jobs.Queue
	// OAuth is sign-in with GitHub and Google, when their keys are set.
	OAuth *oauth.Plugin
	// Providers are OAuth's providers, for the sign-in page's buttons.
	Providers []Provider
	Mail      *MailAccounts
	// Push sends notifications of new mail to devices that asked.
	Push *Push
	// Keel is sign-in with keel, when PETREL_KEEL_ISSUER is set: one
	// sign-in for all of a user's mailboxes on keel-mail.
	Keel *Keel

	// Teams shows teams: inviting people, roles, switching. Off unless
	// PETREL_TEAMS=true; everyone still has a team of their own.
	Teams bool
	// Apps are the switcher in the top bar: the provider's other web apps
	// and Petrel's own place among them (PETREL_APPS); none: no switcher.
	Apps []AppLink
	// Name is the product's name in the top bar (PETREL_NAME).
	Name string
	// Files is the provider's file picker (PETREL_FILES); nil: none.
	Files *AppLink
	// Shared are theme and language cookies shared with other apps on a
	// parent domain (PETREL_SHARED_*); nil: none.
	Shared *SharedPrefs

	direct []DirectServer
	oauth  map[string]*MailProvider
}

// Provider is a sign-in button.
type Provider struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Current is the app, for loads and actions.
var Current *App

// Open opens the database and sets up accounts, email and sign-in with
// other providers, from the environment.
func Open(logger *slog.Logger) (*App, error) {
	dbPath := env("DATABASE_PATH", "app.db")
	// A transaction takes its turn to write from its start: one that reads
	// first and writes then fails at once, without waiting, when someone
	// else wrote in between.
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	if err := setUpKeys(dbPath, logger); err != nil {
		return nil, err
	}
	q, err := jobs.New(db, jobs.Options{Logger: logger})
	if err != nil {
		return nil, err
	}
	acc, err := accounts.New(db, accounts.Options{
		Send:    sender(logger, q),
		BaseURL: os.Getenv("BASE_URL"),
		RPName:  env("APP_NAME", "Petrel"),
	})
	if err != nil {
		return nil, err
	}
	if err := acc.Migrate(context.Background()); err != nil {
		return nil, err
	}
	// PETREL_ALLOW_PRIVATE_HOSTS lets mailboxes on private addresses and any
	// port connect: for local test servers, never on a public instance.
	allowPrivate := os.Getenv("PETREL_ALLOW_PRIVATE_HOSTS") == "true"
	// PETREL_EXTRA_PORTS allows more ports on public addresses, such as a
	// calendar server on 8443.
	ports, err := extraPorts(os.Getenv("PETREL_EXTRA_PORTS"))
	if err != nil {
		return nil, err
	}
	pmail.AllowPorts(ports...)
	a := &App{DB: db, Accounts: acc, Jobs: q, Mail: NewMailAccounts(db, logger, allowPrivate), oauth: mailProviders(), Teams: os.Getenv("PETREL_TEAMS") == "true", Apps: appsFromEnv(), Name: nameFromEnv(), Files: filesFromEnv(), Shared: sharedPrefsFromEnv()}
	a.Mail.oauth = a.oauth
	a.Mail.reportAdmins = os.Getenv("PETREL_REPORT_ADMINS") == "true"
	a.Push = NewPush(db, a.Mail, logger)
	a.Mail.OnFollowUpDue = a.Push.FollowUpDue
	if a.direct, err = loadDirect(); err != nil {
		return nil, err
	}
	if a.direct == nil {
		if a.Keel, err = loadKeel(); err != nil {
			return nil, err
		}
		a.Mail.keel = a.Keel
	} else if os.Getenv("PETREL_KEEL_ISSUER") != "" {
		logger.Info("sign-in with keel is off in direct mode (PETREL_AUTH_MODE=direct)")
	}
	// Snoozed mail wakes on time; unsent uploads go after a day.
	if err := q.Schedule("wake-snoozed", "@every 1m", a.Mail.Wake); err != nil {
		return nil, err
	}
	// Messages scheduled to send later go out on time.
	if err := q.Schedule("send-scheduled", "@every 1m", a.Mail.SendDue); err != nil {
		return nil, err
	}
	// New messages of muted conversations skip the inbox.
	if err := q.Schedule("sweep-muted", "@every 2m", a.Mail.SweepMuted); err != nil {
		return nil, err
	}
	// Senders whose mail leaves the inbox by itself, but for the newest.
	if err := q.Schedule("run-sweeps", "@every 10m", a.Mail.RunSweeps); err != nil {
		return nil, err
	}
	// Sent messages waiting for a reply: answered, or due to follow up.
	if err := q.Schedule("follow-ups", "@every 5m", a.Mail.CheckFollowUps); err != nil {
		return nil, err
	}
	if err := q.Schedule("drop-uploads", "@every 1h", func(ctx context.Context) error {
		a.Mail.DropUploads(ctx, 0, nil)
		return nil
	}); err != nil {
		return nil, err
	}
	// Filters from before labels had one spelling are put right.
	if err := q.Schedule("fix-label-rules", "@every 30m", a.Mail.FixLabelRules); err != nil {
		return nil, err
	}
	if err := a.setUpOAuth(); err != nil {
		return nil, err
	}
	Current = a
	return a, nil
}

// sender delivers account emails: with SMTP_HOST, through SMTP in a
// background job, so they're retried; without it, to the log, link
// included, for development.
func sender(logger *slog.Logger, q *jobs.Queue) func(context.Context, accounts.Email) error {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		return func(_ context.Context, e accounts.Email) error {
			logger.Info("email (set SMTP_HOST to send it)", "to", e.To, "subject", e.Subject, "link", e.Link)
			return nil
		}
	}
	port, err := strconv.Atoi(env("SMTP_PORT", "587"))
	if err != nil {
		port = 587
	}
	mailer := mail.New(mail.SMTP{Host: host, Port: port, Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD")},
		env("MAIL_FROM", "Petrel <noreply@localhost>"))
	return accounts.SendWith(mailer, q)
}

func (a *App) setUpOAuth() error {
	var providers []*oauth.Provider
	if a.Keel != nil {
		providers = append(providers, a.Keel.signInProvider())
		a.Providers = append(a.Providers, Provider{Name: KeelProvider, Label: "keel"})
	}
	if !a.KeelOnly() {
		if id := os.Getenv("GITHUB_CLIENT_ID"); id != "" {
			providers = append(providers, oauth.GitHub(id, os.Getenv("GITHUB_CLIENT_SECRET")))
			a.Providers = append(a.Providers, Provider{Name: "github", Label: "GitHub"})
		}
		if id := os.Getenv("GOOGLE_CLIENT_ID"); id != "" {
			providers = append(providers, oauth.Google(id, os.Getenv("GOOGLE_CLIENT_SECRET")))
			a.Providers = append(a.Providers, Provider{Name: "google", Label: "Google"})
		}
	}
	if len(providers) == 0 {
		return nil
	}
	secret := os.Getenv("OAUTH_SECRET")
	if len(secret) < 32 {
		return fmt.Errorf("app: set OAUTH_SECRET to at least 32 random characters to sign in with keel, GitHub or Google")
	}
	a.OAuth = oauth.New(oauth.Options{
		Secret:    secret,
		Providers: providers,
		OnLogin:   a.onLogin,
		URL:       os.Getenv("BASE_URL"),
	})
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// extraPorts reads PETREL_EXTRA_PORTS: ports separated by commas or spaces.
func extraPorts(s string) ([]int, error) {
	var out []int
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := strconv.Atoi(f)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("app: PETREL_EXTRA_PORTS: %q isn't a port", f)
		}
		out = append(out, p)
	}
	return out, nil
}
