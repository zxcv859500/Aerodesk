package main

import (
	"testing"
	"time"
)

func TestParseTURNCredentialTTL(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		{name: "default", want: 0},
		{name: "minimum", value: "1m", want: time.Minute},
		{name: "maximum", value: "24h", want: 24 * time.Hour},
		{name: "invalid duration", value: "soon", wantErr: true},
		{name: "below minimum", value: "59s", wantErr: true},
		{name: "above maximum", value: "24h1s", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseTURNCredentialTTL(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseTURNCredentialTTL(%q) error = %v, wantErr %v", test.value, err, test.wantErr)
			}
			if err == nil && got != test.want {
				t.Fatalf("parseTURNCredentialTTL(%q) = %s, want %s", test.value, got, test.want)
			}
		})
	}
}
