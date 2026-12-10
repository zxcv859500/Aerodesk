package host

import (
	"errors"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

const audioRTPMTU = 1200

type audioTrackBinding struct {
	id          string
	writer      webrtc.TrackLocalWriter
	ssrc        webrtc.SSRC
	payloadType webrtc.PayloadType
}

// unlockedAudioTrack delegates codec negotiation to Pion's static sample
// track, but keeps network writes outside the binding lock used by Unbind.
type unlockedAudioTrack struct {
	*webrtc.TrackLocalStaticSample

	mu         sync.Mutex
	packetizer rtp.Packetizer
	clockRate  uint32
	bindings   []audioTrackBinding
}

func newUnlockedAudioTrack(track *webrtc.TrackLocalStaticSample) *unlockedAudioTrack {
	return &unlockedAudioTrack{TrackLocalStaticSample: track}
}

func (t *unlockedAudioTrack) Bind(ctx webrtc.TrackLocalContext) (webrtc.RTPCodecParameters, error) {
	codec, err := t.TrackLocalStaticSample.Bind(ctx)
	if err != nil {
		return codec, err
	}

	binding := audioTrackBinding{
		id: ctx.ID(), writer: ctx.WriteStream(), ssrc: ctx.SSRC(), payloadType: codec.PayloadType,
	}
	t.mu.Lock()
	if t.packetizer == nil {
		t.clockRate = codec.ClockRate
		t.packetizer = rtp.NewPacketizer(audioRTPMTU, uint8(codec.PayloadType), uint32(binding.ssrc),
			&codecs.OpusPayloader{}, rtp.NewRandomSequencer(), codec.ClockRate)
	}
	for i := range t.bindings {
		if t.bindings[i].id == binding.id {
			t.bindings[i] = binding
			t.mu.Unlock()
			return codec, nil
		}
	}
	t.bindings = append(t.bindings, binding)
	t.mu.Unlock()
	return codec, nil
}

func (t *unlockedAudioTrack) Unbind(ctx webrtc.TrackLocalContext) error {
	t.mu.Lock()
	for i := range t.bindings {
		if t.bindings[i].id == ctx.ID() {
			t.bindings[i] = t.bindings[len(t.bindings)-1]
			t.bindings = t.bindings[:len(t.bindings)-1]
			break
		}
	}
	t.mu.Unlock()

	// WriteSample never enters the delegate's RTP write path, so its own Unbind
	// only clears the codec-negotiation binding and cannot wait on network I/O.
	return t.TrackLocalStaticSample.Unbind(ctx)
}

func (t *unlockedAudioTrack) WriteSample(sample media.Sample) error {
	t.mu.Lock()
	if t.packetizer == nil {
		t.mu.Unlock()
		return nil
	}
	ticks := uint32(sample.Duration.Seconds() * float64(t.clockRate))
	if sample.PrevDroppedPackets > 0 {
		t.packetizer.SkipSamples(ticks * uint32(sample.PrevDroppedPackets))
	}
	packets := t.packetizer.Packetize(sample.Data, ticks)
	bindings := append([]audioTrackBinding(nil), t.bindings...)
	t.mu.Unlock()

	var writeErr error
	for _, packet := range packets {
		for _, binding := range bindings {
			header := packet.Header.Clone()
			header.SSRC = uint32(binding.ssrc)
			header.PayloadType = uint8(binding.payloadType)
			if _, err := binding.writer.WriteRTP(&header, packet.Payload); err != nil {
				writeErr = errors.Join(writeErr, err)
			}
		}
	}
	return writeErr
}
