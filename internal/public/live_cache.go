package public

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/klahr/zonventure/internal/ws"
)

// liveSnapshotAge bounds how old a shared live snapshot may be even when
// the event topic has been quiet: the board's clock runs from the
// snapshot's server_now, and a second's lag doesn't show.
const liveSnapshotAge = time.Second

// liveCache shares the board's snapshot between every socket watching
// the same live token. Each viewer used to rebuild it for itself on every
// wake-up, so N screens cost N times buildLive's queries; now the first to
// ask builds it and the rest, asking meanwhile or soon after, get the same
// encoded frame. The zero value is ready to use.
type liveCache struct {
	mu sync.Mutex
	m  map[string]*liveEntry
}

type liveEntry struct {
	started time.Time
	done    chan struct{}
	frame   []byte
	showMap bool
	status  int
}

// liveKept bounds the cache: past it, entries older than a minute go when
// the next one is built.
const liveKept = 256

// liveFrame returns the encoded "snapshot" frame for token, and whether the
// event shows its map, from a build started after the event topic's last
// publish, liveSnapshotAge ago and since. Concurrent callers share one
// build. status is buildLive's; a failed build is not kept.
//
// A viewer that has just connected passes its connect time as since: the
// hub only records publishes while someone listens, and some changes (an
// adventure's look) publish nothing, so a frame built before it connected
// may miss what changed while no board was open.
func (h *Handlers) liveFrame(ctx context.Context, token string, eventID int64, since time.Time) (frame []byte, showMap bool, status int) {
	fresh := h.Hub.LastPublish(ws.EventTopic(eventID))
	if floor := time.Now().Add(-liveSnapshotAge); floor.After(fresh) {
		fresh = floor
	}
	if since.After(fresh) {
		fresh = since
	}
	c := &h.live
	c.mu.Lock()
	if e := c.m[token]; e != nil && e.started.After(fresh) {
		c.mu.Unlock()
		select {
		case <-e.done:
			return e.frame, e.showMap, e.status
		case <-ctx.Done():
			return nil, false, http.StatusServiceUnavailable
		}
	}
	if c.m == nil {
		c.m = map[string]*liveEntry{}
	}
	now := time.Now()
	if len(c.m) >= liveKept {
		for k, e := range c.m {
			if now.Sub(e.started) > time.Minute {
				delete(c.m, k)
			}
		}
	}
	e := &liveEntry{started: now, done: make(chan struct{})}
	c.m[token] = e
	c.mu.Unlock()

	// Not this socket's context: other viewers wait on the build.
	snap, _, status, _ := h.buildLive(context.WithoutCancel(ctx), token)
	e.status = status
	if status == http.StatusOK {
		e.showMap = snap.ShowMap
		if f, err := ws.Frame("snapshot", snap); err == nil {
			e.frame = f
		} else {
			e.status = http.StatusInternalServerError
		}
	}
	close(e.done)
	if e.status != http.StatusOK {
		c.mu.Lock()
		if c.m[token] == e {
			delete(c.m, token)
		}
		c.mu.Unlock()
	}
	return e.frame, e.showMap, e.status
}
