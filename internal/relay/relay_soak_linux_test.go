//go:build linux

package relay

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRelayHostViewerLifecycleSoak(t *testing.T) {
	const warmupCycles = 32
	const soakCycles = 1000
	loopbackIPs := make([]string, 64)
	for index := range loopbackIPs {
		loopbackIPs[index] = net.IPv4(127, 0, 0, byte(index+1)).String()
	}
	h := setup(t, nil)
	seenSessions := make(map[string]struct{}, warmupCycles+soakCycles)
	var baseline fileResourceSnapshot

	for cycle := 0; cycle < warmupCycles+soakCycles; cycle++ {
		runRelayLifecycleCycle(t, h, cycle, loopbackIPs, seenSessions)
		eventually(t, func() bool {
			h.server.mu.Lock()
			defer h.server.mu.Unlock()
			return len(h.server.peers) == 0 && len(h.server.rooms) == 0 && h.server.pending == 0
		})
		if cycle == warmupCycles-1 {
			runtime.GC()
			baseline = snapshotFileResources(t)
		}
	}
	runtime.GC()
	deadline := time.Now().Add(2 * time.Second)
	var final fileResourceSnapshot
	for {
		final = snapshotFileResources(t)
		if final.fileDescriptors <= baseline.fileDescriptors+2 &&
			final.goroutines <= baseline.goroutines+4 && final.heapAlloc <= baseline.heapAlloc+16<<20 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process resources did not settle after %d lifecycle cycles: baseline=%+v final=%+v", soakCycles, baseline, final)
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.server.mu.Lock()
	attemptIPCount := len(h.server.attempts)
	h.server.mu.Unlock()
	if attemptIPCount != len(loopbackIPs) {
		t.Fatalf("rate limiter retained %d source IPs after soak, want %d", attemptIPCount, len(loopbackIPs))
	}
}

func runRelayLifecycleCycle(t *testing.T, h *harness, cycle int, loopbackIPs []string, seenSessions map[string]struct{}) {
	t.Helper()
	hostIP := loopbackIPs[cycle%len(loopbackIPs)]
	viewerIP := loopbackIPs[(cycle+1)%len(loopbackIPs)]
	host := dialFromLoopbackIP(t, h, hostIP, false)
	defer host.Close()
	send(t, host, message{Type: "hello", Role: "host", Room: testRoom, Token: testToken, HostKey: testKey})
	read(t, host, "ready")

	viewer := dialFromLoopbackIP(t, h, viewerIP, true)
	defer viewer.Close()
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
		_ = viewer.Close()
	}
}

type fileResourceSnapshot struct {
	fileDescriptors int
	goroutines      int
	heapAlloc       uint64
}

func snapshotFileResources(t *testing.T) fileResourceSnapshot {
	t.Helper()
	snapshot, err := readFileResources()
	if err != nil {
		t.Fatalf("read process resources: %v", err)
	}
	return snapshot
}

func readFileResources() (fileResourceSnapshot, error) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return fileResourceSnapshot{}, err
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return fileResourceSnapshot{
		fileDescriptors: len(entries),
		goroutines:      runtime.NumGoroutine(),
		heapAlloc:       memory.HeapAlloc,
	}, nil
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
	return connection
}
