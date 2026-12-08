// Package tracks draws an event's teams on a map from their phones'
// pings: a trail per team, and per group of a team split up (a split
// step), for race control and the live board alike.
//
// Each ping remembers the group its phone was walking as it was taken
// (location_pings.groups: the Tag of play.Engine.WalkingGroup), so a
// group's trail is the walk of whoever walked it while it was out — its
// own players, or others for players gone — nothing from before the
// split, and stays apart after the groups meet again. A ping in no group
// is the team's.
package tracks

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/klahr/zonventure/internal/graph"
	"github.com/klahr/zonventure/internal/graph/session"
	"github.com/klahr/zonventure/internal/icscal"
	"github.com/klahr/zonventure/internal/play"
)

type Point struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	ServerTS string  `json:"server_ts"`
}

type Track struct {
	TeamID    int64   `json:"team_id"`
	TeamName  string  `json:"team_name"`
	AvatarURL string  `json:"avatar_url,omitempty"`
	Points    []Point `json:"points"`
	// Group and GroupLabel are set on the trail of one group of a team
	// split up: its key (its path's port) and its name.
	Group      string `json:"group,omitempty"`
	GroupLabel string `json:"group_label,omitempty"`
	// Past says no one is on the trail now: a group that has met the
	// others again, the team's own while it is split up, or a stretch of
	// a trail left and taken up again later — a team or a group has a
	// trail per stretch, the newest last, and only it may be without
	// Past. Draw its line, but no marker at its end.
	Past bool `json:"past,omitempty"`
}

// Group is one group of a team split up now: its key, its name, its
// step and the players in it, and At its latest ping — whoever walked
// it — if any was taken in it.
type Group struct {
	Key, Label, Node string
	Members          []int64
	At               *Point
}

// fork is a group as a ping names it (play.GroupTag): the split and the
// path it took.
type fork struct{ Split, Port string }

// awayAfter is how long a phone may stay silent before its player counts
// as away, as the engine counts it.
const awayAfter = play.AwayAfter

// team is a team's graph state, as tracks read it.
type team struct {
	graphID int64
	split   string
	// raw are the stored groups as stored, and strands those of them the
	// engine plays (play.StoredGroups), as Query reads them.
	raw     []byte
	strands []session.Strand
	// since bounds the pings of the team's groups this time out, as
	// server_ts: when the team came to its split. A group's pings of an
	// earlier walk of the split, or the team's before it, are older. ""
	// for a team together, or where not known.
	since string
}

func teams(ctx context.Context, db *sql.DB, eventID int64) (map[int64]team, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT team_id, graph_id, COALESCE(split, ''), strands, node_entered_at FROM team_graph_state WHERE event_id = $1`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]team{}
	for rows.Next() {
		var (
			id int64
			st Stored
		)
		if err := rows.Scan(&id, &st.GraphID, &st.Split, &st.Strands, &st.Entered); err != nil {
			return nil, err
		}
		out[id] = st.team()
	}
	return out, rows.Err()
}

// Stored is a team's graph state as team_graph_state has it: the graph
// it plays, its split and groups, and when it came to its step.
type Stored struct {
	GraphID int64
	Split   string
	Strands []byte
	Entered sql.NullTime
}

func (st Stored) team() team {
	t := team{graphID: st.GraphID, split: st.Split, raw: st.Strands}
	if t.split != "" && st.Entered.Valid {
		// Split, the team's own clock is when it came to the split.
		t.since = st.Entered.Time.UTC().Format(time.DateTime)
	}
	return t
}

// Groups are the groups of each of the teams that is split up now, by
// team, from their stored state as the caller read it, named from the
// graphs in e's cache.
func Groups(ctx context.Context, e *play.Engine, stored map[int64]Stored) (map[int64][]Group, error) {
	ts := make(map[int64]team, len(stored))
	for id, st := range stored {
		ts[id] = st.team()
	}
	return groups(ctx, e, ts)
}

func groups(ctx context.Context, e *play.Engine, ts map[int64]team) (map[int64][]Group, error) {
	out := map[int64][]Group{}
	var (
		teamIDs     []int64
		tags, since []string
	)
	// Where each team's group, by its tag, is in out.
	type at struct {
		team int64
		tag  string
	}
	index := map[at]int{}
	for id, t := range ts {
		if t.split == "" {
			continue
		}
		// A team whose graph can't be read is shown whole, as Query draws
		// it, rather than failing every other team's place with it; so is
		// one whose groups no longer fit it, dealt afresh on its next view.
		splits, err := e.Splits(ctx, t.graphID)
		if err != nil {
			continue
		}
		g := splits.Graph()
		for _, st := range play.StoredGroups(splits, t.split, t.raw) {
			tag := play.GroupTag(t.split, st.Port)
			index[at{id, tag}] = len(out[id])
			out[id] = append(out[id], Group{Key: st.Port, Label: session.GroupLabel(g, "", t.split, st.Port), Node: st.Current, Members: st.Members})
			teamIDs, tags = append(teamIDs, id), append(tags, tag)
			since = append(since, t.since)
		}
	}
	if len(tags) == 0 {
		return out, nil
	}
	// Each group's latest ping by its tag this time out (team.since),
	// read off idx_pings_team_ts newest first: a group no one has pinged
	// in yet has no place — none from an earlier walk of the split, nor
	// the team's.
	rows, err := e.DB.QueryContext(ctx, `
		SELECT q.team, q.tag, p.lat, p.lng, p.server_ts
		FROM unnest($1::bigint[], $2::text[], $3::text[]) AS q(team, tag, since)
		JOIN LATERAL (
			SELECT lat, lng, server_ts FROM location_pings
			WHERE team_id = q.team AND server_ts >= q.since AND groups && ARRAY[q.tag]
			ORDER BY server_ts DESC
			LIMIT 1
		) p ON true`, teamIDs, tags, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id  int64
			tag string
			p   Point
		)
		if err := rows.Scan(&id, &tag, &p.Lat, &p.Lng, &p.ServerTS); err != nil {
			return nil, err
		}
		if i, ok := index[at{id, tag}]; ok {
			out[id][i].At = &p
		}
	}
	return out, rows.Err()
}

// Query builds the event's trails: per team, its own from the pings in
// no group, then one per group its pings were in — each cut in two where
// it was left and taken up again (cut), so the team's walk before a split
// and after the join, or a group's in one round and the next, are two
// trails rather than one line across the map.
func Query(ctx context.Context, e *play.Engine, eventID int64) ([]Track, error) {
	db := e.DB
	ts, err := teams(ctx, db, eventID)
	if err != nil {
		return nil, err
	}
	// Smooth each line by collapsing pings into time buckets and emitting
	// one centroid per bucket. Buckets are 10s wide, widened in 10s steps
	// once the event's ping history spans more than 20 minutes so a track
	// never exceeds ~120 points: this is resent on every push, and full
	// 10s resolution over a multi-hour event made it megabytes. server_ts
	// is a UTC 'YYYY-MM-DD HH24:MI:SS' string from now_text(), and the
	// bucket start goes back out in that format. The centroid is an
	// inverse-variance weighted mean: pings with smaller `accuracy` (in
	// metres) dominate, with a 1m floor to bound the weight and a 50m
	// fallback when accuracy is null. The newest ping's id orders buckets
	// of one time. A ping names one group (Tag); one stored naming
	// more counts for the first. Read as groups[1], not unnested, the
	// planner sizes the aggregate right; the span reads idx_pings_run_ts'
	// two ends, and the teams are joined once bucketed — hours of pings
	// stay a scan and a hash aggregate, well under JIT's thresholds. Only
	// the last 24 hours of pings are read, a range of
	// idx_pings_event_ts, so a long-open event costs what a day of it does.
	rows, err := db.QueryContext(ctx, trailsSQL, eventID)
	if err != nil {
		return nil, err
	}
	type teamLines struct {
		id     int64
		name   string
		avatar string
		lines  []*line
		byTag  map[string]*line
	}
	var (
		all   []*teamLines
		width float64
	)
	for rows.Next() {
		var (
			id        int64
			name, lin string
			avatarKey string
			b         bucket
		)
		if err := rows.Scan(&id, &name, &avatarKey, &lin, &b.Lat, &b.Lng, &b.ServerTS, &b.id, &b.weight, &width); err != nil {
			rows.Close()
			return nil, err
		}
		if len(all) == 0 || all[len(all)-1].id != id {
			all = append(all, &teamLines{id: id, name: name, avatar: avatarKey, byTag: map[string]*line{}})
		}
		tl := all[len(all)-1]
		// A tag not read is the team's.
		var l line
		if split, port, ok := play.ParseGroupTag(lin); ok {
			l.group, l.tag = &fork{split, port}, lin
		}
		at := tl.byTag[l.tag]
		if at == nil {
			at = &l
			tl.byTag[l.tag] = at
			tl.lines = append(tl.lines, at)
		}
		at.pts = append(at.pts, b)
	}
	// A read cut short is an error, not fewer trails.
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}

	var out []Track
	for _, tl := range all {
		t, known := ts[tl.id]
		// The team's graph, to name its groups' trails: read only for a
		// team with one.
		var g *graph.Graph
		graphOf := func() *graph.Graph {
			if g == nil && known {
				g, _ = e.Graph(ctx, t.graphID)
			}
			return g
		}
		for _, l := range tl.lines {
			l.merge()
		}
		if known && t.split != "" {
			// The groups as the engine plays them: none that no longer fit
			// the graph — the team's pings meanwhile (play.WalkingGroup) —
			// so no group of them is drawn live.
			t.strands = nil
			if splits, err := e.Splits(ctx, t.graphID); err == nil {
				t.strands = play.StoredGroups(splits, t.split, t.raw)
			}
		}
		for _, pc := range cut(tl.lines, t, known, time.Duration(width)*time.Second) {
			tr := Track{TeamID: tl.id, TeamName: tl.name, Points: make([]Point, len(pc.pts)), Past: pc.past}
			if tl.avatar != "" {
				tr.AvatarURL = play.TeamAvatarURL(tl.id, tl.avatar)
			}
			for i, b := range pc.pts {
				tr.Points[i] = b.Point
			}
			if pc.group != nil {
				tr.Group, tr.GroupLabel = pc.group.Port, pc.group.Port
				if g := graphOf(); g != nil {
					tr.GroupLabel = session.GroupLabel(g, "", pc.group.Split, pc.group.Port)
				}
			}
			out = append(out, tr)
		}
	}
	if out == nil {
		out = []Track{}
	}
	return out, nil
}

// trailsSQL reads only the pings of the 24 hours before the event's
// newest: a self-guided event open for months would otherwise aggregate
// its whole history on every rebuild, and its ~120 points would each
// stand for hours. A timed event's whole walk fits.
const trailsSQL = `
		WITH hi AS (
		  SELECT MAX(server_ts) AS hi FROM location_pings WHERE event_id = $1
		), lo AS (
		  SELECT to_char(hi.hi::timestamp - make_interval(hours => 24), 'YYYY-MM-DD HH24:MI:SS') AS since FROM hi
		), span AS (
		  SELECT GREATEST(10, CEIL(EXTRACT(EPOCH FROM
		           (SELECT hi FROM hi)::timestamp -
		           (SELECT MIN(server_ts) FROM location_pings WHERE event_id = $1 AND server_ts >= (SELECT since FROM lo))::timestamp) / 1200) * 10)::float8 AS w
		), pts AS (
		  SELECT p.team_id, COALESCE(p.groups[1], '') AS lin, p.lat, p.lng, p.id,
		         FLOOR(date_part('epoch', p.server_ts::timestamp) / s.w) AS k,
		         1 / power(GREATEST(COALESCE(p.accuracy, 50), 1), 2) AS wt
		  FROM location_pings p CROSS JOIN span s
		  WHERE p.event_id = $1 AND p.server_ts >= (SELECT since FROM lo)
		), buckets AS (
		  SELECT team_id, lin, k, SUM(lat * wt) / SUM(wt) AS lat, SUM(lng * wt) / SUM(wt) AS lng, MAX(id) AS id, SUM(wt) AS wt
		  FROM pts
		  GROUP BY team_id, lin, k
		)
		SELECT b.team_id, t.name, CASE WHEN t.avatar_mime_type IS NOT NULL THEN t.avatar_key ELSE '' END, b.lin, b.lat, b.lng,
		       to_char(to_timestamp(b.k * s.w) AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS') AS server_ts,
		       b.id, b.wt, s.w
		FROM buckets b JOIN teams t ON t.id = b.team_id CROSS JOIN span s
		ORDER BY b.team_id, b.lin, b.k
	`

// bucket is a trail's point: its pings' centroid over one time bucket,
// and the newest one's id.
type bucket struct {
	Point
	id int64
	// weight is its pings' accuracy weights summed, as the centroid took
	// them.
	weight float64
}

// newer reports whether a was walked after b: a later bucket, or of one
// time, a later ping.
func (a bucket) newer(b bucket) bool {
	return a.ServerTS > b.ServerTS || a.ServerTS == b.ServerTS && a.id > b.id
}

// line is all of a team's pings in one group, by time — or in none, the
// team's own, its group nil.
type line struct {
	group *fork
	tag   string
	pts   []bucket
}

// merge orders the line's points by time, one per bucket.
func (l *line) merge() {
	slices.SortStableFunc(l.pts, func(a, b bucket) int { return strings.Compare(a.ServerTS, b.ServerTS) })
	out := l.pts[:0]
	for _, b := range l.pts {
		if n := len(out); n > 0 && out[n-1].ServerTS == b.ServerTS {
			// One centroid of both, as the SQL weighs a bucket's pings.
			p := &out[n-1]
			w := p.weight + b.weight
			if w > 0 {
				p.Lat, p.Lng = (p.Lat*p.weight+b.Lat*b.weight)/w, (p.Lng*p.weight+b.Lng*b.weight)/w
			}
			p.id, p.weight = max(p.id, b.id), w
			continue
		}
		out = append(out, b)
	}
	l.pts = out
}

func (l *line) last() bucket { return l.pts[len(l.pts)-1] }

// piece is one trail drawn: a stretch of a line.
type piece struct {
	*line
	pts  []bucket
	past bool
}

// cut draws a team's lines as trails. A line is cut where its walk was
// left for another's and taken up again: a group's where a point of the
// team's own — before the split or after the join — falls between two of
// its own, and the team's where a group's does. The team's line taken up after
// a join starts where the groups were last; a group's taken up again,
// for a second round, is another trail.
//
// A team split up has its own pings this time out (team.since) from a
// phone in no group — one joining late, as the server was updated, or
// one whose group could not be read: they are not the team taken up
// again, so they cut no group's trail, nor make a group's walk one of a
// round before.
//
// Only the newest trail of a line anyone is on now has no past: a group
// out now whose trail is of this round (fresh); the team's while it is
// together — ending at its newest ping, a group's at the join until a
// phone pings for the team — and, split up, while no group has set off
// (session.SetOff), no group has walked since the split, or a phone in
// none (one joining late) still pings for it. A team not known keeps its every line.
func cut(lines []*line, t team, known bool, width time.Duration) []piece {
	// stray: a point of the team's own taken while it is split up now, by
	// a phone in no group.
	stray := func(l *line, p bucket) bool {
		return known && l.group == nil && t.split != "" && t.since != "" && p.ServerTS >= t.since
	}
	byTag := map[string]*line{}
	var groups []*line
	for _, l := range lines {
		byTag[l.tag] = l
		if l.group != nil {
			groups = append(groups, l)
		}
	}
	team := byTag[""]
	segs := map[*line][][]bucket{}
	for _, l := range lines {
		// The lines whose walk parts l's: every group's, of the team's;
		// the team's, of a group's.
		parting := groups
		if l.group != nil {
			parting = nil
			if team != nil {
				parting = []*line{team}
			}
		}
		var others []string
		for _, o := range parting {
			for _, p := range o.pts {
				if !stray(o, p) {
					others = append(others, p.ServerTS)
				}
			}
		}
		slices.Sort(others)
		var cur []bucket
		for i, p := range l.pts {
			if i > 0 && between(others, l.pts[i-1].ServerTS, p.ServerTS) {
				segs[l] = append(segs[l], cur)
				cur = nil
			}
			cur = append(cur, p)
		}
		segs[l] = append(segs[l], cur)
	}
	// begun is where the newest trail of l starts — of the team's, the
	// newest not of strays; "" if it has none.
	begun := func(l *line) string {
		s := segs[l]
		for k := len(s) - 1; k >= 0; k-- {
			if !stray(l, s[k][0]) {
				return s[k][0].ServerTS
			}
		}
		return ""
	}
	// fresh: group l's newest trail was walked since the team's was taken
	// up last — this round's, not one before.
	fresh := func(l *line) bool {
		return team == nil || l.last().ServerTS >= begun(team)
	}

	live := map[*line]bool{}
	// together: the team is together now, and its groups may have met.
	together := false
	switch {
	case !known:
		for _, l := range lines {
			live[l] = true
		}
	case t.split == "":
		live[team] = true
		together = true
	default:
		var out []*line
		for _, st := range t.strands {
			if l := byTag[play.GroupTag(t.split, st.Port)]; l != nil && fresh(l) {
				live[l] = true
				out = append(out, l)
			}
		}
		if team != nil {
			live[team] = !session.SetOff(t.split, t.strands) || len(out) == 0 || stillWalked(team, out, begun, width)
		}
	}
	delete(live, nil)

	// Joins: the team's line taken up after its groups have met starts
	// where they were last.
	if team != nil {
		s := segs[team]
		for k := range s {
			lower := ""
			if k > 0 {
				lower = s[k-1][len(s[k-1])-1].ServerTS
			}
			if stray(team, s[k][0]) {
				continue // the groups are out still
			}
			from, to := s[k][0].ServerTS, s[k][len(s[k])-1].ServerTS
			var at *bucket
			met := true
			for _, o := range groups {
				in := false
				for i, p := range o.pts {
					if p.ServerTS > lower && s[k][0].newer(p) {
						in = true
						if at == nil || p.newer(*at) {
							at = &o.pts[i]
						}
					}
				}
				if in && slices.ContainsFunc(o.pts, func(p bucket) bool { return p.ServerTS > from && p.ServerTS < to }) {
					met = false // still out: a phone in no group, not a join
				}
			}
			if at != nil && met {
				s[k] = append([]bucket{*at}, s[k]...)
			}
		}
	}

	var out []piece
	for _, l := range lines {
		for k, s := range segs[l] {
			out = append(out, piece{line: l, pts: s, past: !live[l] || k < len(segs[l])-1})
		}
	}
	// Met again: the team is where any of its groups' phones pinged
	// last, until one of its own pings.
	if together {
		var at *bucket
		for _, o := range groups {
			if at == nil || o.last().newer(*at) {
				p := o.last()
				at = &p
			}
		}
		if at != nil && (team == nil || at.newer(team.last())) {
			for i := range out {
				if out[i].line == team {
					out[i].past = true
				}
			}
			out = append(out, piece{line: &line{}, pts: []bucket{*at}})
		}
	}
	return out
}

// between reports whether a sorted list has a time after a, before b.
func between(sorted []string, a, b string) bool {
	i := sort.Search(len(sorted), func(i int) bool { return sorted[i] > a })
	return i < len(sorted) && sorted[i] < b
}

// stillWalked reports whether the team's own line is walked while its
// groups are out: a phone in no group — one joining late — pinged after
// the first group set off, and lately, as its groups have.
func stillWalked(own *line, groups []*line, begun func(*line) string, width time.Duration) bool {
	first, newest := begun(groups[0]), groups[0].last().ServerTS
	for _, l := range groups {
		first = min(first, begun(l))
		newest = max(newest, l.last().ServerTS)
	}
	last := own.last().ServerTS
	if last <= first {
		return false
	}
	a, ok1 := icscal.ParseTimestamp(last)
	b, ok2 := icscal.ParseTimestamp(newest)
	return ok1 && ok2 && b.Sub(a) <= max(awayAfter, 2*width)
}
