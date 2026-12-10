// Package relay provides authenticated, single-viewer WebRTC signaling.
// Desktop video and input travel separately over DTLS/SRTP/SCTP.
package relay

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

const maxMessageSize = 128 << 10
const embeddedViewerOrigin = "https://aerodesk-client.invalid"

// Config configures a relay. Put the HTTP handler behind a trusted HTTPS
// reverse proxy. Forwarded client-IP headers are deliberately not trusted.
type Config struct {
	HostKey          string
	TURNSecret       string
	TURNURLs         []string
	STUNURLs         []string
	MaxRooms         int
	MaxConnections   int
	AuthTimeout      time.Duration
	IdleTimeout      time.Duration
	PingInterval     time.Duration
	CredentialTTL    time.Duration
	SessionPublicKey ed25519.PublicKey
	SessionActive    func(string) bool
}

type iceServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type message struct {
	Type          string      `json:"type"`
	Role          string      `json:"role,omitempty"`
	Room          string      `json:"room,omitempty"`
	Token         string      `json:"token,omitempty"`
	HostKey       string      `json:"hostKey,omitempty"`
	Authorization string      `json:"authorization,omitempty"`
	SDP           string      `json:"sdp,omitempty"`
	Session       string      `json:"session,omitempty"`
	Message       string      `json:"message,omitempty"`
	ICEServers    []iceServer `json:"iceServers,omitempty"`
}

type room struct {
	host          *peer
	viewer        *peer
	tokenHash     [sha256.Size]byte
	offered       bool
	answered      bool
	session       string
	nativeSession bool
	authorization sessionauth.Claims
	expiryTimer   *time.Timer
}

type attempt struct {
	tokens float64
	last   time.Time
}

// Server is safe for concurrent use. Close it on shutdown: net/http Shutdown
// does not close upgraded WebSocket connections.
type Server struct {
	config   Config
	hostHash [sha256.Size]byte
	mu       sync.Mutex
	rooms    map[string]*room
	peers    map[*peer]struct{}
	attempts map[string]attempt
	pending  int
	closed   bool
}

type peer struct {
	server *Server
	conn   *websocket.Conn
	queue  chan message
	done   chan struct{}
	once   sync.Once
	roomID string
	role   string
}

// New rejects incomplete TURN configuration rather than advertising unusable
// credentials or accidentally operating an open TURN server.
func New(config Config) (*Server, error) {
	if len(config.HostKey) < 32 {
		return nil, errors.New("AERODESK_HOST_KEY must contain at least 32 characters")
	}
	if len(config.TURNURLs) > 0 && len(config.TURNSecret) < 32 {
		return nil, errors.New("TURN URLs require AERODESK_TURN_SECRET of at least 32 characters")
	}
	if len(config.TURNURLs) == 0 && config.TURNSecret != "" {
		return nil, errors.New("AERODESK_TURN_SECRET requires TURN URLs")
	}
	for _, value := range config.TURNURLs {
		if !validICEURL(value, "turn", "turns") {
			return nil, errors.New("invalid TURN URL")
		}
	}
	for _, value := range config.STUNURLs {
		if !validICEURL(value, "stun", "stuns") {
			return nil, errors.New("invalid STUN URL")
		}
	}
	if config.MaxRooms <= 0 {
		config.MaxRooms = 128
	}
	if config.MaxConnections <= 0 {
		config.MaxConnections = 512
	}
	if config.AuthTimeout <= 0 {
		config.AuthTimeout = 5 * time.Second
	}
	if config.IdleTimeout <= 0 {
		config.IdleTimeout = 90 * time.Second
	}
	if config.PingInterval <= 0 {
		config.PingInterval = 25 * time.Second
	}
	if config.PingInterval >= config.IdleTimeout {
		return nil, errors.New("ping interval must be less than idle timeout")
	}
	if config.CredentialTTL <= 0 {
		config.CredentialTTL = 12 * time.Hour
	}
	if config.CredentialTTL > 24*time.Hour || config.CredentialTTL < time.Minute {
		return nil, errors.New("TURN credential TTL must be between one minute and 24 hours")
	}
	if len(config.SessionPublicKey) != 0 && len(config.SessionPublicKey) != ed25519.PublicKeySize {
		return nil, errors.New("session authorization public key must be an Ed25519 key")
	}
	hash := sha256.Sum256([]byte(config.HostKey))
	config.HostKey = ""
	config.STUNURLs = append([]string(nil), config.STUNURLs...)
	config.TURNURLs = append([]string(nil), config.TURNURLs...)
	config.SessionPublicKey = append(ed25519.PublicKey(nil), config.SessionPublicKey...)
	return &Server{config: config, hostHash: hash, rooms: make(map[string]*room), peers: make(map[*peer]struct{}), attempts: make(map[string]attempt)}, nil
}

func validICEURL(raw string, schemes ...string) bool {
	if len(raw) > 2048 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.Opaque == "" || strings.ContainsAny(u.Opaque, " \t\r\n@") {
		return false
	}
	for _, scheme := range schemes {
		if u.Scheme == scheme {
			return true
		}
	}
	return false
}

// Handler serves /ws. Mount it there alongside the viewer assets.
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.serveHTTP) }

func sameOrigin(r *http.Request) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		return true
	} // Native hosts authenticate separately.
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || !strings.EqualFold(u.Host, r.Host) {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	// The external connection must use HTTPS even though a reverse proxy
	// usually reaches this handler over HTTP. Plain HTTP is development-only.
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && r.TLS == nil && (strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback()))
}

func websocketOriginAllowed(r *http.Request) bool {
	// This is only the WebView2 app's reserved local origin. The websocket
	// handshake still requires a valid role-specific credential after upgrade.
	return sameOrigin(r) || r.Header.Get("Origin") == embeddedViewerOrigin
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet || !websocketOriginAllowed(r) {
		http.Error(w, "request rejected", http.StatusForbidden)
		return
	}
	if !s.admit(r.RemoteAddr) {
		http.Error(w, "relay unavailable", http.StatusTooManyRequests)
		return
	}
	u := websocket.Upgrader{CheckOrigin: websocketOriginAllowed, HandshakeTimeout: s.config.AuthTimeout}
	conn, err := u.Upgrade(w, r, nil)
	if err != nil {
		s.mu.Lock()
		s.pending--
		s.mu.Unlock()
		return
	}
	p := &peer{server: s, conn: conn, queue: make(chan message, 16), done: make(chan struct{})}
	s.mu.Lock()
	s.pending--
	if s.closed {
		s.mu.Unlock()
		p.close()
		return
	}
	s.peers[p] = struct{}{}
	s.mu.Unlock()
	defer s.remove(p)
	defer p.close()
	conn.SetReadLimit(8192)
	_ = conn.SetReadDeadline(time.Now().Add(s.config.AuthTimeout))
	kind, payload, err := conn.ReadMessage()
	var hello message
	if err != nil || kind != websocket.TextMessage || json.Unmarshal(payload, &hello) != nil {
		return
	}
	if hello.Role != "host" && hello.Role != "viewer" {
		p.reject("authentication failed")
		return
	}
	if hello.Type == "session" {
		origin := r.Header.Get("Origin")
		// WebView2 serves its bundled viewer from this reserved virtual origin.
		// Only viewer sessions may use it; browser pages cannot resolve .invalid,
		// and the signed session grant remains mandatory.
		allowedEmbeddedViewer := hello.Role == "viewer" && origin == embeddedViewerOrigin
		if (origin != "" && !sameOrigin(r) && !allowedEmbeddedViewer) || len(s.config.SessionPublicKey) != ed25519.PublicKeySize || s.config.SessionActive == nil {
			p.reject("authentication failed")
			return
		}
		claims, err := sessionauth.Verify(s.config.SessionPublicKey, hello.Authorization, hello.Role, time.Now())
		if err != nil || hello.Room != claims.SessionID || !s.config.SessionActive(claims.SessionID) {
			p.reject("authentication failed")
			return
		}
		ice, err := s.iceServersForSession(claims)
		if err != nil {
			p.reject("relay unavailable")
			return
		}
		if err := s.registerSession(p, hello.Role, claims, ice); err != nil {
			p.reject(err.Error())
			return
		}
	} else {
		// The reserved WebView2 origin is exclusively for signed native sessions;
		// do not let it enter the legacy bearer-link protocol.
		if r.Header.Get("Origin") == embeddedViewerOrigin || hello.Type != "hello" || !isHex(hello.Room, 32) || !isHex(hello.Token, 64) ||
			(hello.Role == "viewer" && r.Header.Get("Origin") == "") {
			p.reject("authentication failed")
			return
		}
		if hello.Role == "host" {
			candidate := sha256.Sum256([]byte(hello.HostKey))
			if subtle.ConstantTimeCompare(candidate[:], s.hostHash[:]) != 1 {
				p.reject("authentication failed")
				return
			}
		}
		ice, err := s.iceServers()
		if err != nil {
			p.reject("relay unavailable")
			return
		}
		if err := s.register(p, hello, ice); err != nil {
			p.reject(err.Error())
			return
		}
	}
	conn.SetReadLimit(maxMessageSize)
	_ = conn.SetReadDeadline(time.Now().Add(s.config.IdleTimeout))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(s.config.IdleTimeout)) })
	go p.writeLoop()
	budget, last := 20.0, time.Now()
	for {
		kind, payload, err := conn.ReadMessage()
		if err != nil {
			return
		}
		now := time.Now()
		budget = min(20, budget+now.Sub(last).Seconds()*5)
		last = now
		if kind != websocket.TextMessage || budget < 1 {
			return
		}
		budget--
		var m message
		if err := json.Unmarshal(payload, &m); err != nil {
			return
		}
		if !s.forward(p, m) {
			return
		}
	}
}

func isHex(value string, size int) bool {
	if len(value) != size {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

// admit bounds unauthenticated sockets and connection churn. Use RemoteAddr
// directly; arbitrary X-Forwarded-For must not bypass these limits.
func (s *Server) admit(remoteAddr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(s.peers)+s.pending >= s.config.MaxConnections {
		return false
	}
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	now := time.Now()
	a, exists := s.attempts[ip]
	if !exists {
		if len(s.attempts) >= 4096 {
			for key, previous := range s.attempts {
				if now.Sub(previous.last) > 2*time.Minute {
					delete(s.attempts, key)
				}
			}
			if len(s.attempts) >= 4096 {
				return false
			}
		}
		a = attempt{tokens: 60, last: now}
	}
	a.tokens = min(60, a.tokens+now.Sub(a.last).Seconds())
	a.last = now
	if a.tokens < 1 {
		s.attempts[ip] = a
		return false
	}
	a.tokens--
	s.attempts[ip] = a
	s.pending++
	return true
}

func (s *Server) register(p *peer, hello message, ice []iceServer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("relay unavailable")
	}
	r := s.rooms[hello.Room]
	tokenHash := sha256.Sum256([]byte(hello.Token))
	if hello.Role == "host" {
		if r != nil || len(s.rooms) >= s.config.MaxRooms {
			return errors.New("session unavailable")
		}
		r = &room{host: p, tokenHash: tokenHash}
		s.rooms[hello.Room] = r
	} else {
		// A missing room still performs a constant-time comparison.
		var expected [sha256.Size]byte
		if r != nil {
			expected = r.tokenHash
		}
		if subtle.ConstantTimeCompare(expected[:], tokenHash[:]) != 1 || r == nil {
			return errors.New("authentication failed")
		}
		if r.viewer != nil {
			return errors.New("session unavailable")
		}
		// A host may have waited for hours. Refresh its TURN credentials for
		// each viewer join instead of reusing those sent at host registration.
		hostICE, err := s.iceServers()
		if err != nil {
			return errors.New("relay unavailable")
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return errors.New("relay unavailable")
		}
		r.viewer = p
		r.offered, r.answered = false, false
		r.session = hex.EncodeToString(nonce[:])
		r.host.send(message{Type: "peer-joined", Session: r.session, ICEServers: hostICE})
	}
	p.roomID, p.role = hello.Room, hello.Role
	p.send(message{Type: "ready", ICEServers: ice})
	return nil
}

func (s *Server) registerSession(p *peer, role string, claims sessionauth.Claims, ice []iceServer) error {
	roomID := "session:" + claims.SessionID
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.config.SessionActive == nil || !s.config.SessionActive(claims.SessionID) ||
		(role != "host" && role != "viewer") {
		return errors.New("authentication failed")
	}
	p.role = role
	r := s.rooms[roomID]
	newRoom := r == nil
	if newRoom {
		if len(s.rooms) >= s.config.MaxRooms {
			return errors.New("session unavailable")
		}
		r = &room{nativeSession: true, authorization: claims}
		s.rooms[roomID] = r
	} else if !r.nativeSession || !sameSessionAuthorization(r.authorization, claims) {
		return errors.New("authentication failed")
	}
	if role == "host" {
		if r.host != nil {
			return errors.New("session unavailable")
		}
		r.host = p
	} else {
		if r.viewer != nil {
			return errors.New("session unavailable")
		}
		r.viewer = p
	}
	p.roomID = roomID
	if !p.send(message{Type: "ready", ICEServers: ice}) {
		return errors.New("relay unavailable")
	}
	if r.host != nil && r.viewer != nil {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			stopRoomExpiry(r)
			delete(s.rooms, roomID)
			r.host.close()
			r.viewer.close()
			return errors.New("relay unavailable")
		}
		r.offered, r.answered = false, false
		r.session = hex.EncodeToString(nonce[:])
		hostICE := ice
		if role == "viewer" {
			var err error
			hostICE, err = s.iceServersForSession(claims)
			if err != nil {
				delete(s.rooms, roomID)
				r.host.close()
				r.viewer.close()
				return errors.New("relay unavailable")
			}
		}
		joined := message{Type: "peer-joined", Session: r.session, ICEServers: hostICE}
		if !r.host.send(joined) || !r.viewer.send(message{Type: "peer-joined", Session: r.session}) {
			stopRoomExpiry(r)
			delete(s.rooms, roomID)
			r.host.close()
			r.viewer.close()
			return errors.New("relay unavailable")
		}
	}
	if newRoom {
		remaining := time.Until(time.Unix(claims.ExpiresAt, 0))
		r.expiryTimer = time.AfterFunc(max(remaining, time.Millisecond), func() {
			s.CloseSession(claims.SessionID)
		})
	}
	return nil
}

func stopRoomExpiry(r *room) {
	if r != nil && r.expiryTimer != nil {
		r.expiryTimer.Stop()
		r.expiryTimer = nil
	}
}

func sameSessionAuthorization(left, right sessionauth.Claims) bool {
	left.Audience, right.Audience = "", ""
	return left == right
}

// CloseSession immediately tears down signaling peers for a revoked or ended
// native session without affecting browser bearer-link rooms.
func (s *Server) CloseSession(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	roomID := "session:" + sessionID
	r := s.rooms[roomID]
	if r == nil || !r.nativeSession {
		return
	}
	stopRoomExpiry(r)
	delete(s.rooms, roomID)
	if r.host != nil {
		r.host.close()
	}
	if r.viewer != nil {
		r.viewer.close()
	}
}

func (s *Server) forward(p *peer, m message) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rooms[p.roomID]
	if r == nil || (r.host != p && r.viewer != p) {
		return false
	}
	switch {
	case p.role == "viewer" && m.Type == "offer":
		if r.host == nil || r.offered || len(m.SDP) == 0 || len(m.SDP) > 96<<10 {
			return false
		}
		r.offered = true
		return r.host.send(message{Type: "offer", SDP: m.SDP, Session: r.session})
	case p.role == "host" && m.Type == "answer":
		if r.viewer == nil {
			return true
		} // Viewer may leave during ICE gathering.
		if m.Session != r.session {
			return true // A previous viewer's ICE gathering may finish late.
		}
		if !r.offered || r.answered || len(m.SDP) == 0 || len(m.SDP) > 96<<10 {
			return false
		}
		r.answered = true
		return r.viewer.send(message{Type: "answer", SDP: m.SDP, Session: r.session})
	case p.role == "host" && m.Type == "disconnect":
		if m.Session != "" && m.Session != r.session {
			return true
		}
		if r.viewer != nil {
			r.viewer.close()
		}
		return true
	default:
		return false
	}
}

func (s *Server) remove(p *peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.peers, p)
	r := s.rooms[p.roomID]
	if r == nil {
		return
	}
	if r.host == p {
		stopRoomExpiry(r)
		delete(s.rooms, p.roomID)
		if r.viewer != nil {
			r.viewer.close()
		}
	} else if r.viewer == p {
		r.viewer = nil
		r.offered, r.answered = false, false
		if r.host != nil {
			r.host.send(message{Type: "peer-left", Session: r.session})
		}
		r.session = ""
	}
}

func (p *peer) close() { p.once.Do(func() { close(p.done); _ = p.conn.Close() }) }

// send only enqueues, so it is safe while the server state mutex is held. A
// stalled peer loses its session instead of accumulating unbounded messages.
func (p *peer) send(m message) bool {
	select {
	case <-p.done:
		return false
	default:
	}
	select {
	case p.queue <- m:
		return true
	default:
		p.close()
		return false
	}
}

// reject runs before writeLoop starts, preserving one WebSocket writer.
func (p *peer) reject(reason string) {
	_ = p.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_ = p.conn.WriteJSON(message{Type: "error", Message: reason})
}

func (p *peer) writeLoop() {
	ticker := time.NewTicker(p.server.config.PingInterval)
	defer ticker.Stop()
	defer p.close()
	for {
		select {
		case <-p.done:
			return
		case m := <-p.queue:
			_ = p.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := p.conn.WriteJSON(m); err != nil {
				return
			}
		case <-ticker.C:
			if err := p.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return
			}
		}
	}
}

func (s *Server) iceServers() ([]iceServer, error) {
	return s.iceServersWithTTL(s.config.CredentialTTL)
}

func (s *Server) iceServersForSession(claims sessionauth.Claims) ([]iceServer, error) {
	remaining := time.Until(time.Unix(claims.ExpiresAt, 0))
	if remaining <= 0 {
		return nil, errors.New("session authorization expired")
	}
	if remaining > s.config.CredentialTTL {
		remaining = s.config.CredentialTTL
	}
	return s.iceServersWithTTL(remaining)
}

func (s *Server) iceServersWithTTL(ttl time.Duration) ([]iceServer, error) {
	if ttl <= 0 {
		return nil, errors.New("invalid ICE credential lifetime")
	}
	servers := make([]iceServer, 0, 2)
	if len(s.config.STUNURLs) > 0 {
		servers = append(servers, iceServer{URLs: s.config.STUNURLs})
	}
	if len(s.config.TURNURLs) > 0 {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return nil, err
		}
		username := strconv.FormatInt(time.Now().Add(ttl).Unix(), 10) + ":" + hex.EncodeToString(nonce[:])
		mac := hmac.New(sha1.New, []byte(s.config.TURNSecret))
		_, _ = mac.Write([]byte(username))
		servers = append(servers, iceServer{URLs: s.config.TURNURLs, Username: username, Credential: base64.StdEncoding.EncodeToString(mac.Sum(nil))})
	}
	return servers, nil
}

// Close revokes every room, including unauthenticated connections.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	for p := range s.peers {
		p.close()
	}
	for _, r := range s.rooms {
		stopRoomExpiry(r)
	}
	s.rooms = make(map[string]*room)
	return nil
}

// String contains only non-sensitive configuration for diagnostics.
func (s *Server) String() string {
	return fmt.Sprintf("AeroDesk relay (rooms limit %d, TURN %t)", s.config.MaxRooms, len(s.config.TURNURLs) > 0)
}
