package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/net/html"
)

const antigravityRegionsURL = AntigravityRegionsFAQURL

// 与前端 egressRegions.ts 的 Google Terms / FAQ 地区拼写兼容规则保持一致。
var antigravityRegionAliases = map[string]string{
	"macao":               "macau",
	"hong kong sar china": "hong kong",
	"macao sar china":     "macau",
	"korea":               "south korea",
	"turkey":              "türkiye",
	"bahamas":             "the bahamas",
	"gambia":              "the gambia",
	"czech republic":      "czechia",
}

func normalizeAntigravityRegionKey(name string) string {
	key := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "’", "'")
	if alias := antigravityRegionAliases[key]; alias != "" {
		return alias
	}
	return key
}

// MatchAntigravityRegion 对照官方地理可用性名单判定出口地区归属（listed / unlisted / unknown）。
func MatchAntigravityRegion(code, country string, countries []string) string {
	key := normalizeAntigravityRegionKey(country)
	if key == "" || len(countries) == 0 {
		return model.RegionStatusUnknown
	}
	for _, entry := range countries {
		switch normalizeAntigravityRegionKey(entry) {
		case key:
			return model.RegionStatusListed
		case key + " (supported territories)":
			return model.RegionStatusUnknown
		}
	}
	if strings.TrimSpace(code) == "" {
		return model.RegionStatusUnknown
	}
	return model.RegionStatusUnlisted
}

// AntigravityRegionCache 缓存官方名单，合并并发刷新，失败时保留最近一次完整结果。
type AntigravityRegionCache struct {
	mu          sync.Mutex
	lastAttempt time.Time
	snapshot    model.AntigravityRegions
}

// CountriesForCheck 体检可复用官方名单。陌生候选线路的返回值及失败冷却均不写回全局缓存。
func (c *AntigravityRegionCache) CountriesForCheck(ctx context.Context, client *http.Client) []string {
	if c.mu.TryLock() {
		snapshot := c.snapshot
		c.mu.Unlock()
		if len(snapshot.Countries) > 0 && time.Since(time.UnixMilli(snapshot.CheckedAt)) < 24*time.Hour {
			return snapshot.Countries
		}
	}
	countries, _ := fetchAntigravityRegions(ctx, client)
	return countries
}

func (c *AntigravityRegionCache) Get(ctx context.Context, client *http.Client, force bool) model.AntigravityRegions {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if ctx.Err() != nil || now.Sub(c.lastAttempt) < time.Minute || (!force &&
		(now.Sub(c.lastAttempt) < 15*time.Minute || (c.snapshot.CheckedAt > 0 && c.snapshot.Error == "" && now.Sub(time.UnixMilli(c.snapshot.CheckedAt)) < 24*time.Hour))) {
		return c.snapshot
	}
	c.lastAttempt = now
	countries, err := fetchAntigravityRegions(ctx, client)
	if err != nil {
		c.snapshot.Error = err.Error()
	} else {
		c.snapshot = model.AntigravityRegions{Countries: countries, CheckedAt: time.Now().UnixMilli()}
	}
	return c.snapshot
}

func fetchAntigravityRegions(ctx context.Context, client *http.Client) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, antigravityRegionsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(model.HeaderAcceptLanguage, "en")
	probe := *client
	probe.Jar = nil
	probe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := probe.Do(req)
	if err != nil {
		return nil, errors.New("无法访问 Antigravity 官方名单")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("官方名单返回 HTTP %d", resp.StatusCode)
	}
	return parseAntigravityRegions(io.LimitReader(resp.Body, 1<<20))
}

var regionGroupCount = regexp.MustCompile(`\((\d+) countries and territories\)$`)

// 只读地理可用性区块。官方标题计数可能滞后，仍要求分组闭合及下一节边界。
func parseAntigravityRegions(body io.Reader) ([]string, error) {
	z := html.NewTokenizer(body)
	var countries []string
	seen := make(map[string]bool)
	var text strings.Builder
	var section, group bool
	var field string
	var expected, count, groups int
	invalid := errors.New("Antigravity 官方地区名单结构不完整")
	for {
		switch z.Next() {
		case html.ErrorToken:
			return nil, invalid
		case html.StartTagToken:
			tok := z.Token()
			if tok.Data == "h2" {
				if section {
					if groups < 5 || group || len(countries) < 150 {
						return nil, invalid
					}
					return countries, nil
				}
				for _, attr := range tok.Attr {
					section = section || (attr.Key == "id" && attr.Val == "what-is-google-antigravitys-geographical-availability")
				}
			}
			if !section {
				continue
			}
			if tok.Data == "details" {
				group, expected, count = true, 0, 0
			}
			if group && (tok.Data == "summary" || tok.Data == "li") {
				field = tok.Data
				text.Reset()
			}
		case html.TextToken:
			if field != "" {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			tag, _ := z.TagName()
			if !group {
				continue
			}
			if string(tag) == field {
				name := strings.Join(strings.Fields(text.String()), " ")
				if field == "summary" {
					match := regionGroupCount.FindStringSubmatch(name)
					if match == nil {
						return nil, invalid
					}
					expected, _ = strconv.Atoi(match[1])
				} else {
					if name == "" || seen[name] {
						return nil, invalid
					}
					seen[name] = true
					countries = append(countries, name)
					count++
				}
				field = ""
			}
			if string(tag) == "details" {
				if count == 0 || count < expected-1 || count > expected+1 {
					return nil, invalid
				}
				groups++
				group = false
			}
		}
	}
}
