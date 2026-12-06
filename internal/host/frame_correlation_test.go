package host

import "testing"

func TestFrameCorrelationTracksActiveFrameAndBoundsHistory(t *testing.T) {
	correlation := &frameCorrelation{}
	correlation.recordTimestamp(99)
	if _, ok := correlation.lookup(99); ok {
		t.Fatal("recorded an RTP timestamp without an active frame")
	}

	correlation.begin(1)
	correlation.recordTimestamp(100)
	correlation.recordTimestamp(100)
	correlation.end()
	first, ok := correlation.lookup(100)
	if !ok || first.frameID != 1 || first.firstSent.IsZero() {
		t.Fatalf("missing first RTP timestamp mapping: %+v, %v", first, ok)
	}
	correlation.recordTimestamp(101)
	if _, ok := correlation.lookup(101); ok {
		t.Fatal("recorded a timestamp after the active frame ended")
	}

	for frameID := uint64(2); frameID <= frameCorrelationCapacity+1; frameID++ {
		correlation.begin(frameID)
		correlation.recordTimestamp(uint32(1000 + frameID))
		correlation.end()
	}
	if _, ok := correlation.lookup(100); ok {
		t.Fatal("retained an RTP mapping beyond the bounded history")
	}
	latest, ok := correlation.lookup(uint32(1000 + frameCorrelationCapacity + 1))
	if !ok || latest.frameID != frameCorrelationCapacity+1 {
		t.Fatalf("missing newest RTP mapping: %+v, %v", latest, ok)
	}
}
