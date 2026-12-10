package viewer

import "testing"

func TestAudioSequenceGapHandlesLossWrapAndLatePackets(t *testing.T) {
	for _, test := range []struct {
		name     string
		previous uint16
		current  uint16
		missing  int
		accept   bool
	}{
		{name: "contiguous", previous: 10, current: 11, missing: 0, accept: true},
		{name: "single loss", previous: 10, current: 12, missing: 1, accept: true},
		{name: "bounded plc", previous: 10, current: 16, missing: 5, accept: true},
		{name: "long interruption resumes", previous: 10, current: 17, missing: 0, accept: true},
		{name: "sequence wrap", previous: 65_535, current: 0, missing: 0, accept: true},
		{name: "duplicate", previous: 10, current: 10, missing: 0, accept: false},
		{name: "late packet", previous: 10, current: 9, missing: 0, accept: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			missing, accept := audioSequenceGap(test.previous, test.current)
			if missing != test.missing || accept != test.accept {
				t.Fatalf("audioSequenceGap(%d, %d) = (%d, %v), want (%d, %v)",
					test.previous, test.current, missing, accept, test.missing, test.accept)
			}
		})
	}
}
