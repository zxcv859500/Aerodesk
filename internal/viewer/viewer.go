// Package viewer connects a native AeroDesk client to one approved session.
package viewer

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/zxcv859500/Aerodesk/internal/audio"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

const maxNativePacket = 8 << 20

var sessionPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Config struct {
	RelayURL      string
	SessionID     string
	Authorization string
	ForceRelay    bool
}

func (c Config) Validate() error {
	u, err := url.Parse(c.RelayURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "/ws" {
		return errors.New("relay URL must be wss://your-server/ws")
	}
	loopback := u.Hostname() == "localhost"
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		loopback = ip.IsLoopback()
	}
	if u.Scheme != "wss" && !(u.Scheme == "ws" && loopback) {
		return errors.New("unencrypted signaling is only allowed on loopback")
	}
	if !sessionPattern.MatchString(c.SessionID) || len(c.Authorization) == 0 ||
		len(c.Authorization) > 8192 || strings.ContainsAny(c.Authorization, "\r\n") ||
		strings.Count(c.Authorization, ".") != 1 {
		return errors.New("invalid paired viewer authorization")
	}
	return nil
}

type signalMessage struct {
	Type          string             `json:"type"`
	Role          string             `json:"role,omitempty"`
	Room          string             `json:"room,omitempty"`
	Authorization string             `json:"authorization,omitempty"`
	SDP           string             `json:"sdp,omitempty"`
	Session       string             `json:"session,omitempty"`
	Message       string             `json:"message,omitempty"`
	ICEServers    []webrtc.ICEServer `json:"iceServers,omitempty"`
}

type offerResult struct {
	pc  *webrtc.PeerConnection
	sdp string
	err error
}

type Engine struct {
	config Config
	input  io.Reader
	output io.Writer
	outMu  sync.Mutex
	mu     sync.Mutex
	data   *webrtc.DataChannel
}

func New(config Config, input io.Reader, output io.Writer) (*Engine, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if input == nil || output == nil {
		return nil, errors.New("input and output pipes are required")
	}
	return &Engine{config: config, input: input, output: output}, nil
}

func (e *Engine) emit(kind byte, payload []byte) error {
	if len(payload)+1 > maxNativePacket {
		return errors.New("native viewer packet exceeds limit")
	}
	packet := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(packet[:4], uint32(len(payload)+1))
	packet[4] = kind
	copy(packet[5:], payload)
	e.outMu.Lock()
	defer e.outMu.Unlock()
	_, err := e.output.Write(packet)
	return err
}

func (e *Engine) status(state, message string) {
	data, _ := json.Marshal(map[string]string{"type": "status", "state": state, "message": message})
	_ = e.emit(4, data)
}

func (e *Engine) Run(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	commands := make(chan []byte, 16)
	inputDone := make(chan error, 1)
	go func() {
		for {
			packet, err := protocol.ReadPacket(e.input)
			if err != nil {
				inputDone <- err
				cancel()
				return
			}
			if packet.Type != 2 {
				inputDone <- errors.New("unexpected native viewer input")
				cancel()
				return
			}
			if _, err := protocol.ParseInput(packet.Payload); err != nil {
				inputDone <- err
				cancel()
				return
			}
			select {
			case commands <- packet.Payload:
			case <-ctx.Done():
				return
			}
		}
	}()
	e.status("connecting", "Connecting to approved session")
	err := e.connect(ctx, commands)
	parentCancelled := parent.Err() != nil
	cancel()
	if parentCancelled {
		return nil
	}
	select {
	case inputErr := <-inputDone:
		if errors.Is(inputErr, io.EOF) {
			return nil
		}
		if inputErr != nil {
			return inputErr
		}
	default:
	}
	return err
}

func (e *Engine) connect(ctx context.Context, commands <-chan []byte) error {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second, Proxy: nil}
	connection, response, err := dialer.DialContext(ctx, e.config.RelayURL, nil)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return errors.New("relay connection failed")
	}
	defer connection.Close()
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stop()
	connection.SetReadLimit(128 << 10)
	_ = connection.SetReadDeadline(time.Now().Add(75 * time.Second))
	connection.SetPongHandler(func(string) error { return connection.SetReadDeadline(time.Now().Add(75 * time.Second)) })
	write := func(message signalMessage) error {
		_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return connection.WriteJSON(message)
	}
	if err := write(signalMessage{
		Type: "session", Role: "viewer", Room: e.config.SessionID, Authorization: e.config.Authorization,
	}); err != nil {
		return errors.New("relay authentication failed")
	}
	connectionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	messages := make(chan signalMessage, 8)
	readError := make(chan error, 1)
	go func() {
		for {
			var message signalMessage
			if readErr := connection.ReadJSON(&message); readErr != nil {
				select {
				case readError <- readErr:
				case <-connectionCtx.Done():
				}
				return
			}
			_ = connection.SetReadDeadline(time.Now().Add(75 * time.Second))
			select {
			case messages <- message:
			case <-connectionCtx.Done():
				return
			}
		}
	}()
	answers := make(chan offerResult, 1)
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	var pc *webrtc.PeerConnection
	defer func() {
		e.mu.Lock()
		e.data = nil
		e.mu.Unlock()
		if pc != nil {
			_ = pc.Close()
		}
	}()
	ready := false
	offerStarted := false
	var sessionID string
	startOffer := func() error {
		if !ready || pc == nil || offerStarted || !sessionPattern.MatchString(sessionID) {
			return errors.New("peer session is not ready")
		}
		offerStarted = true
		localOffer, offerErr := pc.CreateOffer(nil)
		if offerErr != nil {
			return offerErr
		}
		gathered := webrtc.GatheringCompletePromise(pc)
		if err := pc.SetLocalDescription(localOffer); err != nil {
			return err
		}
		currentPC := pc
		go func() {
			timer := time.NewTimer(20 * time.Second)
			defer timer.Stop()
			var result offerResult
			result.pc = currentPC
			select {
			case <-gathered:
				if local := currentPC.LocalDescription(); local != nil {
					result.sdp = local.SDP
				} else {
					result.err = errors.New("missing local offer")
				}
			case <-timer.C:
				result.err = errors.New("ICE gathering timed out")
			case <-connectionCtx.Done():
				return
			}
			select {
			case answers <- result:
			case <-connectionCtx.Done():
			}
		}()
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readError:
			return err
		case <-ticker.C:
			if err := connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return errors.New("relay connection lost")
			}
		case command := <-commands:
			e.mu.Lock()
			channel := e.data
			e.mu.Unlock()
			if channel != nil && channel.ReadyState() == webrtc.DataChannelStateOpen {
				if err := channel.SendText(string(command)); err != nil {
					return errors.New("control channel failed")
				}
			}
		case result := <-answers:
			if result.pc != pc {
				continue
			}
			if result.err != nil {
				return errors.New("WebRTC offer failed")
			}
			if err := write(signalMessage{Type: "offer", SDP: result.sdp}); err != nil {
				return errors.New("relay signaling failed")
			}
		case message := <-messages:
			switch message.Type {
			case "ready":
				if ready {
					return errors.New("duplicate relay ready")
				}
				ready = true
				pc, err = e.newPeer(connectionCtx, message.ICEServers)
				if err != nil {
					return errors.New("WebRTC setup failed")
				}
				e.status("waiting", "Waiting for host signaling")
			case "peer-joined":
				if !ready || pc == nil || !sessionPattern.MatchString(message.Session) || offerStarted {
					return errors.New("invalid peer join")
				}
				sessionID = message.Session
				if err := startOffer(); err != nil {
					return errors.New("WebRTC offer failed")
				}
			case "answer":
				if !ready || pc == nil || !offerStarted || message.Session != sessionID || len(message.SDP) == 0 || len(message.SDP) > 100<<10 {
					return errors.New("invalid relay answer")
				}
				if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: message.SDP}); err != nil {
					return errors.New("invalid WebRTC answer")
				}
			case "error":
				return errors.New("relay rejected the approved session")
			case "peer-left":
				return errors.New("host disconnected from the approved session")
			default:
				return errors.New("unexpected relay message")
			}
		}
	}
}

func (e *Engine) newPeer(ctx context.Context, ice []webrtc.ICEServer) (*webrtc.PeerConnection, error) {
	settings := webrtc.SettingEngine{}
	settings.SetIncludeLoopbackCandidate(true)
	settings.SetICETimeouts(8*time.Second, 15*time.Second, 2*time.Second)
	configuration := webrtc.Configuration{ICEServers: ice}
	if e.config.ForceRelay {
		configuration.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(configuration)
	if err != nil {
		return nil, err
	}
	for range protocol.MaxScreens {
		if _, err = pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
			Direction: webrtc.RTPTransceiverDirectionRecvonly,
		}); err != nil {
			_ = pc.Close()
			return nil, err
		}
	}
	if _, err = pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionRecvonly,
	}); err != nil {
		_ = pc.Close()
		return nil, err
	}
	channel, err := pc.CreateDataChannel("control", nil)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	e.mu.Lock()
	e.data = channel
	e.mu.Unlock()
	channel.OnOpen(func() { e.status("connected", "Connected to host") })
	channel.OnMessage(func(message webrtc.DataChannelMessage) {
		if !message.IsString || len(message.Data) > protocol.MaxControlMessageBytes {
			return
		}
		_ = e.emit(4, message.Data)
	})
	channel.OnClose(func() { e.status("disconnected", "Host control channel closed") })
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			e.mu.Lock()
			channel := e.data
			e.mu.Unlock()
			if channel != nil && channel.ReadyState() == webrtc.DataChannelStateOpen {
				e.status("connected", "Connected to host")
			}
		case webrtc.PeerConnectionStateDisconnected:
			e.status("disconnected", "Host connection interrupted")
		case webrtc.PeerConnectionStateFailed:
			e.status("error", "WebRTC connection failed")
		}
	})
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeAudio && strings.EqualFold(track.Codec().MimeType, webrtc.MimeTypeOpus) {
			go e.readAudio(ctx, track)
			return
		}
		if track.Kind() != webrtc.RTPCodecTypeVideo || track.Codec().MimeType != webrtc.MimeTypeH264 {
			return
		}
		screen, ok := screenIndexFromTrackID(track.ID())
		if !ok {
			return
		}
		go e.readVideo(ctx, track, screen)
	})
	return pc, nil
}

func (e *Engine) readAudio(ctx context.Context, track *webrtc.TrackRemote) {
	decoder, err := audio.NewDecoder()
	if err != nil {
		return
	}
	defer decoder.Close()
	var previousSequence uint16
	hasPrevious := false
	for {
		packet, _, readErr := track.ReadRTP()
		if readErr != nil || ctx.Err() != nil {
			return
		}
		if hasPrevious {
			missing, accept := audioSequenceGap(previousSequence, packet.SequenceNumber)
			if !accept {
				continue
			}
			for range missing {
				concealed, concealErr := decoder.ConcealFrame()
				if concealErr != nil || e.emit(5, concealed) != nil {
					return
				}
			}
		}
		previousSequence = packet.SequenceNumber
		hasPrevious = true
		frame, decodeErr := decoder.DecodePacket(packet.Payload)
		if decodeErr != nil {
			continue
		}
		if e.emit(5, frame) != nil {
			return
		}
	}
}

func screenIndexFromTrackID(id string) (int, bool) {
	if id == "screen" {
		return 0, true // Compatibility with the original single-track host.
	}
	if !strings.HasPrefix(id, "screen-") {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimPrefix(id, "screen-"))
	return index, err == nil && index >= 0 && index < protocol.MaxScreens
}

func (e *Engine) readVideo(ctx context.Context, track *webrtc.TrackRemote, screen int) {
	assembler := &h264RTPAssembler{}
	var lastTimestamp uint32
	hasLastTimestamp := false
	for {
		packet, _, err := track.ReadRTP()
		if err != nil || ctx.Err() != nil {
			return
		}
		frame, err := assembler.push(h264RTPPacket{
			sequenceNumber: packet.SequenceNumber,
			timestamp:      packet.Timestamp,
			marker:         packet.Marker,
			payload:        packet.Payload,
		})
		if err != nil || len(frame) == 0 {
			continue
		}
		duration := uint32(16_667)
		if hasLastTimestamp {
			if measured := h264DurationMicroseconds(packet.Timestamp - lastTimestamp); measured > 0 {
				duration = measured
			}
		}
		lastTimestamp = packet.Timestamp
		hasLastTimestamp = true
		payload := make([]byte, 5+len(frame))
		payload[0] = byte(screen)
		binary.BigEndian.PutUint32(payload[1:5], duration)
		copy(payload[5:], frame)
		if err := e.emit(3, payload); err != nil {
			return
		}
	}
}
