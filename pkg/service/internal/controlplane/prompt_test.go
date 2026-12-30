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

func TestCandidateGuideAndSkill(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		p := PromptTemplateByID("studioctl", lang, "proxy_candidates")
		if p.ID != "proxy_candidates" || msgCandidateTitle[lang] == "" || msgCandidatePrompt[lang] == "" || !strings.Contains(p.Prompt, "studioctl status --json") {
			t.Fatalf("missing candidate guide: %s", lang)
		}
		for _, action := range []string{"list", "add", "update", "delete"} {
			tool := "studio_browser_proxy_candidates_list"
			if action != "list" {
				tool = "studio_browser_proxy_candidates_manage"
			}
			for _, name := range []string{"studioctl browser proxy-candidates " + action, tool} {
				if !strings.Contains(p.Prompt, name) || !strings.Contains(string(embeddedControlSkillMD), name) {
					t.Fatalf("missing %s in guide or skill (%s)", name, lang)
				}
			}
		}
		if !strings.Contains(BrowserPrompt("custom-cli", lang).Prompt, "custom-cli browser proxy-candidates list") {
			t.Fatalf("browser setup does not reference candidates for %s", lang)
		}
	}
}
