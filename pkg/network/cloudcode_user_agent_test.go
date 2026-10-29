package network

import (
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestRuntimeCloudCodeHostVersion(t *testing.T) {
	original := CloudCodeHostVersion()
	t.Cleanup(func() { SetCloudCodeHostVersion(original) })

	if !SetCloudCodeHostVersion("2.30.0") {
		t.Fatal("valid version rejected")
	}
	if got := DefaultCloudCodeHostUserAgent(); !strings.HasPrefix(got, "antigravity/hub/2.30.0 ") {
		t.Fatalf("dynamic UA = %q", got)
	}
	for _, invalid := range []string{"", "2.31.0\r\nX-Evil: yes", "2.31.0/comment", "999invalid", "3.foo", "2.31.0-rc.1"} {
		if SetCloudCodeHostVersion(invalid) {
			t.Fatalf("unsafe version accepted: %q", invalid)
		}
	}
	if got := CloudCodeHostVersion(); got != "2.30.0" {
		t.Fatalf("invalid update changed version to %q", got)
	}
}

func TestAdvanceCloudCodeHostVersionIsConcurrentAndMonotonic(t *testing.T) {
	original := CloudCodeHostVersion()
	t.Cleanup(func() { SetCloudCodeHostVersion(original) })
	if !SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("failed to set baseline")
	}

	versions := []string{"2.29.0", "2.31.0", "2.30.5", "2.28.9", "999invalid"}
	var wg sync.WaitGroup
	for _, version := range versions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			AdvanceCloudCodeHostVersion(version)
		}()
	}
	wg.Wait()
	if got := CloudCodeHostVersion(); got != "2.31.0" {
		t.Fatalf("concurrent advance ended at %q", got)
	}
}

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
