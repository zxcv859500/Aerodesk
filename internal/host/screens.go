package host

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/zxcv859500/Aerodesk/internal/protocol"
)

type ScreenDescriptor struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func validateScreens(screens []ScreenDescriptor) error {
	if len(screens) > protocol.MaxScreens {
		return errors.New("too many screens")
	}
	lastIndex := -1
	for _, screen := range screens {
		if screen.Index <= lastIndex || screen.Index < 0 || screen.Index >= protocol.MaxScreens ||
			strings.TrimSpace(screen.Name) == "" || screen.Name != strings.TrimSpace(screen.Name) ||
			len(screen.Name) > 128 || screen.Width < 1 || screen.Width > 32_768 ||
			screen.Height < 1 || screen.Height > 32_768 {
			return errors.New("invalid screen descriptor")
		}
		lastIndex = screen.Index
	}
	return nil
}

func encodeScreens(screens []ScreenDescriptor) ([]byte, error) {
	if err := validateScreens(screens); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"type": "screens", "screens": screens})
}
