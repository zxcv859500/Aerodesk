package host

import (
	"encoding/json"
	"testing"
)

func TestScreenDescriptorsAreBoundedAndStable(t *testing.T) {
	valid := []ScreenDescriptor{
		{Index: 0, Name: "화면 1", Width: 1920, Height: 1080},
		{Index: 1, Name: "화면 2", Width: 1280, Height: 1024},
	}
	payload, err := encodeScreens(valid)
	if err != nil {
		t.Fatal(err)
	}
	var message struct {
		Type    string             `json:"type"`
		Screens []ScreenDescriptor `json:"screens"`
	}
	if err := json.Unmarshal(payload, &message); err != nil || message.Type != "screens" || len(message.Screens) != 2 {
		t.Fatalf("screen metadata = %s, %v", payload, err)
	}
	for _, screens := range [][]ScreenDescriptor{
		{{Index: 0, Name: "화면 1", Width: 1920, Height: 1080}, {Index: 0, Name: "중복 화면", Width: 1280, Height: 1024}},
		{{Index: 0, Name: " 화면 1", Width: 1920, Height: 1080}},
		{{Index: 0, Name: "화면 1", Width: 0, Height: 1080}},
		{{Index: 0, Name: "화면 1", Width: 1920, Height: 32_769}},
		{{Index: 0, Name: "화면 1", Width: 1920, Height: 1080}, {Index: 1, Name: "화면 2", Width: 1920, Height: 1080},
			{Index: 2, Name: "화면 3", Width: 1920, Height: 1080}, {Index: 3, Name: "화면 4", Width: 1920, Height: 1080},
			{Index: 4, Name: "화면 5", Width: 1920, Height: 1080}},
	} {
		if err := validateScreens(screens); err == nil {
			t.Errorf("accepted invalid descriptors: %+v", screens)
		}
	}
}
