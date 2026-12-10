package host

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

const frameCorrelationCapacity = 1024

type correlatedFrame struct {
	frameID   uint64
	firstSent time.Time
}

type frameCorrelation struct {
	currentFrame  [protocol.MaxScreens]atomic.Uint64
	mu            sync.Mutex
	byTimestamp   map[frameTimestamp]correlatedFrame
	streamScreens map[string]int
	nextStream    int
	recent        [frameCorrelationCapacity]struct {
		screen    int
		timestamp uint32
		frameID   uint64
	}
	next  int
	count int
}

type frameTimestamp struct {
	screen    int
	timestamp uint32
}

func (c *frameCorrelation) begin(screen int, frameID uint64) {
	if screen >= 0 && screen < len(c.currentFrame) {
		c.currentFrame[screen].Store(frameID)
	}
}

func (c *frameCorrelation) end(screen int) {
	if screen >= 0 && screen < len(c.currentFrame) {
		c.currentFrame[screen].Store(0)
	}
}

func (c *frameCorrelation) recordTimestamp(screen int, timestamp uint32) {
	if screen < 0 || screen >= len(c.currentFrame) {
		return
	}
	frameID := c.currentFrame[screen].Load()
	if frameID == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byTimestamp == nil {
		c.byTimestamp = make(map[frameTimestamp]correlatedFrame, frameCorrelationCapacity)
	}
	key := frameTimestamp{screen: screen, timestamp: timestamp}
	if existing, ok := c.byTimestamp[key]; ok && existing.frameID == frameID {
		return
	}

	if c.count == len(c.recent) {
		oldest := c.recent[c.next]
		oldestKey := frameTimestamp{screen: oldest.screen, timestamp: oldest.timestamp}
		if current, ok := c.byTimestamp[oldestKey]; ok && current.frameID == oldest.frameID {
			delete(c.byTimestamp, oldestKey)
		}
	} else {
		c.count++
	}
	c.recent[c.next] = struct {
		screen    int
		timestamp uint32
		frameID   uint64
	}{screen: screen, timestamp: timestamp, frameID: frameID}
	c.next = (c.next + 1) % len(c.recent)
	c.byTimestamp[key] = correlatedFrame{frameID: frameID, firstSent: time.Now()}
}

func (c *frameCorrelation) lookup(screen int, timestamp uint32) (correlatedFrame, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	frame, ok := c.byTimestamp[frameTimestamp{screen: screen, timestamp: timestamp}]
	return frame, ok
}

func (c *frameCorrelation) bindStream(streamID string) (int, bool) {
	if streamID == "" {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.streamScreens == nil {
		c.streamScreens = make(map[string]int)
	}
	if screen, ok := c.streamScreens[streamID]; ok {
		return screen, true
	}
	if c.nextStream >= protocol.MaxScreens {
		return 0, false
	}
	screen := c.nextStream
	c.nextStream++
	c.streamScreens[streamID] = screen
	return screen, true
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
	screen, ok := i.correlation.bindStream(info.ID)
	if !ok {
		return writer
	}
	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		if header != nil {
			i.correlation.recordTimestamp(screen, header.Timestamp)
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
