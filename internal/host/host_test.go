package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

type blockingTrackLocalWriter struct {
	started     chan struct{}
	release     chan struct{}
	releaseOnce sync.Once
}

func (w *blockingTrackLocalWriter) WriteRTP(_ *rtp.Header, payload []byte) (int, error) {
	close(w.started)
	<-w.release
	return len(payload), nil
}

func (*blockingTrackLocalWriter) Write(payload []byte) (int, error) {
	return len(payload), nil
}

type testTrackLocalContext struct {
	writer webrtc.TrackLocalWriter
	codec  webrtc.RTPCodecParameters
}

func (c testTrackLocalContext) CodecParameters() []webrtc.RTPCodecParameters {
	return []webrtc.RTPCodecParameters{c.codec}
}

func (testTrackLocalContext) HeaderExtensions() []webrtc.RTPHeaderExtensionParameter { return nil }
func (testTrackLocalContext) SSRC() webrtc.SSRC                                      { return 1 }
func (testTrackLocalContext) SSRCRetransmission() webrtc.SSRC                        { return 0 }
func (testTrackLocalContext) SSRCForwardErrorCorrection() webrtc.SSRC                { return 0 }
func (c testTrackLocalContext) WriteStream() webrtc.TrackLocalWriter                 { return c.writer }
func (testTrackLocalContext) ID() string                                             { return "audio" }
func (testTrackLocalContext) RTCPReader() interceptor.RTCPReader                     { return nil }

func newBlockingAudioTrack(t *testing.T, writer *blockingTrackLocalWriter) (*unlockedAudioTrack, testTrackLocalContext) {
	t.Helper()
	staticTrack, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48_000, Channels: 2},
		"audio", "test-session",
	)
	if err != nil {
		t.Fatal(err)
	}
	track := newUnlockedAudioTrack(staticTrack)
	trackContext := testTrackLocalContext{
		writer: writer,
		codec:  webrtc.RTPCodecParameters{RTPCodecCapability: staticTrack.Codec(), PayloadType: 111},
	}
	if _, err := track.Bind(trackContext); err != nil {
		t.Fatal(err)
	}
	return track, trackContext
}

func TestConfigRequiresTLSExceptLoopback(t *testing.T) {
	config := Config{RelayURL: "wss://remote.example/ws", Room: strings.Repeat("a", 32), Token: strings.Repeat("b", 64), HostKey: strings.Repeat("k", 32)}
	if err := config.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"ws://remote.example/ws", "wss://u:p@remote.example/ws", "wss://remote.example/ws?token=x", "wss://remote.example/", "file:///ws"} {
		config.RelayURL = address
		if err := config.Validate(); err == nil {
			t.Errorf("accepted %s", address)
		}
	}
	for _, address := range []string{"ws://127.0.0.1:3000/ws", "ws://localhost:3000/ws", "ws://[::1]:3000/ws"} {
		config.RelayURL = address
		if err := config.Validate(); err != nil {
			t.Errorf("rejected %s: %v", address, err)
		}
	}
}

func TestPairedSessionHostUsesAudienceGrantAndStopsWhenRevoked(t *testing.T) {
	authorization := strings.Repeat("a", 300) + "." + strings.Repeat("b", 86)
	received := make(chan signalMessage, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer connection.Close()
		var hello signalMessage
		if err := connection.ReadJSON(&hello); err != nil {
			t.Error(err)
			return
		}
		received <- hello
		_ = connection.WriteJSON(signalMessage{Type: "error", Message: "authentication failed"})
	}))
	defer server.Close()
	config := Config{
		RelayURL:  "ws" + strings.TrimPrefix(server.URL, "http") + "/ws",
		SessionID: strings.Repeat("1", 32), Authorization: authorization,
	}
	engine, err := New(config, strings.NewReader(""), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.connect(context.Background()); !errors.Is(err, ErrSessionAuthorizationRejected) {
		t.Fatalf("revoked session error = %v", err)
	}
	select {
	case hello := <-received:
		if hello.Type != "session" || hello.Role != "host" || hello.Room != config.SessionID ||
			hello.Authorization != authorization || hello.Token != "" || hello.HostKey != "" {
			t.Fatalf("unexpected paired-session host greeting: %+v", hello)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("relay did not receive the paired-session host greeting")
	}
}

func TestSessionConfigRejectsMixedLegacyCredentials(t *testing.T) {
	config := Config{
		RelayURL: "wss://relay.example/ws", SessionID: strings.Repeat("1", 32),
		Authorization: strings.Repeat("a", 300) + "." + strings.Repeat("b", 86),
	}
	if err := config.Validate(); err != nil {
		t.Fatal(err)
	}
	config.Room = strings.Repeat("2", 32)
	if err := config.Validate(); err == nil {
		t.Fatal("paired-session config accepted legacy room credentials")
	}
}

func TestQueueDropsDependenciesUntilIDR(t *testing.T) {
	queue := newFrameQueue()
	queue.push(protocol.Frame{Data: []byte{1}})
	if len(queue.frames) != 0 {
		t.Fatal("accepted P frame before IDR")
	}
	queue.push(protocol.Frame{Data: []byte{2}, Keyframe: true})
	queue.push(protocol.Frame{Data: []byte{3}})
	queue.push(protocol.Frame{Data: []byte{4}})
	if !queue.push(protocol.Frame{Data: []byte{5}}) {
		t.Fatal("overflow did not request IDR")
	}
	if len(queue.frames) != 0 {
		t.Fatal("retained dependent frames on overflow")
	}
	queue.push(protocol.Frame{Data: []byte{6}})
	queue.push(protocol.Frame{Data: []byte{7}, Keyframe: true})
	frame, ok := queue.pop(context.Background())
	if !ok || frame.Data[0] != 7 {
		t.Fatal("did not recover at next IDR")
	}
}

func TestFrameQueueRecordsMonotonicEnqueueTime(t *testing.T) {
	queue := newFrameQueue()
	queue.push(protocol.Frame{ID: 10, Data: []byte{1}, Keyframe: true})
	frame, ok := queue.pop(context.Background())
	if !ok || frame.QueueEnqueuedAt.IsZero() {
		t.Fatal("queued frame is missing its enqueue timestamp")
	}
	if wait := time.Since(frame.QueueEnqueuedAt); wait < 0 {
		t.Fatalf("queue timestamp is in the future: %s", wait)
	}
}

func TestDisconnectedPeerReportsStatusAndReleasesInput(t *testing.T) {
	var events []map[string]any
	p := &peer{
		queues:     []*frameQueue{newFrameQueue()},
		audioQueue: newAudioQueue(),
		ctx:        context.Background(),
		emit: func(value any) {
			event, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("unexpected event type %T", value)
			}
			events = append(events, event)
		},
	}
	p.connected.Store(true)
	p.audioAvailable.Store(true)
	p.audioEnabled.Store(true)
	p.queues[0].push(protocol.Frame{ID: 1, Data: []byte{1}, Keyframe: true})
	p.audioQueue.push([]byte{2})

	p.handleConnectionState(webrtc.PeerConnectionStateDisconnected)

	if p.connected.Load() {
		t.Fatal("disconnected peer still reports connected")
	}
	if len(p.queues[0].frames) != 0 {
		t.Fatal("disconnected peer retained queued video")
	}
	if len(p.audioQueue.frames) != 0 {
		t.Fatal("disconnected peer retained queued audio")
	}
	if len(events) != 2 || events[0]["type"] != "status" || events[0]["state"] != "disconnected" || events[1]["type"] != "release" {
		t.Fatalf("disconnect did not report status and release input: %#v", events)
	}
	p.handleConnectionState(webrtc.PeerConnectionStateConnected)
	if len(p.audioQueue.frames) != 0 {
		t.Fatal("reconnected peer retained audio from the previous connection")
	}
	p.enqueueAudio([]byte{3})
	frame, ok := p.audioQueue.pop()
	if !ok || len(frame) != 1 || frame[0] != 3 {
		t.Fatalf("reconnected peer did not accept new audio: %v", frame)
	}
}

func TestAudioEnqueueIsSerializedWithDisconnect(t *testing.T) {
	p := &peer{
		audioQueue: newAudioQueue(),
		ctx:        context.Background(),
		emit:       func(any) {},
	}
	p.connected.Store(true)
	p.audioAvailable.Store(true)
	p.audioEnabled.Store(true)

	const producers = 32
	start := make(chan struct{})
	var writers sync.WaitGroup
	writers.Add(producers)
	for range producers {
		go func() {
			defer writers.Done()
			<-start
			p.enqueueAudio([]byte{1})
		}()
	}
	close(start)
	p.handleConnectionState(webrtc.PeerConnectionStateDisconnected)
	writers.Wait()
	if queued := len(p.audioQueue.frames); queued != 0 {
		t.Fatalf("disconnected peer retained %d racing audio frames", queued)
	}
}

func TestAudioGenerationInvalidatesInFlightFrames(t *testing.T) {
	p := &peer{audioQueue: newAudioQueue(), ctx: context.Background(), emit: func(any) {}}
	p.setAudioConnectionState(true)
	p.setAudioState(true, true)

	p.audioMu.Lock()
	connectedGeneration := p.audioGeneration
	p.audioMu.Unlock()
	if !p.audioWriteAllowed(connectedGeneration) {
		t.Fatal("current audio generation was rejected")
	}

	p.setAudioState(true, false)
	if p.audioWriteAllowed(connectedGeneration) {
		t.Fatal("mute transition did not invalidate the in-flight audio frame")
	}
	p.setAudioState(true, true)
	p.audioMu.Lock()
	unmutedGeneration := p.audioGeneration
	p.audioMu.Unlock()
	if !p.audioWriteAllowed(unmutedGeneration) {
		t.Fatal("new audio generation was rejected after unmute")
	}

	p.setAudioConnectionState(false)
	if p.audioWriteAllowed(unmutedGeneration) {
		t.Fatal("disconnect did not invalidate the in-flight audio frame")
	}
}

func TestAudioStateChangeDoesNotWaitForRTPWrite(t *testing.T) {
	writer := &blockingTrackLocalWriter{started: make(chan struct{}), release: make(chan struct{})}
	track, trackContext := newBlockingAudioTrack(t, writer)
	p := &peer{audioQueue: newAudioQueue(), audioTrack: track, ctx: context.Background(), emit: func(any) {}}
	p.connected.Store(true)

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- p.writeAudioPacket(0, media.Sample{Data: []byte{1}, Duration: 20 * time.Millisecond})
	}()
	<-writer.started

	stateDone := make(chan struct{})
	go func() {
		p.setAudioConnectionState(false)
		close(stateDone)
	}()
	select {
	case <-stateDone:
	case <-time.After(time.Second):
		writer.releaseOnce.Do(func() { close(writer.release) })
		t.Fatal("audio state change waited for the blocked RTP write")
	}
	writer.releaseOnce.Do(func() { close(writer.release) })
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
	if err := track.Unbind(trackContext); err != nil {
		t.Fatal(err)
	}
}

func TestUnlockedAudioTrackUnbindDoesNotWaitForBlockedRTPWrite(t *testing.T) {
	writer := &blockingTrackLocalWriter{started: make(chan struct{}), release: make(chan struct{})}
	track, trackContext := newBlockingAudioTrack(t, writer)

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- track.WriteSample(media.Sample{Data: []byte{1}, Duration: 20 * time.Millisecond})
	}()
	<-writer.started

	unbindDone := make(chan error, 1)
	go func() {
		unbindDone <- track.Unbind(trackContext)
	}()
	select {
	case err := <-unbindDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		writer.releaseOnce.Do(func() { close(writer.release) })
		t.Fatal("audio track unbind waited for the blocked RTP write")
	}
	select {
	case err := <-writeDone:
		t.Fatalf("RTP write unexpectedly ended before transport release: %v", err)
	default:
	}
	writer.releaseOnce.Do(func() { close(writer.release) })
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
}

func TestPeerCloseStopsICEBeforeClosingPeerConnection(t *testing.T) {
	writer := &blockingTrackLocalWriter{started: make(chan struct{}), release: make(chan struct{})}
	defer writer.releaseOnce.Do(func() { close(writer.release) })
	track, trackContext := newBlockingAudioTrack(t, writer)
	writeDone := make(chan error, 1)
	go func() {
		writeDone <- track.WriteSample(media.Sample{Data: []byte{1}, Duration: 20 * time.Millisecond})
	}()
	<-writer.started

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	ice := pc.SCTP().Transport().ICETransport()
	closeCalled := false
	closeErr := stopICEBeforePeerClose(func() error {
		if err := ice.Stop(); err != nil {
			return err
		}
		// The test writer models the shared ICE transport releasing an RTP send.
		// The PeerConnection close operation must begin only after this release.
		writer.releaseOnce.Do(func() { close(writer.release) })
		return nil
	}, func() error {
		closeCalled = true
		select {
		case err := <-writeDone:
			if err != nil {
				t.Errorf("blocked RTP write returned an error: %v", err)
			}
		case <-time.After(time.Second):
			t.Error("peer connection close began before the blocked RTP write was released")
		}
		return pc.Close()
	})
	if !closeCalled {
		t.Fatal("peer connection close was not called")
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err := track.Unbind(trackContext); err != nil {
		t.Fatal(err)
	}
}

func TestWebRTCVideoAndValidatedControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	emitted := make(chan []byte, 100)
	failed := make(chan struct{}, 1)
	p, err := newPeer(ctx, nil, false, 1, func(value any) {
		b, _ := json.Marshal(value)
		select {
		case emitted <- b:
		default:
		}
	}, func() {
		select {
		case failed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	initialScreens := []ScreenDescriptor{{Index: 0, Name: "화면 1", Width: 1920, Height: 1080}}
	if err := p.sendScreens(initialScreens); err != nil {
		t.Fatal(err)
	}
	// The native capture stream starts before a viewer negotiates. These frames
	// must not hit an unbound SRTP writer and abort the pending connection.
	for range 10 {
		p.enqueue(protocol.Frame{ID: 1, Data: []byte{0, 0, 0, 1, 0x65, 0x88}, Keyframe: true, Duration: time.Second / 60})
	}
	if len(p.queues[0].frames) != 0 {
		t.Fatal("queued frames before DTLS connected")
	}
	settings := webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(true)
	viewer, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Close()
	if _, err = viewer.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		t.Fatal(err)
	}
	control, err := viewer.CreateDataChannel("control", nil)
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan struct{})
	control.OnOpen(func() { close(opened) })
	pongs := make(chan string, 1)
	screenUpdates := make(chan []ScreenDescriptor, 8)
	control.OnMessage(func(message webrtc.DataChannelMessage) {
		var screenMessage struct {
			Type    string             `json:"type"`
			Screens []ScreenDescriptor `json:"screens"`
		}
		if json.Unmarshal(message.Data, &screenMessage) == nil && screenMessage.Type == "screens" {
			screenUpdates <- screenMessage.Screens
			return
		}
		if !strings.Contains(string(message.Data), "frame-presented-ack") && !strings.Contains(string(message.Data), `"type":"pong"`) {
			return
		}
		select {
		case pongs <- string(message.Data):
		default:
		}
	})
	received := make(chan uint32, 1)
	viewer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		packet, _, readErr := track.ReadRTP()
		if readErr == nil && len(packet.Payload) > 0 {
			select {
			case received <- packet.Timestamp:
			default:
			}
		}
	})
	offer, err := viewer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(viewer)
	if err = viewer.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gathered:
	case <-ctx.Done():
		t.Fatal("viewer ICE timed out")
	}
	answer, err := p.answer(viewer.LocalDescription().SDP)
	if err != nil {
		t.Fatal(err)
	}
	if err = viewer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-opened:
	case <-ctx.Done():
		t.Fatal("control channel did not open")
	}
	select {
	case screens := <-screenUpdates:
		if len(screens) != 1 || screens[0] != initialScreens[0] {
			t.Fatalf("open-time screen selection = %+v, want %+v", screens, initialScreens)
		}
	case <-ctx.Done():
		t.Fatal("control open did not replay the current screen selection")
	}
	updatedScreens := []ScreenDescriptor{{Index: 0, Name: "화면 1", Width: 1280, Height: 720}}
	if err := p.sendScreens(updatedScreens); err != nil {
		t.Fatal(err)
	}
	for replay := 0; replay < 2; replay++ {
		if replay == 1 {
			if err := p.sendCurrentScreens(); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case screens := <-screenUpdates:
			if len(screens) != 1 || screens[0] != updatedScreens[0] {
				t.Fatalf("screen selection update = %+v, want %+v", screens, updatedScreens)
			}
		case <-ctx.Done():
			t.Fatal("current screen selection was not delivered")
		}
	}
	p.enqueue(protocol.Frame{
		ID: 42, Data: []byte{0, 0, 0, 1, 0x65, 0x88, 0x84, 0x21}, Keyframe: true, Duration: time.Second / 60,
		HasCaptureTiming: true, CaptureToEncodeCallback: 250 * time.Microsecond,
		EncodeCallbackLatency: 200 * time.Microsecond,
	})
	select {
	case timestamp := <-received:
		if err = control.SendText(fmt.Sprintf(`{"type":"frame-presented","rtpTimestamp":%d}`, timestamp)); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("H264 RTP did not arrive")
	}
	select {
	case ack := <-pongs:
		if !strings.Contains(ack, `"type":"frame-presented-ack"`) ||
			!strings.Contains(ack, `"matched":true`) || !strings.Contains(ack, `"frameId":42`) {
			t.Fatalf("viewer frame acknowledgement did not resolve its host frame ID: %s", ack)
		}
	case <-ctx.Done():
		t.Fatal("missing frame correlation acknowledgement")
	}
	frameEventFound := false
	framePresentedEventFound := false
	for !frameEventFound || !framePresentedEventFound {
		select {
		case event := <-emitted:
			if strings.Contains(string(event), `"type":"frame-sent"`) {
				if !strings.Contains(string(event), `"captureToEncodeCallbackNs":250000`) ||
					!strings.Contains(string(event), `"encodeCallbackLatencyNs":200000`) ||
					!strings.Contains(string(event), `"queueWaitNs":`) ||
					!strings.Contains(string(event), `"trackWriteCallNs":`) {
					t.Fatalf("frame telemetry is missing host timing fields: %s", event)
				}
				frameEventFound = true
			}
			if strings.Contains(string(event), `"type":"frame-presented"`) {
				if !strings.Contains(string(event), `"matched":true`) ||
					!strings.Contains(string(event), `"frameId":42`) ||
					!strings.Contains(string(event), `"displayAckRoundTripNs":`) {
					t.Fatalf("frame presentation event is missing correlation data: %s", event)
				}
				framePresentedEventFound = true
			}
		case <-ctx.Done():
			t.Fatal("missing frame send/presentation event")
		}
	}
	if err = control.SendText(`{"type":"key","action":"down","code":"KeyA"}`); err != nil {
		t.Fatal(err)
	}
	found := false
	for !found {
		select {
		case event := <-emitted:
			found = strings.Contains(string(event), `"code":"KeyA"`)
		case <-ctx.Done():
			t.Fatal("validated key did not reach native pipe")
		}
	}
	if err = control.SendText(`{"type":"ping","id":123}`); err != nil {
		t.Fatal(err)
	}
	select {
	case pong := <-pongs:
		if !strings.Contains(pong, `"type":"pong"`) {
			t.Fatal(pong)
		}
	case <-ctx.Done():
		t.Fatal("missing pong")
	}
	if err = control.SendText(`{"type":"quality","bitrate":2000000}`); err != nil {
		t.Fatal(err)
	}
	found = false
	for !found {
		select {
		case event := <-emitted:
			found = strings.Contains(string(event), `"bps":2000000`)
		case <-ctx.Done():
			t.Fatal("quality did not reach encoder")
		}
	}
	if err = control.SendText(`{"type":"resize","width":1280,"height":720}`); err != nil {
		t.Fatal(err)
	}
	found = false
	for !found {
		select {
		case event := <-emitted:
			found = strings.Contains(string(event), `"type":"resize"`) &&
				strings.Contains(string(event), `"width":1280`) &&
				strings.Contains(string(event), `"height":720`)
		case <-ctx.Done():
			t.Fatal("resize request did not reach native host")
		}
	}
	if err = control.SendText(`{"type":"key","action":"down","code":"Execute"}`); err != nil {
		t.Fatal(err)
	}
	select {
	case <-failed:
	case <-ctx.Done():
		t.Fatal("malformed remote input did not terminate session")
	}
}

func TestWebRTCMultipleScreensUseSeparateTracksAndInputMetadata(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	emitted := make(chan map[string]any, 32)
	p, err := newPeer(ctx, nil, false, 2, func(value any) {
		if event, ok := value.(map[string]any); ok {
			select {
			case emitted <- event:
			default:
			}
		}
	}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	if err := p.sendScreens([]ScreenDescriptor{
		{Index: 0, Name: "화면 1", Width: 1920, Height: 1080},
		{Index: 1, Name: "화면 2", Width: 1280, Height: 1024},
	}); err != nil {
		t.Fatal(err)
	}

	settings := webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(true)
	viewer, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Close()
	for range 2 {
		if _, err := viewer.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
			Direction: webrtc.RTPTransceiverDirectionRecvonly,
		}); err != nil {
			t.Fatal(err)
		}
	}
	control, err := viewer.CreateDataChannel("control", nil)
	if err != nil {
		t.Fatal(err)
	}
	controlOpened := make(chan struct{})
	control.OnOpen(func() { close(controlOpened) })
	acknowledgements := make(chan string, 8)
	control.OnMessage(func(message webrtc.DataChannelMessage) {
		if message.IsString && strings.Contains(string(message.Data), "frame-presented-ack") {
			acknowledgements <- string(message.Data)
		}
	})
	type receivedFrame struct {
		screen    string
		timestamp uint32
	}
	frames := make(chan receivedFrame, 4)
	viewer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		packet, _, readErr := track.ReadRTP()
		if readErr == nil {
			frames <- receivedFrame{screen: track.ID(), timestamp: packet.Timestamp}
		}
	})
	offer, err := viewer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(viewer)
	if err = viewer.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gathered:
	case <-ctx.Done():
		t.Fatal("viewer ICE gathering timed out")
	}
	answer, err := p.answer(viewer.LocalDescription().SDP)
	if err != nil {
		t.Fatal(err)
	}
	if err = viewer.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-controlOpened:
	case <-ctx.Done():
		t.Fatal("screen control channel did not open")
	}
	for screen := 0; screen < 2; screen++ {
		p.enqueue(protocol.Frame{Screen: screen, ID: uint64(100 + screen),
			Data:     []byte{0, 0, 0, 1, 0x65, 0x88, byte(0x20 + screen)},
			Keyframe: true, Duration: time.Second / 60})
	}
	seen := map[string]uint32{}
	for len(seen) < 2 {
		select {
		case frame := <-frames:
			seen[frame.screen] = frame.timestamp
		case <-ctx.Done():
			t.Fatalf("received tracks = %v", seen)
		}
	}
	for screen, expectedID := range map[string]int{"screen-0": 100, "screen-1": 101} {
		if _, ok := seen[screen]; !ok {
			t.Fatalf("missing synthetic track %s: %v", screen, seen)
		}
		screenIndex := expectedID - 100
		if err := control.SendText(fmt.Sprintf(`{"type":"frame-presented","screen":%d,"rtpTimestamp":%d}`, screenIndex, seen[screen])); err != nil {
			t.Fatal(err)
		}
		select {
		case acknowledgement := <-acknowledgements:
			if !strings.Contains(acknowledgement, fmt.Sprintf(`"screen":%d`, screenIndex)) ||
				!strings.Contains(acknowledgement, `"matched":true`) ||
				!strings.Contains(acknowledgement, fmt.Sprintf(`"frameId":%d`, expectedID)) {
				t.Fatalf("screen %d correlation acknowledgement = %s", screenIndex, acknowledgement)
			}
		case <-ctx.Done():
			t.Fatalf("screen %d frame correlation timed out", screenIndex)
		}
	}
}
