package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
	"golang.org/x/time/rate"
)

type peer struct {
	connected        atomic.Bool
	signalID         string
	pc               *webrtc.PeerConnection
	tracks           []*webrtc.TrackLocalStaticSample
	ctx              context.Context
	cancel           context.CancelFunc
	queues           []*frameQueue
	frameCorrelation *frameCorrelation
	emit             func(any)
	onFailure        func()
	closeOnce        sync.Once
	controlOnce      sync.Once
	screensSendMu    sync.Mutex
	mu               sync.Mutex
	target           int
	ceiling          int
	lastAdjust       time.Time
	lastKeyframe     time.Time
	control          *webrtc.DataChannel
	screens          []ScreenDescriptor
}

func newPeer(ctx context.Context, ice []webrtc.ICEServer, forceRelay bool, screenCount int, emit func(any), onFailure func()) (*peer, error) {
	if screenCount < 1 || screenCount > protocol.MaxScreens {
		return nil, errors.New("invalid negotiated screen count")
	}
	mediaEngine := &webrtc.MediaEngine{}
	frameCorrelation := &frameCorrelation{}
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
			SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e02a",
			RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "ccm", Parameter: "fir"}, {Type: "goog-remb"}}},
		PayloadType: 102}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, err
	}
	registry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(mediaEngine, registry); err != nil {
		return nil, err
	}
	registry.Add(&frameCorrelationFactory{correlation: frameCorrelation})
	settings := webrtc.SettingEngine{}
	// Include loopback for deterministic local development and integration tests.
	settings.SetIncludeLoopbackCandidate(true)
	settings.SetICETimeouts(8*time.Second, 15*time.Second, 2*time.Second)
	api := webrtc.NewAPI(webrtc.WithMediaEngine(mediaEngine), webrtc.WithInterceptorRegistry(registry), webrtc.WithSettingEngine(settings))
	config := webrtc.Configuration{ICEServers: ice}
	if forceRelay {
		config.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := api.NewPeerConnection(config)
	if err != nil {
		return nil, err
	}
	peerCtx, cancel := context.WithCancel(ctx)
	p := &peer{pc: pc, ctx: peerCtx, cancel: cancel, queues: make([]*frameQueue, screenCount),
		frameCorrelation: frameCorrelation, emit: emit, onFailure: onFailure, target: 6_000_000, ceiling: 6_000_000}
	for screen := range screenCount {
		p.queues[screen] = newFrameQueue()
		track, trackErr := webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264},
			fmt.Sprintf("screen-%d", screen), fmt.Sprintf("aerodesk-screen-%d", screen),
		)
		if trackErr != nil {
			_ = pc.Close()
			return nil, trackErr
		}
		sender, addErr := pc.AddTrack(track)
		if addErr != nil {
			_ = pc.Close()
			return nil, addErr
		}
		p.tracks = append(p.tracks, track)
		go p.readRTCP(sender)
		go p.writeFrames(screen)
	}
	for _, queue := range p.queues {
		queue.waitingKey = true
	}
	pc.OnConnectionStateChange(p.handleConnectionState)
	pc.OnDataChannel(func(channel *webrtc.DataChannel) {
		if channel.Label() != "control" || !channel.Ordered() || channel.MaxRetransmits() != nil || channel.MaxPacketLifeTime() != nil {
			_ = channel.Close()
			return
		}
		accepted := false
		p.controlOnce.Do(func() { accepted = true })
		if !accepted {
			_ = channel.Close()
			return
		}
		p.mu.Lock()
		p.control = channel
		p.mu.Unlock()
		channel.OnOpen(func() { _ = p.sendCurrentScreens() })
		limiter := rate.NewLimiter(240, 480)
		channel.OnMessage(func(message webrtc.DataChannelMessage) {
			if peerCtx.Err() != nil {
				return
			}
			if !message.IsString || !limiter.Allow() {
				emit(map[string]string{"type": "status", "state": "error", "message": "Invalid or excessive control messages"})
				onFailure()
				return
			}
			input, parseErr := protocol.ParseInput(message.Data)
			if parseErr != nil {
				emit(map[string]string{"type": "status", "state": "error", "message": "Invalid control event rejected"})
				onFailure()
				return
			}
			switch input.Type {
			case "ping":
				response, _ := json.Marshal(map[string]any{"type": "pong", "id": *input.ID})
				_ = channel.SendText(string(response))
			case "quality":
				p.mu.Lock()
				p.ceiling = *input.Bitrate
				p.target = *input.Bitrate
				p.mu.Unlock()
				emit(map[string]any{"type": "bitrate", "bps": *input.Bitrate})
			case "frame-presented":
				entry, matched := p.frameCorrelation.lookup(input.Screen, *input.RTPTimeStamp)
				ack := map[string]any{
					"type": "frame-presented-ack", "rtpTimestamp": *input.RTPTimeStamp, "screen": input.Screen,
					"matched": matched,
				}
				presentation := map[string]any{
					"type": "frame-presented", "rtpTimestamp": *input.RTPTimeStamp, "screen": input.Screen,
					"matched": matched,
				}
				if matched {
					ack["frameId"] = entry.frameID
					presentation["frameId"] = entry.frameID
					presentation["displayAckRoundTripNs"] = time.Since(entry.firstSent).Nanoseconds()
				}
				response, _ := json.Marshal(ack)
				_ = channel.SendText(string(response))
				emit(presentation)
			default:
				if input.TelemetryID != nil {
					ack, _ := json.Marshal(map[string]any{"type": "input-ack", "telemetryId": *input.TelemetryID})
					_ = channel.SendText(string(ack))
				}
				emit(input)
			}
		})
		channel.OnClose(func() { emit(map[string]any{"type": "release"}) })
	})
	return p, nil
}

func (p *peer) handleConnectionState(state webrtc.PeerConnectionState) {
	switch state {
	case webrtc.PeerConnectionStateConnected:
		p.connected.Store(true)
		p.emit(map[string]any{"type": "status", "state": "connected", "message": "Viewer connected"})
		p.requestKeyframe()
	case webrtc.PeerConnectionStateDisconnected:
		p.connected.Store(false)
		for _, queue := range p.queues {
			queue.reset()
		}
		p.emit(map[string]any{"type": "status", "state": "disconnected", "message": "Viewer disconnected"})
		p.emit(map[string]any{"type": "release"})
	case webrtc.PeerConnectionStateFailed:
		p.connected.Store(false)
		p.emit(map[string]string{"type": "status", "state": "error", "message": "WebRTC connection failed"})
		p.onFailure()
	}
}

func (p *peer) sendClipboard(text string) error {
	p.mu.Lock()
	channel := p.control
	p.mu.Unlock()
	if channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return errors.New("control channel is not open")
	}
	payload, err := json.Marshal(map[string]string{"type": "clipboard-text", "text": text})
	if err != nil {
		return err
	}
	return channel.SendText(string(payload))
}

func (p *peer) sendScreens(screens []ScreenDescriptor) error {
	if err := validateScreens(screens); err != nil {
		return err
	}
	filtered := make([]ScreenDescriptor, 0, len(screens))
	for _, screen := range screens {
		if screen.Index < len(p.tracks) {
			filtered = append(filtered, screen)
		}
	}
	p.screensSendMu.Lock()
	defer p.screensSendMu.Unlock()
	return p.publishScreensLocked(filtered)
}

// publishScreensLocked serializes the stored selection and its wire message
// with the control channel's open-time replay.
func (p *peer) publishScreensLocked(screens []ScreenDescriptor) error {
	payload, err := encodeScreens(screens)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.screens = append([]ScreenDescriptor(nil), screens...)
	channel := p.control
	p.mu.Unlock()
	if channel == nil || channel.ReadyState() != webrtc.DataChannelStateOpen {
		return nil
	}
	return channel.SendText(string(payload))
}

func (p *peer) sendCurrentScreens() error {
	p.screensSendMu.Lock()
	defer p.screensSendMu.Unlock()
	p.mu.Lock()
	screens := append([]ScreenDescriptor(nil), p.screens...)
	p.mu.Unlock()
	return p.publishScreensLocked(screens)
}

func (p *peer) answer(sdp string) (string, error) {
	if err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdp}); err != nil {
		return "", err
	}
	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(p.pc)
	if err := p.pc.SetLocalDescription(answer); err != nil {
		return "", err
	}
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-p.ctx.Done():
		return "", p.ctx.Err()
	case <-timer.C:
		return "", errors.New("ICE gathering timed out")
	case <-gathered:
	}
	local := p.pc.LocalDescription()
	if local == nil {
		return "", errors.New("missing local description")
	}
	return local.SDP, nil
}

func (p *peer) requestKeyframe() {
	p.mu.Lock()
	if time.Since(p.lastKeyframe) < 250*time.Millisecond {
		p.mu.Unlock()
		return
	}
	p.lastKeyframe = time.Now()
	p.mu.Unlock()
	p.emit(map[string]any{"type": "keyframe"})
}

func (p *peer) enqueue(frame protocol.Frame) {
	if p.ctx.Err() != nil || !p.connected.Load() || frame.Screen < 0 || frame.Screen >= len(p.queues) {
		return
	}
	if p.queues[frame.Screen].push(frame) {
		p.requestKeyframe()
	}
}

func (p *peer) writeFrames(screen int) {
	for {
		frame, ok := p.queues[screen].pop(p.ctx)
		if !ok {
			return
		}
		queueWait := time.Since(frame.QueueEnqueuedAt)
		if queueWait < 0 {
			queueWait = 0
		}
		writeStarted := time.Now()
		p.frameCorrelation.begin(screen, frame.ID)
		writeErr := p.tracks[screen].WriteSample(media.Sample{Data: frame.Data, Duration: frame.Duration})
		p.frameCorrelation.end(screen)
		if writeErr != nil {
			p.emit(map[string]string{"type": "status", "state": "error", "message": "Video send failed"})
			p.onFailure()
			return
		}
		event := map[string]any{
			"type": "frame-sent", "screen": screen, "frameId": frame.ID, "sentAtUnixNs": time.Now().UnixNano(),
			"encodeCallbackLatencyNs": frame.EncodeCallbackLatency.Nanoseconds(),
			"queueWaitNs":             queueWait.Nanoseconds(), "trackWriteCallNs": time.Since(writeStarted).Nanoseconds(),
		}
		if frame.HasCaptureTiming {
			event["captureToEncodeCallbackNs"] = frame.CaptureToEncodeCallback.Nanoseconds()
		}
		p.emit(event)
	}
}

func (p *peer) adjust(loss float64, estimate int) {
	p.mu.Lock()
	if time.Since(p.lastAdjust) < 2*time.Second {
		p.mu.Unlock()
		return
	}
	p.lastAdjust = time.Now()
	next := p.target
	if estimate > 0 && estimate < next {
		next = estimate
	} else if loss > 0.10 {
		next = next * 3 / 4
	} else if loss > 0.03 {
		next = next * 9 / 10
	} else if loss < 0.01 {
		next += 150_000
	}
	if next > p.ceiling {
		next = p.ceiling
	}
	if next < protocol.MinBitrate {
		next = protocol.MinBitrate
	}
	changed := next != p.target
	p.target = next
	p.mu.Unlock()
	if changed {
		p.emit(map[string]any{"type": "bitrate", "bps": next})
	}
}

func (p *peer) readRTCP(sender *webrtc.RTPSender) {
	for {
		packets, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, packet := range packets {
			switch report := packet.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				p.requestKeyframe()
			case *rtcp.ReceiverReport:
				for _, reception := range report.Reports {
					p.adjust(float64(reception.FractionLost)/256, 0)
				}
			case *rtcp.ReceiverEstimatedMaximumBitrate:
				if report.Bitrate > 0 && report.Bitrate < float32(protocol.MaxBitrate) {
					p.adjust(0, int(report.Bitrate))
				}
			}
		}
	}
}

func (p *peer) close() {
	p.closeOnce.Do(func() {
		p.connected.Store(false)
		p.cancel()
		_ = p.pc.Close()
		p.emit(map[string]any{"type": "release"})
	})
}
