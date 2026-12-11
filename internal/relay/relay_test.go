package relay

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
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
	closedBy(t, c, time.Now().Add(2*time.Second))
}

func closedBy(t *testing.T, c *websocket.Conn, deadline time.Time) {
	t.Helper()
	_ = c.SetReadDeadline(deadline)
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

func TestNativeSessionAuthorizationAndSyntheticWebRTC(t *testing.T) {
	for _, forceTURN := range []bool{false, true} {
		name := "direct"
		if forceTURN {
			name = "TURN"
		}
		t.Run(name, func(t *testing.T) {
			runNativeSessionWebRTC(t, forceTURN)
		})
	}
}

func TestNativeSessionViewerCanWaitForHostBeforeOffering(t *testing.T) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	claims := sessionauth.Claims{
		Version: 1, SessionID: strings.Repeat("9", 32), ClientID: strings.Repeat("8", 64),
		HostID: strings.Repeat("7", 64), PairID: strings.Repeat("6", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("4", 64), HostNonce: strings.Repeat("3", 64),
		Approval: "approved", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}
	claims.Audience = "viewer"
	viewerToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	claims.Audience = "host"
	hostToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	h := setup(t, func(c *Config) {
		c.SessionPublicKey = serverPublic
		c.SessionActive = func(string) bool { return true }
	})
	viewer := h.dial(t, false)
	send(t, viewer, message{Type: "session", Role: "viewer", Room: claims.SessionID, Authorization: viewerToken})
	read(t, viewer, "ready")

	host := h.dial(t, false)
	send(t, host, message{Type: "session", Role: "host", Room: claims.SessionID, Authorization: hostToken})
	read(t, host, "ready")
	hostJoined := read(t, host, "peer-joined")
	viewerJoined := read(t, viewer, "peer-joined")
	if hostJoined.Session == "" || viewerJoined.Session != hostJoined.Session {
		t.Fatalf("peer session notification mismatch: host=%+v viewer=%+v", hostJoined, viewerJoined)
	}
}

func TestNativeSessionOriginAllowsOnlyReservedEmbeddedViewerOrigin(t *testing.T) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	claims := sessionauth.Claims{
		Version: 1, SessionID: strings.Repeat("9", 32), ClientID: strings.Repeat("8", 64),
		HostID: strings.Repeat("7", 64), PairID: strings.Repeat("6", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("4", 64), HostNonce: strings.Repeat("3", 64),
		Approval: "approved", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}
	viewerClaims := claims
	viewerClaims.Audience = "viewer"
	viewerToken, err := sessionauth.Sign(serverPrivate, viewerClaims)
	if err != nil {
		t.Fatal(err)
	}
	hostClaims := claims
	hostClaims.Audience = "host"
	hostToken, err := sessionauth.Sign(serverPrivate, hostClaims)
	if err != nil {
		t.Fatal(err)
	}
	h := setup(t, func(c *Config) {
		c.SessionPublicKey = serverPublic
		c.SessionActive = func(string) bool { return true }
	})

	dialWithOrigin := func(origin string) (*websocket.Conn, *http.Response, error) {
		header := http.Header{"Origin": []string{origin}}
		connection, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", header)
		if err != nil {
			return nil, response, err
		}
		t.Cleanup(func() { _ = connection.Close() })
		return connection, nil, nil
	}
	viewer, _, err := dialWithOrigin(embeddedViewerOrigin)
	if err != nil {
		t.Fatal(err)
	}
	send(t, viewer, message{Type: "session", Role: "viewer", Room: viewerClaims.SessionID, Authorization: viewerToken})
	read(t, viewer, "ready")

	for _, test := range []struct {
		name   string
		role   string
		token  string
		origin string
	}{
		{name: "other viewer origin", role: "viewer", token: viewerToken, origin: "https://attacker.example"},
		{name: "reserved origin is viewer-only", role: "host", token: hostToken, origin: embeddedViewerOrigin},
	} {
		t.Run(test.name, func(t *testing.T) {
			connection, response, err := dialWithOrigin(test.origin)
			if test.name == "other viewer origin" {
				if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
					t.Fatalf("unexpected cross-origin WebSocket upgrade result: response=%v, error=%v", response, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("reserved viewer origin did not upgrade: %v", err)
			}
			send(t, connection, message{Type: "session", Role: test.role, Room: claims.SessionID, Authorization: test.token})
			if failure := read(t, connection, "error"); failure.Message != "authentication failed" || len(failure.ICEServers) != 0 {
				t.Fatalf("session origin exception disclosed relay information: %+v", failure)
			}
			closed(t, connection)
		})
	}

	for _, role := range []string{"host", "viewer"} {
		t.Run("reserved origin rejects legacy "+role, func(t *testing.T) {
			connection, _, err := dialWithOrigin(embeddedViewerOrigin)
			if err != nil {
				t.Fatal(err)
			}
			send(t, connection, message{
				Type: "hello", Role: role, Room: strings.Repeat("a", 32),
				Token: strings.Repeat("b", 64), HostKey: "not-used",
			})
			if failure := read(t, connection, "error"); failure.Message != "authentication failed" {
				t.Fatalf("legacy protocol reached reserved origin: %+v", failure)
			}
			closed(t, connection)
		})
	}
}

func TestNativeSessionAuthorizationExpiryClosesPairedRelayPeers(t *testing.T) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostClaims := sessionauth.Claims{
		Version: 1, Audience: "host", SessionID: strings.Repeat("a", 32),
		ClientID: strings.Repeat("b", 64), HostID: strings.Repeat("c", 64), PairID: strings.Repeat("d", 32),
		ClientNonce: strings.Repeat("e", 64), ServerNonce: strings.Repeat("f", 64), HostNonce: strings.Repeat("1", 64),
		Approval: "approved", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(5 * time.Second).Unix(),
	}
	hostToken, err := sessionauth.Sign(serverPrivate, hostClaims)
	if err != nil {
		t.Fatal(err)
	}
	viewerClaims := hostClaims
	viewerClaims.Audience = "viewer"
	viewerToken, err := sessionauth.Sign(serverPrivate, viewerClaims)
	if err != nil {
		t.Fatal(err)
	}
	h := setup(t, func(c *Config) {
		c.SessionPublicKey = serverPublic
		c.SessionActive = func(string) bool { return true }
	})
	host := h.dial(t, false)
	send(t, host, message{Type: "session", Role: "host", Room: hostClaims.SessionID, Authorization: hostToken})
	read(t, host, "ready")
	viewer := h.dial(t, true)
	send(t, viewer, message{Type: "session", Role: "viewer", Room: hostClaims.SessionID, Authorization: viewerToken})
	read(t, viewer, "ready")
	read(t, host, "peer-joined")
	read(t, viewer, "peer-joined")

	closeDeadline := time.Unix(hostClaims.ExpiresAt, 0).Add(2 * time.Second)
	closedBy(t, host, closeDeadline)
	closedBy(t, viewer, closeDeadline)
	h.server.mu.Lock()
	_, roomStillActive := h.server.rooms["session:"+hostClaims.SessionID]
	h.server.mu.Unlock()
	if roomStillActive {
		t.Fatal("expired paired native session remained in the relay room map")
	}
}

func TestRemoveNativeViewerBeforeHostKeepsSessionRoomAvailable(t *testing.T) {
	server, err := New(Config{HostKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	roomID := "session:" + strings.Repeat("a", 32)
	sessionRoom := &room{nativeSession: true}
	viewer := &peer{
		server: server,
		roomID: roomID,
		queue:  make(chan message, 16),
		done:   make(chan struct{}),
	}
	sessionRoom.viewer = viewer
	server.rooms[roomID] = sessionRoom
	server.peers[viewer] = struct{}{}

	server.remove(viewer)

	if sessionRoom.viewer != nil {
		t.Fatal("disconnected viewer remained in the native session room")
	}
	if server.rooms[roomID] != sessionRoom {
		t.Fatal("native session room was removed before its host could connect")
	}
}

func TestNativeViewerOfferBeforeHostClosesAndCanReconnect(t *testing.T) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	claims := sessionauth.Claims{
		Version: 1, SessionID: strings.Repeat("a", 32), ClientID: strings.Repeat("b", 64),
		HostID: strings.Repeat("c", 64), PairID: strings.Repeat("d", 32),
		ClientNonce: strings.Repeat("e", 64), ServerNonce: strings.Repeat("f", 64), HostNonce: strings.Repeat("1", 64),
		Approval: "approved", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}
	claims.Audience = "viewer"
	viewerToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	claims.Audience = "host"
	hostToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	h := setup(t, func(c *Config) {
		c.SessionPublicKey = serverPublic
		c.SessionActive = func(string) bool { return true }
	})
	connect := func(role, token string) *websocket.Conn {
		conn := h.dial(t, false)
		send(t, conn, message{Type: "session", Role: role, Room: claims.SessionID, Authorization: token})
		read(t, conn, "ready")
		return conn
	}

	viewer := connect("viewer", viewerToken)
	send(t, viewer, message{Type: "offer", SDP: "offer-before-host"})
	closed(t, viewer)
	eventually(t, func() bool {
		h.server.mu.Lock()
		defer h.server.mu.Unlock()
		current := h.server.rooms["session:"+claims.SessionID]
		return current != nil && current.viewer == nil
	})

	host := connect("host", hostToken)
	viewer = connect("viewer", viewerToken)
	if read(t, host, "peer-joined").Session == "" {
		t.Fatal("host joined session without a signaling session ID")
	}
	if read(t, viewer, "peer-joined").Session == "" {
		t.Fatal("viewer rejoined session without a signaling session ID")
	}
	send(t, viewer, message{Type: "offer", SDP: "offer-after-host"})
	if offer := read(t, host, "offer"); offer.SDP != "offer-after-host" {
		t.Fatalf("expected reconnected viewer offer to reach host, got %q", offer.SDP)
	}
}

func runNativeSessionWebRTC(t *testing.T, forceTURN bool) {
	serverPublic, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	active := atomic.Bool{}
	active.Store(true)
	claims := sessionauth.Claims{
		Version: 1, SessionID: strings.Repeat("1", 32), ClientID: strings.Repeat("2", 64),
		HostID: strings.Repeat("3", 64), PairID: strings.Repeat("4", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("6", 64),
		HostNonce: strings.Repeat("7", 64), Approval: "approved",
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(2 * time.Minute).Unix(),
	}
	claims.Audience = "host"
	hostToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	claims.Audience = "viewer"
	viewerToken, err := sessionauth.Sign(serverPrivate, claims)
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.Repeat("s", 32)
	turnURL := ""
	closeTURN := func() {}
	if forceTURN {
		turnURL, closeTURN = startSessionTURN(t, secret)
	}
	defer closeTURN()
	h := setup(t, func(c *Config) {
		c.SessionPublicKey = serverPublic
		c.SessionActive = func(string) bool { return active.Load() }
		if forceTURN {
			c.TURNSecret = secret
			c.TURNURLs = []string{turnURL}
			c.CredentialTTL = time.Hour
		}
	})

	// The native session endpoint rejects credentials while approval is absent,
	// before disclosing any ICE or TURN information.
	active.Store(false)
	unauthorized := h.dial(t, false)
	send(t, unauthorized, message{Type: "session", Role: "viewer", Room: claims.SessionID, Authorization: viewerToken})
	if failure := read(t, unauthorized, "error"); failure.Message != "authentication failed" || len(failure.ICEServers) != 0 {
		t.Fatalf("unapproved session disclosed relay details: %+v", failure)
	}
	closed(t, unauthorized)
	active.Store(true)
	for _, credentials := range []struct{ role, token, room string }{
		{"viewer", hostToken, claims.SessionID},
		{"viewer", viewerToken + "x", claims.SessionID},
		{"viewer", viewerToken, strings.Repeat("8", 32)},
	} {
		c := h.dial(t, false)
		send(t, c, message{Type: "session", Role: credentials.role, Room: credentials.room, Authorization: credentials.token})
		if failure := read(t, c, "error"); failure.Message != "authentication failed" || len(failure.ICEServers) != 0 {
			t.Fatalf("invalid session grant disclosed relay details: %+v", failure)
		}
		closed(t, c)
	}

	hostWS := h.dial(t, false)
	send(t, hostWS, message{Type: "session", Role: "host", Room: claims.SessionID, Authorization: hostToken})
	hostReady := read(t, hostWS, "ready")
	duplicateHost := h.dial(t, false)
	send(t, duplicateHost, message{Type: "session", Role: "host", Room: claims.SessionID, Authorization: hostToken})
	if failure := read(t, duplicateHost, "error"); failure.Message != "session unavailable" {
		t.Fatalf("duplicate host was not rejected: %+v", failure)
	}
	closed(t, duplicateHost)
	wrongPairClaims := claims
	wrongPairClaims.Audience = "viewer"
	wrongPairClaims.PairID = strings.Repeat("8", 32)
	wrongPairToken, err := sessionauth.Sign(serverPrivate, wrongPairClaims)
	if err != nil {
		t.Fatal(err)
	}
	wrongPair := h.dial(t, false)
	send(t, wrongPair, message{Type: "session", Role: "viewer", Room: claims.SessionID, Authorization: wrongPairToken})
	if failure := read(t, wrongPair, "error"); failure.Message != "authentication failed" {
		t.Fatalf("grant from another pairing joined an existing session: %+v", failure)
	}
	closed(t, wrongPair)
	viewerWS := h.dial(t, false)
	send(t, viewerWS, message{Type: "session", Role: "viewer", Room: claims.SessionID, Authorization: viewerToken})
	viewerReady := read(t, viewerWS, "ready")
	hostJoined := read(t, hostWS, "peer-joined")
	viewerJoined := read(t, viewerWS, "peer-joined")
	if hostJoined.Session == "" || viewerJoined.Session != hostJoined.Session || (forceTURN && (len(hostReady.ICEServers) == 0 || len(viewerReady.ICEServers) == 0)) {
		t.Fatalf("session peers did not receive signaling configuration: host=%+v viewer=%+v hostJoined=%+v viewerJoined=%+v", hostReady, viewerReady, hostJoined, viewerJoined)
	}
	if forceTURN {
		for _, ready := range []message{hostReady, viewerReady} {
			if len(ready.ICEServers) != 1 {
				t.Fatalf("expected one TURN server, got %+v", ready.ICEServers)
			}
			// Credential expiry is bounded to the session grant and can round down
			// by one second while JSON crosses the wire.
			expires, parseErr := strconv.ParseInt(strings.SplitN(ready.ICEServers[0].Username, ":", 2)[0], 10, 64)
			if parseErr != nil || expires > claims.ExpiresAt || expires < time.Now().Add(time.Minute).Unix() {
				t.Fatalf("TURN credentials outlive session authorization: %+v", ready.ICEServers)
			}
		}
	}

	icePolicy := webrtc.ICETransportPolicyAll
	if forceTURN {
		icePolicy = webrtc.ICETransportPolicyRelay
	}
	toICEServers := func(input []iceServer) []webrtc.ICEServer {
		out := make([]webrtc.ICEServer, 0, len(input))
		for _, item := range input {
			out = append(out, webrtc.ICEServer{URLs: item.URLs, Username: item.Username, Credential: item.Credential})
		}
		return out
	}
	hostPC, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: toICEServers(hostReady.ICEServers), ICETransportPolicy: icePolicy})
	if err != nil {
		t.Fatal(err)
	}
	defer hostPC.Close()
	viewerPC, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: toICEServers(viewerReady.ICEServers), ICETransportPolicy: icePolicy})
	if err != nil {
		t.Fatal(err)
	}
	defer viewerPC.Close()
	viewerChannel, err := viewerPC.CreateDataChannel("session-auth-probe", nil)
	if err != nil {
		t.Fatal(err)
	}
	acknowledged := make(chan struct{}, 1)
	viewerChannel.OnOpen(func() { _ = viewerChannel.SendText("approved session probe") })
	viewerChannel.OnMessage(func(data webrtc.DataChannelMessage) {
		if string(data.Data) == "approved session acknowledged" {
			select {
			case acknowledged <- struct{}{}:
			default:
			}
		}
	})
	hostPC.OnDataChannel(func(channel *webrtc.DataChannel) {
		channel.OnMessage(func(data webrtc.DataChannelMessage) {
			if string(data.Data) == "approved session probe" {
				_ = channel.SendText("approved session acknowledged")
			}
		})
	})

	hostSignalErr := make(chan error, 1)
	go func() {
		_, payload, readErr := hostWS.ReadMessage()
		if readErr != nil {
			hostSignalErr <- readErr
			return
		}
		var offer message
		if readErr = json.Unmarshal(payload, &offer); readErr != nil || offer.Type != "offer" {
			hostSignalErr <- fmt.Errorf("expected session offer, got %s: %w", payload, readErr)
			return
		}
		if readErr = hostPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); readErr != nil {
			hostSignalErr <- readErr
			return
		}
		answer, answerErr := hostPC.CreateAnswer(nil)
		if answerErr != nil {
			hostSignalErr <- answerErr
			return
		}
		gathered := webrtc.GatheringCompletePromise(hostPC)
		if answerErr = hostPC.SetLocalDescription(answer); answerErr != nil {
			hostSignalErr <- answerErr
			return
		}
		select {
		case <-gathered:
		case <-time.After(12 * time.Second):
			hostSignalErr <- fmt.Errorf("host ICE gathering timed out")
			return
		}
		answer = *hostPC.LocalDescription()
		hostSignalErr <- hostWS.WriteJSON(message{Type: "answer", SDP: answer.SDP, Session: offer.Session})
	}()

	offer, err := viewerPC.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(viewerPC)
	if err := viewerPC.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gathered:
	case <-time.After(12 * time.Second):
		t.Fatal("viewer ICE gathering timed out")
	}
	offer = *viewerPC.LocalDescription()
	if err := viewerWS.WriteJSON(message{Type: "offer", SDP: offer.SDP}); err != nil {
		t.Fatal(err)
	}
	answerMessage := make(chan message, 1)
	answerErr := make(chan error, 1)
	go func() {
		_, payload, readErr := viewerWS.ReadMessage()
		if readErr != nil {
			answerErr <- readErr
			return
		}
		var answer message
		if readErr = json.Unmarshal(payload, &answer); readErr != nil {
			answerErr <- readErr
			return
		}
		if answer.Type != "answer" {
			answerErr <- fmt.Errorf("expected answer, got %s", answer.Type)
			return
		}
		answerMessage <- answer
	}()
	select {
	case err := <-hostSignalErr:
		if err != nil {
			t.Fatalf("host signaling: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("host did not answer session offer")
	}
	var answer message
	select {
	case answer = <-answerMessage:
	case err := <-answerErr:
		t.Fatalf("viewer signaling: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("viewer did not receive session answer")
	}
	if err := viewerPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer.SDP}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-acknowledged:
	case <-time.After(18 * time.Second):
		if state := viewerPC.ConnectionState(); state != webrtc.PeerConnectionStateConnected {
			t.Fatalf("synthetic peer connection did not connect over %s: %s", map[bool]string{true: "TURN", false: "direct"}[forceTURN], state)
		}
		t.Fatal("approved session data channel did not exchange a probe")
	}

	active.Store(false)
	h.server.CloseSession(claims.SessionID)
	closed(t, hostWS)
	closed(t, viewerWS)
}

func startSessionTURN(t *testing.T, secret string) (string, func()) {
	t.Helper()
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	turnServer, err := turn.NewServer(turn.ServerConfig{
		Realm: "aerodesk.test",
		AuthHandler: func(request *turn.RequestAttributes) (string, []byte, bool) {
			expires, parseErr := strconv.ParseInt(strings.SplitN(request.Username, ":", 2)[0], 10, 64)
			if parseErr != nil || expires < time.Now().Unix() {
				return "", nil, false
			}
			mac := hmac.New(sha1.New, []byte(secret))
			_, _ = mac.Write([]byte(request.Username))
			password := base64.StdEncoding.EncodeToString(mac.Sum(nil))
			return request.Username, turn.GenerateAuthKey(request.Username, request.Realm, password), true
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn:            listener,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{RelayAddress: net.ParseIP("127.0.0.1"), Address: "127.0.0.1"},
			PermissionHandler:     func(_ net.Addr, peerIP net.IP) bool { return peerIP.IsLoopback() },
		}},
	})
	if err != nil {
		_ = listener.Close()
		t.Fatal(err)
	}
	port := listener.LocalAddr().(*net.UDPAddr).Port
	return fmt.Sprintf("turn:127.0.0.1:%d?transport=udp", port), func() { _ = turnServer.Close() }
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
