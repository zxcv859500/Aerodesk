package viewer

// audioSequenceGap rejects duplicate and late RTP packets while asking Opus
// PLC for short gaps. Longer interruptions resume at the next received frame.
func audioSequenceGap(previous, current uint16) (missing int, accept bool) {
	distance := uint16(current - previous)
	if distance == 0 || distance > 32_768 {
		return 0, false
	}
	missing = int(distance - 1)
	if missing > 5 {
		return 0, true
	}
	return missing, true
}
