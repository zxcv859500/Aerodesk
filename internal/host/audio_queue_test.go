package host

import "testing"

func TestAudioQueueDropsOldestFrameWhenFull(t *testing.T) {
	queue := newAudioQueue()
	for i := 0; i < maxQueuedAudioFrames; i++ {
		queue.push([]byte{byte(i)})
	}
	queue.push([]byte{maxQueuedAudioFrames})
	if got := len(queue.frames); got != maxQueuedAudioFrames {
		t.Fatalf("queued frames = %d, want %d", got, maxQueuedAudioFrames)
	}
	first, ok := queue.pop()
	if !ok || len(first) != 1 || first[0] != 1 {
		t.Fatalf("oldest queued frame = %v, want frame 1", first)
	}
	last := []byte(nil)
	for {
		frame, ok := queue.pop()
		if !ok {
			break
		}
		last = frame
	}
	if len(last) != 1 || last[0] != maxQueuedAudioFrames {
		t.Fatalf("newest queued frame = %v, want frame %d", last, maxQueuedAudioFrames)
	}
}

func TestAudioQueueClearRemovesPendingFrames(t *testing.T) {
	queue := newAudioQueue()
	queue.push([]byte{1})
	queue.push([]byte{2})
	queue.clear()
	if _, ok := queue.pop(); ok {
		t.Fatal("audio queue retained a pending frame after clear")
	}
}
