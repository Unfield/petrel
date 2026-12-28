package mailboxes

import (
	"net/http"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

type Page struct {
	Accounts     []app.MailAccount `json:"accounts"`
	AllowPrivate bool              `json:"allowPrivate"`
	Direct       bool              `json:"direct"`
	// Keel: the mailboxes come from keel, which adds and removes them.
	Keel      bool               `json:"keel"`
	OAuth     []app.MailProvider `json:"oauth"`
	Connected string             `json:"connected"`
	Error     string             `json:"error"`
}

func Load(ctx *kit.Ctx) (Page, error) {
	app.Current.Mail.SyncKeelSoon(ctx, app.UserID(ctx))
	list, err := app.Current.Mail.List(ctx, app.UserID(ctx))
	q := ctx.URL().Query()
	return Page{Accounts: list, AllowPrivate: app.Current.Mail.AllowPrivate(), Direct: app.Current.Direct() || app.Current.KeelOnly(),
		Keel: app.Current.KeelOnly(), OAuth: app.Current.OAuthProviders(), Connected: q.Get("connected"), Error: q.Get("error")}, err
}

type Connect struct {
	Email        string `form:"email" validate:"required,email,max=254" label:"Email address"`
	Name         string `form:"name" validate:"max=80" label:"Your name"`
	Password     string `form:"password" validate:"required,max=500" label:"Password"`
	Protocol     string `form:"protocol" validate:"required,oneof=imap|jmap|pop3"`
	Username     string `form:"username" validate:"max=254"`
	Host         string `form:"host" validate:"max=253"`
	Port         int    `form:"port" validate:"max=65535"`
	Security     string `form:"security" validate:"oneof=tls|starttls|plain"`
	SMTPHost     string `form:"smtpHost" validate:"max=253" label:"SMTP server"`
	SMTPPort     int    `form:"smtpPort" validate:"max=65535" label:"SMTP port"`
	SMTPSecurity string `form:"smtpSecurity" validate:"oneof=tls|starttls|plain"`
	JMAPURL      string `form:"jmapUrl" validate:"max=500" label:"JMAP session URL"`
	CalDAV       string `form:"caldav" validate:"max=500" label:"Calendar address"`
}

type Remove struct {
	ID int64 `form:"id" validate:"required"`
}

type Done struct {
	Done  string `json:"done"`
	Email string `json:"email"`
}

var Actions = kit.Actions{
	"connect": kit.FormAction(func(ctx *kit.Ctx, in Connect) (Done, error) {
		if app.Current.Direct() {
			return Done{}, kit.FormError(ctx.T("acc.mb.directOnly"))
		}
		if app.Current.KeelOnly() {
			return Done{}, kit.FormError(ctx.T("acc.mb.keelOnly"))
		}
		if err := app.LimitConnect(ctx); err != nil {
			return Done{}, err
		}
		s := mail.Settings{Protocol: mail.Protocol(in.Protocol), Username: strings.TrimSpace(in.Username)}
		if s.Username == "" {
			s.Username = in.Email
		}
		if s.Protocol == mail.JMAP {
			if !strings.HasPrefix(in.JMAPURL, "https://") && !(app.Current.Mail.AllowPrivate() && strings.HasPrefix(in.JMAPURL, "http://")) {
				return Done{}, kit.FieldError("jmapUrl", ctx.T("e.jmapUrl"))
			}
			s.JMAPURL = in.JMAPURL
		} else {
			if in.Host == "" || in.Port == 0 {
				return Done{}, kit.FieldError("host", ctx.T("e.host"))
			}
			if in.SMTPHost == "" || in.SMTPPort == 0 {
				return Done{}, kit.FieldError("smtpHost", ctx.T("e.smtpHost"))
			}
			s.Incoming = mail.Server{Host: strings.TrimSpace(in.Host), Port: in.Port, Security: mail.Security(in.Security)}
			s.SMTP = mail.Server{Host: strings.TrimSpace(in.SMTPHost), Port: in.SMTPPort, Security: mail.Security(in.SMTPSecurity)}
		}
		if in.CalDAV = strings.TrimSpace(in.CalDAV); in.CalDAV != "" {
			if !strings.HasPrefix(in.CalDAV, "https://") && !(app.Current.Mail.AllowPrivate() && strings.HasPrefix(in.CalDAV, "http://")) {
				return Done{}, kit.FieldError("caldav", ctx.T("e.caldav"))
			}
			s.CalDAV = in.CalDAV
		}
		c := mail.Credentials{Username: s.Username, Password: in.Password}
		if err := app.Current.Mail.Test(ctx, s, c); err != nil {
			var ke *kit.HTTPError
			if e := app.MailError(ctx, err); asHTTP(e, &ke) {
				return Done{}, kit.FormError(ke.Message)
			}
			return Done{}, kit.FormError(ctx.T("e.connect", map[string]any{"error": err.Error()}))
		}
		if _, err := app.Current.Mail.Create(ctx, app.UserID(ctx), in.Email, strings.TrimSpace(in.Name), s, c); err != nil {
			return Done{}, kit.FormError(err.Error())
		}
		return Done{Done: "connected", Email: in.Email}, nil
	}),
	"remove": kit.FormAction(func(ctx *kit.Ctx, in Remove) (Done, error) {
		// A mailbox shared with me: leave it.
		if a, err := app.Current.Mail.Account(ctx, app.UserID(ctx), in.ID); err == nil && a.Shared != nil {
			if err := app.Current.Mail.DropShare(ctx, app.UserID(ctx), in.ID, ""); err != nil {
				return Done{}, err
			}
			return Done{Done: "removed"}, nil
		}
		if app.Current.Mail.Managed(ctx, app.UserID(ctx), in.ID) {
			return Done{}, kit.FormError(ctx.T("acc.mb.keelManaged"))
		}
		if err := app.Current.Mail.Delete(ctx, app.UserID(ctx), in.ID); err != nil {
			return Done{}, kit.Error(http.StatusNotFound, ctx.T("e.notConnected"))
		}
		return Done{Done: "removed"}, nil
	}),
}

func asHTTP(err error, target **kit.HTTPError) bool {
	e, ok := err.(*kit.HTTPError)
	if ok {
		*target = e
	}
	return ok
}
