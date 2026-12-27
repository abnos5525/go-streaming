package hls

import (
	"testing"

	"github.com/abnos5525/go-streaming/internal/protocols/rtp"
)

func TestMapPTSClampsGOPJump(t *testing.T) {
	h := &Hub{}
	if g := h.MapPTS(2482387921); g != 2482387921 {
		t.Fatalf("init %d", g)
	}
	if g := h.MapPTS(2482387921); g != 2482387921 {
		t.Fatalf("same AU %d", g)
	}
	if g := h.MapPTS(2482387921 + int64(rtp.Frame90k)); g != 2482387921+int64(rtp.Frame90k) {
		t.Fatalf("frame %d", g)
	}
	// Production freeze on b087a2124bcf95c2: camera PTS jumped backward ~1.4e8.
	if g := h.MapPTS(2339195785); g != 2482387921+2*int64(rtp.Frame90k) {
		t.Fatalf("GOP jump %d", g)
	}
	h2 := &Hub{}
	h2.MapPTS(12000)
	if g := h2.MapPTS(4800); g != 12001 {
		t.Fatalf("B-frame must stay monotonic without a fake 40ms frame, got %d", g)
	}
}

func TestAUAccMarkerAndTS(t *testing.T) {
	var a Acc
	if a.FlushTS(1) != nil {
		t.Fatal("empty")
	}
	a.Append(1, [][]byte{{0x61, 1}})
	if au := a.FlushTS(1); au != nil {
		t.Fatal("same ts")
	}
	a.Append(1, [][]byte{{0x61, 2}})
	au := a.FlushTS(2)
	if len(au) != 2 || au[0][1] != 1 || au[1][1] != 2 {
		t.Fatalf("ts change %x", au)
	}
	a.Append(2, [][]byte{{0x65, 9}})
	got := a.Take()
	if len(got) != 1 || got[0][0] != 0x65 {
		t.Fatal(got)
	}
}
