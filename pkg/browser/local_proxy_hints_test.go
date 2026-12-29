package browser

import (
	"strings"
	"testing"
)

func TestClashListenersYAMLSyntaxAndLabels(t *testing.T) {
	for _, text := range []string{
		"listeners:\n- name: TW-01\n  port: 17921\n- name: generic\n  port: 17922\n  proxy: 'HK-02'\nrules:\n- MATCH,DIRECT\n",
		"listeners:\n  - name: TW-01\n    port: 17921\n  - {name: generic, port: 17922, proxy: 'HK-02'}\n",
		"listeners: [{name: TW-01, port: 17921}, {name: generic, port: 17922, proxy: HK-02}]\n",
	} {
		hints := ParseClashListenersYAML(text)
		if len(hints) != 2 {
			t.Fatalf("expected two listeners, got %+v", hints)
		}
		if hints[0].Port != 17921 || hints[0].Region != "TW" || hints[0].Timezone != "Asia/Taipei" ||
			hints[1].Port != 17922 || hints[1].Region != "HK" || hints[1].Timezone != "Asia/Hong_Kong" {
			t.Fatalf("unexpected listener regions: %+v", hints)
		}
	}
	// Commas, colons and comments inside quoted labels are ordinary YAML content.
	hints := ParseClashListenersYAML(`
proxies:
  - {name: private-node, server: hidden.example, password: private-password}
listeners:
  - {name: fallback, port: 17921, proxy: "TW: 台灣, 板橋 #1", password: private-password}
  - {name: fallback, port: 17922, proxy: US-02}
  - {name: unnamed-region, port: "17923"}
  - {name: bad-port, port: invalid}
  - {name: invalid-port, port: 0}
`)
	if len(hints) != 3 || hints[0].Region != "TW" || hints[2].Region != "" {
		t.Fatalf("unexpected parsed hints: %+v", hints)
	}
	for _, hint := range hints {
		if strings.Contains(hint.Label, "private-") || strings.Contains(hint.Label, "hidden.example") {
			t.Fatal("listener hints exposed proxy credentials")
		}
	}
	for _, text := range []string{"listeners: [", "listeners: not-a-list", "proxies: [{name: US-node, port: 17921}]"} {
		if hints := ParseClashListenersYAML(text); len(hints) != 0 {
			t.Fatalf("invalid or unrelated YAML produced hints: %+v", hints)
		}
	}
}

func TestListenerRegionNames(t *testing.T) {
	for _, tc := range []struct{ name, region string }{
		{"台灣 板橋", "TW"}, {"臺灣 臺北", "TW"}, {"Taipei-01", "TW"}, {"TW-01", "TW"},
		{"US-01", "US"}, {"LA-02", "US"}, {"LosAngeles", "US"}, {"SanJose 03", "US"},
		{"JP-01 Tokyo", "JP"}, {"SG-01", "SG"}, {"HK-01", "HK"}, {"KR Seoul", "KR"},
		{"UK London", "GB"}, {"DE Frankfurt", "DE"}, {"FR Paris", "FR"},
		{"🇺🇸 美国家宽01", "US"}, {"東京", "JP"}, {"法蘭克福", "DE"},
		{"Hong Kong-01", "HK"}, {"Los Angeles-02", "US"}, {"United States-03", "US"},
		{"Australia", ""}, {"business", ""}, {"launched", ""}, {"network", ""}, {"proxy-default", ""},
	} {
		if got := inferRegionFromNodeName(tc.name); got != tc.region {
			t.Errorf("region of %q = %q, want %q", tc.name, got, tc.region)
		}
	}
}
