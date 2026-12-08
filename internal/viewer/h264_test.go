package viewer

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestH264SingleNALAggregationAndFragmentation(t *testing.T) {
	tests := []struct {
		name    string
		packets [][]byte
		want    []byte
	}{
		{
			name:    "single NAL",
			packets: [][]byte{{0x65, 0xaa}},
			want:    []byte{0, 0, 0, 1, 0x65, 0xaa},
		},
		{
			name:    "STAP-A parameter sets",
			packets: [][]byte{{0x78, 0, 2, 0x67, 0x11, 0, 2, 0x68, 0x22}},
			want:    []byte{0, 0, 0, 1, 0x67, 0x11, 0, 0, 0, 1, 0x68, 0x22},
		},
		{
			name:    "FU-A IDR",
			packets: [][]byte{{0x7c, 0x85, 0xaa}, {0x7c, 0x45, 0xbb}},
			want:    []byte{0, 0, 0, 1, 0x65, 0xaa, 0xbb},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var accessUnit h264AccessUnit
			for _, packet := range test.packets {
				if err := accessUnit.push(packet); err != nil {
					t.Fatalf("push: %v", err)
				}
			}
			got, err := accessUnit.take()
			if err != nil {
				t.Fatalf("take: %v", err)
			}
			if !bytes.Equal(got, test.want) {
				t.Fatalf("access unit = %x, want %x", got, test.want)
			}
		})
	}
}

func TestH264AssemblerRejectsMalformedAndUnboundedInput(t *testing.T) {
	for _, payload := range [][]byte{
		{},
		{0x78, 0, 8, 0x67},
		{0x7c, 0x45, 0xaa}, // FU-A end without start
		{0x7c, 0x85, 0xaa}, // incomplete FU-A at access-unit boundary
	} {
		var accessUnit h264AccessUnit
		if len(payload) > 0 && payload[0] == 0x7c && payload[1] == 0x85 {
			if err := accessUnit.push(payload); err != nil {
				t.Fatalf("start fragment: %v", err)
			}
			if _, err := accessUnit.take(); err == nil {
				t.Fatal("incomplete fragment was accepted")
			}
		} else if err := accessUnit.push(payload); err == nil {
			t.Fatalf("malformed payload %x was accepted", payload)
		}
	}

	var accessUnit h264AccessUnit
	if err := accessUnit.appendNALU(bytes.Repeat([]byte{0x61}, maxAccessUnitBytes)); err == nil {
		t.Fatal("oversized access unit was accepted")
	}
}

func TestH264RTPAssemblerDropsSequenceGapsAndTimestampCrossings(t *testing.T) {
	t.Run("sequence gap drops the damaged access unit then recovers", func(t *testing.T) {
		var assembler h264RTPAssembler
		if frame, err := assembler.push(h264RTPPacket{
			sequenceNumber: 10, timestamp: 100, payload: []byte{0x41, 0x11},
		}); err != nil || frame != nil {
			t.Fatalf("first packet = %x, %v", frame, err)
		}
		if frame, err := assembler.push(h264RTPPacket{
			sequenceNumber: 12, timestamp: 100, marker: true, payload: []byte{0x41, 0x22},
		}); err != nil || frame != nil {
			t.Fatalf("packet after sequence gap = %x, %v; want dropped", frame, err)
		}
		frame, err := assembler.push(h264RTPPacket{
			sequenceNumber: 13, timestamp: 200, marker: true, payload: []byte{0x65, 0xaa},
		})
		if err != nil || !bytes.Equal(frame, []byte{0, 0, 0, 1, 0x65, 0xaa}) {
			t.Fatalf("recovered access unit = %x, %v", frame, err)
		}
	})

	t.Run("timestamp boundary resets an unterminated access unit", func(t *testing.T) {
		var assembler h264RTPAssembler
		if _, err := assembler.push(h264RTPPacket{
			sequenceNumber: 21, timestamp: 300, payload: []byte{0x41, 0x11},
		}); err != nil {
			t.Fatal(err)
		}
		frame, err := assembler.push(h264RTPPacket{
			sequenceNumber: 22, timestamp: 400, marker: true, payload: []byte{0x65, 0xbb},
		})
		if err != nil || !bytes.Equal(frame, []byte{0, 0, 0, 1, 0x65, 0xbb}) {
			t.Fatalf("new timestamp access unit = %x, %v", frame, err)
		}
	})

	t.Run("sequence number wraps", func(t *testing.T) {
		var assembler h264RTPAssembler
		packets := []h264RTPPacket{
			{sequenceNumber: 65535, timestamp: 500, payload: []byte{0x67, 0x11}},
			{sequenceNumber: 0, timestamp: 500, payload: []byte{0x68, 0x22}},
			{sequenceNumber: 1, timestamp: 500, marker: true, payload: []byte{0x65, 0x33}},
		}
		var frame []byte
		var err error
		for _, packet := range packets {
			frame, err = assembler.push(packet)
			if err != nil {
				t.Fatal(err)
			}
		}
		want := []byte{0, 0, 0, 1, 0x67, 0x11, 0, 0, 0, 1, 0x68, 0x22, 0, 0, 0, 1, 0x65, 0x33}
		if !bytes.Equal(frame, want) {
			t.Fatalf("wrapped sequence access unit = %x, want %x", frame, want)
		}
	})
}

func TestH264DurationMicrosecondsWidensBeforeMultiplication(t *testing.T) {
	if got := h264DurationMicroseconds(4_500); got != 50_000 {
		t.Fatalf("50 ms RTP delta = %d µs, want 50000", got)
	}
	if got := h264DurationMicroseconds(89_999); got != 999_988 {
		t.Fatalf("maximum accepted RTP delta = %d µs, want 999988", got)
	}
	for _, delta := range []uint32{0, 90_000} {
		if got := h264DurationMicroseconds(delta); got != 0 {
			t.Fatalf("invalid RTP delta %d produced %d µs", delta, got)
		}
	}
}

func TestViewerConfigRequiresSecureBoundSessionGrant(t *testing.T) {
	base := Config{
		RelayURL: "wss://relay.example/ws", SessionID: "0123456789abcdef0123456789abcdef",
		Authorization: "payload.signature",
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	invalid := []Config{
		{RelayURL: "ws://relay.example/ws", SessionID: base.SessionID, Authorization: base.Authorization},
		{RelayURL: "wss://relay.example/ws", SessionID: "../", Authorization: base.Authorization},
		{RelayURL: "wss://relay.example/ws", SessionID: base.SessionID, Authorization: "payload.signature\n"},
		{RelayURL: "https://relay.example/ws", SessionID: base.SessionID, Authorization: base.Authorization},
	}
	for _, config := range invalid {
		if err := config.Validate(); err == nil {
			t.Fatalf("invalid config accepted: %+v", config)
		}
	}
}

func TestViewerFramePacketCarriesBoundedDurationAndAnnexB(t *testing.T) {
	frame := []byte{0, 0, 0, 1, 0x65, 0xaa}
	payload := make([]byte, 4+len(frame))
	binary.BigEndian.PutUint32(payload[:4], 16_667)
	copy(payload[4:], frame)
	var output bytes.Buffer
	engine := &Engine{output: &output}
	if err := engine.emit(3, payload); err != nil {
		t.Fatalf("emit frame: %v", err)
	}
	packet := output.Bytes()
	if got := binary.BigEndian.Uint32(packet[:4]); got != uint32(len(payload)+1) {
		t.Fatalf("packet length = %d, want %d", got, len(payload)+1)
	}
	if packet[4] != 3 {
		t.Fatalf("packet kind = %d, want video frame 3", packet[4])
	}
	if got := binary.BigEndian.Uint32(packet[5:9]); got != 16_667 {
		t.Fatalf("duration = %d", got)
	}
	if !bytes.Equal(packet[9:], frame) {
		t.Fatalf("frame changed: %x", packet[9:])
	}
}
