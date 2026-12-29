package kit

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/i18n"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// FormatInteger 按当前界面语言格式化整数（含本地化千分位分组）。
func FormatInteger(lang string, n int64) string {
	lang = model.NormalizeStudioLanguage(lang)
	return i18n.FormatNumber(lang, n, i18n.NumberOptions{Integer: true})
}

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

// FormatTokenWithCompact 用于空间充裕的详情/提示区域：展示原始分组整数，
// 当当前语言下存在量级换算单位时在末尾附带格式化结果（如 295,096 (29.51 万) / 295,096 (295.1K)）。
func FormatTokenWithCompact(lang string, n int64) string {
	lang = model.NormalizeStudioLanguage(lang)
	raw := FormatInteger(lang, n)
	compact := FormatCompactTokens(lang, n)
	if !hasCompactUnit(compact) {
		return raw
	}
	return raw + " (" + compact + ")"
}

// FormatCompactDuration 用于紧凑区域直接展示格式化后的耗时：
// 1 秒以内显示 ms，1 分钟以内按 2 位小数显示 s，1 分钟及以上按当前语言显示分/秒。
func FormatCompactDuration(lang string, ms int64) string {
	if ms < 0 {
		return "—"
	}
	lang = model.NormalizeStudioLanguage(lang)
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + " ms"
	}
	if ms < 60_000 {
		return formatFixedSeconds(lang, float64(ms)/1000) + " s"
	}
	mins := ms / 60_000
	remMs := ms % 60_000
	minUnit, secUnit, gap := durationUnits(lang)
	if remMs == 0 {
		return FormatInteger(lang, mins) + minUnit
	}
	return FormatInteger(lang, mins) + minUnit + gap + formatFixedSeconds(lang, float64(remMs)/1000) + secUnit
}

// FormatDurationWithCompact 用于空间充裕的详情/提示区域：保留原始毫秒并在 >= 1s 时附带格式化耗时。
func FormatDurationWithCompact(lang string, ms int64) string {
	if ms < 0 {
		return "—"
	}
	lang = model.NormalizeStudioLanguage(lang)
	raw := FormatInteger(lang, ms) + " ms"
	if ms < 1000 {
		return raw
	}
	return raw + " (" + FormatCompactDuration(lang, ms) + ")"
}

// FormatCountdown 将剩余秒数格式化为简洁的本地化倒计时文本（天/时/分/<1分）。
func FormatCountdown(p *Page, seconds int64) string {
	minutes := seconds / 60
	switch {
	case minutes >= 1440:
		key := "formatCountdownDaysHours"
		if minutes/60%24 == 0 {
			key = "formatCountdownDays"
		}
		return p.T(key, "days", strconv.FormatInt(minutes/1440, 10), "hours", strconv.FormatInt(minutes/60%24, 10))
	case minutes >= 60:
		key := "formatCountdownHoursMinutes"
		if minutes%60 == 0 {
			key = "formatCountdownHours"
		}
		return p.T(key, "hours", strconv.FormatInt(minutes/60, 10), "minutes", strconv.FormatInt(minutes%60, 10))
	case minutes > 0:
		return p.T("formatCountdownMinutes", "minutes", strconv.FormatInt(minutes, 10))
	default:
		return p.T("formatCountdownLessThanMinute")
	}
}

func formatFixedSeconds(lang string, sec float64) string {
	return i18n.FormatNumber(lang, sec, i18n.NumberOptions{
		MinFractionDigits: 2,
		MaxFractionDigits: 2,
		NoGrouping:        true,
	})
}

func durationUnits(lang string) (minUnit, secUnit, gap string) {
	switch lang {
	case model.LanguageChinese, "zh-TW":
		return " 分", " 秒", " "
	case "ja":
		return "分", "秒", ""
	case "ko":
		return "분", "초", " "
	case "ru":
		return " мин", " с", " "
	default:
		return "m", "s", " "
	}
}

func hasCompactUnit(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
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
