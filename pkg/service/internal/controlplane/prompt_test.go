package controlplane

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBrowserPromptAcrossLanguages(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		browser, exists := msgBrowserPrompt[lang]
		if !exists {
			t.Fatalf("browser translation missing for %s", lang)
		}
		for _, command := range []string{"studioctl browser list --json", "studioctl account list --json", "--proxy-mode custom", "2FA",
			"studioctl browser create", "studioctl browser bind", "studioctl browser update", "--fingerprint-mode isolated", "local_proxy_hints"} {
			if !strings.Contains(browser, command) {
				t.Fatalf("browser prompt %s is missing %s", lang, command)
			}
		}
		for _, command := range []string{"account proxy set", "--proxy-mode account", "--reset-fp", "--region "} {
			if strings.Contains(browser, command) {
				t.Fatalf("browser prompt %s includes an unrelated write %s", lang, command)
			}
		}
	}
}
