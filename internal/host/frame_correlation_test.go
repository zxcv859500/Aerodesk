package host

import "testing"

func TestFrameCorrelationTracksActiveFrameAndBoundsHistory(t *testing.T) {
	correlation := &frameCorrelation{}
	correlation.recordTimestamp(0, 99)
	if _, ok := correlation.lookup(0, 99); ok {
		t.Fatal("recorded an RTP timestamp without an active frame")
	}

	correlation.begin(0, 1)
	correlation.recordTimestamp(0, 100)
	correlation.recordTimestamp(0, 100)
	correlation.end(0)
	first, ok := correlation.lookup(0, 100)
	if !ok || first.frameID != 1 || first.firstSent.IsZero() {
		t.Fatalf("missing first RTP timestamp mapping: %+v, %v", first, ok)
	}
	correlation.recordTimestamp(0, 101)
	if _, ok := correlation.lookup(0, 101); ok {
		t.Fatal("recorded a timestamp after the active frame ended")
	}

	for frameID := uint64(2); frameID <= frameCorrelationCapacity+1; frameID++ {
		correlation.begin(0, frameID)
		correlation.recordTimestamp(0, uint32(1000+frameID))
		correlation.end(0)
	}
	if _, ok := correlation.lookup(0, 100); ok {
		t.Fatal("retained an RTP mapping beyond the bounded history")
	}
	latest, ok := correlation.lookup(0, uint32(1000+frameCorrelationCapacity+1))
	if !ok || latest.frameID != frameCorrelationCapacity+1 {
		t.Fatalf("missing newest RTP mapping: %+v, %v", latest, ok)
	}
}

func TestFrameCorrelationSeparatesScreensWithSharedRTPTimestamps(t *testing.T) {
	correlation := &frameCorrelation{}
	correlation.begin(0, 11)
	correlation.begin(1, 22)
	correlation.recordTimestamp(0, 9000)
	correlation.recordTimestamp(1, 9000)
	correlation.end(0)
	correlation.end(1)
	first, okFirst := correlation.lookup(0, 9000)
	second, okSecond := correlation.lookup(1, 9000)
	if !okFirst || !okSecond || first.frameID != 11 || second.frameID != 22 {
		t.Fatalf("screen correlations collided: first=%+v/%v second=%+v/%v", first, okFirst, second, okSecond)
	}
}
