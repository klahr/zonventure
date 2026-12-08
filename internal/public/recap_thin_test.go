package public

import "testing"

func TestThinTrack(t *testing.T) {
	pts := make([]recapTrack, 10001)
	for i := range pts {
		pts[i].Lat = float64(i)
	}
	got := thinTrack(pts, 2000)
	if len(got) != 2000 || got[0].Lat != 0 || got[len(got)-1].Lat != 10000 {
		t.Fatalf("thinTrack: %d points, %v..%v", len(got), got[0].Lat, got[len(got)-1].Lat)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Lat <= got[i-1].Lat {
			t.Fatalf("point %d out of order", i)
		}
	}
	if short := thinTrack(pts[:5], 2000); len(short) != 5 {
		t.Fatal("a short track was thinned")
	}
}
