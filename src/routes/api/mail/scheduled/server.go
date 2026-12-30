// Package scheduled lists the messages waiting to be sent, and cancels one,
// sends it now or at another time.
package scheduled

import (
	"errors"
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Scheduled, error) {
	return app.Current.Mail.ScheduledList(ctx, app.UserID(ctx))
}

// In is what to do with one: "cancel" puts it back in Drafts, "now"
// sends it, "move" sends it at SendAt instead.
type In struct {
	ID     int64      `json:"id" validate:"required"`
	Action string     `json:"action" validate:"required,oneof=cancel|now|move"`
	SendAt *time.Time `json:"sendAt"`
}

type Out struct {
	DraftID string `json:"draftId,omitempty"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	var out Out
	var err error
	switch in.Action {
	case "cancel":
		out.DraftID, err = app.Current.Mail.CancelScheduled(ctx, user, in.ID)
	case "move":
		if in.SendAt == nil {
			return out, kit.Error(http.StatusBadRequest, ctx.T("e.sendAt"))
		}
		err = app.Current.Mail.Reschedule(ctx, user, in.ID, *in.SendAt)
	default:
		err = app.Current.Mail.SendScheduledNow(ctx, user, in.ID)
	}
	if errors.Is(err, app.ErrNoScheduled) {
		return out, kit.Error(http.StatusNotFound, ctx.T("e.noScheduled"))
	}
	if err != nil {
		return out, app.MailError(ctx, err)
	}
	return out, nil
}
