package player

import (
	"fmt"
	"testing"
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
