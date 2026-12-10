package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
)

const MinBitrate = 500_000
const MaxBitrate = 20_000_000
const MaxClipboardText = 8 * 1024
const MaxControlMessageBytes = 64 * 1024
const MaxScreens = 4
const MinResizeWidth = 320
const MinResizeHeight = 180
const MaxResizeWidth = 3840
const MaxResizeHeight = 2160

// Input uses pointers so missing required values cannot silently become coordinates (0,0).
type Input struct {
	Type         string   `json:"type"`
	Screen       int      `json:"screen"`
	Action       string   `json:"action,omitempty"`
	X            *float64 `json:"x,omitempty"`
	Y            *float64 `json:"y,omitempty"`
	Button       *int     `json:"button,omitempty"`
	Code         string   `json:"code,omitempty"`
	DX           *float64 `json:"dx,omitempty"`
	DY           *float64 `json:"dy,omitempty"`
	Bitrate      *int     `json:"bitrate,omitempty"`
	Width        *int     `json:"width,omitempty"`
	Height       *int     `json:"height,omitempty"`
	ID           *float64 `json:"id,omitempty"`
	RTPTimeStamp *uint32  `json:"rtpTimestamp,omitempty"`
	Text         string   `json:"text,omitempty"`
	TelemetryID  *uint64  `json:"telemetryId,omitempty"`
}

var keyPattern = regexp.MustCompile(`^(Key[A-Z]|Digit[0-9]|F([1-9]|1[0-9]|2[0-4])|Numpad[0-9]|Arrow(Up|Down|Left|Right)|(Shift|Control|Alt|Meta)(Left|Right)|Enter|Escape|Backspace|Tab|Space|Minus|Equal|BracketLeft|BracketRight|Backslash|Semicolon|Quote|Backquote|Comma|Period|Slash|CapsLock|Delete|Insert|Home|End|PageUp|PageDown|Numpad(Add|Subtract|Multiply|Divide|Decimal|Enter|Equal)|IntlBackslash|IntlYen|IntlRo|Lang[12])$`)

func inRange(v *float64, min, max float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= min && *v <= max
}

func ParseInput(data []byte) (Input, error) {
	var in Input
	bad := errors.New("invalid control event")
	if len(data) == 0 || len(data) > MaxControlMessageBytes {
		return in, bad
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return in, bad
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return in, bad
	}
	if in.Screen < 0 || in.Screen >= MaxScreens {
		return Input{}, bad
	}
	switch in.Type {
	case "pointer":
		if (in.Action != "move" && in.Action != "down" && in.Action != "up") || !inRange(in.X, 0, 1) || !inRange(in.Y, 0, 1) || in.Button == nil || *in.Button < 0 || *in.Button > 2 {
			return Input{}, bad
		}
	case "key":
		if (in.Action != "down" && in.Action != "up") || !keyPattern.MatchString(in.Code) {
			return Input{}, bad
		}
	case "wheel":
		if !inRange(in.DX, -2000, 2000) || !inRange(in.DY, -2000, 2000) {
			return Input{}, bad
		}
	case "release":
	case "quality":
		if in.Bitrate == nil || *in.Bitrate < MinBitrate || *in.Bitrate > MaxBitrate {
			return Input{}, bad
		}
	case "ping":
		if !inRange(in.ID, 0, 9_007_199_254_740_991) {
			return Input{}, bad
		}
	case "frame-presented":
		if in.RTPTimeStamp == nil {
			return Input{}, bad
		}
	case "resize":
		if in.Width == nil || *in.Width < MinResizeWidth || *in.Width > MaxResizeWidth ||
			in.Height == nil || *in.Height < MinResizeHeight || *in.Height > MaxResizeHeight {
			return Input{}, bad
		}
	case "clipboard-get":
	case "clipboard-set":
		if len(in.Text) == 0 || len(in.Text) > MaxClipboardText {
			return Input{}, bad
		}
	default:
		return Input{}, bad
	}
	if (in.Type == "pointer" || in.Type == "key" || in.Type == "wheel") &&
		in.TelemetryID != nil && *in.TelemetryID == 0 {
		return Input{}, bad
	}
	return in, nil
}
