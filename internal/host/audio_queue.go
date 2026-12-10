package host

const maxQueuedAudioFrames = 8

// audioQueue bounds capture-to-network delay. On overload it drops the oldest
// frame so a slow sender does not turn into seconds of stale audio.
type audioQueue struct {
	frames chan []byte
}

func newAudioQueue() *audioQueue {
	return &audioQueue{frames: make(chan []byte, maxQueuedAudioFrames)}
}

func (q *audioQueue) push(frame []byte) {
	select {
	case q.frames <- frame:
		return
	default:
	}
	select {
	case <-q.frames:
	default:
	}
	select {
	case q.frames <- frame:
	default:
	}
}

func (q *audioQueue) pop() ([]byte, bool) {
	select {
	case frame := <-q.frames:
		return frame, true
	default:
		return nil, false
	}
}

func (q *audioQueue) clear() {
	if q == nil {
		return
	}
	for {
		select {
		case <-q.frames:
		default:
			return
		}
	}
}
