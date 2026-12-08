package player

import (
	"fmt"
	"testing"
	"time"
)

func TestIPBucket(t *testing.T) {
	cases := map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::/64",
		"fe80::1%eth0":         "fe80::/64",
		"not-an-ip":            "not-an-ip",
	}
	for in, want := range cases {
		if got := ipBucket(in); got != want {
			t.Errorf("ipBucket(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAllowMagicLinkBucketsIPv6By64(t *testing.T) {
	l := &playLimiter{}
	for i := 0; i < MagicLinkBurst; i++ {
		if ok, _ := l.AllowMagicLink(fmt.Sprintf("2001:db8::%x", i+1)); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if ok, _ := l.AllowMagicLink("2001:db8::ffff"); ok {
		t.Fatal("a fresh address in the same /64 got a fresh bucket")
	}
	if ok, _ := l.AllowMagicLink("2001:db8:0:1::1"); !ok {
		t.Fatal("another /64 was refused")
	}
}

func TestVoucherMissPerNetwork(t *testing.T) {
	l := &playLimiter{}
	for i := 0; i < VoucherMissBurst; i++ {
		if ok, _ := l.VoucherGuessAllowed("2001:db8::1"); !ok {
			t.Fatalf("guess %d refused", i+1)
		}
		l.RecordVoucherMiss(fmt.Sprintf("2001:db8::%x", i+1))
	}
	if ok, retry := l.VoucherGuessAllowed("2001:db8::abcd"); ok || retry <= 0 {
		t.Fatalf("guess past the network's miss budget allowed (retry %v)", retry)
	}
	if ok, _ := l.VoucherGuessAllowed("198.51.100.1"); !ok {
		t.Fatal("another network was refused")
	}
}

func TestVoucherMissGlobal(t *testing.T) {
	l := &playLimiter{}
	for i := 0; i < VoucherMissGlobalBurst; i++ {
		ip := fmt.Sprintf("10.%d.%d.1", i/256, i%256)
		if ok, _ := l.VoucherGuessAllowed(ip); !ok {
			t.Fatalf("guess %d refused", i+1)
		}
		l.RecordVoucherMiss(ip)
	}
	if ok, retry := l.VoucherGuessAllowed("192.0.2.99"); ok || retry <= 0 {
		t.Fatalf("guess past the global miss budget allowed (retry %v)", retry)
	}
	if len(l.voucherMisses) > VoucherMissGlobalBurst {
		t.Fatalf("per-network map holds %d entries", len(l.voucherMisses))
	}
}

func TestAllowAnswerDevBurst(t *testing.T) {
	l := &playLimiter{}
	for i := 0; i < AnswerBurst; i++ {
		if ok, _ := l.AllowAnswer(1, false); !ok {
			t.Fatalf("player attempt %d refused", i+1)
		}
	}
	if ok, retry := l.AllowAnswer(1, false); ok || retry <= 0 {
		t.Fatalf("player attempt %d allowed (retry %v)", AnswerBurst+1, retry)
	}
	for i := 0; i < DevAnswerBurst; i++ {
		if ok, _ := l.AllowAnswer(2, true); !ok {
			t.Fatalf("dev attempt %d refused", i+1)
		}
	}
	if ok, _ := l.AllowAnswer(2, true); ok {
		t.Fatalf("dev attempt %d allowed", DevAnswerBurst+1)
	}
}

func TestSweepDropsStaleEntries(t *testing.T) {
	l := &playLimiter{}
	l.AllowMagicLink("203.0.113.7")
	l.AllowAnswer(1, false)
	l.AllowLocation(1)
	l.RecordVoucherMiss("203.0.113.8")

	count := func(m interface{ Range(func(k, v any) bool) }) int {
		n := 0
		m.Range(func(_, _ any) bool { n++; return true })
		return n
	}
	now := time.Now()
	l.sweep(now)
	if count(&l.magic) != 1 || count(&l.answers) != 1 || count(&l.locations) != 1 || len(l.voucherMisses) != 1 {
		t.Fatal("sweep dropped entries still inside their window")
	}
	l.sweep(now.Add(2 * time.Hour))
	if count(&l.magic) != 0 || count(&l.answers) != 0 || count(&l.locations) != 0 || len(l.voucherMisses) != 0 || len(l.voucherMissAll) != 0 {
		t.Fatal("sweep kept entries past their window")
	}
}
