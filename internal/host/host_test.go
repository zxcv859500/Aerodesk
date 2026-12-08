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
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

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
		queue: newFrameQueue(),
		emit: func(value any) {
			event, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("unexpected event type %T", value)
			}
			events = append(events, event)
		},
	}
	p.connected.Store(true)
	p.queue.push(protocol.Frame{ID: 1, Data: []byte{1}, Keyframe: true})

	p.handleConnectionState(webrtc.PeerConnectionStateDisconnected)

	if p.connected.Load() {
		t.Fatal("disconnected peer still reports connected")
	}
	if len(p.queue.frames) != 0 {
		t.Fatal("disconnected peer retained queued video")
	}
	if len(events) != 2 || events[0]["type"] != "status" || events[0]["state"] != "disconnected" || events[1]["type"] != "release" {
		t.Fatalf("disconnect did not report status and release input: %#v", events)
	}
}

func TestWebRTCVideoAndValidatedControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	emitted := make(chan []byte, 100)
	failed := make(chan struct{}, 1)
	p, err := newPeer(ctx, nil, false, func(value any) {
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
	// The native capture stream starts before a viewer negotiates. These frames
	// must not hit an unbound SRTP writer and abort the pending connection.
	for range 10 {
		p.enqueue(protocol.Frame{ID: 1, Data: []byte{0, 0, 0, 1, 0x65, 0x88}, Keyframe: true, Duration: time.Second / 60})
	}
	if len(p.queue.frames) != 0 {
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
	control.OnMessage(func(message webrtc.DataChannelMessage) {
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
