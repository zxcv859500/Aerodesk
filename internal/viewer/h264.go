package viewer

import (
	"encoding/binary"
	"errors"
)

const maxAccessUnitBytes = 8 << 20

var startCode = []byte{0, 0, 0, 1}

// h264AccessUnit joins H.264 single-NAL, STAP-A, and FU-A RTP payloads into
// Annex-B access units. It rejects overlapping/incomplete fragments instead
// of forwarding partial frames to the native decoder.
type h264AccessUnit struct {
	fragment []byte
	frame    []byte
}

type h264RTPPacket struct {
	sequenceNumber uint16
	timestamp      uint32
	marker         bool
	payload        []byte
}

// h264RTPAssembler drops damaged access units instead of joining payloads
// across RTP sequence gaps or timestamp boundaries.
type h264RTPAssembler struct {
	accessUnit   h264AccessUnit
	lastSequence uint16
	hasSequence  bool
	timestamp    uint32
	hasTimestamp bool
	dropping     bool
}

func (a *h264RTPAssembler) push(packet h264RTPPacket) ([]byte, error) {
	sequenceGap := a.hasSequence && packet.sequenceNumber != a.lastSequence+1
	a.lastSequence = packet.sequenceNumber
	a.hasSequence = true

	if a.dropping {
		if packet.marker {
			a.dropping = false
			a.hasTimestamp = false
			a.accessUnit.reset()
		}
		return nil, nil
	}
	if sequenceGap {
		a.accessUnit.reset()
		a.hasTimestamp = false
		a.dropping = !packet.marker
		return nil, nil
	}
	if a.hasTimestamp && packet.timestamp != a.timestamp {
		a.accessUnit.reset()
		a.hasTimestamp = false
	}
	if !a.hasTimestamp {
		a.timestamp = packet.timestamp
		a.hasTimestamp = true
	}
	if err := a.accessUnit.push(packet.payload); err != nil {
		a.accessUnit.reset()
		a.hasTimestamp = false
		a.dropping = !packet.marker
		return nil, err
	}
	if !packet.marker {
		return nil, nil
	}
	frame, err := a.accessUnit.take()
	a.hasTimestamp = false
	if err != nil {
		a.accessUnit.reset()
	}
	return frame, err
}

func h264DurationMicroseconds(timestampDelta uint32) uint32 {
	if timestampDelta == 0 || timestampDelta >= 90_000 {
		return 0
	}
	return uint32(uint64(timestampDelta) * 1_000_000 / 90_000)
}

func (a *h264AccessUnit) push(payload []byte) error {
	if len(payload) == 0 {
		return errors.New("empty H.264 payload")
	}
	switch payload[0] & 0x1f {
	case 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23:
		if len(a.fragment) != 0 {
			return errors.New("interleaved H.264 fragment")
		}
		return a.appendNALU(payload)
	case 24:
		if len(a.fragment) != 0 {
			return errors.New("interleaved H.264 aggregation")
		}
		for offset := 1; offset < len(payload); {
			if len(payload)-offset < 2 {
				return errors.New("truncated H.264 aggregation")
			}
			n := int(binary.BigEndian.Uint16(payload[offset : offset+2]))
			offset += 2
			if n == 0 || n > len(payload)-offset {
				return errors.New("invalid H.264 aggregation length")
			}
			if err := a.appendNALU(payload[offset : offset+n]); err != nil {
				return err
			}
			offset += n
		}
		return nil
	case 28:
		if len(payload) < 3 {
			return errors.New("short H.264 fragment")
		}
		fu := payload[1]
		if fu&0x20 != 0 { // reserved bit
			return errors.New("invalid H.264 fragment header")
		}
		if fu&0x80 != 0 {
			if len(a.fragment) != 0 {
				return errors.New("overlapping H.264 fragments")
			}
			a.fragment = append(a.fragment[:0], payload[0]&0xe0|(fu&0x1f))
		} else if len(a.fragment) == 0 {
			return errors.New("H.264 fragment has no start")
		}
		a.fragment = append(a.fragment, payload[2:]...)
		if len(a.fragment) > maxAccessUnitBytes {
			return errors.New("oversized H.264 fragment")
		}
		if fu&0x40 != 0 {
			nalu := a.fragment
			a.fragment = nil
			return a.appendNALU(nalu)
		}
		return nil
	default:
		return errors.New("unsupported H.264 packetization mode")
	}
}

func (a *h264AccessUnit) appendNALU(nalu []byte) error {
	if len(nalu) == 0 || len(a.frame)+len(startCode)+len(nalu) > maxAccessUnitBytes {
		return errors.New("invalid or oversized H.264 access unit")
	}
	a.frame = append(a.frame, startCode...)
	a.frame = append(a.frame, nalu...)
	return nil
}

func (a *h264AccessUnit) take() ([]byte, error) {
	if len(a.fragment) != 0 {
		a.reset()
		return nil, errors.New("incomplete H.264 fragment at frame boundary")
	}
	if len(a.frame) == 0 {
		return nil, errors.New("empty H.264 access unit")
	}
	frame := a.frame
	a.frame = nil
	return frame, nil
}

func (a *h264AccessUnit) reset() {
	a.fragment = nil
	a.frame = nil
}
