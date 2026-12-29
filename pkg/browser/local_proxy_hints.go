package browser

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const hintProbeTimeout = 120 * time.Millisecond

var commonLocalProxyPorts = []struct {
	port  int
	label string
}{
	{7890, "Local Proxy 7890"},
	{7891, "Local Proxy 7891"},
	{7897, "Local Proxy 7897"},
	{6152, "Local Proxy 6152 (Surge)"},
	{1087, "Local Proxy 1087"},
	{1080, "Local Proxy 1080"},
	{10808, "Local Proxy 10808"},
	{10809, "Local Proxy 10809"},
	{20171, "Local Proxy 20171"},
}

// ScanLocalProxyHints 只读汇聚本机可用无账密代理候选（Clash listeners / Studio 已配代理 / 环境变量 / 常见监听端口），
// 严格剥离任何密码、Token 与远端服务器凭据，用于前端一键填入及外部 AI 辅助配置。
func ScanLocalProxyHints(globalOutbound model.OutboundProxyConfig, accounts []model.AccountInfo) []model.LocalProxyHint {
	byKey := make(map[string]model.LocalProxyHint)
	addHint := func(h model.LocalProxyHint) {
		if h.Host == "" || !model.ValidTCPPort(h.Port) {
			return
		}
		if h.Protocol != model.OutboundProxyProtocolSOCKS5 {
			h.Protocol = model.OutboundProxyProtocolHTTP
		}
		key := fmt.Sprintf("%s://%s:%d", h.Protocol, strings.ToLower(h.Host), h.Port)
		if existing, exists := byKey[key]; exists {
			if existing.Region == "" && h.Region != "" {
				existing.Region = h.Region
				existing.Timezone = h.Timezone
				existing.Label = h.Label
				byKey[key] = existing
			}
			return
		}
		byKey[key] = h
	}

	for _, hint := range ReadClashListenerHints() {
		addHint(hint)
	}
	collectConfiguredProxyHints(globalOutbound, accounts, addHint)
	collectEnvProxyHints(addHint)

	// 常见本机默认端口仅当正在监听时才补充，避免返回一堆噪音。
	probeCommonLocalPorts(byKey, addHint)

	hints := make([]model.LocalProxyHint, 0, len(byKey))
	for _, h := range byKey {
		hints = append(hints, h)
	}
	probeHintsReachability(hints)
	sort.Slice(hints, func(i, j int) bool {
		if hints[i].Reachable != hints[j].Reachable {
			return hints[i].Reachable
		}
		if hints[i].Port != hints[j].Port {
			return hints[i].Port < hints[j].Port
		}
		return hints[i].Label < hints[j].Label
	})
	return hints
}

func collectConfiguredProxyHints(
	globalOutbound model.OutboundProxyConfig,
	accounts []model.AccountInfo,
	add func(model.LocalProxyHint),
) {
	if res := resolveGlobalProxyResolution(globalOutbound); res.Status == model.BrowserProxyStatusOK {
		add(model.LocalProxyHint{
			Label:    fmt.Sprintf("Studio Global (%s:%d)", res.Host, res.Port),
			Source:   "global_proxy",
			Protocol: res.Protocol,
			Host:     res.Host,
			Port:     res.Port,
		})
	}
	for _, acc := range accounts {
		res := resolveAccountProxyResolution(acc.ProxyConfig)
		if res.Status != model.BrowserProxyStatusOK {
			continue
		}
		add(model.LocalProxyHint{
			Label:    fmt.Sprintf("Account Proxy (%s:%d)", res.Host, res.Port),
			Source:   "account_proxy",
			Protocol: res.Protocol,
			Host:     res.Host,
			Port:     res.Port,
		})
	}
}

func collectEnvProxyHints(add func(model.LocalProxyHint)) {
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.User != nil || parsed.Hostname() == "" {
			continue
		}
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || !model.ValidTCPPort(port) {
			continue
		}
		proto := model.OutboundProxyProtocolHTTP
		if strings.HasPrefix(strings.ToLower(parsed.Scheme), "socks") {
			proto = model.OutboundProxyProtocolSOCKS5
		}
		add(model.LocalProxyHint{
			Label:    fmt.Sprintf("Env %s (%s:%d)", strings.ToUpper(key), parsed.Hostname(), port),
			Source:   "env_proxy",
			Protocol: proto,
			Host:     parsed.Hostname(),
			Port:     port,
		})
	}
}

func probeCommonLocalPorts(existing map[string]model.LocalProxyHint, add func(model.LocalProxyHint)) {
	var wg sync.WaitGroup
	// existing 与 add 共用同一张表，等所有探测结束后再写入。
	listening := make([]bool, len(commonLocalProxyPorts))
	for i, item := range commonLocalProxyPorts {
		key := model.LoopbackHTTPURL(item.port)
		if _, ok := existing[key]; ok {
			continue
		}
		wg.Go(func() { listening[i] = dialLoopbackPort(model.LoopbackIPv4, item.port) })
	}
	wg.Wait()
	for i, item := range commonLocalProxyPorts {
		if listening[i] {
			add(model.LocalProxyHint{
				Label: item.label, Source: "local_port", Protocol: model.OutboundProxyProtocolHTTP,
				Host: model.LoopbackIPv4, Port: item.port, Reachable: true,
			})
		}
	}
}

func probeHintsReachability(hints []model.LocalProxyHint) {
	var wg sync.WaitGroup
	for i := range hints {
		if hints[i].Reachable || !isLoopbackProxyHost(hints[i].Host) {
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			hints[idx].Reachable = dialLoopbackPort(hints[idx].Host, hints[idx].Port)
		}(i)
	}
	wg.Wait()
}

func dialLoopbackPort(host string, port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), hintProbeTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// ReadClashListenerHints 从配置文件读取本机监听端口、节点名称与地区，不探测网络。
func ReadClashListenerHints() []model.LocalProxyHint {
	for _, path := range candidateClashConfigPaths() {
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			continue
		}
		if parsed := ParseClashListenersYAML(string(raw)); len(parsed) > 0 {
			return parsed
		}
	}
	return nil
}

func candidateClashConfigPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	var paths []string
	appendFlClash := func(dir string) {
		if accepted := resolveFlClashAcceptedBody(dir); accepted != "" {
			paths = append(paths, accepted)
		}
		paths = append(paths, filepath.Join(dir, "config.yaml"))
	}
	switch runtime.GOOS {
	case "darwin":
		base := filepath.Join(home, "Library", "Application Support")
		appendFlClash(filepath.Join(base, "com.follow.clash"))
		paths = append(paths, filepath.Join(base, "io.github.clash-verge-rev.clash-verge-rev", "clash-verge.yaml"))
	case "windows":
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			appendFlClash(filepath.Join(appData, "com.follow.clash"))
			paths = append(paths, filepath.Join(appData, "io.github.clash-verge-rev.clash-verge-rev", "clash-verge.yaml"))
		}
	default:
		base := filepath.Join(home, ".config")
		appendFlClash(filepath.Join(base, "com.follow.clash"))
		paths = append(paths, filepath.Join(base, "io.github.clash-verge-rev.clash-verge-rev", "clash-verge.yaml"))
	}
	return paths
}

func resolveFlClashAcceptedBody(flclashDir string) string {
	raw, err := os.ReadFile(filepath.Join(flclashDir, "accepted.json"))
	if err != nil {
		return ""
	}
	var doc struct {
		Body struct {
			Generation string `json:"generation"`
		} `json:"body"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	gen := strings.TrimSpace(doc.Body.Generation)
	if gen == "" || strings.ContainsAny(gen, `/\..`) {
		return ""
	}
	return filepath.Join(flclashDir, "accepted", gen+".body")
}

// ParseClashListenersYAML 仅解析 Clash/FlClash YAML 的 listeners 本地端口与地区标签（绝不读取任何节点密码/密钥）。
func ParseClashListenersYAML(yamlText string) []model.LocalProxyHint {
	inListeners := false
	curPort := 0
	curProxy := ""
	byPort := make(map[int]model.LocalProxyHint)
	flush := func() {
		if model.ValidTCPPort(curPort) && curProxy != "" {
			byPort[curPort] = buildListenerHint(curPort, curProxy)
		}
		curPort, curProxy = 0, ""
	}

	for rawLine := range strings.SplitSeq(yamlText, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		isTopLevel := !strings.HasPrefix(rawLine, " ") && !strings.HasPrefix(rawLine, "\t")
		if isTopLevel {
			if inListeners {
				flush()
				break
			}
			if trimmed == "listeners:" {
				inListeners = true
			}
			continue
		}
		if !inListeners {
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			flush()
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
			if strings.HasPrefix(rest, "{") {
				if p, name, ok := parseFlowListener(rest); ok {
					byPort[p] = buildListenerHint(p, name)
				}
				continue
			}
			applyListenerKV(rest, &curPort, &curProxy)
			continue
		}
		applyListenerKV(trimmed, &curPort, &curProxy)
	}
	if inListeners {
		flush()
	}

	ports := make([]int, 0, len(byPort))
	for p := range byPort {
		ports = append(ports, p)
	}
	slices.Sort(ports)
	out := make([]model.LocalProxyHint, 0, len(ports))
	for _, p := range ports {
		out = append(out, byPort[p])
	}
	return out
}

func parseFlowListener(line string) (int, string, bool) {
	start := strings.IndexByte(line, '{')
	end := strings.LastIndexByte(line, '}')
	if start < 0 || end <= start {
		return 0, "", false
	}
	port := 0
	proxy := ""
	for part := range strings.SplitSeq(line[start+1:end], ",") {
		applyListenerKV(part, &port, &proxy)
	}
	return port, proxy, model.ValidTCPPort(port) && proxy != ""
}

func applyListenerKV(segment string, port *int, proxy *string) {
	k, v, ok := strings.Cut(segment, ":")
	if !ok {
		return
	}
	val := strings.Trim(strings.TrimSpace(v), `"'`)
	switch strings.TrimSpace(k) {
	case "port":
		if p, err := strconv.Atoi(val); err == nil {
			*port = p
		}
	case "proxy":
		if val != "" {
			*proxy = val
		}
	}
}

func buildListenerHint(port int, rawName string) model.LocalProxyHint {
	name := stripListenerPoolPrefix(rawName)
	region := inferRegionFromNodeName(name)
	tz := TimezoneForRegion(region)
	return model.LocalProxyHint{
		Label:    fmt.Sprintf("%d · %s", port, name),
		Source:   "clash_listener",
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     model.LoopbackIPv4,
		Port:     port,
		Region:   region,
		Timezone: tz,
	}
}

func stripListenerPoolPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "[Pool-") {
		if _, tail, ok := strings.Cut(s, "]"); ok && strings.TrimSpace(tail) != "" {
			return strings.TrimSpace(tail)
		}
	}
	return s
}

func inferRegionFromNodeName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(name, "🇯🇵") || strings.Contains(name, "日本") || strings.Contains(name, "东京") || strings.Contains(name, "大阪") || strings.Contains(lower, "japan"):
		return "JP"
	case strings.Contains(name, "🇸🇬") || strings.Contains(name, "新加坡") || strings.Contains(name, "狮城") || strings.Contains(lower, "singapore"):
		return "SG"
	case strings.Contains(name, "🇬🇧") || strings.Contains(name, "英国") || strings.Contains(name, "伦敦") || strings.Contains(lower, "london"):
		return "GB"
	case strings.Contains(name, "🇩🇪") || strings.Contains(name, "德国") || strings.Contains(name, "法兰克福"):
		return "DE"
	case strings.Contains(name, "🇫🇷") || strings.Contains(name, "法国"):
		return "FR"
	case strings.Contains(name, "🇰🇷") || strings.Contains(name, "韩国") || strings.Contains(name, "首尔"):
		return "KR"
	case strings.Contains(name, "🇹🇼") || strings.Contains(name, "台湾") || strings.Contains(name, "台北"):
		return "TW"
	case strings.Contains(name, "🇭🇰") || strings.Contains(name, "香港"):
		return "HK"
	case strings.Contains(name, "🇺🇸") || strings.Contains(name, "美国") || strings.Contains(name, "洛杉矶") || strings.Contains(name, "圣何塞") || strings.Contains(name, "凤凰城") || strings.Contains(name, "圣克拉拉") || strings.Contains(lower, "united states"):
		return "US"
	default:
		return ""
	}
}

// MatchLocalProxyHint 查找与指定 host:port 匹配的本机代理提示，用于 auto 时区推导。
func MatchLocalProxyHint(hints []model.LocalProxyHint, host string, port int) (model.LocalProxyHint, bool) {
	if port <= 0 || strings.TrimSpace(host) == "" {
		return model.LocalProxyHint{}, false
	}
	lowerHost := strings.ToLower(strings.TrimSpace(host))
	for _, h := range hints {
		if h.Port == port && (strings.ToLower(h.Host) == lowerHost || (isLoopbackProxyHost(h.Host) && isLoopbackProxyHost(lowerHost))) {
			return h, true
		}
	}
	return model.LocalProxyHint{}, false
}
