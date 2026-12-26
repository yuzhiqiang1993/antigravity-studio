package sessions

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var hosts = [...]string{"", model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceCLI, model.SessionSourceVSCode}
var sortKeys = []string{"sessionsSortRecent", "sessionsSortInteractions", "sessionsSortContext", "sessionsSortSize", "sessionsSortTitle"}

// 服务已按物理来源合并相同 ID。索引和排序只引用本次快照，不改写服务对象。
type entry struct {
	*model.SessionItem
	ordinal         int
	paths           []string
	sources         []string
	search, title   string
	limit, physical int64
	limitKind       string
	flash           time.Time
	previousRatio   float32
}

type catalog struct {
	items      []*entry
	workspaces []string
	counts     map[string]int
	hasSource  [len(hosts)]bool
	size       int64
	incomplete bool
}

func indexCatalog(data model.SessionCatalogResult) *catalog {
	c := &catalog{counts: make(map[string]int), incomplete: data.SourceDetectionIncomplete}
	for i := range data.Items {
		item := &data.Items[i]
		if item.IsSubagent {
			continue
		}
		title := safeText(item.Title)
		e := &entry{SessionItem: item, ordinal: len(c.items) + 1, title: strings.ToLower(title)}
		if item.ContextBreakdown != nil {
			e.limit = item.ContextBreakdown.ContextLimit
			e.physical = item.ContextBreakdown.PhysicalContextLimit
			e.limitKind = item.ContextBreakdown.LimitKind
		}
		for i, host := range hosts[1:] {
			if slices.Contains(item.SourceHosts, host) || slices.Contains(item.SourceInferredHosts, host) ||
				(item.SourceHosts == nil && item.SourceInferredHosts == nil && host == item.SourceType) {
				e.sources = append(e.sources, host)
				c.hasSource[i+1] = true
			}
		}
		for _, raw := range append([]string{item.WorkspacePath}, item.WorkspacePaths...) {
			key := cleanPath(raw)
			if key == "" || slices.Contains(e.paths, key) {
				continue
			}
			if c.counts[key] == 0 {
				c.workspaces = append(c.workspaces, key)
			}
			c.counts[key]++
			e.paths = append(e.paths, key)
		}
		e.search = strings.ToLower(strings.Join([]string{item.ID, title, item.WorkspaceName, item.WorkspacePath, strings.Join(e.paths, "\n")}, "\n"))
		c.items = append(c.items, e)
		c.size += item.SizeBytes
		c.incomplete = c.incomplete || item.SourceDetectionIncomplete
	}
	slices.Sort(c.workspaces)
	return c
}

func cleanPath(raw string) string {
	key := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	root := 1
	if len(key) >= 3 && key[1:3] == ":/" {
		root = 3
		if key[0] >= 'a' && key[0] <= 'z' {
			key = strings.ToUpper(key[:1]) + key[1:]
		}
	}
	for len(key) > root && strings.HasSuffix(key, "/") {
		key = key[:len(key)-1]
	}
	return key
}

func (e *entry) toApp() bool {
	if len(e.sources) == 1 {
		return e.sources[0] == model.SessionSourceCLI
	}
	return e.SourceType == model.SessionSourceCLI
}

type filter struct {
	query, workspace, order string
	source                  int
	rule                    cleanupRule
}

type results struct {
	items  []*entry
	facets [len(hosts)]int
	size   int64
}

func (f filter) apply(c *catalog, now int64, live map[string]string) *results {
	r := &results{}
	query := strings.ToLower(strings.TrimSpace(f.query))
	for _, e := range c.items {
		if f.workspace != "" && !slices.Contains(e.paths, f.workspace) || query != "" && !strings.Contains(e.search, query) || !f.rule.matches(e, now, live) {
			continue
		}
		r.facets[0]++
		for i := 1; i < len(hosts); i++ {
			if slices.Contains(e.sources, hosts[i]) {
				r.facets[i]++
			}
		}
		if f.source != 0 && !slices.Contains(e.sources, hosts[f.source]) {
			continue
		}
		r.items = append(r.items, e)
		r.size += e.SizeBytes
	}
	slices.SortStableFunc(r.items, f.compare)
	return r
}

func (f filter) compare(a, b *entry) int {
	if a.IsPinned != b.IsPinned {
		if a.IsPinned {
			return -1
		}
		return 1
	}
	recent := cmp.Compare(b.UpdatedAtEpochMillis, a.UpdatedAtEpochMillis)
	switch f.order {
	case "sessionsSortInteractions":
		return cmp.Or(cmp.Compare(b.StepCount, a.StepCount), cmp.Compare(b.ModelCallCount, a.ModelCallCount), recent)
	case "sessionsSortContext":
		return cmp.Or(cmp.Compare(b.ContextTokens, a.ContextTokens), cmp.Compare(b.TotalTokens, a.TotalTokens), recent)
	case "sessionsSortSize":
		return cmp.Or(cmp.Compare(b.SizeBytes, a.SizeBytes), recent)
	case "sessionsSortTitle":
		return cmp.Compare(cmp.Or(a.title, a.ID), cmp.Or(b.title, b.ID))
	}
	return recent
}

type group struct {
	key   string
	items []*entry
	size  int64
}

func groups(items []*entry) []*group {
	byPath := make(map[string]*group)
	var out []*group
	for _, e := range items {
		key := cleanPath(e.WorkspacePath)
		g := byPath[key]
		if g == nil {
			g = &group{key: key}
			out = append(out, g)
			byPath[key] = g
		}
		g.items = append(g.items, e)
		g.size += e.SizeBytes
	}
	return out
}

func shortID(id string) string { return id[:min(8, len(id))] }

var (
	markup   = regexp.MustCompile(`<[^>]+>`)
	command  = regexp.MustCompile(`^/[a-zA-Z0-9_-]+(?:\s+|$)`)
	deepPath = regexp.MustCompile(`/(?:Users|home)/[^/\s]+/(?:[^/\s]+/)+([^/\s]+/[^/\s]+)`)
	prefix   = regexp.MustCompile(`(?i)^(?:task\s*:\s*|\[[^\]]+\]\s*:?\s*|(?:you are|act as) (?:a|an|the) [^\n.,;]{2,42}[.,;]\s+)`)
)

func displayTitle(raw, workspace string) string {
	text := requestBody(raw)
	text = command.ReplaceAllString(strings.TrimSpace(markup.ReplaceAllString(text, "")), "")
	var title string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, " #*\t-`"))
		if line == "" {
			continue
		}
		if stripped := prefix.ReplaceAllString(line, ""); stripped != "" {
			line = stripped
		}
		title += line
		if !strings.HasSuffix(line, ":") {
			break
		}
		title += " "
	}
	if len(workspace) >= 6 {
		title = strings.ReplaceAll(title, workspace, path.Base(cleanPath(workspace)))
	}
	return clip(deepPath.ReplaceAllString(title, "…/$1"), 180)
}

func clip(text string, n int) string {
	for pos := range text {
		if n == 0 {
			return text[:pos] + "…"
		}
		n--
	}
	return text
}

func storage(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", max(0, n))
}

func tokens(n int64) string {
	switch {
	case n == 1<<20, n == 2<<20:
		return fmt.Sprintf("%dM", n>>20)
	case n >= 1_000_000:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(n)/1e6), "0"), ".") + "M"
	case n >= 1_000:
		return fmt.Sprintf("%dK", (n+500)/1000)
	}
	return fmt.Sprint(n)
}

func (v *screen) relative(ms int64) string {
	if ms <= 0 {
		return "--"
	}
	d := v.now().Sub(time.UnixMilli(ms))
	switch {
	case d < time.Minute:
		return v.T("sessionsJustNow")
	case d < time.Hour:
		return v.count("sessionsMinutesAgo", int(d/time.Minute))
	case d < 24*time.Hour:
		return v.count("sessionsHoursAgo", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return v.count("sessionsDaysAgo", int(d/(24*time.Hour)))
	}
	return time.UnixMilli(ms).Format("2006-01-02")
}
