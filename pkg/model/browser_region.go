package model

import (
	"fmt"
	"strings"
)

// BrowserRegionPreset 描述一个区域的完整浏览器地域指纹预设（时区、BCP-47 语言/Locale 及中心城市基准坐标）。
type BrowserRegionPreset struct {
	Code      string
	Timezone  string
	Language  string
	Latitude  float64
	Longitude float64
}

var browserRegionPresets = []BrowserRegionPreset{
	{Code: "US", Timezone: "America/New_York", Language: "en-US", Latitude: 40.7128, Longitude: -74.0060},
	{Code: "US-EAST", Timezone: "America/New_York", Language: "en-US", Latitude: 40.7128, Longitude: -74.0060},
	{Code: "US-WEST", Timezone: "America/Los_Angeles", Language: "en-US", Latitude: 34.0522, Longitude: -118.2437},
	{Code: "CA", Timezone: "America/Toronto", Language: "en-CA", Latitude: 43.6532, Longitude: -79.3832},
	{Code: "JP", Timezone: "Asia/Tokyo", Language: "ja-JP", Latitude: 35.6762, Longitude: 139.6503},
	{Code: "SG", Timezone: "Asia/Singapore", Language: "en-SG", Latitude: 1.3521, Longitude: 103.8198},
	{Code: "GB", Timezone: "Europe/London", Language: "en-GB", Latitude: 51.5074, Longitude: -0.1278},
	{Code: "DE", Timezone: "Europe/Berlin", Language: "de-DE", Latitude: 52.5200, Longitude: 13.4050},
	{Code: "FR", Timezone: "Europe/Paris", Language: "fr-FR", Latitude: 48.8566, Longitude: 2.3522},
	{Code: "NL", Timezone: "Europe/Amsterdam", Language: "nl-NL", Latitude: 52.3676, Longitude: 4.9041},
	{Code: "KR", Timezone: "Asia/Seoul", Language: "ko-KR", Latitude: 37.5665, Longitude: 126.9780},
	{Code: "TW", Timezone: "Asia/Taipei", Language: "zh-TW", Latitude: 25.0330, Longitude: 121.5654},
	{Code: "HK", Timezone: "Asia/Hong_Kong", Language: "zh-HK", Latitude: 22.3193, Longitude: 114.1694},
	{Code: "AU", Timezone: "Australia/Sydney", Language: "en-AU", Latitude: -33.8688, Longitude: 151.2093},
	{Code: "IN", Timezone: "Asia/Kolkata", Language: "en-IN", Latitude: 19.0760, Longitude: 72.8777},
	{Code: "BR", Timezone: "America/Sao_Paulo", Language: "pt-BR", Latitude: -23.5505, Longitude: -46.6333},
}

var browserRegionAliases = map[string]string{
	"US": "US", "USA": "US", "UNITED STATES": "US", "AMERICA": "US", "美国": "US",
	"US-EAST": "US-EAST", "USEAST": "US-EAST", "NY": "US-EAST", "NYC": "US-EAST", "美东": "US-EAST", "纽约": "US-EAST",
	"US-WEST": "US-WEST", "USWEST": "US-WEST", "LA": "US-WEST", "LAX": "US-WEST", "SJ": "US-WEST", "SJC": "US-WEST", "美西": "US-WEST", "洛杉矶": "US-WEST", "圣何塞": "US-WEST",
	"CA": "CA", "CANADA": "CA", "加拿大": "CA", "多伦多": "CA",
	"JP": "JP", "JAPAN": "JP", "TOKYO": "JP", "日本": "JP", "东京": "JP", "大阪": "JP",
	"SG": "SG", "SINGAPORE": "SG", "新加坡": "SG", "狮城": "SG",
	"GB": "GB", "UK": "GB", "LONDON": "GB", "英国": "GB", "伦敦": "GB",
	"DE": "DE", "EU": "DE", "GERMANY": "DE", "德国": "DE", "法兰克福": "DE", "柏林": "DE",
	"FR": "FR", "FRANCE": "FR", "法国": "FR", "巴黎": "FR",
	"NL": "NL", "NETHERLANDS": "NL", "荷兰": "NL", "阿姆斯特丹": "NL",
	"KR": "KR", "KOREA": "KR", "SEOUL": "KR", "韩国": "KR", "首尔": "KR",
	"TW": "TW", "TAIWAN": "TW", "台湾": "TW", "台北": "TW",
	"HK": "HK", "HONG KONG": "HK", "香港": "HK",
	"AU": "AU", "AUSTRALIA": "AU", "澳大利亚": "AU", "澳洲": "AU", "悉尼": "AU",
	"IN": "IN", "INDIA": "IN", "印度": "IN",
	"BR": "BR", "BRAZIL": "BR", "巴西": "BR",
}

// SupportedBrowserRegionCodes 返回对外展示与校验错误提示用的标准区域代码列表。
func SupportedBrowserRegionCodes() string {
	return "US, US-WEST, JP, SG, GB, DE, FR, NL, KR, TW, HK, CA, AU, IN, BR"
}

// ResolveBrowserRegionPreset 将国家/地区代码或常见中英文名称解析为标准区域指纹预设。
func ResolveBrowserRegionPreset(raw string) (BrowserRegionPreset, error) {
	key := strings.ToUpper(strings.TrimSpace(raw))
	key = strings.ReplaceAll(key, "_", "-")
	code, ok := browserRegionAliases[key]
	if !ok {
		return BrowserRegionPreset{}, fmt.Errorf("unsupported region %q (supported: %s)", raw, SupportedBrowserRegionCodes())
	}
	for _, p := range browserRegionPresets {
		if p.Code == code {
			return p, nil
		}
	}
	return BrowserRegionPreset{}, fmt.Errorf("unsupported region %q", raw)
}

// LookupBrowserRegionByTimezone 根据生效的 IANA 时区反查对应的区域预设（用于自动补齐 CDP Locale 与城市基准坐标）。
func LookupBrowserRegionByTimezone(tz string) (BrowserRegionPreset, bool) {
	trimmed := strings.TrimSpace(tz)
	if trimmed == "" {
		return BrowserRegionPreset{}, false
	}
	for _, p := range browserRegionPresets {
		if strings.EqualFold(p.Timezone, trimmed) {
			return p, true
		}
	}
	return BrowserRegionPreset{}, false
}
