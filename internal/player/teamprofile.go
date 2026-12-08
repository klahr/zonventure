package player

import (
	"net/http"

	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/httpx"
	"github.com/klahr/zonventure/internal/imageutil"
	"github.com/klahr/zonventure/internal/play"
	"github.com/klahr/zonventure/internal/ws"
)

// What a team shows of itself — the players' names, its name and its
// picture — is the players' to set until the team begins (play.TeamBegun),
// and fixed for them after, so the leaderboard, the organisers' view and
// the recap keep one name and one picture throughout. Organisers can
// still change them from the event page.

// CodeTeamStarted is the refusal code once the team has begun.
const CodeTeamStarted = "team_started"

// refuseOnceBegun writes the refusal and reports true when the team has
// begun.
func (h *Handlers) refuseOnceBegun(w http.ResponseWriter, r *http.Request, teamID int64) bool {
	begun, err := play.TeamBegun(r.Context(), h.DB, teamID)
	if err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "loading team failed", err)
		return true
	}
	if begun {
		httpx.JSON(w, http.StatusConflict, map[string]string{
			"error": "names and the team picture are fixed once your team has begun",
			"code":  CodeTeamStarted,
		})
	}
	return begun
}

// teamAvatarURL is where the team's picture is served, or "" without one.
func teamAvatarURL(tc teamContext) string {
	if tc.AvatarKey == "" {
		return ""
	}
	return play.TeamAvatarURL(tc.TeamID, tc.AvatarKey)
}

// SetMyTeamAvatar stores a picture for the calling player's team: a
// multipart `file`, read and normalised by imageutil.ReadUpload as every
// picture upload is.
func (h *Handlers) SetMyTeamAvatar(w http.ResponseWriter, r *http.Request) {
	slot, _ := auth.SlotFromContext(r.Context())
	if h.refuseOnceBegun(w, r, slot.TeamID) {
		return
	}
	data, mime, ok := imageutil.ReadUpload(w, r, imageutil.DefaultMaxDim)
	if !ok {
		return
	}
	if err := h.Storage.PutTeamAvatar(r.Context(), slot.TeamID, data, mime); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "saving the picture failed", err)
		return
	}
	h.Hub.Publish(ws.EventTopic(slot.EventID), "changed", nil)
	httpx.JSON(w, http.StatusOK, map[string]string{"url": play.TeamAvatarURLOf(r.Context(), h.DB, slot.TeamID)})
}

// DeleteMyTeamAvatar removes the calling player's team picture.
func (h *Handlers) DeleteMyTeamAvatar(w http.ResponseWriter, r *http.Request) {
	slot, _ := auth.SlotFromContext(r.Context())
	if h.refuseOnceBegun(w, r, slot.TeamID) {
		return
	}
	if err := h.Storage.DeleteTeamAvatar(r.Context(), slot.TeamID); err != nil {
		httpx.ServerErr(w, http.StatusInternalServerError, "removing the picture failed", err)
		return
	}
	h.Hub.Publish(ws.EventTopic(slot.EventID), "changed", nil)
	w.WriteHeader(http.StatusNoContent)
}
