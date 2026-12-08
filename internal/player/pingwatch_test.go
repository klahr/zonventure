package player

import (
	"testing"
	"time"
)

func TestPingWatchTellsOnlyWhatChanges(t *testing.T) {
	var w pingWatch
	t0 := time.Unix(1_700_000_000, 0)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

	if !w.changed(1, 10, "", at(0)) {
		t.Fatal("a phone's first fix must tell the team")
	}
	if w.changed(1, 10, "", at(3)) {
		t.Fatal("a fix in the same place must not tell the team")
	}
	if !w.changed(1, 10, ",park", at(6)) {
		t.Fatal("entering a zone must tell the team")
	}
	if !w.changed(2, 10, ",park", at(7)) {
		t.Fatal("a teammate's first fix must tell the team")
	}
	if w.changed(2, 10, ",park", at(9)) {
		t.Fatal("a teammate in the same place must not tell the team")
	}
	if !w.changed(1, 10, "", at(12)) {
		t.Fatal("leaving a zone must tell the team")
	}
	if !w.changed(2, 10, ",park", at(13)) {
		t.Fatal("the team's latest fix moving to another place must tell the team")
	}
	if w.changed(2, 10, ",park", at(20)) {
		t.Fatal("nothing new within pingQuietMax must not tell the team")
	}
	if !w.changed(2, 10, ",park", at(29)) {
		t.Fatal("a team not told for pingQuietMax must be told")
	}
	w.forget(2)
	if !w.changed(2, 10, ",park", at(30)) {
		t.Fatal("a forgotten phone's next fix must tell the team")
	}
	if !w.changed(1, 10, ",park", at(30+int(pingStale/time.Second)+1)) {
		t.Fatal("a phone back from silence must tell the team")
	}
}
