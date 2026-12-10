// Package host connects the native capture process to a remote WebRTC viewer.
package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

type Config struct {
	RelayURL      string
	Room          string
	Token         string
	HostKey       string
	SessionID     string
	Authorization string
	ForceRelay    bool
}

var ErrSessionAuthorizationRejected = errors.New("paired session authorization was ended or revoked")

var roomPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var tokenPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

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
	if c.SessionID != "" {
		if !roomPattern.MatchString(c.SessionID) || len(c.Authorization) == 0 || len(c.Authorization) > 8192 ||
			strings.ContainsAny(c.Authorization, "\r\n") || strings.Count(c.Authorization, ".") != 1 ||
			c.Room != "" || c.Token != "" || c.HostKey != "" {
			return errors.New("invalid paired session authorization")
		}
		return nil
	}
	if c.Authorization != "" {
		return errors.New("paired session authorization requires a session ID")
	}
	if !roomPattern.MatchString(c.Room) || !tokenPattern.MatchString(c.Token) {
		return errors.New("invalid room or session token")
	}
	if len(c.HostKey) < 32 || len(c.HostKey) > 1024 {
		return errors.New("host registration key must contain 32 to 1024 characters")
	}
	return nil
}

// RandomCredentials is useful to embedders; the Mac app independently uses SecRandomCopyBytes.
func RandomCredentials() (room, token string, err error) {
	var data [48]byte
	if _, err = rand.Read(data[:]); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(data[:16]), hex.EncodeToString(data[16:]), nil
}

type signalMessage struct {
	Session       string             `json:"session,omitempty"`
	Type          string             `json:"type"`
	Role          string             `json:"role,omitempty"`
	Room          string             `json:"room,omitempty"`
	Token         string             `json:"token,omitempty"`
	HostKey       string             `json:"hostKey,omitempty"`
	Authorization string             `json:"authorization,omitempty"`
	SDP           string             `json:"sdp,omitempty"`
	Message       string             `json:"message,omitempty"`
	ICEServers    []webrtc.ICEServer `json:"iceServers,omitempty"`
}

type Engine struct {
	config         Config
	input          io.Reader
	output         io.Writer
	outMu          sync.Mutex
	mu             sync.Mutex
	peer           *peer
	commands       chan struct{}
	failures       chan *peer
	screensMu      sync.RWMutex
	screens        []ScreenDescriptor
	audioAvailable atomic.Bool
	audioEnabled   atomic.Bool
}

func New(config Config, input io.Reader, output io.Writer) (*Engine, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if input == nil || output == nil {
		return nil, errors.New("input and output pipes are required")
	}
	return &Engine{config: config, input: input, output: output, commands: make(chan struct{}, 1), failures: make(chan *peer, 4)}, nil
}

func (e *Engine) emit(value any) {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	_ = json.NewEncoder(e.output).Encode(value)
}

func (e *Engine) status(state, message string) {
	e.emit(map[string]string{"type": "status", "state": state, "message": message})
}

func (e *Engine) current() *peer { e.mu.Lock(); defer e.mu.Unlock(); return e.peer }

func (e *Engine) setPeer(next *peer) {
	e.mu.Lock()
	old := e.peer
	e.peer = next
	e.mu.Unlock()
	if old != nil && old != next {
		e.emit(map[string]string{"type": "release"})
		old.close()
	}
}

func (e *Engine) readInput() error {
	for {
		packet, err := protocol.ReadPacket(e.input)
		if err != nil {
			return err
		}
		switch packet.Type {
		case 1:
			frame, err := protocol.ParseFrame(packet.Payload)
			if err != nil {
				return err
			}
			if p := e.current(); p != nil {
				p.enqueue(frame)
			}
		case 3:
			frame, err := protocol.ParseAudioFrame(packet.Payload)
			if err != nil {
				return err
			}
			if p := e.current(); p != nil {
				p.enqueueAudio(frame)
			}
		case 2:
			var command struct {
				Type      string             `json:"type"`
				Text      string             `json:"text,omitempty"`
				Screens   []ScreenDescriptor `json:"screens,omitempty"`
				Available *bool              `json:"available,omitempty"`
				Enabled   *bool              `json:"enabled,omitempty"`
			}
			if len(packet.Payload) > protocol.MaxControlMessageBytes || json.Unmarshal(packet.Payload, &command) != nil {
				return errors.New("invalid host command")
			}
			switch command.Type {
			case "disconnect":
				select {
				case e.commands <- struct{}{}:
				default:
				}
			case "clipboard-text":
				if len(command.Text) > protocol.MaxClipboardText {
					return errors.New("invalid clipboard text")
				}
				if p := e.current(); p != nil {
					_ = p.sendClipboard(command.Text)
				}
			case "screens":
				if err := e.setScreens(command.Screens); err != nil {
					return errors.New("invalid screen selection")
				}
			case "audio-state":
				if command.Available == nil || command.Enabled == nil || (*command.Enabled && !*command.Available) {
					return errors.New("invalid audio state")
				}
				e.audioAvailable.Store(*command.Available)
				e.audioEnabled.Store(*command.Enabled)
				if p := e.current(); p != nil {
					p.setAudioState(*command.Available, *command.Enabled)
				}
			default:
				return errors.New("invalid host command")
			}
		}
	}
}

func (e *Engine) setScreens(screens []ScreenDescriptor) error {
	if err := validateScreens(screens); err != nil {
		return err
	}
	e.screensMu.Lock()
	e.screens = append([]ScreenDescriptor(nil), screens...)
	e.screensMu.Unlock()
	if p := e.current(); p != nil {
		_ = p.sendScreens(screens)
	}
	return nil
}

func (e *Engine) currentScreens() []ScreenDescriptor {
	e.screensMu.RLock()
	defer e.screensMu.RUnlock()
	return append([]ScreenDescriptor(nil), e.screens...)
}

func countVideoTracks(sdp string) int {
	count := 0
	for _, line := range strings.Split(sdp, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "m=video ") {
			count++
		}
	}
	return count
}

func (e *Engine) Run(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer e.setPeer(nil)
	inputDone := make(chan error, 1)
	go func() { err := e.readInput(); inputDone <- err; cancel() }()
	backoff := time.Second
	for ctx.Err() == nil {
		e.status("connecting", "Connecting to rendezvous server")
		started := time.Now()
		err := e.connect(ctx)
		e.setPeer(nil)
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, ErrSessionAuthorizationRejected) {
			return err
		}
		e.status("disconnected", "Signaling unavailable; reconnecting")
		_ = err // Never include signaling payloads or secrets in logs/status.
		if time.Since(started) > 30*time.Second {
			backoff = time.Second
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
		if backoff < 15*time.Second {
			backoff *= 2
			if backoff > 15*time.Second {
				backoff = 15 * time.Second
			}
		}
	}
	select {
	case err := <-inputDone:
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("native pipe: %w", err)
		}
	default:
	}
	return nil
}

type answerResult struct {
	peer *peer
	sdp  string
	err  error
}

func (e *Engine) connect(ctx context.Context) error {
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
	connection.SetReadLimit(128 * 1024)
	_ = connection.SetReadDeadline(time.Now().Add(75 * time.Second))
	connection.SetPongHandler(func(string) error { return connection.SetReadDeadline(time.Now().Add(75 * time.Second)) })
	connection.SetPingHandler(func(message string) error {
		_ = connection.SetReadDeadline(time.Now().Add(75 * time.Second))
		return connection.WriteControl(websocket.PongMessage, []byte(message), time.Now().Add(5*time.Second))
	})
	write := func(message signalMessage) error {
		_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return connection.WriteJSON(message)
	}
	hello := signalMessage{Type: "hello", Role: "host", Room: e.config.Room, Token: e.config.Token, HostKey: e.config.HostKey}
	if e.config.SessionID != "" {
		hello.Type, hello.Room, hello.Authorization = "session", e.config.SessionID, e.config.Authorization
		hello.Token, hello.HostKey = "", ""
	}
	if err = write(hello); err != nil {
		return err
	}
	connectionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	messages := make(chan signalMessage, 8)
	readError := make(chan error, 1)
	go func() {
		for {
			var message signalMessage
			if readErr := connection.ReadJSON(&message); readErr != nil {
				readError <- readErr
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
	answers := make(chan answerResult, 4)
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	var ice []webrtc.ICEServer
	ready := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err = <-readError:
			return err
		case <-ticker.C:
			if err = connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return err
			}
		case <-e.commands:
			e.setPeer(nil)
			e.status("ready", "Viewer disconnected locally")
			if err = write(signalMessage{Type: "disconnect"}); err != nil {
				return err
			}
		case failed := <-e.failures:
			if failed != nil && failed == e.current() {
				e.setPeer(nil)
				e.status("ready", "Viewer connection ended")
				if err = write(signalMessage{Type: "disconnect", Session: failed.signalID}); err != nil {
					return err
				}
			}
		case answer := <-answers:
			if answer.peer != e.current() {
				continue
			}
			if answer.err != nil {
				e.setPeer(nil)
				e.status("ready", "Could not negotiate video; check TURN configuration")
				if err = write(signalMessage{Type: "disconnect", Session: answer.peer.signalID}); err != nil {
					return err
				}
				continue
			}
			if err = write(signalMessage{Type: "answer", SDP: answer.sdp, Session: answer.peer.signalID}); err != nil {
				return err
			}
		case message := <-messages:
			switch message.Type {
			case "ready":
				if ready {
					return errors.New("duplicate ready")
				}
				ready = true
				ice = message.ICEServers
				e.status("ready", "Ready for a viewer")
			case "peer-joined":
				e.setPeer(nil)
				ice = message.ICEServers
			case "peer-left":
				e.setPeer(nil)
				e.status("ready", "Viewer disconnected")
			case "offer":
				if !ready || !roomPattern.MatchString(message.Session) || len(message.SDP) == 0 || len(message.SDP) > 100*1024 {
					return errors.New("invalid offer")
				}
				screenCount := countVideoTracks(message.SDP)
				if screenCount < 1 || screenCount > protocol.MaxScreens {
					return errors.New("invalid screen offer")
				}
				e.setPeer(nil)
				var p *peer
				p, err = newPeer(connectionCtx, ice, e.config.ForceRelay, screenCount, func(value any) {
					e.mu.Lock()
					defer e.mu.Unlock()
					if e.peer == p {
						e.emit(value)
					}
				}, func() {
					select {
					case e.failures <- p:
					default:
					}
				})
				if err != nil {
					return err
				}
				p.signalID = message.Session
				p.setAudioState(e.audioAvailable.Load(), e.audioEnabled.Load())
				if err = p.sendScreens(e.currentScreens()); err != nil {
					p.close()
					return errors.New("invalid host screen selection")
				}
				e.setPeer(p)
				e.emit(map[string]any{"type": "screen-capacity", "count": screenCount})
				go func(p *peer, sdp string) {
					answer, answerErr := p.answer(sdp)
					select {
					case answers <- answerResult{peer: p, sdp: answer, err: answerErr}:
					case <-connectionCtx.Done():
					}
				}(p, message.SDP)
			case "error":
				if e.config.SessionID != "" {
					return ErrSessionAuthorizationRejected
				}
				return errors.New("relay rejected signaling")
			default:
				return errors.New("unexpected relay message")
			}
		}
	}
}
