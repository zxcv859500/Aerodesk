// Package protocol contains the bounded pipe and input formats shared with the Mac app.
package protocol

import (
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/audio"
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
	if data[0] != 1 && data[0] != 2 && data[0] != 3 {
		return Packet{}, errors.New("unknown pipe packet type")
	}
	return Packet{Type: data[0], Payload: data[1:]}, nil
}

// ParseAudioFrame validates one 20 ms, 48 kHz stereo signed little-endian PCM
// frame from the native macOS capture process.
func ParseAudioFrame(data []byte) ([]byte, error) {
	if len(data) != audio.PCMFrameBytes {
		return nil, errors.New("invalid audio frame size")
	}
	return data, nil
}

type Frame struct {
	Screen                  int
	ID                      uint64
	Data                    []byte
	Duration                time.Duration
	Keyframe                bool
	HasCaptureTiming        bool
	CaptureToEncodeCallback time.Duration
	EncodeCallbackLatency   time.Duration
	// QueueEnqueuedAt is process-local monotonic timing metadata. It is set by
	// the host queue and is not part of the pipe frame format.
	QueueEnqueuedAt time.Time
}

func ParseFrame(data []byte) (Frame, error) {
	const headerSize = 29
	if len(data) < headerSize+4 {
		return Frame{}, errors.New("short video frame")
	}
	screen := int(data[0])
	if screen >= MaxScreens {
		return Frame{}, errors.New("invalid screen index")
	}
	duration := binary.BigEndian.Uint32(data[1:5])
	id := binary.BigEndian.Uint64(data[5:13])
	captureToEncodeNs := binary.BigEndian.Uint64(data[13:21])
	encodeCallbackNs := binary.BigEndian.Uint64(data[21:29])
	hasCaptureTiming := captureToEncodeNs != ^uint64(0)
	if duration == 0 || duration > 1_000_000 {
		return Frame{}, errors.New("invalid video duration")
	}
	const maxDurationNs = uint64(1<<63 - 1)
	if (hasCaptureTiming && captureToEncodeNs > maxDurationNs) || encodeCallbackNs > maxDurationNs {
		return Frame{}, errors.New("invalid frame timing duration")
	}
	video := data[headerSize:]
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
	captureToEncodeDuration := time.Duration(0)
	if hasCaptureTiming {
		captureToEncodeDuration = time.Duration(captureToEncodeNs)
	}
	return Frame{
		Screen:                  screen,
		ID:                      id,
		Data:                    video,
		Duration:                time.Duration(duration) * time.Microsecond,
		Keyframe:                keyframe,
		HasCaptureTiming:        hasCaptureTiming,
		CaptureToEncodeCallback: captureToEncodeDuration,
		EncodeCallbackLatency:   time.Duration(encodeCallbackNs),
	}, nil
}
