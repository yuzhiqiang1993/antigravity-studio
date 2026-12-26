package locale

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestEmbeddedDictionaries(t *testing.T) {
	en := dictionaries[model.LanguageEnglish]()
	if len(en.Messages) == 0 {
		t.Fatal("英文词典为空")
	}
	for _, lang := range model.StudioLanguages() {
		d := dictionaries[lang]()
		if len(d.Messages) != len(en.Messages) {
			t.Fatalf("%s 有 %d 条文案，英文有 %d 条", lang, len(d.Messages), len(en.Messages))
		}
		for key := range en.Messages {
			if _, ok := d.Messages[key]; !ok {
				t.Errorf("%s 缺少文案 %s", lang, key)
			}
		}
		for key := range d.Plurals {
			if _, ok := d.Messages[key]; !ok {
				t.Errorf("%s 词形缺少默认文案 %s", lang, key)
			}
		}
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct {
		lang, key string
		pairs     []string
		want      string
	}{
		{"", "entryReload", nil, "重新加载"},
		{"zh_Hant_HK.UTF-8", "entryReload", nil, "重新載入"},
		{"unknown", "entryReload", nil, "Reload"},
		{"en", "accountsPoolThresholdSuffix", nil, ""},
		{"ja", "unknownKey", nil, "unknownKey"},
		{"en", "settingsOutboundTestSuccess", []string{"endpoint", "${latencyMs}", "latencyMs", "42"}, "Connected · ${latencyMs} · 42ms"},
		{"en", "accountsHostUnimportedNotice", []string{"email", "$count", "count", "1"}, "Detected host signed in with $count, syncing to Studio..."},
		{"pt-PT", "activityRetentionDays", []string{"days", "0"}, "Registros mantidos por 0 dia"},
		{"ru", "activityRetentionDays", []string{"days", "1,021", "rawCount", "1021"}, "Логи хранятся 1,021 день"},
		{"ru", "activityRetentionDays", []string{"days", "22"}, "Логи хранятся 22 дня"},
		{"ru", "activityRetentionDays", []string{"days", "11"}, "Логи хранятся 11 дней"},
		{"ru", "announcementResetAvgInterval", []string{"days", "1,5", "rawCount", "1.5"}, "Средний интервал: 1,5 дня"},
	} {
		if got := Text(tc.lang, tc.key, tc.pairs...); got != tc.want {
			t.Errorf("Text(%q, %q, %q) = %q, want %q", tc.lang, tc.key, tc.pairs, got, tc.want)
		}
	}
}
