package play

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/klahr/zonventure/internal/graph/session"
)

// PingPlace is what a fix at lat, lng can show the team: the zones of its
// graph the fix lies in, and its adventure's starting point. Two fixes
// with the same place show a team the same, unless walked: a condition
// asks how far the team walked, which any fix may change.
func (e *Engine) PingPlace(ctx context.Context, teamID int64, lat, lng float64) (place string, walked bool, err error) {
	var (
		graphID                    int64
		startLat, startLng, startR sql.NullFloat64
	)
	err = e.DB.QueryRowContext(ctx, `
		SELECT tgs.graph_id, adv.start_lat, adv.start_lng, adv.start_radius_m
		FROM team_graph_state tgs
		JOIN adventure_graphs g ON g.id = tgs.graph_id
		JOIN adventures adv ON adv.id = g.adventure_id
		WHERE tgs.team_id = $1`, teamID).Scan(&graphID, &startLat, &startLng, &startR)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNoGraph
	}
	if err != nil {
		return "", false, err
	}
	loaded, err := e.loadGraph(ctx, e.DB, graphID)
	if err != nil {
		return "", false, err
	}
	g := loaded.g
	if g.Stations {
		return "", false, nil
	}
	var b strings.Builder
	if z := session.NewStartPlace(nullFloat(startLat), nullFloat(startLng), nullFloat(startR), ""); z != nil && session.ZoneContains(*z, lat, lng) {
		b.WriteString(session.StartPlaceSlug)
	}
	for _, z := range g.Zones {
		if session.ZoneContains(z, lat, lng) {
			b.WriteByte(',')
			b.WriteString(z.Slug)
		}
	}
	return b.String(), loaded.walked, nil
}
