package model

import "testing"

func TestResolveStudioDefaultLanguage(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"zh-CN", "zh-CN"},
		{"zh_CN.UTF-8", "zh-CN"},
		{"zh-TW", "zh-TW"},
		{"zh-HK", "zh-TW"},
		{"zh_MO.UTF-8", "zh-TW"},
		{"zh-Hant-HK", "zh-TW"},
		{"zh-Hans-TW", "zh-CN"},
		{"zh-Hans-CN", "zh-CN"},
		{"en-US", "en-US"},
		{"en_GB.UTF-8", "en-US"},
		{"ja-JP", "ja"},
		{"ko_KR.UTF-8", "ko"},
		{"es-MX", "es"},
		{"pt_BR.UTF-8", "pt-BR"},
		{"pt-PT", "pt-BR"},
		{"id_ID.UTF-8", "id"},
		{"vi-VN", "vi"},
		{"ru_RU.UTF-8", "ru"},
		{"fr-FR", "en-US"},
		{"", "en-US"},
	}
	for _, tc := range cases {
		if got := ResolveStudioDefaultLanguage(tc.raw); got != tc.want {
			t.Fatalf("ResolveStudioDefaultLanguage(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestLocalizedMessageFallback(t *testing.T) {
	msg := LocalizedMessage{LanguageChinese: "文件", LanguageEnglish: "File"}
	for raw, want := range map[string]string{
		"": "文件", " ZH_Hant_HK.UTF-8 ": "文件", "en-GB": "File", "zhx": "File", "xx-YY": "File",
	} {
		if got := msg.Text(raw); got != want {
			t.Errorf("Text(%q) = %q, want %q", raw, got, want)
		}
	}
	msg["zh-TW"] = "檔案"
	if got := msg.Text("zh-Hant"); got != "檔案" {
		t.Fatalf("unexpected traditional translation %q", got)
	}
	delete(msg, LanguageChinese)
	if got := msg.Text("zh-CN"); got != "File" {
		t.Fatalf("missing translation returned %q", got)
	}
	if got := ResolveToolActionLabelForLang("read_file", "ja-JP"); got != "ファイルを表示" {
		t.Fatalf("unexpected tool label %q", got)
	}
	if got := ResolveToolActionLabelForLang("read_file", "xx-YY"); got != "View File" {
		t.Fatalf("unknown language returned %q", got)
	}
}

func TestPluralMessage(t *testing.T) {
	message := PluralMessage{
		"en-US": {One: "file", Other: "files"},
		"zh-CN": {Other: "个文件"},
		"ru":    {One: "файл", Few: "файла", Other: "файлов"},
		"es":    {One: "archivo", Other: "archivos"},
		"pt-BR": {One: "arquivo", Other: "arquivos"},
	}
	for _, tc := range []struct {
		tag   string
		count int
		want  string
	}{
		{"en-GB", 1, "file"}, {"en-US", 0, "files"}, {"en-US", 21, "files"},
		{"es-AR", 1, "archivo"}, {"es", 0, "archivos"},
		{"pt", 0, "arquivo"}, {"pt-BR", 1, "arquivo"}, {"pt-BR", 1001, "arquivos"},
		{"ru-RU", 1, "файл"}, {"ru", 2, "файла"}, {"ru", 5, "файлов"},
		{"ru", 11, "файлов"}, {"ru", 21, "файл"}, {"ru", 22, "файла"}, {"ru", 101, "файл"},
		{"ja", 1, "file"}, {"zh-CN", 1, "个文件"}, {"zh-CN", 2, "个文件"},
	} {
		if got := message.Text(tc.tag, tc.count); got != tc.want {
			t.Errorf("%s %d: got %q, want %q", tc.tag, tc.count, got, tc.want)
		}
	}
}
