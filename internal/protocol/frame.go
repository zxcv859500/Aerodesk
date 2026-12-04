// Package protocol contains the bounded pipe and input formats shared with the Mac app.
package protocol

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

const MaxPacket = 8 * 1024 * 1024

type Packet struct {
	Type    byte
	Payload []byte
}

// ReadPacket does not allocate until the untrusted length has been bounded.
func ReadPacket(r io.Reader) (Packet, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Packet{}, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n < 1 || n > MaxPacket {
		return Packet{}, errors.New("invalid pipe packet size")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return Packet{}, err
	}
	if data[0] != 1 && data[0] != 2 {
		return Packet{}, errors.New("unknown pipe packet type")
	}
	return Packet{Type: data[0], Payload: data[1:]}, nil
}

type Frame struct {
	ID       uint64
	Data     []byte
	Duration time.Duration
	Keyframe bool
	// QueueEnqueuedAt is process-local monotonic timing metadata. It is set by
	// the host queue and is not part of the pipe frame format.
	QueueEnqueuedAt time.Time
}

func ParseFrame(data []byte) (Frame, error) {
	if len(data) < 16 {
		return Frame{}, errors.New("short video frame")
	}
	duration := binary.BigEndian.Uint32(data[:4])
	id := binary.BigEndian.Uint64(data[4:12])
	if duration == 0 || duration > 1_000_000 {
		return Frame{}, errors.New("invalid video duration")
	}
	video := data[12:]
	if !(len(video) >= 4 && video[0] == 0 && video[1] == 0 && (video[2] == 1 || (video[2] == 0 && video[3] == 1))) {
		return Frame{}, errors.New("expected Annex-B H.264")
	}
	keyframe := false
	for i := 0; i+3 < len(video); i++ {
		if video[i] == 0 && video[i+1] == 0 && video[i+2] == 1 && video[i+3]&31 == 5 {
			keyframe = true
			break
		}
	}
	return Frame{ID: id, Data: video, Duration: time.Duration(duration) * time.Microsecond, Keyframe: keyframe}, nil
}
