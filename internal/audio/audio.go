// Package audio defines the bounded PCM and Opus frames used by the host and
// native viewer sidecars.
package audio

import (
	"encoding/binary"
	"errors"

	"github.com/kazzmir/opus-go/opus"
)

const (
	SampleRate        = 48_000
	Channels          = 2
	FrameDurationMs   = 20
	SamplesPerChannel = SampleRate * FrameDurationMs / 1000
	PCMFrameBytes     = SamplesPerChannel * Channels * 2
	MaxOpusPacketSize = 4_000
	OpusBitrate       = 128_000
)

var ErrInvalidPCMFrame = errors.New("audio frame must be 20 ms of 48 kHz stereo s16le PCM")

type Encoder struct {
	codec *opus.Encoder
}

func NewEncoder() (*Encoder, error) {
	codec, err := opus.NewEncoder(SampleRate, Channels, opus.ApplicationAudio)
	if err != nil {
		return nil, err
	}
	if err := codec.SetBitrate(OpusBitrate); err != nil {
		_ = codec.Close()
		return nil, err
	}
	return &Encoder{codec: codec}, nil
}

func (e *Encoder) EncodePCM(frame []byte) ([]byte, error) {
	if e == nil || e.codec == nil || len(frame) != PCMFrameBytes {
		return nil, ErrInvalidPCMFrame
	}
	pcm := make([]int16, SamplesPerChannel*Channels)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(frame[i*2 : i*2+2]))
	}
	packet := make([]byte, MaxOpusPacketSize)
	n, err := e.codec.Encode(pcm, SamplesPerChannel, packet)
	if err != nil {
		return nil, err
	}
	if n <= 0 || n > len(packet) {
		return nil, errors.New("Opus encoder returned an invalid packet size")
	}
	return packet[:n], nil
}

func (e *Encoder) Close() error {
	if e == nil || e.codec == nil {
		return nil
	}
	err := e.codec.Close()
	e.codec = nil
	return err
}

type Decoder struct {
	codec *opus.Decoder
}

func NewDecoder() (*Decoder, error) {
	codec, err := opus.NewDecoder(SampleRate, Channels)
	if err != nil {
		return nil, err
	}
	return &Decoder{codec: codec}, nil
}

// DecodePacket returns one PCM frame. A nil packet asks Opus to conceal one
// lost frame, as required for RTP sequence gaps.
func (d *Decoder) DecodePacket(packet []byte) ([]byte, error) {
	if d == nil || d.codec == nil || len(packet) > MaxOpusPacketSize {
		return nil, errors.New("invalid Opus audio packet")
	}
	pcm := make([]int16, SamplesPerChannel*Channels)
	n, err := d.codec.Decode(packet, pcm, SamplesPerChannel, false)
	if err != nil {
		return nil, err
	}
	if n != SamplesPerChannel {
		return nil, errors.New("Opus packet did not decode to one 20 ms audio frame")
	}
	frame := make([]byte, PCMFrameBytes)
	for i, sample := range pcm {
		binary.LittleEndian.PutUint16(frame[i*2:i*2+2], uint16(sample))
	}
	return frame, nil
}

func (d *Decoder) ConcealFrame() ([]byte, error) {
	return d.DecodePacket(nil)
}

func (d *Decoder) Close() error {
	if d == nil || d.codec == nil {
		return nil
	}
	err := d.codec.Close()
	d.codec = nil
	return err
}
