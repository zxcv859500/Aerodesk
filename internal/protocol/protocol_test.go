package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"strings"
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
	audioPacket := append([]byte{0, 0, 15, 1, 3}, make([]byte, 3_840)...)
	p, err = ReadPacket(bytes.NewReader(audioPacket))
	if err != nil || p.Type != 3 || len(p.Payload) != 3_840 {
		t.Fatalf("valid audio packet: type=%d bytes=%d err=%v", p.Type, len(p.Payload), err)
	}
}

func TestParseAudioFrameBoundsFixedPCMShape(t *testing.T) {
	frame := make([]byte, 3_840)
	if parsed, err := ParseAudioFrame(frame); err != nil || len(parsed) != len(frame) {
		t.Fatalf("valid audio frame: %d bytes, %v", len(parsed), err)
	}
	for _, size := range []int{0, 3_839, 3_841} {
		if _, err := ParseAudioFrame(make([]byte, size)); err == nil {
			t.Errorf("accepted audio frame of %d bytes", size)
		}
	}
}

func TestFrameFindsIDRAfterParameterSets(t *testing.T) {
	data := make([]byte, 29, 41)
	data[0] = 2
	binary.BigEndian.PutUint32(data[1:5], 16_666)
	binary.BigEndian.PutUint64(data[5:13], 7)
	binary.BigEndian.PutUint64(data[13:21], 750_000)
	binary.BigEndian.PutUint64(data[21:29], 500_000)
	data = append(data, 0, 0, 0, 1, 0x67, 0x42, 0, 0, 0, 1, 0x68, 0, 0, 1, 0x65, 0x88)
	frame, err := ParseFrame(data)
	if err != nil || frame.Screen != 2 || frame.ID != 7 || !frame.Keyframe || !frame.HasCaptureTiming || frame.Duration.Microseconds() != 16666 ||
		frame.CaptureToEncodeCallback.Nanoseconds() != 750_000 || frame.EncodeCallbackLatency.Nanoseconds() != 500_000 {
		t.Fatalf("frame %+v %v", frame, err)
	}
	data[len(data)-2] = 0x41
	frame, err = ParseFrame(data)
	if err != nil || frame.Keyframe {
		t.Fatalf("non-IDR %+v %v", frame, err)
	}
	invalidDuration := append([]byte(nil), data...)
	binary.BigEndian.PutUint32(invalidDuration[1:5], 0)
	if _, err = ParseFrame(invalidDuration); err == nil {
		t.Fatal("accepted zero duration")
	}
	invalidScreen := append([]byte(nil), data...)
	invalidScreen[0] = MaxScreens
	if _, err = ParseFrame(invalidScreen); err == nil {
		t.Fatal("accepted an unnegotiated screen index")
	}
	invalidTiming := append([]byte(nil), data...)
	binary.BigEndian.PutUint64(invalidTiming[13:21], ^uint64(0)-1)
	if _, err = ParseFrame(invalidTiming); err == nil {
		t.Fatal("accepted an overflowing frame timing duration")
	}
	reencodedFrame := append([]byte(nil), data...)
	binary.BigEndian.PutUint64(reencodedFrame[13:21], ^uint64(0))
	frame, err = ParseFrame(reencodedFrame)
	if err != nil || frame.HasCaptureTiming || frame.EncodeCallbackLatency.Nanoseconds() != 500_000 {
		t.Fatalf("re-encoded frame timing %+v %v", frame, err)
	}
}

func TestControlInputValidation(t *testing.T) {
	valid := []string{
		`{"type":"pointer","action":"down","x":0.3,"y":1,"button":0}`,
		`{"type":"pointer","action":"move","x":0,"y":1,"button":0,"screen":3}`,
		`{"type":"key","action":"up","code":"MetaLeft"}`,
		`{"type":"wheel","dx":-100,"dy":2000}`,
		`{"type":"frame-presented","rtpTimestamp":4294967295}`,
		`{"type":"pointer","action":"move","x":0.5,"y":0.5,"button":0,"telemetryId":42}`,
		`{"type":"release"}`, `{"type":"quality","bitrate":500000}`, `{"type":"ping","id":0}`,
		`{"type":"clipboard-get"}`, `{"type":"clipboard-set","text":"hello"}`,
		`{"type":"resize","width":320,"height":180}`, `{"type":"resize","width":3840,"height":2160}`,
	}
	for _, s := range valid {
		if _, err := ParseInput([]byte(s)); err != nil {
			t.Errorf("rejected %s", s)
		}
	}
	invalid := []string{
		`{"type":"pointer","action":"move","y":0,"button":0}`,
		`{"type":"frame-presented"}`, `{"type":"frame-presented","rtpTimestamp":4294967296}`,
		`{"type":"frame-presented","rtpTimestamp":1.5}`,
		`{"type":"pointer","action":"down","x":-0.1,"y":0,"button":0}`,
		`{"type":"pointer","action":"down","x":0,"y":0,"button":4}`,
		`{"type":"pointer","action":"down","x":0,"y":0,"button":0,"screen":4}`,
		`{"type":"wheel","dx":0,"dy":0,"screen":-1}`,
		`{"type":"pointer","action":"down","x":null,"y":0,"button":0}`,
		`{"type":"wheel","dx":0,"dy":2001}`, `{"type":"key","action":"press","code":"KeyA"}`,
		`{"type":"key","action":"down","code":"LaunchShell"}`, `{"type":"quality","bitrate":499999}`,
		`{"type":"ping","id":1e99}`, `{"type":"release","command":"anything"}`, `{"type":"release"}{}`,
		`{"type":"clipboard-set","text":""}`,
		`{"type":"key","action":"down","code":"KeyA","telemetryId":0}`,
		`{"type":"resize"}`, `{"type":"resize","width":319,"height":180}`,
		`{"type":"resize","width":320,"height":179}`, `{"type":"resize","width":3841,"height":2160}`,
		`{"type":"resize","width":320,"height":2161}`, `{"type":"resize","width":320.5,"height":180}`,
	}
	for _, s := range invalid {
		if _, err := ParseInput([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

func TestControlInputAllowsMaxClipboardTextAfterJSONEscaping(t *testing.T) {
	text := strings.Repeat("\"", MaxClipboardText)
	payload, err := json.Marshal(Input{Type: "clipboard-set", Text: text})
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) <= 16*1024 || len(payload) > MaxControlMessageBytes {
		t.Fatalf("escaped max clipboard text has unexpected payload size %d", len(payload))
	}
	parsed, err := ParseInput(payload)
	if err != nil || parsed.Text != text {
		t.Fatalf("max clipboard text rejected after JSON escaping: err=%v, text length=%d", err, len(parsed.Text))
	}
}

func FuzzParseInput(f *testing.F) {
	f.Add([]byte(`{"type":"release"}`))
	f.Add([]byte(`{"type":"pointer","x":0,"y":1}`))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ParseInput(data) })
}
