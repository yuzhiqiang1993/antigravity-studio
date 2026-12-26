package model

import (
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// PluralMessage 只用于非负整数计数。Other 是通用文案，其余词形按各语种的需要提供。
type PluralMessage map[string]struct{ One, Few, Many, Other string }

func (m PluralMessage) Text(lang string, count int) string {
	tag := NormalizeStudioLanguage(lang)
	forms, ok := m[tag]
	if !ok {
		tag, forms = LanguageEnglish, m[LanguageEnglish]
	}
	if count < 0 || (forms.One == "" && forms.Few == "" && forms.Many == "") {
		return forms.Other
	}
	switch plural.Cardinal.MatchPlural(language.Make(tag), count, 0, 0, 0, 0) {
	case plural.One:
		if forms.One != "" {
			return forms.One
		}
	case plural.Few:
		if forms.Few != "" {
			return forms.Few
		}
	case plural.Many:
		if forms.Many != "" {
			return forms.Many
		}
	}
	return forms.Other
}
