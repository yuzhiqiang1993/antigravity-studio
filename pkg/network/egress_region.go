package network

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	defaultGoogleTermsRegionURL = GoogleTermsRegionURL
	egressRegionBodyLimit       = 512 * 1024
	egressRegionProbeTimeout    = 8 * time.Second
)

var (
	termsCountryLinkPattern  = regexp.MustCompile(`(?i)Country version:\s*</a>\s*([^<]+)`)
	termsCountryPlainPattern = regexp.MustCompile(`(?i)Country version:\s*([^<\r\n]+)`)
)

var googleTermsCountryToCode = map[string]string{
	"united states":        "US",
	"japan":                "JP",
	"singapore":            "SG",
	"taiwan":               "TW",
	"hong kong":            "HK",
	"macao":                "MO",
	"macau":                "MO",
	"china":                "CN",
	"united kingdom":       "GB",
	"south korea":          "KR",
	"korea":                "KR",
	"canada":               "CA",
	"germany":              "DE",
	"france":               "FR",
	"australia":            "AU",
	"netherlands":          "NL",
	"india":                "IN",
	"ireland":              "IE",
	"switzerland":          "CH",
	"sweden":               "SE",
	"norway":               "NO",
	"finland":              "FI",
	"denmark":              "DK",
	"italy":                "IT",
	"spain":                "ES",
	"poland":               "PL",
	"brazil":               "BR",
	"mexico":               "MX",
	"argentina":            "AR",
	"malaysia":             "MY",
	"thailand":             "TH",
	"vietnam":              "VN",
	"indonesia":            "ID",
	"philippines":          "PH",
	"new zealand":          "NZ",
	"turkey":               "TR",
	"türkiye":              "TR",
	"russia":               "RU",
	"ukraine":              "UA",
	"israel":               "IL",
	"united arab emirates": "AE",
	"south africa":         "ZA",
}

// ParseGoogleTermsCountry 从 Google Terms 页面 HTML 中解析当前出口地区名并映射 ISO 两位代码。
func ParseGoogleTermsCountry(body string) (regionCode string, countryName string) {
	var raw string
	if m := termsCountryLinkPattern.FindStringSubmatch(body); len(m) >= 2 {
		raw = m[1]
	} else if m := termsCountryPlainPattern.FindStringSubmatch(body); len(m) >= 2 {
		raw = m[1]
	}
	countryName = strings.TrimSpace(html.UnescapeString(raw))
	if countryName == "" {
		return "", ""
	}
	regionCode = googleTermsCountryToCode[strings.ToLower(countryName)]
	return regionCode, countryName
}

// DetectEgressRegion 不携带任何账号凭据请求 Google 条款页，探测当前 HTTP 客户端的实际出口国家/地区。
func DetectEgressRegion(ctx context.Context, client *http.Client) *model.EgressRegionResult {
	return detectEgressRegionFromURL(ctx, client, defaultGoogleTermsRegionURL)
}

func detectEgressRegionFromURL(ctx context.Context, client *http.Client, targetURL string) *model.EgressRegionResult {
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, egressRegionProbeTimeout)
	defer cancel()

	if client == nil {
		return &model.EgressRegionResult{CheckedAt: time.Now().UnixMilli(), Error: "出口地区探测失败: " + ErrMissingOutboundClient.Error()}
	}

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return &model.EgressRegionResult{
			CheckedAt: time.Now().UnixMilli(),
			Error:     "构造出口探测请求失败: " + err.Error(),
		}
	}
	req.Header.Set(model.HeaderAcceptLanguage, "en-US,en;q=0.9")
	req.Header.Set(model.HeaderUserAgent, "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return &model.EgressRegionResult{
			CheckedAt: time.Now().UnixMilli(),
			Error:     "出口地区探测失败: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	checkedAt := time.Now().UnixMilli()
	body, err := io.ReadAll(io.LimitReader(resp.Body, egressRegionBodyLimit))
	if err != nil {
		return &model.EgressRegionResult{
			CheckedAt: checkedAt,
			Error:     "读取出口探测响应失败: " + err.Error(),
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &model.EgressRegionResult{
			CheckedAt: checkedAt,
			Error:     fmt.Sprintf("出口地区探测返回 HTTP %d", resp.StatusCode),
		}
	}

	code, name := ParseGoogleTermsCountry(string(body))
	if code == "" && name == "" {
		return &model.EgressRegionResult{
			CheckedAt: checkedAt,
			Error:     "未能从响应中解析出口国家/地区",
		}
	}
	return &model.EgressRegionResult{
		RegionCode:  code,
		CountryName: name,
		CheckedAt:   checkedAt,
	}
}
