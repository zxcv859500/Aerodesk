//go:build linux

package relay

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestRelayHostViewerLifecycleSoak(t *testing.T) {
	const cycles = 200
	loopbackIPs := []string{
		"127.0.0.1", "127.0.0.2", "127.0.0.3", "127.0.0.4",
		"127.0.0.5", "127.0.0.6", "127.0.0.7", "127.0.0.8",
	}
	h := setup(t, nil)
	seenSessions := make(map[string]struct{}, cycles)

	for cycle := 0; cycle < cycles; cycle++ {
		hostIP := loopbackIPs[cycle%len(loopbackIPs)]
		viewerIP := loopbackIPs[(cycle+1)%len(loopbackIPs)]
		host := dialFromLoopbackIP(t, h, hostIP, false)
		send(t, host, message{Type: "hello", Role: "host", Room: testRoom, Token: testToken, HostKey: testKey})
		read(t, host, "ready")

		viewer := dialFromLoopbackIP(t, h, viewerIP, true)
		send(t, viewer, message{Type: "hello", Role: "viewer", Room: testRoom, Token: testToken})
		read(t, viewer, "ready")
		joined := read(t, host, "peer-joined")
		if joined.Session == "" {
			t.Fatalf("cycle %d received an empty session ID", cycle)
		}
		if _, exists := seenSessions[joined.Session]; exists {
			t.Fatalf("cycle %d reused session ID %q", cycle, joined.Session)
		}
		seenSessions[joined.Session] = struct{}{}

		send(t, viewer, message{Type: "offer", SDP: fmt.Sprintf("v=0\r\no=viewer-%d", cycle)})
		offer := read(t, host, "offer")
		if offer.Session != joined.Session || !strings.HasSuffix(offer.SDP, fmt.Sprintf("viewer-%d", cycle)) {
			t.Fatalf("cycle %d offer changed: %q", cycle, offer.SDP)
		}
		send(t, host, message{Type: "answer", SDP: fmt.Sprintf("v=0\r\no=host-%d", cycle), Session: offer.Session})
		answer := read(t, viewer, "answer")
		if answer.Session != offer.Session || !strings.HasSuffix(answer.SDP, fmt.Sprintf("host-%d", cycle)) {
			t.Fatalf("cycle %d answer changed: %q", cycle, answer.SDP)
		}

		if cycle%2 == 0 {
			if err := viewer.Close(); err != nil {
				t.Fatalf("cycle %d close viewer: %v", cycle, err)
			}
			left := read(t, host, "peer-left")
			if left.Session != joined.Session {
				t.Fatalf("cycle %d peer-left session = %q, want %q", cycle, left.Session, joined.Session)
			}
			if err := host.Close(); err != nil {
				t.Fatalf("cycle %d close host: %v", cycle, err)
			}
		} else {
			if err := host.Close(); err != nil {
				t.Fatalf("cycle %d close host: %v", cycle, err)
			}
			closed(t, viewer)
		}

		eventually(t, func() bool {
			h.server.mu.Lock()
			defer h.server.mu.Unlock()
			return len(h.server.peers) == 0 && len(h.server.rooms) == 0 && h.server.pending == 0
		})
	}

	h.server.mu.Lock()
	attemptIPCount := len(h.server.attempts)
	h.server.mu.Unlock()
	if attemptIPCount != len(loopbackIPs) {
		t.Fatalf("rate limiter retained %d source IPs after soak, want %d", attemptIPCount, len(loopbackIPs))
	}
}

func dialFromLoopbackIP(t *testing.T, h *harness, localIP string, origin bool) *websocket.Conn {
	t.Helper()
	localAddress := &net.TCPAddr{IP: net.ParseIP(localIP)}
	dialer := websocket.Dialer{
		NetDialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{LocalAddr: localAddress}).DialContext(ctx, network, address)
		},
	}
	header := http.Header{}
	if origin {
		header.Set("Origin", h.http.URL)
	}
	connection, _, err := dialer.Dial("ws"+strings.TrimPrefix(h.http.URL, "http")+"/ws", header)
	if err != nil {
		t.Fatalf("dial from %s: %v", localIP, err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return connection
}
