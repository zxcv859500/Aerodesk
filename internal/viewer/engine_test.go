package viewer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/zxcv859500/Aerodesk/internal/audio"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
	"github.com/zxcv859500/Aerodesk/internal/relay"
	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

type nativeTestPacket struct {
	kind    byte
	payload []byte
}

func TestScreenIndexFromTrackID(t *testing.T) {
	for id, expected := range map[string]int{"screen": 0, "screen-0": 0, "screen-3": 3} {
		if actual, ok := screenIndexFromTrackID(id); !ok || actual != expected {
			t.Errorf("screenIndexFromTrackID(%q) = %d, %v; want %d", id, actual, ok, expected)
		}
	}
	for _, id := range []string{"", "video", "screen-4", "screen--1"} {
		if actual, ok := screenIndexFromTrackID(id); ok {
			t.Errorf("screenIndexFromTrackID(%q) = %d, want rejection", id, actual)
		}
	}
}

func TestEngineNegotiatesApprovedSessionAndReceivesH264AndControl(t *testing.T) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	claims := sessionauth.Claims{
		Version: 1, SessionID: strings.Repeat("1", 32), ClientID: strings.Repeat("2", 64),
		HostID: strings.Repeat("3", 64), PairID: strings.Repeat("4", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("6", 64), HostNonce: strings.Repeat("7", 64),
		Approval: "approved", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(2 * time.Minute).Unix(),
	}
	claims.Audience = "host"
	hostGrant, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	claims.Audience = "viewer"
	viewerGrant, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	service, err := relay.New(relay.Config{
		HostKey:          strings.Repeat("k", 32),
		SessionPublicKey: serverPublic,
		SessionActive:    func(string) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Handler())
	defer func() { _ = service.Close(); server.Close() }()

	relayURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	hostSocket, _, err := websocket.DefaultDialer.Dial(relayURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hostSocket.Close()
	if err := hostSocket.WriteJSON(signalMessage{
		Type: "session", Role: "host", Room: claims.SessionID, Authorization: hostGrant,
	}); err != nil {
		t.Fatal(err)
	}
	var hostReady signalMessage
	_ = hostSocket.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := hostSocket.ReadJSON(&hostReady); err != nil || hostReady.Type != "ready" {
		t.Fatalf("host ready message = %+v, %v", hostReady, err)
	}

	viewerInput, viewerInputWriter := io.Pipe()
	viewerOutputReader, viewerOutput := io.Pipe()
	defer viewerInputWriter.Close()
	defer viewerOutput.Close()
	packets := make(chan nativeTestPacket, 64)
	readerDone := make(chan struct{})
	go readNativeTestPackets(viewerOutputReader, packets, readerDone)
	engine, err := New(Config{
		RelayURL: relayURL, SessionID: claims.SessionID, Authorization: viewerGrant,
	}, viewerInput, viewerOutput)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engineDone := make(chan error, 1)
	go func() { engineDone <- engine.Run(ctx) }()

	var joined signalMessage
	_ = hostSocket.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := hostSocket.ReadJSON(&joined); err != nil || joined.Type != "peer-joined" {
		t.Fatalf("host peer join = %+v, %v", joined, err)
	}
	settings := webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(true)
	hostPC, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{
		ICEServers: joined.ICEServers,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer hostPC.Close()
	tracks := make([]*webrtc.TrackLocalStaticSample, 2)
	for screen := range tracks {
		tracks[screen], err = webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264}, fmt.Sprintf("screen-%d", screen), "synthetic-host",
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := hostPC.AddTrack(tracks[screen]); err != nil {
			t.Fatal(err)
		}
	}
	pcm := make([]byte, audio.PCMFrameBytes)
	for sample := 0; sample < audio.SamplesPerChannel; sample++ {
		value := int16(8_000)
		if sample%2 != 0 {
			value = -value
		}
		binary.LittleEndian.PutUint16(pcm[sample*audio.Channels*2:], uint16(value))
		binary.LittleEndian.PutUint16(pcm[(sample*audio.Channels+1)*2:], uint16(value))
	}
	encoder, err := audio.NewEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	opusPacket, err := encoder.EncodePCM(pcm)
	if err != nil {
		t.Fatal(err)
	}
	audioTrack, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: audio.SampleRate,
			Channels: audio.Channels, SDPFmtpLine: "minptime=10;useinbandfec=1"},
		"audio", "synthetic-host",
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hostPC.AddTrack(audioTrack); err != nil {
		t.Fatal(err)
	}
	clipboardReceived := make(chan string, 1)
	controlOpened := make(chan struct{}, 1)
	hostDataChannel := make(chan *webrtc.DataChannel, 1)
	hostPC.OnDataChannel(func(channel *webrtc.DataChannel) {
		channel.OnOpen(func() {
			select {
			case controlOpened <- struct{}{}:
			default:
			}
			select {
			case hostDataChannel <- channel:
			default:
			}
		})
		channel.OnMessage(func(message webrtc.DataChannelMessage) {
			if message.IsString {
				select {
				case clipboardReceived <- string(message.Data):
				default:
				}
			}
		})
	})

	var offer signalMessage
	_ = hostSocket.SetReadDeadline(time.Now().Add(15 * time.Second))
	if err := hostSocket.ReadJSON(&offer); err != nil || offer.Type != "offer" || offer.SDP == "" {
		t.Fatalf("viewer offer = %+v, %v", offer, err)
	}
	if err := hostPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		t.Fatal(err)
	}
	answer, err := hostPC.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(hostPC)
	if err := hostPC.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gathered:
	case <-time.After(15 * time.Second):
		t.Fatal("host ICE gathering timed out")
	}
	answer = *hostPC.LocalDescription()
	if err := hostSocket.WriteJSON(signalMessage{Type: "answer", SDP: answer.SDP, Session: offer.Session}); err != nil {
		t.Fatal(err)
	}

	connected := false
	deadline := time.After(15 * time.Second)
	for !connected {
		select {
		case packet := <-packets:
			if packet.kind == 4 {
				var event map[string]any
				if json.Unmarshal(packet.payload, &event) == nil && event["state"] == "connected" {
					connected = true
				}
			}
		case <-deadline:
			t.Fatal("viewer transport did not connect")
		}
	}
	audioDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(audio.FrameDurationMs * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-audioDone:
				return
			case <-ticker.C:
				if writeErr := audioTrack.WriteSample(media.Sample{
					Data: opusPacket, Duration: audio.FrameDurationMs * time.Millisecond,
				}); writeErr != nil {
					return
				}
			}
		}
	}()
	defer close(audioDone)

	frames := make(map[int]nativeTestPacket)
	frameDeadline := time.After(10 * time.Second)
	for len(frames) < len(tracks) {
		for _, track := range tracks {
			if err := track.WriteSample(media.Sample{
				Data: []byte{0, 0, 0, 1, 0x65, 0x88, 0x84}, Duration: 16 * time.Millisecond,
			}); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case packet := <-packets:
			if packet.kind == 3 {
				if len(packet.payload) <= 5 || packet.payload[0] >= protocol.MaxScreens {
					t.Fatalf("invalid native screen frame payload: %x", packet.payload)
				}
				frames[int(packet.payload[0])] = packet
			}
		case <-time.After(100 * time.Millisecond):
		case <-frameDeadline:
			t.Fatal("viewer did not receive a synthetic H.264 frame")
		}
	}
	for screen := range tracks {
		frame := frames[screen]
		if len(frame.payload) <= 9 || int(frame.payload[0]) != screen || binary.BigEndian.Uint32(frame.payload[1:5]) == 0 {
			t.Fatalf("invalid native frame payload for screen %d: %x", screen, frame.payload)
		}
		if !bytes.HasPrefix(frame.payload[5:], []byte{0, 0, 0, 1}) || frame.payload[9]&0x1f != 5 {
			t.Fatalf("screen %d received a non-IDR Annex-B access unit: %x", screen, frame.payload[5:])
		}
	}
	audioReceived := false
	audioDeadline := time.NewTimer(5 * time.Second)
	defer audioDeadline.Stop()
	for !audioReceived {
		select {
		case packet := <-packets:
			if packet.kind != 5 {
				continue
			}
			if len(packet.payload) != audio.PCMFrameBytes {
				t.Fatalf("native viewer audio payload bytes=%d", len(packet.payload))
			}
			audioReceived = true
		case <-audioDeadline.C:
			t.Fatal("native viewer did not decode a synthetic Opus audio frame")
		}
	}

	select {
	case <-controlOpened:
	case <-time.After(5 * time.Second):
		t.Fatal("viewer control data channel did not open")
	}
	channel := <-hostDataChannel
	if err := channel.SendText(`{"type":"screens","screens":[{"index":0,"name":"Synthetic primary","width":1280,"height":720},{"index":1,"name":"Synthetic secondary","width":640,"height":360}]}`); err != nil {
		t.Fatal(err)
	}
	metadataSeen := false
	screenDeadline := time.After(5 * time.Second)
	for !metadataSeen {
		select {
		case packet := <-packets:
			if packet.kind != 4 {
				continue
			}
			var event map[string]any
			if json.Unmarshal(packet.payload, &event) == nil && event["type"] == "screens" {
				metadataSeen = true
			}
		case <-screenDeadline:
			t.Fatal("viewer sidecar did not forward screen metadata")
		}
	}
	text := strings.Repeat("\"", 8*1024)
	command, _ := json.Marshal(map[string]string{"type": "clipboard-set", "text": text})
	if len(command) <= 16*1024 || len(command) > protocol.MaxControlMessageBytes {
		t.Fatalf("escaped clipboard command has unexpected size %d", len(command))
	}
	inputPacket := make([]byte, 5+len(command))
	binary.BigEndian.PutUint32(inputPacket[:4], uint32(len(command)+1))
	inputPacket[4] = 2
	copy(inputPacket[5:], command)
	if _, err := viewerInputWriter.Write(inputPacket); err != nil {
		t.Fatal(err)
	}
	select {
	case received := <-clipboardReceived:
		var input map[string]string
		if err := json.Unmarshal([]byte(received), &input); err != nil || input["type"] != "clipboard-set" || input["text"] != text {
			t.Fatalf("viewer control message = %q, %v", received, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("host did not receive viewer text control message")
	}

	cancel()
	_ = viewerInputWriter.Close()
	select {
	case err := <-engineDone:
		if err != nil {
			t.Fatalf("viewer engine stopped with error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("viewer engine did not stop after cancellation")
	}
	_ = viewerOutput.Close()
	select {
	case <-readerDone:
	case <-time.After(time.Second):
		t.Fatal("native packet reader did not stop")
	}
}

func TestRunPreservesRelayAndInputErrorsButHonorsParentCancellation(t *testing.T) {
	config := Config{
		RelayURL: "ws://127.0.0.1:1/ws", SessionID: strings.Repeat("a", 32), Authorization: "header.payload",
	}

	t.Run("relay connection error", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		engine, err := New(config, reader, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		err = engine.Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "relay connection failed") {
			t.Fatalf("Run() error = %v, want relay connection failure", err)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		ready := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer connection.Close()
			var joined signalMessage
			if connection.ReadJSON(&joined) != nil || joined.Type != "session" {
				return
			}
			if connection.WriteJSON(signalMessage{Type: "ready"}) != nil {
				return
			}
			close(ready)
			for {
				if _, _, err := connection.ReadMessage(); err != nil {
					return
				}
			}
		}))
		defer server.Close()
		config.RelayURL = "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		engine, err := New(config, reader, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		runDone := make(chan error, 1)
		go func() { runDone <- engine.Run(context.Background()) }()
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Fatal("viewer did not establish signaling before invalid input")
		}
		payload := []byte(`{"type":"invalid"}`)
		packet := make([]byte, 5+len(payload))
		binary.BigEndian.PutUint32(packet[:4], uint32(len(payload)+1))
		packet[4] = 2
		copy(packet[5:], payload)
		if _, err := writer.Write(packet); err != nil {
			t.Fatalf("write invalid input: %v", err)
		}
		select {
		case err := <-runDone:
			if err == nil || err.Error() != "invalid control event" {
				t.Fatalf("Run() error = %v, want invalid control event", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("viewer did not stop after invalid native input")
		}
	})

	t.Run("parent cancellation", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		engine, err := New(config, reader, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := engine.Run(ctx); err != nil {
			t.Fatalf("Run() after parent cancellation = %v, want nil", err)
		}
	})
}

func readNativeTestPackets(reader io.Reader, packets chan<- nativeTestPacket, done chan<- struct{}) {
	defer close(done)
	for {
		var header [4]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(header[:])
		if n == 0 || n > maxNativePacket {
			return
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(reader, data); err != nil {
			return
		}
		select {
		case packets <- nativeTestPacket{kind: data[0], payload: data[1:]}:
		case <-time.After(time.Second):
			return
		}
	}
}
