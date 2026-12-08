package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/emailtpl"
	"github.com/klahr/zonventure/internal/httpx"
	"github.com/klahr/zonventure/internal/listing"
	"github.com/klahr/zonventure/internal/logx"
	"github.com/klahr/zonventure/internal/settings"
	"github.com/klahr/zonventure/internal/ws"
)

type updateEventRequest struct {
	Name        *string `json:"name,omitempty"`
	ScheduledAt *string `json:"scheduled_at,omitempty"`
	ShowMap     *bool   `json:"show_map,omitempty"`
	// Public-store fields. nil pointers leave the column untouched
	// so a partial PATCH from the arrange UI doesn't accidentally
	// reset them. PublicForSale=false implicitly hides the row from
	// /store regardless of what the price columns say; the listing
	// query filters on public_for_sale alone.
	PublicForSale    *bool   `json:"public_for_sale,omitempty"`
	TicketPriceCents *int    `json:"ticket_price_cents,omitempty"`
	TicketCurrency   *string `json:"ticket_currency,omitempty"`
	TicketTeamSize   *int    `json:"ticket_team_size,omitempty"`
	// Translations replaces the event's name and meeting place in other
	// languages, by language tag: {"en": {"name": "…"}}.
	// An empty one takes them all away.
	Translations *listing.Translations `json:"translations,omitempty"`
	// SecretRoles turns the adventure's saboteur on or off for this
	// event. Teams already dealt keep what they were dealt.
	SecretRoles *bool `json:"secret_roles,omitempty"`
	// SalesStopped takes a self-guided event out of the store and
	// refuses checkout, without pausing the teams that play it.
	SalesStopped *bool `json:"sales_stopped,omitempty"`
	// MeetingPlace is where teams meet, in the organiser's words; ""
	// clears it.
	MeetingPlace *string `json:"meeting_place,omitempty"`
	// Billing 'free' makes a self-guided event a free trial: price 0,
	// a ticket for an email address, nothing charged to anyone. 'teams'
	// turns it back, without a price. The site's own organisation only.
	Billing *string `json:"billing,omitempty"`
}

// empty says the request names no field to change.
func (req updateEventRequest) empty() bool {
	return req.Name == nil && req.ScheduledAt == nil && req.ShowMap == nil &&
		req.PublicForSale == nil && req.TicketPriceCents == nil &&
		req.TicketCurrency == nil && req.TicketTeamSize == nil &&
		req.Translations == nil && req.SecretRoles == nil &&
		req.SalesStopped == nil && req.MeetingPlace == nil && req.Billing == nil
}

// listingChanged says the request changes what the store shows, so the
// listing goes back to a draft until it is submitted for review.
func (req updateEventRequest) listingChanged() bool {
	return req.Name != nil || req.TicketPriceCents != nil || req.TicketTeamSize != nil ||
		req.Translations != nil || req.Billing != nil
}

// eventUpdateRow is what UpdateEvent's checks read of the event.
type eventUpdateRow struct {
	billing       string
	publicForSale bool
	orgSlug       string
	price         sql.NullInt64
	teamSize      int
}

// eventPatch is a checked UpdateEvent: the column assignments of one
// UPDATE and their arguments.
type eventPatch struct {
	sets []string
	args []any
	// billing is the billing written, "" when it stays.
	billing string
}

// arg adds v to the patch's arguments and returns its placeholder.
func (p *eventPatch) arg(v any) string {
	p.args = append(p.args, v)
	return fmt.Sprintf("$%d", len(p.args))
}

// set adds an assignment; format holds one %s per value, in order.
func (p *eventPatch) set(format string, vals ...any) {
	ph := make([]any, len(vals))
	for i, v := range vals {
		ph[i] = p.arg(v)
	}
	p.sets = append(p.sets, fmt.Sprintf(format, ph...))
}

// UpdateEvent amends mutable run settings. scheduled_at is only editable
// while the event is still "scheduled"; show_map can be toggled at any
// time so the arranger can turn the audience map on/off live. Every
// field is checked before any is written, and they are written together:
// a request refused for one field changes nothing.
func (h *Handlers) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	eventID, ok := eventIDFrom(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad event id")
		return
	}
	if _, ok := h.authorizeEvent(w, r, eventID); !ok {
		return
	}
	var req updateEventRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.empty() {
		httpx.Error(w, http.StatusBadRequest, "nothing to update")
		return
	}
	patch, ok := h.validateEventUpdate(w, r, eventID, req)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "update failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var oldSched sql.NullString
	if req.ScheduledAt != nil {
		if err := tx.QueryRowContext(ctx,
			`SELECT scheduled_at FROM events WHERE id = $1 FOR UPDATE`, eventID).Scan(&oldSched); err != nil {
			httpx.ServerErr(w, http.StatusInternalServerError, "update failed", err)
			return
		}
	}
	if err := applyEventUpdate(ctx, tx, eventID, patch); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "update failed", err)
		return
	}
	if req.ScheduledAt != nil {
		if err := rescheduleSlotExpiry(ctx, tx, eventID, oldSched); err != nil {
			httpx.ServerErr(w, http.StatusInternalServerError, "update failed", err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "update failed", err)
		return
	}
	if patch.billing != "" {
		logx.Info("admin.event.billing", "event_id", eventID, "billing", patch.billing)
	}
	if req.listingChanged() {
		if err := h.settleEventListing(ctx, eventID); err != nil {
			httpx.ServerErr(w, http.StatusInternalServerError, "listing review failed", err)
			return
		}
	}
	h.Hub.Publish(ws.EventTopic(eventID), "changed", nil)
	httpx.JSON(w, http.StatusNoContent, nil)
}

// validateEventUpdate runs every read and check of an UpdateEvent and
// returns what to write. false when it answered.
func (h *Handlers) validateEventUpdate(w http.ResponseWriter, r *http.Request, eventID int64, req updateEventRequest) (eventPatch, bool) {
	ctx := r.Context()
	var (
		p  eventPatch
		ev eventUpdateRow
	)
	if err := h.DB.QueryRowContext(ctx, `
		SELECT e.billing, e.public_for_sale, COALESCE(o.slug, ''), e.ticket_price_cents, e.ticket_team_size
		FROM events e JOIN organizations o ON o.id = e.org_id WHERE e.id = $1
	`, eventID).Scan(&ev.billing, &ev.publicForSale, &ev.orgSlug, &ev.price, &ev.teamSize); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "lookup failed", err)
		return p, false
	}

	changeBilling, ok := h.checkEventBilling(w, r, ev, req.Billing, req.TicketPriceCents != nil)
	if !ok {
		return p, false
	}
	// Tickets are sold in the platform's currency only: the one value
	// accepted, kept for clients that still send it.
	if req.TicketCurrency != nil && !strings.EqualFold(strings.TrimSpace(*req.TicketCurrency), settings.Currency) {
		httpx.Error(w, http.StatusBadRequest, "tickets are sold in "+strings.ToUpper(settings.Currency))
		return p, false
	}
	if req.TicketTeamSize != nil && (*req.TicketTeamSize < 1 || *req.TicketTeamSize > 50) {
		httpx.Error(w, http.StatusBadRequest, "ticket_team_size must be between 1 and 50")
		return p, false
	}
	// A ticket must cost more than the platform takes for its team, or
	// it couldn't be sold (ticketSaleRouting): refused here, where the
	// price is set, with the new price and team size together.
	if req.TicketPriceCents != nil || req.TicketTeamSize != nil {
		price, size := ev.price, ev.teamSize
		if req.TicketPriceCents != nil {
			price = sql.NullInt64{Int64: int64(*req.TicketPriceCents), Valid: *req.TicketPriceCents > 0}
		}
		if req.TicketTeamSize != nil {
			size = *req.TicketTeamSize
		}
		if fee := h.storeFee(1, size); price.Valid && fee > 0 && price.Int64 <= fee {
			httpx.JSON(w, http.StatusConflict, map[string]any{
				"error":     fmt.Sprintf("a ticket must cost more than the platform's %s for its team", emailtpl.Money("en", fee, settings.Currency)),
				"code":      "price_below_fee",
				"fee_cents": fee,
			})
			return p, false
		}
	}

	if changeBilling {
		// Free is price 0; back to teams leaves the price to be set.
		var price sql.NullInt64
		if *req.Billing == "free" {
			price = sql.NullInt64{Valid: true}
		}
		p.set("billing = %s, ticket_currency = %s, ticket_price_cents = %s", *req.Billing, settings.Currency, price)
		p.billing = *req.Billing
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if _, err := validateBlurb(name, MaxNameLen); err != nil {
			httpx.Error(w, http.StatusBadRequest, "name "+err.Error())
			return p, false
		}
		p.set("name = %s", name)
	}
	if req.ScheduledAt != nil {
		if !h.requireEventOp(w, ctx, eventID, OpRescheduleEvent) {
			return p, false
		}
		var schedAt any
		if *req.ScheduledAt != "" {
			t, perr := parseISO8601(*req.ScheduledAt)
			if perr != nil {
				httpx.Error(w, http.StatusBadRequest, "invalid scheduled_at: "+perr.Error())
				return p, false
			}
			schedAt = t.UTC().Format("2006-01-02 15:04:05")
		}
		// Calendar invites are re-sent only when the time really moves.
		ph := p.arg(schedAt)
		p.sets = append(p.sets, fmt.Sprintf(
			"scheduled_at = %[1]s::text, ics_sequence = ics_sequence + CASE WHEN scheduled_at IS DISTINCT FROM %[1]s::text THEN 1 ELSE 0 END", ph))
	}
	if req.MeetingPlace != nil {
		place := strings.TrimSpace(*req.MeetingPlace)
		if len([]rune(place)) > 200 {
			httpx.Error(w, http.StatusBadRequest, "meeting_place is too long (max 200 chars)")
			return p, false
		}
		p.set("meeting_place = %s", place)
	}
	if req.SecretRoles != nil {
		p.set("secret_roles = %s", *req.SecretRoles)
	}
	if req.SalesStopped != nil {
		if !ev.publicForSale {
			httpx.Error(w, http.StatusConflict, "only a self-guided event sells tickets")
			return p, false
		}
		p.set("sales_stopped = %s", *req.SalesStopped)
	}
	if req.ShowMap != nil {
		v := 0
		if *req.ShowMap {
			v = 1
		}
		p.set("show_map = %s", v)
	}
	// public_for_sale is the Quest/Event type marker — set once at
	// CreateEvent, immutable thereafter. Flipping it on a live event
	// would silently change the type (regular event becomes a quest
	// mid-flight, or vice versa) which is never what the operator wants.
	// Refuse the change unless the requested value matches the stored
	// one (idempotent no-op).
	if req.PublicForSale != nil && *req.PublicForSale != ev.publicForSale {
		httpx.Error(w, http.StatusConflict,
			"public_for_sale is set at creation time and cannot be changed afterwards")
		return p, false
	}
	if req.TicketPriceCents != nil {
		var v sql.NullInt64
		if *req.TicketPriceCents > 0 {
			v = sql.NullInt64{Int64: int64(*req.TicketPriceCents), Valid: true}
		}
		// A price is always in the platform's currency: saving one moves
		// an older listing in another currency over.
		p.set("ticket_price_cents = %s, ticket_currency = %s", v, settings.Currency)
	}
	if req.TicketTeamSize != nil {
		p.set("ticket_team_size = %s", *req.TicketTeamSize)
	}
	if req.Translations != nil {
		tr, err := cleanEventTranslations(*req.Translations)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "translations: "+err.Error())
			return p, false
		}
		doc, _ := json.Marshal(tr)
		p.set("translations = %s", doc)
	}
	return p, true
}

// rescheduleSlotExpiry moves the player links of the event's teams to
// the new default expiry (auth.DefaultSlotExpiresAt) when scheduled_at
// really changed, so a moved event's links don't die at the old date.
// Only links still live are moved: revoked or expired ones (expires_at
// in the past) and never-expiring ones (NULL) stay as they are.
func rescheduleSlotExpiry(ctx context.Context, tx *sql.Tx, eventID int64, oldSched sql.NullString) error {
	var newSched sql.NullString
	if err := tx.QueryRowContext(ctx,
		`SELECT scheduled_at FROM events WHERE id = $1`, eventID).Scan(&newSched); err != nil {
		return err
	}
	if oldSched == newSched {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE player_slots SET expires_at = $1
		 WHERE team_id IN (SELECT id FROM teams WHERE event_id = $2)
		   AND expires_at IS NOT NULL AND expires_at <> '' AND expires_at > now_text()
	`, auth.DefaultSlotExpiresAt(ctx, tx, eventID), eventID)
	return err
}

// applyEventUpdate writes a checked patch in one UPDATE. A patch with
// nothing to write (public_for_sale restated, billing unchanged) is a
// no-op.
func applyEventUpdate(ctx context.Context, tx *sql.Tx, eventID int64, p eventPatch) error {
	if len(p.sets) == 0 {
		return nil
	}
	args := append(p.args, eventID)
	_, err := tx.ExecContext(ctx,
		fmt.Sprintf(`UPDATE events SET %s WHERE id = $%d`, strings.Join(p.sets, ", "), len(args)), args...)
	return err
}
