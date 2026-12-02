package admin

import (
	"net/http"

	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/emailtpl"
	"github.com/klahr/zonventure/internal/httpx"
	"github.com/klahr/zonventure/internal/logx"
)

// checkEventBilling checks UpdateEvent's billing: an admin of the
// site's own organisation (HomeOrg) makes its self-guided event free
// (price 0) or charged per team again (no price, to be set). Another
// organisation's free tickets would be the platform's cost, so only the
// home one gives them. A free event's price can't be set; pricing says
// the request sets one. change says the billing is to be written; ok is
// false when it answered.
func (h *Handlers) checkEventBilling(w http.ResponseWriter, r *http.Request, ev eventUpdateRow, billing *string, pricing bool) (change, ok bool) {
	if billing == nil {
		if pricing && ev.billing == "free" {
			httpx.Error(w, http.StatusConflict, "a free event has no price: set billing to teams first")
			return false, false
		}
		return false, true
	}
	if me, _ := auth.FromContext(r.Context()); me.Role != auth.RoleOrgAdmin || h.HomeOrg == "" || ev.orgSlug != h.HomeOrg {
		httpx.Error(w, http.StatusForbidden, "only the site's own organisation's admins set an event's billing")
		return false, false
	}
	switch {
	case *billing != "free" && *billing != "teams":
		httpx.Error(w, http.StatusBadRequest, "billing must be free or teams")
		return false, false
	case *billing == ev.billing:
		return false, true
	case ev.billing == "prepaid":
		httpx.Error(w, http.StatusConflict, "a prepaid event's billing can't be changed")
		return false, false
	case !ev.publicForSale:
		httpx.Error(w, http.StatusConflict, "only a self-guided event can be free")
		return false, false
	case pricing:
		httpx.Error(w, http.StatusConflict, "set the billing or the price, not both")
		return false, false
	}
	return true, true
}

// giveStoreFreeTicket is the store's "buy" on a free event: no
// checkout, the team made at once and its link mailed, as a gift from
// the organisation. The buyer's browser goes straight to the team page.
// One unfinished ticket per email address and event, so the form can't
// be used to mail someone over and over; once its team has completed
// the adventure or withdrawn, the address can get another. The route's
// per-IP limiter does the rest.
func (h *Handlers) giveStoreFreeTicket(w http.ResponseWriter, r *http.Request, eventID int64, email string, teamSize int) {
	ctx := r.Context()
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "free ticket failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var had bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM teams WHERE event_id = $1 AND email = $2 AND completed_at IS NULL AND withdrawn_at IS NULL)`, eventID, email).Scan(&had); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "free ticket failed", err)
		return
	}
	if had {
		httpx.JSON(w, http.StatusConflict, map[string]string{"error": "this email address already has a ticket", "code": "already_have"})
		return
	}
	// The email and the players' names are in the language the visitor
	// browsed in, as a bought ticket's are, and the team starts playing
	// in it; it can switch.
	lang := emailtpl.LangFromRequest(r)
	teamID, teamToken, voucher, err := createTicketTeamIn(ctx, tx, eventID, email, teamSize, lang)
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "free ticket failed", err)
		return
	}
	if _, err := tx.ExecContext(ctx, `UPDATE teams SET lang = $1 WHERE id = $2`, lang, teamID); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "free ticket failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "free ticket failed", err)
		return
	}
	logx.Info("admin.store.free_ticket", "event_id", eventID, "team_id", teamID)
	if err := h.sendTicketTeamLink(ctx, eventID, email, teamToken, voucher, lang, nil, true); err != nil {
		logx.Warn("admin.store.free_ticket.mail", "event_id", eventID, "team_id", teamID, "err", err.Error())
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, BuyTicketResponse{CheckoutURL: "/team/" + teamToken})
}
