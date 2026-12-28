package kit

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// FormatCompactTokens 按当前界面语言将 Token 数量换算为易读紧凑单位：
// 东亚四语（简中/繁中/日/韩）采用万/亿（萬/億、万/億、만/억）量级，其余语言采用 CLDR 紧凑单位。
func FormatCompactTokens(lang string, n int64) string {
	lang = model.NormalizeStudioLanguage(lang)
	if n < 0 {
		return "-" + FormatCompactTokens(lang, -n)
	}
	if wan, yi, space, ok := cjkCompactUnits(lang); ok {
		if n >= 1e8 {
			return trimCompactDecimal(float64(n)/1e8, 2) + space + yi
		}
		if n >= 1e4 {
			return trimCompactDecimal(float64(n)/1e4, 2) + space + wan
		}
		return strconv.FormatInt(n, 10)
	}
	return i18n.FormatNumber(lang, n, i18n.NumberOptions{
		Notation:          i18n.CompactShort,
		MaxFractionDigits: 2,
	})
}

func cjkCompactUnits(lang string) (wan, yi, space string, ok bool) {
	switch lang {
	case model.LanguageChinese:
		return "万", "亿", " ", true
	case "zh-TW":
		return "萬", "億", " ", true
	case "ja":
		return "万", "億", "", true
	case "ko":
		return "만", "억", "", true
	default:
		return "", "", "", false
	}
}

func trimCompactDecimal(v float64, maxDigits int) string {
	pow := math.Pow10(maxDigits)
	rounded := math.Round(v*pow) / pow
	text := strconv.FormatFloat(rounded, 'f', maxDigits, 64)
	return strings.TrimRight(strings.TrimRight(text, "0"), ".")
}
