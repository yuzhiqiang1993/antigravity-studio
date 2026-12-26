// Package locale 提供原生界面文案。词典由 scripts/sync-native-locales.mjs 同步。
package locale

import (
	"cmp"
	"embed"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

//go:embed messages/*.json
var resources embed.FS

type dictionary struct {
	Messages map[string]string
	Plurals  map[string]variants
}

type variants struct{ Param, One, Few, Many, Other string }

// 每种语言只在首次使用时解析一次，未使用的词典留在只读资源中。
var dictionaries = func() map[string]func() dictionary {
	loaders := make(map[string]func() dictionary)
	for _, lang := range model.StudioLanguages() {
		loaders[lang] = sync.OnceValue(func() dictionary {
			var d dictionary
			data, err := resources.ReadFile("messages/" + lang + ".json")
			if err != nil || json.Unmarshal(data, &d) != nil {
				return dictionary{}
			}
			return d
		})
	}
	return loaders
}()

var placeholder = regexp.MustCompile(`\{\{\w+\}\}|\$?\{\w+\}|\$[A-Za-z_]\w*`)

// Text 接受交替的参数名和值。rawCount 用于选词形，显示值可另行格式化。
func Text(lang, key string, pairs ...string) string {
	lang = model.NormalizeStudioLanguage(lang)
	d := dictionaries[lang]()
	text, ok := d.Messages[key]
	if !ok && lang != model.LanguageEnglish {
		lang = model.LanguageEnglish
		d = dictionaries[lang]()
		text, ok = d.Messages[key]
	}
	if !ok {
		text = key
	}
	if len(pairs) < 2 {
		return text
	}
	params := make(map[string]string, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		params[pairs[i]] = pairs[i+1]
	}
	if forms, ok := d.Plurals[key]; ok {
		raw, found := params["rawCount"]
		if !found {
			raw = params[cmp.Or(forms.Param, "count")]
		}
		text = forms.selectText(lang, raw, text)
	}
	return placeholder.ReplaceAllStringFunc(text, func(token string) string {
		if value, ok := params[strings.Trim(token, "${}")]; ok {
			return value
		}
		return token
	})
}

func (v variants) selectText(lang, raw, fallback string) string {
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	n = math.Abs(n)
	if err != nil || math.IsNaN(n) || n >= math.MaxInt {
		return fallback
	}
	// Intl.PluralRules 默认最多三位小数。整数复用 Studio 的 CLDR 规则。
	whole, fraction := math.Modf(n)
	switch math.Round(fraction * 1000) {
	case 0:
	case 1000:
		whole++
	default:
		// 当前词典中，巴葡 0.x / 1.x 用单数，俄语小数有单独的 other。
		if lang == "pt-BR" && whole < 2 {
			return cmp.Or(v.One, fallback)
		}
		return cmp.Or(v.Other, fallback)
	}
	return model.PluralMessage{lang: {One: v.One, Few: v.Few, Many: v.Many, Other: fallback}}.Text(lang, int(whole))
}
