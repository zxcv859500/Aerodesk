package host

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

const frameCorrelationCapacity = 1024

type correlatedFrame struct {
	frameID   uint64
	firstSent time.Time
}

type frameCorrelation struct {
	currentFrame atomic.Uint64
	mu           sync.Mutex
	byTimestamp  map[uint32]correlatedFrame
	recent       [frameCorrelationCapacity]struct {
		timestamp uint32
		frameID   uint64
	}
	next  int
	count int
}

func (c *frameCorrelation) begin(frameID uint64) {
	c.currentFrame.Store(frameID)
}

func (c *frameCorrelation) end() {
	c.currentFrame.Store(0)
}

func (c *frameCorrelation) recordTimestamp(timestamp uint32) {
	frameID := c.currentFrame.Load()
	if frameID == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byTimestamp == nil {
		c.byTimestamp = make(map[uint32]correlatedFrame, frameCorrelationCapacity)
	}
	if existing, ok := c.byTimestamp[timestamp]; ok && existing.frameID == frameID {
		return
	}

	if c.count == len(c.recent) {
		oldest := c.recent[c.next]
		if current, ok := c.byTimestamp[oldest.timestamp]; ok && current.frameID == oldest.frameID {
			delete(c.byTimestamp, oldest.timestamp)
		}
	} else {
		c.count++
	}
	c.recent[c.next] = struct {
		timestamp uint32
		frameID   uint64
	}{timestamp: timestamp, frameID: frameID}
	c.next = (c.next + 1) % len(c.recent)
	c.byTimestamp[timestamp] = correlatedFrame{frameID: frameID, firstSent: time.Now()}
}

func (c *frameCorrelation) lookup(timestamp uint32) (correlatedFrame, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	frame, ok := c.byTimestamp[timestamp]
	return frame, ok
}

type frameCorrelationFactory struct {
	correlation *frameCorrelation
}

func (f *frameCorrelationFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &frameCorrelationInterceptor{correlation: f.correlation}, nil
}

type frameCorrelationInterceptor struct {
	correlation *frameCorrelation
}

func (i *frameCorrelationInterceptor) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return reader
}

func (i *frameCorrelationInterceptor) BindRTCPWriter(writer interceptor.RTCPWriter) interceptor.RTCPWriter {
	return writer
}

func (i *frameCorrelationInterceptor) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if info == nil || !strings.EqualFold(info.MimeType, webrtc.MimeTypeH264) {
		return writer
	}
	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		if header != nil {
			i.correlation.recordTimestamp(header.Timestamp)
		}
		return writer.Write(header, payload, attributes)
	})
}

func (*frameCorrelationInterceptor) UnbindLocalStream(*interceptor.StreamInfo) {}

func (i *frameCorrelationInterceptor) BindRemoteStream(_ *interceptor.StreamInfo, reader interceptor.RTPReader) interceptor.RTPReader {
	return reader
}

func (*frameCorrelationInterceptor) UnbindRemoteStream(*interceptor.StreamInfo) {}

func (*frameCorrelationInterceptor) Close() error { return nil }
