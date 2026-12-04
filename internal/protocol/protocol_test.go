package protocol

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestPacketRejectsUnboundedAndTruncatedData(t *testing.T) {
	for _, n := range []uint32{0, MaxPacket + 1, ^uint32(0)} {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], n)
		if _, err := ReadPacket(bytes.NewReader(b[:])); err == nil {
			t.Fatalf("accepted length %d", n)
		}
	}
	if _, err := ReadPacket(bytes.NewReader([]byte{0, 0, 0, 8, 1, 0})); err != io.ErrUnexpectedEOF {
		t.Fatalf("truncated packet: %v", err)
	}
	p, err := ReadPacket(bytes.NewReader([]byte{0, 0, 0, 3, 2, '{', '}'}))
	if err != nil || p.Type != 2 || string(p.Payload) != "{}" {
		t.Fatalf("valid packet: %+v %v", p, err)
	}
}

func TestFrameFindsIDRAfterParameterSets(t *testing.T) {
	data := []byte{0, 0, 0x41, 0x1a, 0, 0, 0, 0, 0, 0, 0, 7, 0, 0, 0, 1, 0x67, 0x42, 0, 0, 0, 1, 0x68, 0, 0, 1, 0x65, 0x88}
	frame, err := ParseFrame(data)
	if err != nil || frame.ID != 7 || !frame.Keyframe || frame.Duration.Microseconds() != 16666 {
		t.Fatalf("frame %+v %v", frame, err)
	}
	data[len(data)-2] = 0x41
	frame, err = ParseFrame(data)
	if err != nil || frame.Keyframe {
		t.Fatalf("non-IDR %+v %v", frame, err)
	}
	if _, err = ParseFrame([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 0x65}); err == nil {
		t.Fatal("accepted zero duration")
	}
}

func TestControlInputValidation(t *testing.T) {
	valid := []string{
		`{"type":"pointer","action":"down","x":0.3,"y":1,"button":0}`,
		`{"type":"key","action":"up","code":"MetaLeft"}`,
		`{"type":"wheel","dx":-100,"dy":2000}`,
		`{"type":"pointer","action":"move","x":0.5,"y":0.5,"button":0,"telemetryId":42}`,
		`{"type":"release"}`, `{"type":"quality","bitrate":500000}`, `{"type":"ping","id":0}`,
		`{"type":"clipboard-get"}`, `{"type":"clipboard-set","text":"hello"}`,
	}
	for _, s := range valid {
		if _, err := ParseInput([]byte(s)); err != nil {
			t.Errorf("rejected %s", s)
		}
	}
	invalid := []string{
		`{"type":"pointer","action":"move","y":0,"button":0}`,
		`{"type":"pointer","action":"down","x":-0.1,"y":0,"button":0}`,
		`{"type":"pointer","action":"down","x":0,"y":0,"button":4}`,
		`{"type":"pointer","action":"down","x":null,"y":0,"button":0}`,
		`{"type":"wheel","dx":0,"dy":2001}`, `{"type":"key","action":"press","code":"KeyA"}`,
		`{"type":"key","action":"down","code":"LaunchShell"}`, `{"type":"quality","bitrate":499999}`,
		`{"type":"ping","id":1e99}`, `{"type":"release","command":"anything"}`, `{"type":"release"}{}`,
		`{"type":"clipboard-set","text":""}`,
		`{"type":"key","action":"down","code":"KeyA","telemetryId":0}`,
	}
	for _, s := range invalid {
		if _, err := ParseInput([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

func FuzzParseInput(f *testing.F) {
	f.Add([]byte(`{"type":"release"}`))
	f.Add([]byte(`{"type":"pointer","x":0,"y":1}`))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ParseInput(data) })
}
