package player

import (
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// playLimiter applies in-process rate limits to the slot-authenticated
// endpoints. Two buckets, both keyed by slot id:
//
//   - Answer: rolling window. Up to AnswerBurst attempts in
//     AnswerWindow. Crucial because puzzle answers are short ("hi",
//     "blue") and trivially brute-forceable; without a rate cap a
//     scripted attacker could enumerate the accept list in seconds.
//     A dev ticket's slot gets DevAnswerBurst: its author walks and
//     taps fast while testing, and the ticket is not public.
//
//   - Location: throttled. At most one ping per LocationMinInterval.
//     Real clients post every 15 seconds; anything faster than 5s is
//     either clock skew or a misbehaving page.
//
// State is per-process and resets on restart — fine for a single
// instance. Bounded growth: every call may trigger a sweep (at most
// once per limiterSweepInterval) that drops the entries whose newest hit
// has left its window, so slots from past events and IPs that stopped
// calling don't stay behind for the life of the process.
type playLimiter struct {
	// lastSweep is when sweep last ran, in Unix nanoseconds.
	lastSweep atomic.Int64

	answers   sync.Map // key: slotID → []time.Time (recent attempts, oldest first)
	answersMu sync.Mutex
	locations sync.Map // key: slotID → time.Time (last ping)
	// magic-link exchange is keyed by IP — there's no slot yet at
	// the point of validation, that's the whole point. Same
	// rolling-window shape as Answer; protects the audit log + DB
	// lookup from a script pummeling /play?t=<random>.
	magic   sync.Map // key: IP bucket (see ipBucket) → []time.Time
	magicMu sync.Mutex
	// Voucher misses. Codes are short (VoucherCodeLen characters, ~31
	// bits) so that they can be typed off a card; what keeps them from
	// being enumerated is a cap on failed lookups, both per network
	// (voucherMisses) and across the whole process (voucherMissAll) so
	// a botnet or a proxy pool can't sidestep the per-IP bucket.
	voucherMu      sync.Mutex
	voucherMisses  map[string][]time.Time // key: IP bucket → recent misses
	voucherMissAll []time.Time            // every recent miss, oldest first
}

const (
	AnswerBurst         = 6
	DevAnswerBurst      = 30
	AnswerWindow        = time.Minute
	LocationMinInterval = 5 * time.Second
	// MagicLinkBurst caps unique magic-link exchanges from one IP.
	// Legitimate users open a link once or twice; a brute-force
	// script burns the budget in seconds. Window is generous so a
	// shared NAT (school, café) doesn't lock the whole subnet out
	// after a few legitimate plays.
	MagicLinkBurst  = 20
	MagicLinkWindow = time.Minute
	// VoucherMissBurst caps wrong voucher codes from one network (an
	// IPv4 address or an IPv6 /64) per VoucherMissWindow. A player with
	// a typo needs two or three tries, not a dozen.
	VoucherMissBurst = 10
	// VoucherMissGlobalBurst caps wrong voucher codes from everyone
	// together per VoucherMissWindow. With ~10k live codes in a 36^6
	// space a guess hits about once in 220,000; at this cap an attacker
	// with any number of addresses needs years per stolen code. When it
	// trips, typed codes pause for everyone until misses age out; the
	// emailed magic links (/play?t=) are unaffected.
	VoucherMissGlobalBurst = 300
	VoucherMissWindow      = time.Hour
)

// limiterSweepInterval is how often maybeSweep walks the maps.
const limiterSweepInterval = time.Minute

// maybeSweep runs sweep when the last one is more than
// limiterSweepInterval ago. Whichever call wins the swap does the work;
// the rest go on without waiting.
func (l *playLimiter) maybeSweep(now time.Time) {
	last := l.lastSweep.Load()
	if now.UnixNano()-last < int64(limiterSweepInterval) {
		return
	}
	if !l.lastSweep.CompareAndSwap(last, now.UnixNano()) {
		return
	}
	l.sweep(now)
}

// sweep drops every entry whose newest hit is outside its window: such an
// entry limits nothing, and a missing one behaves the same.
func (l *playLimiter) sweep(now time.Time) {
	l.answersMu.Lock()
	// DevAnswerBurst and AnswerBurst share AnswerWindow.
	answerCutoff := now.Add(-AnswerWindow)
	l.answers.Range(func(k, v any) bool {
		hits := v.([]time.Time)
		if len(hits) == 0 || !hits[len(hits)-1].After(answerCutoff) {
			l.answers.Delete(k)
		}
		return true
	})
	l.answersMu.Unlock()

	locCutoff := now.Add(-LocationMinInterval)
	l.locations.Range(func(k, v any) bool {
		if !v.(time.Time).After(locCutoff) {
			// CompareAndDelete: a ping stored since the Range read v stays.
			l.locations.CompareAndDelete(k, v)
		}
		return true
	})

	l.magicMu.Lock()
	magicCutoff := now.Add(-MagicLinkWindow)
	l.magic.Range(func(k, v any) bool {
		hits := v.([]time.Time)
		if len(hits) == 0 || !hits[len(hits)-1].After(magicCutoff) {
			l.magic.Delete(k)
		}
		return true
	})
	l.magicMu.Unlock()

	l.voucherMu.Lock()
	voucherCutoff := now.Add(-VoucherMissWindow)
	for k, v := range l.voucherMisses {
		if len(v) == 0 || !v[len(v)-1].After(voucherCutoff) {
			delete(l.voucherMisses, k)
		}
	}
	l.voucherMissAll = pruneSince(l.voucherMissAll, voucherCutoff)
	l.voucherMu.Unlock()
}

// ipBucket is the key IP-based limiters count under: an IPv4 address
// as-is, an IPv6 address by its /64 — one subscriber is routinely given
// a whole /64, so keying on the full address would hand an attacker 2^64
// fresh buckets.
func ipBucket(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	p, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

// pruneSince drops the entries at or before cutoff from an oldest-first
// list, in place.
func pruneSince(hits []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(hits) && !hits[i].After(cutoff) {
		i++
	}
	return hits[i:]
}

// VoucherGuessAllowed reports whether a voucher lookup from ip may go
// ahead: false (with how long to wait) once the network or everyone
// together has used up the miss budget. Only misses count (RecordVoucherMiss),
// so players entering real codes never use it up.
func (l *playLimiter) VoucherGuessAllowed(ip string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	now := time.Now()
	l.maybeSweep(now)
	cutoff := now.Add(-VoucherMissWindow)
	key := ipBucket(ip)

	l.voucherMu.Lock()
	defer l.voucherMu.Unlock()

	l.voucherMissAll = pruneSince(l.voucherMissAll, cutoff)
	if n := len(l.voucherMissAll); n >= VoucherMissGlobalBurst {
		return false, retryAfter(l.voucherMissAll[n-VoucherMissGlobalBurst], now)
	}
	if key == "" {
		return true, 0
	}
	hits := pruneSince(l.voucherMisses[key], cutoff)
	if len(hits) == 0 {
		delete(l.voucherMisses, key)
		return true, 0
	}
	l.voucherMisses[key] = hits
	if n := len(hits); n >= VoucherMissBurst {
		return false, retryAfter(hits[n-VoucherMissBurst], now)
	}
	return true, 0
}

// RecordVoucherMiss counts a voucher lookup from ip that matched no code.
func (l *playLimiter) RecordVoucherMiss(ip string) {
	if l == nil {
		return
	}
	now := time.Now()
	cutoff := now.Add(-VoucherMissWindow)
	key := ipBucket(ip)

	l.voucherMu.Lock()
	defer l.voucherMu.Unlock()

	l.voucherMissAll = append(pruneSince(l.voucherMissAll, cutoff), now)
	if key == "" {
		return
	}
	if l.voucherMisses == nil {
		l.voucherMisses = map[string][]time.Time{}
	}
	l.voucherMisses[key] = append(pruneSince(l.voucherMisses[key], cutoff), now)
	// Bound the map: a proxy pool leaves one entry per address behind.
	if len(l.voucherMisses) > 4*VoucherMissGlobalBurst {
		for k, v := range l.voucherMisses {
			if len(pruneSince(v, cutoff)) == 0 {
				delete(l.voucherMisses, k)
			}
		}
	}
}

// retryAfter is how long until the miss at oldest leaves the window.
func retryAfter(oldest, now time.Time) time.Duration {
	retry := VoucherMissWindow - now.Sub(oldest)
	if retry < time.Second {
		retry = time.Second
	}
	return retry.Round(time.Second)
}

// AllowAnswer returns (ok, retryAfter). ok=false means the slot has
// exhausted AnswerBurst (DevAnswerBurst for a dev ticket) attempts in
// AnswerWindow and must wait retryAfter before its next attempt.
func (l *playLimiter) AllowAnswer(slotID int64, dev bool) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	now := time.Now()
	l.maybeSweep(now)

	l.answersMu.Lock()
	defer l.answersMu.Unlock()

	var hits []time.Time
	if v, ok := l.answers.Load(slotID); ok {
		hits = v.([]time.Time)
	}
	cutoff := now.Add(-AnswerWindow)
	// Drop expired hits in-place (cheap; lists are tiny).
	pruned := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}
	burst := AnswerBurst
	if dev {
		burst = DevAnswerBurst
	}
	if len(pruned) >= burst {
		// Lockout until the oldest hit ages out of the window.
		oldest := pruned[0]
		retry := AnswerWindow - now.Sub(oldest)
		if retry < time.Second {
			retry = time.Second
		}
		l.answers.Store(slotID, pruned)
		return false, retry.Round(time.Second)
	}
	pruned = append(pruned, now)
	l.answers.Store(slotID, pruned)
	return true, 0
}

// AllowMagicLink rate-limits /play?t=<token> exchanges by IP (an IPv6
// address counts by its /64, see ipBucket). Same
// rolling-window shape as AllowAnswer but keyed by client IP since
// the magic-link exchange runs before any slot session exists. The
// 144-bit tokens are cryptographically infeasible to brute-force,
// but the gate stops a misbehaving client (or an attacker probing)
// from burning the audit log + DB lookup on every miss.
func (l *playLimiter) AllowMagicLink(ip string) (bool, time.Duration) {
	if l == nil || ip == "" {
		return true, 0
	}
	ip = ipBucket(ip)
	now := time.Now()
	l.maybeSweep(now)

	l.magicMu.Lock()
	defer l.magicMu.Unlock()

	var hits []time.Time
	if v, ok := l.magic.Load(ip); ok {
		hits = v.([]time.Time)
	}
	cutoff := now.Add(-MagicLinkWindow)
	pruned := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}
	if len(pruned) >= MagicLinkBurst {
		oldest := pruned[0]
		retry := MagicLinkWindow - now.Sub(oldest)
		if retry < time.Second {
			retry = time.Second
		}
		l.magic.Store(ip, pruned)
		return false, retry.Round(time.Second)
	}
	pruned = append(pruned, now)
	l.magic.Store(ip, pruned)
	return true, 0
}

// AllowLocation reports whether the slot may post a fresh location
// ping. Returns retryAfter when not allowed, rounded up to the next
// whole second.
func (l *playLimiter) AllowLocation(slotID int64) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	now := time.Now()
	l.maybeSweep(now)
	v, ok := l.locations.Load(slotID)
	if !ok {
		l.locations.Store(slotID, now)
		return true, 0
	}
	last := v.(time.Time)
	gap := now.Sub(last)
	if gap < LocationMinInterval {
		retry := LocationMinInterval - gap
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry.Round(time.Second)
	}
	l.locations.Store(slotID, now)
	return true, 0
}
