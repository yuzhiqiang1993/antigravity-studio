package network

import (
	"bytes"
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

var regionGroupCount = regexp.MustCompile(`(?i)\b(\d+)\s+countries(?:\s+(?:and|or)\s+territories|\s*/\s*territories)?\b`)

func headingLevel(tag string) int {
	if len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6' {
		return int(tag[1] - '0')
	}
	return 0
}

func isDocumentEndTag(tag string) bool {
	return tag == "main" || tag == "article" || tag == "footer" || tag == "body" || tag == "html"
}

func attrValue(attrs []html.Attribute, key string) string {
	for _, attr := range attrs {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func isGeoHeading(id, title string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "what-is-google-antigravitys-geographical-availability" || id == "geographical-availability" {
		return true
	}
	if strings.Contains(id, "mobile") || strings.Contains(id, "workspace") || strings.Contains(id, "business") {
		return false
	}
	if strings.Contains(id, "geographical-availability") || strings.Contains(id, "supported-countries") || strings.Contains(id, "available-countries") {
		return true
	}
	title = strings.ToLower(title)
	if strings.Contains(title, "mobile") || strings.Contains(title, "workspace") || strings.Contains(title, "business") {
		return false
	}
	return strings.Contains(title, "geographical availability") ||
		strings.Contains(title, "supported countries") ||
		strings.Contains(title, "available countries")
}

func isExcludedSubheading(id, title string) bool {
	combined := strings.ToLower(id + " " + title)
	for _, kw := range []string{"unsupported", "not available", "excluded", "ineligible"} {
		if strings.Contains(combined, kw) {
			return true
		}
	}
	return false
}

func regionCountMatches(count, expected int) bool {
	if count == 0 || expected <= 0 {
		return false
	}
	tol := max(3, expected/10)
	return count >= expected-tol && count <= expected+tol
}

func isLikelyRegionItem(name string) bool {
	if name == "" || len(name) > 80 {
		return false
	}
	last := name[len(name)-1]
	return last != '.' && last != '?' && last != '!' && last != ':'
}

type regionCollector struct {
	counted, plain         []string
	countedSeen, plainSeen map[string]bool
	countedGroups          int
	sawCounted, badCounted bool
}

func (c *regionCollector) reset() {
	*c = regionCollector{
		countedSeen: make(map[string]bool),
		plainSeen:   make(map[string]bool),
	}
}

func (c *regionCollector) empty() bool {
	return !c.sawCounted && len(c.counted) == 0 && len(c.plain) == 0
}

func (c *regionCollector) addPlain(name string) {
	if !isLikelyRegionItem(name) || c.plainSeen[name] {
		return
	}
	c.plainSeen[name] = true
	c.plain = append(c.plain, name)
}

func (c *regionCollector) finishDetails(expected int, hasCount bool, items []string) {
	if hasCount {
		c.sawCounted = true
		added := 0
		for _, name := range items {
			if name == "" || c.countedSeen[name] {
				continue
			}
			c.countedSeen[name] = true
			c.counted = append(c.counted, name)
			added++
		}
		if !regionCountMatches(added, expected) {
			c.badCounted = true
			return
		}
		c.countedGroups++
		return
	}
	if len(items) < 5 {
		return
	}
	for _, name := range items {
		c.addPlain(name)
	}
}

func (c *regionCollector) result() ([]string, bool) {
	if c.sawCounted {
		if c.badCounted || c.countedGroups < 5 || len(c.counted) < 150 {
			return nil, false
		}
		return c.counted, true
	}
	if len(c.plain) >= 150 {
		return c.plain, true
	}
	return nil, false
}

// 解析官方地理可用性名单：优先按地理可用性标题区块提取（兼容任意标题层级、无括号计数及纯列表），
// 若页面彻底变更标题结构，再兜底扫描整页符合国家计数特征的折叠分组，始终要求分组与页面边界完整。
func parseAntigravityRegions(body io.Reader) ([]string, error) {
	invalid := errors.New("Antigravity 官方地区名单结构不完整")
	raw, err := io.ReadAll(body)
	if err != nil || len(raw) == 0 {
		return nil, invalid
	}
	if countries, ok := parseRegionSection(raw); ok {
		return countries, nil
	}
	if countries, ok := parseRegionDetailsFallback(raw); ok {
		return countries, nil
	}
	return nil, invalid
}

type sectionParser struct {
	col                                                         regionCollector
	sectionLevel, inHeading, asideDepth, detailsDepth, expected int
	headingID, field                                            string
	hasCount                                                    bool
	groupItems                                                  []string
	headingText                                                 strings.Builder
	text                                                        strings.Builder
}

func (p *sectionParser) resetSection() {
	p.sectionLevel, p.detailsDepth, p.field = 0, 0, ""
	p.col.reset()
}

func (p *sectionParser) finishIfReady() ([]string, bool) {
	if p.detailsDepth == 0 {
		if res, ok := p.col.result(); ok {
			return res, true
		}
	}
	p.resetSection()
	return nil, false
}

func (p *sectionParser) onStart(tok html.Token) ([]string, bool) {
	if tok.Data == "aside" {
		p.asideDepth++
		return nil, false
	}
	if level := headingLevel(tok.Data); level > 0 {
		if p.sectionLevel > 0 && level <= p.sectionLevel {
			if res, ok := p.finishIfReady(); ok {
				return res, true
			}
		}
		p.inHeading, p.headingID = level, attrValue(tok.Attr, "id")
		p.headingText.Reset()
		return nil, false
	}
	if p.sectionLevel == 0 || p.asideDepth > 0 {
		return nil, false
	}
	if tok.Data == "details" {
		p.detailsDepth++
		if p.detailsDepth == 1 {
			p.hasCount, p.expected, p.groupItems = false, 0, nil
		}
	} else if (p.detailsDepth == 1 && tok.Data == "summary") || tok.Data == "li" {
		p.field = tok.Data
		p.text.Reset()
	}
	return nil, false
}

func (p *sectionParser) onEnd(tag string) ([]string, bool) {
	if tag == "aside" && p.asideDepth > 0 {
		p.asideDepth--
		return nil, false
	}
	if p.inHeading > 0 && headingLevel(tag) == p.inHeading {
		title := normalizeSpace(p.headingText.String())
		if p.sectionLevel == 0 && isGeoHeading(p.headingID, title) {
			p.sectionLevel = p.inHeading
			p.col.reset()
		} else if p.sectionLevel > 0 && isExcludedSubheading(p.headingID, title) {
			p.inHeading = 0
			return p.finishIfReady()
		} else if p.sectionLevel > 0 && p.col.empty() && isGeoHeading(p.headingID, title) {
			p.sectionLevel = p.inHeading
		}
		p.inHeading = 0
		return nil, false
	}
	if p.sectionLevel == 0 {
		return nil, false
	}
	if isDocumentEndTag(tag) {
		return p.finishIfReady()
	}
	if p.asideDepth > 0 {
		return nil, false
	}
	if p.field != "" && tag == p.field {
		name := normalizeSpace(p.text.String())
		if p.field == "summary" && p.detailsDepth == 1 {
			if m := regionGroupCount.FindStringSubmatch(name); m != nil {
				p.hasCount = true
				p.expected, _ = strconv.Atoi(m[1])
			}
		} else if p.field == "li" && name != "" {
			if p.detailsDepth == 1 {
				p.groupItems = append(p.groupItems, name)
			} else if p.detailsDepth == 0 {
				p.col.addPlain(name)
			}
		}
		p.field = ""
	}
	if tag == "details" && p.detailsDepth > 0 {
		p.detailsDepth--
		if p.detailsDepth == 0 {
			p.col.finishDetails(p.expected, p.hasCount, p.groupItems)
		}
	}
	return nil, false
}

func parseRegionSection(raw []byte) ([]string, bool) {
	z := html.NewTokenizer(bytes.NewReader(raw))
	var p sectionParser
	p.col.reset()
	for {
		switch z.Next() {
		case html.ErrorToken:
			return nil, false
		case html.StartTagToken:
			if res, ok := p.onStart(z.Token()); ok {
				return res, true
			}
		case html.TextToken:
			if p.inHeading > 0 {
				p.headingText.Write(z.Text())
			}
			if p.field != "" {
				p.text.Write(z.Text())
			}
		case html.EndTagToken:
			tagBytes, _ := z.TagName()
			if res, ok := p.onEnd(string(tagBytes)); ok {
				return res, true
			}
		}
	}
}

func parseRegionDetailsFallback(raw []byte) ([]string, bool) {
	z := html.NewTokenizer(bytes.NewReader(raw))
	var col regionCollector
	col.reset()
	var asideDepth, detailsDepth, expected int
	var hasCount, closedAfterLast bool
	var field string
	var groupItems []string
	var text strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			if !closedAfterLast || detailsDepth != 0 {
				return nil, false
			}
			return col.result()
		case html.StartTagToken:
			tok := z.Token()
			if tok.Data == "aside" {
				asideDepth++
				continue
			}
			if headingLevel(tok.Data) > 0 && detailsDepth == 0 && col.countedGroups > 0 {
				closedAfterLast = true
			}
			if asideDepth > 0 {
				continue
			}
			if tok.Data == "details" {
				detailsDepth++
				if detailsDepth == 1 {
					hasCount, expected, groupItems = false, 0, nil
				}
			} else if detailsDepth == 1 && (tok.Data == "summary" || tok.Data == "li") {
				field = tok.Data
				text.Reset()
			}
		case html.TextToken:
			if field != "" {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			tagBytes, _ := z.TagName()
			tag := string(tagBytes)
			if tag == "aside" && asideDepth > 0 {
				asideDepth--
				continue
			}
			if isDocumentEndTag(tag) && detailsDepth == 0 && col.countedGroups > 0 {
				closedAfterLast = true
			}
			if asideDepth > 0 {
				continue
			}
			if field != "" && tag == field {
				name := normalizeSpace(text.String())
				if field == "summary" {
					if m := regionGroupCount.FindStringSubmatch(name); m != nil {
						hasCount = true
						expected, _ = strconv.Atoi(m[1])
					}
				} else if name != "" {
					groupItems = append(groupItems, name)
				}
				field = ""
			}
			if tag == "details" && detailsDepth > 0 {
				detailsDepth--
				if detailsDepth == 0 && hasCount {
					col.finishDetails(expected, true, groupItems)
					closedAfterLast = false
				}
			}
		}
	}
}
