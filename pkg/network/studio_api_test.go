package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestStudioAPIBaseURL(t *testing.T) {
	t.Setenv(envThemeRegistryBaseURL, "")
	t.Setenv(model.EnvStudioAPIBaseURL, "")
	if got := StudioAPIBaseURL(); got != model.DefaultStudioAPIBaseURL {
		t.Fatalf("default StudioAPIBaseURL() = %q, want %q", got, model.DefaultStudioAPIBaseURL)
	}

	t.Setenv(model.EnvStudioAPIBaseURL, "https://example.test/api/")
	if got := StudioAPIBaseURL(); got != "https://example.test/api" {
		t.Fatalf("custom StudioAPIBaseURL() = %q, want trimmed url", got)
	}

	for _, off := range []string{"off", "NONE", "false", "0"} {
		t.Setenv(model.EnvStudioAPIBaseURL, off)
		if got := StudioAPIBaseURL(); got != "" {
			t.Fatalf("StudioAPIBaseURL() with %q = %q, want empty", off, got)
		}
	}

	t.Setenv(model.EnvStudioAPIBaseURL, "")
	t.Setenv(envThemeRegistryBaseURL, "http://127.0.0.1:9999/registry.json")
	if got := StudioAPIBaseURL(); got != "" {
		t.Fatalf("loopback registry override should disable public API, got %q", got)
	}
}
