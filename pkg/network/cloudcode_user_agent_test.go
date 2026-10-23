package network

import (
	"runtime"
	"strings"
	"testing"
)

func TestCloudCodeUserAgent(t *testing.T) {
	details := " (aidev_client; os_type=" + runtime.GOOS + "; arch=" + runtime.GOARCH + ")"
	for _, tt := range []struct {
		name, version, subclient, product string
	}{
		{"app", "2.25.0", "hub", "antigravity/hub/2.25.0"},
		{"ide", "1.107.0", "", "antigravity/1.107.0"},
		{"unknown", "", "", "antigravity"},
		{"unknown app", "", "hub", "antigravity/hub"},
		{"trimmed", " 2.25.0 \r\n", " hub\n", "antigravity/hub/2.25.0"},
		{"header injection", "2.25.0\r\nX-Evil: yes", "hub\r\nX-Other: yes", "antigravity/hub/2.25.0"},
		{"invalid delimiters", "2.25.0;cl=123", "hub/comment", "antigravity"},
		{"control bytes", "\x002.25.0", "", "antigravity"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := CloudCodeUserAgent(tt.version, tt.subclient)
			if want := tt.product + details; got != want {
				t.Fatalf("UA = %q, want %q", got, want)
			}
			if strings.ContainsAny(got, "\r\n\x00") || strings.Contains(got, "cl=") {
				t.Fatalf("unsafe or fabricated UA: %q", got)
			}
		})
	}
}
