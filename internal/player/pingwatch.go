package player

import (
	"sync"
	"time"
)

// pingQuietMax is the longest a pinging team's phones go without being
// told to read their view again, though no fix changed its place: a
// teammate's phone falling silent (a phone counts while heard within the
// last minute) shows only on a read.
const pingQuietMax = 15 * time.Second

// pingStale is how long a phone may go without a fix and its next one
// still count as the same place: past it, the phone has dropped out of
// the team's players and comes back with its fix.
const pingStale = 45 * time.Second

// pingWatchKeep is how long a silent slot or team is remembered.
const pingWatchKeep = 10 * time.Minute

// pingWatch remembers, per phone and per team, the place of the last fix
// (play.Engine.PingPlace), so a fix that shows the team nothing new
// wakes no phone. The zero value is ready.
type pingWatch struct {
	mu    sync.Mutex
	slots map[int64]pingSeen
	teams map[int64]pingSeen
	swept time.Time
}

type pingSeen struct {
	place string
	// at is when the slot's fix came, or when the team's phones were
	// last told to read.
	at time.Time
}

// changed records the slot's fix at place and reports whether the team's
// phones should read their view again: the phone's place changed, the
// team's latest fix (its position) moved to another place, the phone
// comes back from silence, or the team has not been told for a while.
func (w *pingWatch) changed(slotID, teamID int64, place string, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.slots == nil {
		w.slots, w.teams = map[int64]pingSeen{}, map[int64]pingSeen{}
	}
	if now.Sub(w.swept) > time.Minute {
		w.swept = now
		for id, s := range w.slots {
			if now.Sub(s.at) > pingWatchKeep {
				delete(w.slots, id)
			}
		}
		for id, s := range w.teams {
			if now.Sub(s.at) > pingWatchKeep {
				delete(w.teams, id)
			}
		}
	}
	slot, slotSeen := w.slots[slotID]
	team, teamSeen := w.teams[teamID]
	w.slots[slotID] = pingSeen{place: place, at: now}
	tell := !slotSeen || slot.place != place || now.Sub(slot.at) > pingStale ||
		!teamSeen || team.place != place || now.Sub(team.at) >= pingQuietMax
	if tell {
		team.at = now
	}
	team.place = place
	w.teams[teamID] = team
	return tell
}

// forget drops the slot, so its next fix is news.
func (w *pingWatch) forget(slotID int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.slots, slotID)
}
