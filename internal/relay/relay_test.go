package relay

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const testKey = "0123456789abcdef0123456789abcdef"
const testRoom = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const testToken = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

type harness struct {
	server *Server
	http   *httptest.Server
}

func setup(t *testing.T, configure func(*Config)) *harness {
	t.Helper()
	cfg := Config{HostKey: testKey}
	if configure != nil {
		configure(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{server: s, http: httptest.NewServer(s.Handler())}
	t.Cleanup(func() { _ = s.Close(); h.http.Close() })
	return h
}

func (h *harness) dial(t *testing.T, origin bool) *websocket.Conn {
	t.Helper()
	header := http.Header{}
	if origin {
		header.Set("Origin", h.http.URL)
	}
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", header)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func read(t *testing.T, c *websocket.Conn, kind string) message {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var m message
	if err := c.ReadJSON(&m); err != nil {
		t.Fatalf("read %s: %v", kind, err)
	}
	if m.Type != kind {
		t.Fatalf("expected type %s, got %s (%s)", kind, m.Type, m.Message)
	}
	return m
}

func send(t *testing.T, c *websocket.Conn, m message) {
	t.Helper()
	if err := c.WriteJSON(m); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) host(t *testing.T) *websocket.Conn {
	t.Helper()
	c := h.dial(t, false)
	send(t, c, message{Type: "hello", Role: "host", Room: testRoom, Token: testToken, HostKey: testKey})
	read(t, c, "ready")
	return c
}

func (h *harness) viewer(t *testing.T) *websocket.Conn {
	t.Helper()
	c := h.dial(t, true)
	send(t, c, message{Type: "hello", Role: "viewer", Room: testRoom, Token: testToken})
	read(t, c, "ready")
	return c
}

func closed(t *testing.T, c *websocket.Conn) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("expected closed WebSocket")
	} else if e, ok := err.(interface{ Timeout() bool }); ok && e.Timeout() {
		t.Fatal("WebSocket timed out instead of closing")
	}
}

func eventually(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("state did not settle")
}

func TestOfferAnswerAndViewerReconnect(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	viewer := h.viewer(t)
	read(t, host, "peer-joined")
	// Forward only SDP and type: untrusted extra credentials are never relayed.
	send(t, viewer, message{Type: "offer", SDP: "v=0\r\no=viewer", HostKey: "do-not-forward", Session: "viewer-must-not-choose"})
	offer := read(t, host, "offer")
	if offer.SDP != "v=0\r\no=viewer" || offer.HostKey != "" || !isHex(offer.Session, 32) {
		t.Fatal("unexpected forwarded offer")
	}
	send(t, host, message{Type: "answer", SDP: "v=0\r\no=host", Session: offer.Session})
	if answer := read(t, viewer, "answer"); answer.SDP != "v=0\r\no=host" {
		t.Fatal("answer changed")
	}
	_ = viewer.Close()
	read(t, host, "peer-left")
	second := h.viewer(t)
	read(t, host, "peer-joined")
	send(t, second, message{Type: "offer", SDP: "fresh offer"})
	newOffer := read(t, host, "offer")
	if newOffer.SDP != "fresh offer" || newOffer.Session == offer.Session {
		t.Fatal("reconnect offer missing")
	}
	send(t, host, message{Type: "answer", SDP: "fresh answer", Session: newOffer.Session})
	read(t, second, "answer")
}

func TestHostDisconnectRevokesViewerAndRoom(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	viewer := h.viewer(t)
	read(t, host, "peer-joined")
	_ = host.Close()
	closed(t, viewer)
	eventually(t, func() bool { h.server.mu.Lock(); defer h.server.mu.Unlock(); return len(h.server.rooms) == 0 })
	late := h.dial(t, true)
	send(t, late, message{Type: "hello", Role: "viewer", Room: testRoom, Token: testToken})
	if read(t, late, "error").Message != "authentication failed" {
		t.Fatal("room revocation failed")
	}
}

func TestViewerReconnectChurnReleasesRelayResources(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	lastSession := ""
	// The limiter allows 60 connections per source IP; one host and these 50
	// sequential viewers keep this churn test below that independent boundary.
	for cycle := 0; cycle < 50; cycle++ {
		viewer := h.viewer(t)
		joined := read(t, host, "peer-joined")
		if joined.Session == "" || joined.Session == lastSession {
			t.Fatalf("cycle %d reused an invalid session ID", cycle)
		}
		lastSession = joined.Session

		if err := viewer.Close(); err != nil {
			t.Fatalf("cycle %d close viewer: %v", cycle, err)
		}
		left := read(t, host, "peer-left")
		if left.Session != joined.Session {
			t.Fatalf("cycle %d peer-left session = %q, want %q", cycle, left.Session, joined.Session)
		}
		eventually(t, func() bool {
			h.server.mu.Lock()
			defer h.server.mu.Unlock()
			r := h.server.rooms[testRoom]
			return len(h.server.peers) == 1 && len(h.server.rooms) == 1 &&
				r != nil && r.viewer == nil && r.session == ""
		})
	}

	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		h.server.mu.Lock()
		defer h.server.mu.Unlock()
		return len(h.server.peers) == 0 && len(h.server.rooms) == 0
	})
}

func TestHostKickKeepsHostAvailable(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	viewer := h.viewer(t)
	read(t, host, "peer-joined")
	send(t, host, message{Type: "disconnect"})
	closed(t, viewer)
	read(t, host, "peer-left")
	h.viewer(t)
	read(t, host, "peer-joined")
}

func TestAuthenticationRejectsUnknownRoomAndBadTokenUniformly(t *testing.T) {
	h := setup(t, nil)
	h.host(t)
	for _, credentials := range [][2]string{{testRoom, strings.Repeat("c", 64)}, {strings.Repeat("d", 32), testToken}} {
		c := h.dial(t, true)
		send(t, c, message{Type: "hello", Role: "viewer", Room: credentials[0], Token: credentials[1]})
		m := read(t, c, "error")
		if m.Message != "authentication failed" || len(m.ICEServers) != 0 {
			t.Fatal("authentication revealed session or TURN information")
		}
		closed(t, c)
	}
}

func TestHostRegistrationRequiresSeparateSecret(t *testing.T) {
	h := setup(t, nil)
	c := h.dial(t, false)
	send(t, c, message{Type: "hello", Role: "host", Room: testRoom, Token: testToken, HostKey: testToken})
	if read(t, c, "error").Message != "authentication failed" {
		t.Fatal("bad host key accepted")
	}
	h.server.mu.Lock()
	defer h.server.mu.Unlock()
	if len(h.server.rooms) != 0 || h.server.config.HostKey != "" {
		t.Fatal("room created or raw registration key retained")
	}
}

func TestMalformedCredentialsAndMissingViewerOrigin(t *testing.T) {
	for _, tc := range []struct {
		name, role, room, token string
		origin                  bool
	}{
		{"short room", "host", "aa", testToken, false},
		{"uppercase token", "host", testRoom, strings.ToUpper(testToken), false},
		{"nonhex token", "host", testRoom, strings.Repeat("z", 64), false},
		{"unknown role", "administrator", testRoom, testToken, true},
		{"missing origin", "viewer", testRoom, testToken, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setup(t, nil)
			c := h.dial(t, tc.origin)
			send(t, c, message{Type: "hello", Role: tc.role, Room: tc.room, Token: tc.token, HostKey: testKey})
			read(t, c, "error")
			closed(t, c)
		})
	}
}

func TestCrossOriginHandshakeRejected(t *testing.T) {
	h := setup(t, nil)
	for _, origin := range []string{"https://attacker.example", "null", h.http.URL + ".attacker.example", h.http.URL + "?trick=1", h.http.URL + "/unexpected"} {
		header := http.Header{"Origin": []string{origin}}
		c, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", header)
		if err == nil {
			_ = c.Close()
			t.Fatal("cross-origin handshake accepted")
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("unexpected status for bad origin: %v", resp)
		}
	}
}

func TestPublicViewerOriginRequiresHTTPSBehindProxy(t *testing.T) {
	for _, tc := range []struct {
		host, origin string
		want         bool
	}{
		{"remote.example", "https://remote.example", true},
		{"remote.example", "http://remote.example", false},
		{"remote.example", "https://other.example", false},
		{"localhost:3000", "http://localhost:3000", true},
		{"127.0.0.1:3000", "http://127.0.0.1:3000", true},
		{"[::1]:3000", "http://[::1]:3000", true},
		{"192.168.1.1:3000", "http://192.168.1.1:3000", false},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/ws", nil)
		r.Header.Set("Origin", tc.origin)
		if got := sameOrigin(r); got != tc.want {
			t.Errorf("origin %q host %q: got %t, want %t", tc.origin, tc.host, got, tc.want)
		}
	}
}

func TestOneViewerPerRoomUnderConcurrentClaims(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	var wg sync.WaitGroup
	results := make(chan message, 8)
	connections := make([]*websocket.Conn, 8)
	for i := range connections {
		connections[i] = h.dial(t, true)
		wg.Add(1)
		go func(c *websocket.Conn) {
			defer wg.Done()
			_ = c.WriteJSON(message{Type: "hello", Role: "viewer", Room: testRoom, Token: testToken})
			_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
			var m message
			_ = c.ReadJSON(&m)
			results <- m
		}(connections[i])
	}
	wg.Wait()
	close(results)
	ready, rejected := 0, 0
	for m := range results {
		if m.Type == "ready" {
			ready++
		} else if m.Type == "error" && m.Message == "session unavailable" {
			rejected++
		}
	}
	if ready != 1 || rejected != 7 {
		t.Fatalf("ready=%d rejected=%d", ready, rejected)
	}
	read(t, host, "peer-joined")
}

func TestDuplicateHostCannotReplaceSession(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	duplicate := h.dial(t, false)
	send(t, duplicate, message{Type: "hello", Role: "host", Room: testRoom, Token: strings.Repeat("c", 64), HostKey: testKey})
	read(t, duplicate, "error")
	h.viewer(t)
	read(t, host, "peer-joined")
}

func TestRoleAndNegotiationStateEnforced(t *testing.T) {
	for _, kind := range []string{"answer", "disconnect", "hello"} {
		t.Run(kind, func(t *testing.T) {
			h := setup(t, nil)
			host := h.host(t)
			viewer := h.viewer(t)
			read(t, host, "peer-joined")
			send(t, viewer, message{Type: kind, SDP: "not permitted"})
			closed(t, viewer)
			read(t, host, "peer-left")
		})
	}
	t.Run("second offer", func(t *testing.T) {
		h := setup(t, nil)
		host := h.host(t)
		viewer := h.viewer(t)
		read(t, host, "peer-joined")
		send(t, viewer, message{Type: "offer", SDP: "first"})
		read(t, host, "offer")
		send(t, viewer, message{Type: "offer", SDP: "second"})
		closed(t, viewer)
		read(t, host, "peer-left")
	})
	t.Run("answer before offer", func(t *testing.T) {
		h := setup(t, nil)
		host := h.host(t)
		viewer := h.viewer(t)
		joined := read(t, host, "peer-joined")
		send(t, host, message{Type: "answer", SDP: "unsolicited", Session: joined.Session})
		closed(t, host)
		closed(t, viewer)
	})
}

func TestStaleAnswerAndDisconnectCannotAffectNewViewer(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	first := h.viewer(t)
	firstJoined := read(t, host, "peer-joined")
	send(t, first, message{Type: "offer", SDP: "first viewer"})
	firstOffer := read(t, host, "offer")
	if firstJoined.Session != firstOffer.Session {
		t.Fatal("offer session differs from joined notification")
	}
	_ = first.Close()
	left := read(t, host, "peer-left")
	if left.Session != firstOffer.Session {
		t.Fatal("leave notification lost session")
	}
	second := h.viewer(t)
	read(t, host, "peer-joined")
	send(t, second, message{Type: "offer", SDP: "second viewer"})
	secondOffer := read(t, host, "offer")
	if secondOffer.Session == firstOffer.Session {
		t.Fatal("session IDs reused")
	}
	// Old negotiation completion/failure can race the next offer. Neither
	// may forward media fingerprints or revoke the new viewer's session.
	send(t, host, message{Type: "answer", SDP: "stale answer", Session: firstOffer.Session})
	send(t, host, message{Type: "disconnect", Session: firstOffer.Session})
	send(t, host, message{Type: "answer", SDP: "missing session"})
	send(t, host, message{Type: "answer", SDP: "current answer", Session: secondOffer.Session})
	if answer := read(t, second, "answer"); answer.SDP != "current answer" {
		t.Fatal("stale negotiation escaped session isolation")
	}
}

func TestTURNRESTCredentialAuthenticatesAndExpires(t *testing.T) {
	secret := strings.Repeat("s", 32)
	h := setup(t, func(c *Config) {
		c.TURNURLs = []string{"turn:turn.example:3478?transport=udp", "turns:turn.example:5349?transport=tcp"}
		c.STUNURLs = []string{"stun:turn.example:3478"}
		c.TURNSecret = secret
		c.CredentialTTL = time.Hour
	})
	c := h.dial(t, false)
	send(t, c, message{Type: "hello", Role: "host", Room: testRoom, Token: testToken, HostKey: testKey})
	m := read(t, c, "ready")
	if len(m.ICEServers) != 2 {
		t.Fatalf("ICE server count %d", len(m.ICEServers))
	}
	turn := m.ICEServers[1]
	parts := strings.Split(turn.Username, ":")
	if len(parts) != 2 || !isHex(parts[1], 32) {
		t.Fatal("malformed expiring username")
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Until(time.Unix(expiry, 0)) < 59*time.Minute || time.Until(time.Unix(expiry, 0)) > time.Hour {
		t.Fatal("invalid credential expiry")
	}
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(turn.Username))
	if turn.Credential != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("credential incompatible with coturn REST authentication")
	}
	viewer := h.dial(t, true)
	send(t, viewer, message{Type: "hello", Role: "viewer", Room: testRoom, Token: testToken})
	viewerReady := read(t, viewer, "ready")
	joined := read(t, c, "peer-joined")
	if len(joined.ICEServers) != 2 || joined.ICEServers[1].Username == turn.Username || joined.ICEServers[1].Username == viewerReady.ICEServers[1].Username {
		t.Fatal("joining viewer must refresh host TURN credentials independently")
	}
	other, err := h.server.iceServers()
	if err != nil || other[1].Username == turn.Username {
		t.Fatal("TURN username should have independent random suffix")
	}
}

func TestAuthenticationTimeoutAndMessageBounds(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		h := setup(t, func(c *Config) { c.AuthTimeout = 40 * time.Millisecond })
		c := h.dial(t, false)
		closed(t, c)
	})
	t.Run("large hello", func(t *testing.T) {
		h := setup(t, nil)
		c := h.dial(t, false)
		_ = c.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("x", 9000)))
		closed(t, c)
	})
	t.Run("binary hello", func(t *testing.T) {
		h := setup(t, nil)
		c := h.dial(t, false)
		_ = c.WriteMessage(websocket.BinaryMessage, []byte(`{"type":"hello"}`))
		closed(t, c)
	})
	t.Run("large SDP", func(t *testing.T) {
		h := setup(t, nil)
		host := h.host(t)
		viewer := h.viewer(t)
		read(t, host, "peer-joined")
		send(t, viewer, message{Type: "offer", SDP: strings.Repeat("x", 100<<10)})
		closed(t, viewer)
		read(t, host, "peer-left")
	})
}

func TestShutdownClosesUnauthenticatedAndAuthenticatedSockets(t *testing.T) {
	h := setup(t, nil)
	host := h.host(t)
	viewer := h.viewer(t)
	read(t, host, "peer-joined")
	pending := h.dial(t, false)
	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	closed(t, host)
	closed(t, viewer)
	closed(t, pending)
	if err := h.server.Close(); err != nil {
		t.Fatal("shutdown must be idempotent")
	}
}

func TestConnectionCapacityAndAttemptRate(t *testing.T) {
	h := setup(t, func(c *Config) { c.MaxConnections = 1 })
	h.dial(t, false)
	c, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", nil)
	if err == nil {
		_ = c.Close()
		t.Fatal("unauthenticated connection cap bypassed")
	}
	if resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatal("expected bounded capacity rejection")
	}
	s, err := New(Config{HostKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if !s.admit("127.0.0.1:1234") {
			t.Fatal("unexpected rate rejection")
		}
		s.mu.Lock()
		s.pending--
		s.mu.Unlock()
	}
	if s.admit("127.0.0.1:5678") {
		t.Fatal("source-port change bypassed rate limit")
	}
}

func TestConfigurationRejectsWeakOrBrokenSettings(t *testing.T) {
	for _, cfg := range []Config{
		{}, {HostKey: "short"},
		{HostKey: testKey, TURNURLs: []string{"turn:turn.example"}},
		{HostKey: testKey, TURNSecret: testKey},
		{HostKey: testKey, TURNSecret: testKey, TURNURLs: []string{"https://attacker.example"}},
		{HostKey: testKey, STUNURLs: []string{"stun:"}},
		{HostKey: testKey, STUNURLs: []string{"stun:with user@host"}},
		{HostKey: testKey, CredentialTTL: 48 * time.Hour},
		{HostKey: testKey, CredentialTTL: time.Second},
		{HostKey: testKey, IdleTimeout: time.Second, PingInterval: time.Second},
	} {
		if _, err := New(cfg); err == nil {
			t.Fatal("invalid relay configuration accepted")
		}
	}
}
