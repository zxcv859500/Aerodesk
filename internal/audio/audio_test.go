package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestOpusFrameRoundTripAndConcealment(t *testing.T) {
	encoder, err := NewEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	decoder, err := NewDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer decoder.Close()

	frame := make([]byte, PCMFrameBytes)
	for i := 0; i < SamplesPerChannel; i++ {
		sample := int16(math.Sin(2*math.Pi*440*float64(i)/SampleRate) * 12_000)
		binary.LittleEndian.PutUint16(frame[(i*Channels)*2:], uint16(sample))
		binary.LittleEndian.PutUint16(frame[(i*Channels+1)*2:], uint16(sample))
	}
	packet, err := encoder.EncodePCM(frame)
	if err != nil {
		t.Fatal(err)
	}
	if len(packet) == 0 || len(packet) > MaxOpusPacketSize {
		t.Fatalf("Opus packet size = %d", len(packet))
	}
	decoded, err := decoder.DecodePacket(packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != PCMFrameBytes || pcmRMS(decoded) < 1_000 {
		t.Fatalf("decoded PCM bytes=%d RMS=%.1f", len(decoded), pcmRMS(decoded))
	}
	concealed, err := decoder.ConcealFrame()
	if err != nil {
		t.Fatalf("conceal a dropped Opus frame: %v", err)
	}
	if len(concealed) != PCMFrameBytes {
		t.Fatalf("concealed PCM bytes=%d", len(concealed))
	}
}

func TestEncoderRejectsMalformedFrames(t *testing.T) {
	encoder, err := NewEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	for _, frame := range [][]byte{nil, make([]byte, PCMFrameBytes-1), make([]byte, PCMFrameBytes+1)} {
		if _, err := encoder.EncodePCM(frame); err == nil {
			t.Fatalf("accepted malformed PCM frame of %d bytes", len(frame))
		}
	}
}

func pcmRMS(frame []byte) float64 {
	var energy float64
	for offset := 0; offset+1 < len(frame); offset += 2 {
		sample := float64(int16(binary.LittleEndian.Uint16(frame[offset : offset+2])))
		energy += sample * sample
	}
	return math.Sqrt(energy / float64(len(frame)/2))
}
