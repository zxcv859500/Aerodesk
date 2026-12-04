package host

import (
	"context"
	"sync"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

// A dropped reference frame invalidates subsequent P frames. Wait for an IDR
// instead of showing corrupted video or allowing the latency queue to grow.
type frameQueue struct {
	mu         sync.Mutex
	frames     []protocol.Frame
	waitingKey bool
	wake       chan struct{}
}

func newFrameQueue() *frameQueue { return &frameQueue{waitingKey: true, wake: make(chan struct{}, 1)} }

func (q *frameQueue) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.frames = nil
	q.waitingKey = true
}

// push returns true if an IDR must be requested after dropping a dependency.
func (q *frameQueue) push(frame protocol.Frame) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	request := false
	if len(q.frames) >= 3 {
		q.frames = nil
		q.waitingKey = true
		request = true
	}
	if q.waitingKey {
		if !frame.Keyframe {
			return request
		}
		q.waitingKey = false
	}
	frame.QueueEnqueuedAt = time.Now()
	q.frames = append(q.frames, frame)
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return request
}

func (q *frameQueue) pop(ctx context.Context) (protocol.Frame, bool) {
	for {
		q.mu.Lock()
		if len(q.frames) > 0 {
			frame := q.frames[0]
			q.frames[0] = protocol.Frame{}
			q.frames = q.frames[1:]
			q.mu.Unlock()
			return frame, true
		}
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			return protocol.Frame{}, false
		case <-q.wake:
		}
	}
}
