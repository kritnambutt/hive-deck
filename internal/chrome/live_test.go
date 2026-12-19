package chrome

import (
	"encoding/base64"
	"encoding/binary"
	"testing"
)

func TestInboxMergesMovesAndWheels(t *testing.T) {
	b := newInbox()
	b.put(LiveIn{T: "move", X: 0.1})
	b.put(LiveIn{T: "move", X: 0.2})
	b.put(LiveIn{T: "down", X: 0.2})
	b.put(LiveIn{T: "wheel", DY: 40})
	b.put(LiveIn{T: "wheel", DY: 60, Y: 0.5})
	b.put(LiveIn{T: "wheel", DY: 10, Mods: 8}) // a turn with Shift held stays apart
	b.put(LiveIn{T: "size", W: 100})
	b.put(LiveIn{T: "size", W: 300})
	q := b.take()
	if len(q) != 5 {
		t.Fatalf("want 5 actions, got %d: %+v", len(q), q)
	}
	if q[0].T != "move" || q[0].X != 0.2 {
		t.Errorf("moves should merge to the last: %+v", q[0])
	}
	if q[1].T != "down" {
		t.Errorf("a click keeps its place: %+v", q[1])
	}
	if q[2].T != "wheel" || q[2].DY != 100 || q[2].Y != 0.5 {
		t.Errorf("wheel turns should add up: %+v", q[2])
	}
	if q[3].Mods != 8 || q[3].DY != 10 {
		t.Errorf("a wheel turn with other keys held stays its own: %+v", q[3])
	}
	if q[4].W != 300 {
		t.Errorf("sizes should merge to the last: %+v", q[4])
	}
	if len(b.take()) != 0 {
		t.Error("take should empty the inbox")
	}
}

func TestFrameHeader(t *testing.T) {
	jpg := []byte{0xff, 0xd8, 0xff, 0xd9}
	b := frame(base64.StdEncoding.EncodeToString(jpg), 1070, 812.6)
	if len(b) != 8 || binary.BigEndian.Uint16(b) != 1070 || binary.BigEndian.Uint16(b[2:]) != 812 || string(b[4:]) != string(jpg) {
		t.Fatalf("bad frame: %v", b)
	}
	if frame("not base64!", 1, 1) != nil {
		t.Error("a frame that won't decode should be dropped")
	}
}
