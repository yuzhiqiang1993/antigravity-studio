package network

import (
	"bytes"
	"context"
	"net"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func detectNativeSystemProxies() []model.NetworkProxyEndpoint {
	switch runtime.GOOS {
	case "darwin":
		return parseMacSystemProxies(nativeProxyCommandOutput())
	case "windows":
		return parseWindowsSystemProxies(nativeProxyCommandOutput())
	case "linux":
		return parseLinuxGSettingsProxies(nativeProxyCommandOutput())
	default:
		return nil
	}
}

func nativeProxyCommandOutput() string {
	switch runtime.GOOS {
	case "darwin":
		return runProxyCommand("/usr/sbin/scutil", "--proxy")
	case "windows":
		return runProxyCommand("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	case "linux":
		return runProxyCommand("gsettings", "list-recursively", "org.gnome.system.proxy")
	default:
		return ""
	}
}

func runProxyCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(out))
}

// 原生命令只描述配置。出站路由按顺序去重并保留 SOCKS，宿主启动只读取分协议的 HTTP 端点。
type systemProxyEndpoints struct {
	launch nativeLaunchProxyEndpoints
	socks  *model.NetworkProxyEndpoint
}

func (p *systemProxyEndpoints) all() []model.NetworkProxyEndpoint {
	if p == nil {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	for _, ep := range []*model.NetworkProxyEndpoint{p.launch.httpEndpoint, p.launch.httpsEndpoint, p.socks} {
		if ep != nil {
			out = append(out, *ep)
		}
	}
	return dedupeEndpoints(out)
}

func systemProxyEndpoint(protocol model.OutboundProxyProtocol, host, portText string) *model.NetworkProxyEndpoint {
	host = strings.TrimSpace(host)
	port, err := strconv.Atoi(portText)
	if err != nil || host == "" || !model.ValidTCPPort(port) {
		return nil
	}
	return &model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port}
}

// parseMacSystemProxies 解析 `scutil --proxy`，启用项才作为系统代理候选。
func parseMacSystemProxies(output string) []model.NetworkProxyEndpoint {
	return parseMacProxySettings(output).all()
}

func parseMacProxySettings(output string) *systemProxyEndpoints {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	read := func(key string, protocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
		if values[key+"Enable"] != "1" {
			return nil
		}
		return systemProxyEndpoint(protocol, values[key+"Proxy"], values[key+"Port"])
	}
	return &systemProxyEndpoints{
		launch: nativeLaunchProxyEndpoints{
			httpEndpoint:  read("HTTP", model.OutboundProxyProtocolHTTP),
			httpsEndpoint: read("HTTPS", model.OutboundProxyProtocolHTTP),
		},
		socks: read("SOCKS", model.OutboundProxyProtocolSOCKS5),
	}
}

// parseWindowsSystemProxies 解析 reg query；支持统一代理、带协议前缀与分协议格式。
func parseWindowsSystemProxies(output string) []model.NetworkProxyEndpoint {
	raw := windowsProxyServer(output)
	if raw == "" {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	if !strings.Contains(raw, "=") {
		if endpoint := parseWindowsProxyValue(raw, model.OutboundProxyProtocolHTTP); endpoint != nil {
			out = append(out, *endpoint)
		}
		return out
	}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(key))
		var protocol model.OutboundProxyProtocol
		switch {
		case scheme == "http" || scheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(scheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			// 忽略 ftp 等非 HTTP/SOCKS 代理条目，防止把无关端口当成 HTTP 代理。
			continue
		}
		if endpoint := parseWindowsProxyValue(value, protocol); endpoint != nil {
			out = append(out, *endpoint)
		}
	}
	return dedupeEndpoints(out)
}

func windowsProxyServer(output string) string {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 3 {
			values[fields[0]] = strings.Join(fields[2:], " ")
		}
	}
	if values["ProxyEnable"] != "0x1" && values["ProxyEnable"] != "1" {
		return ""
	}
	return strings.TrimSpace(values["ProxyServer"])
}

func parseWindowsProxyValue(raw string, defaultProtocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	protocol := defaultProtocol
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.User != nil {
			return nil
		}
		lowerScheme := strings.ToLower(parsed.Scheme)
		switch {
		case lowerScheme == "http" || lowerScheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(lowerScheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			return nil
		}
		return systemProxyEndpoint(protocol, parsed.Hostname(), parsed.Port())
	}
	host, portText, err := net.SplitHostPort(trimmed)
	if err != nil {
		return nil
	}
	return systemProxyEndpoint(protocol, host, portText)
}

// parseLinuxGSettingsProxies 解析 `gsettings list-recursively org.gnome.system.proxy`。
// 仅在 mode 为 manual 时提取已配置的 HTTP / HTTPS / SOCKS 代理。
func parseLinuxGSettingsProxies(output string) []model.NetworkProxyEndpoint {
	return parseLinuxProxySettings(output).all()
}

func parseLinuxProxySettings(output string) *systemProxyEndpoints {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	values := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		key := fields[0] + " " + fields[1]
		val := strings.Trim(strings.Join(fields[2:], " "), "'\"")
		values[key] = strings.TrimSpace(val)
	}
	if values["org.gnome.system.proxy mode"] != "manual" {
		return nil
	}
	read := func(schema string, protocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
		return systemProxyEndpoint(protocol, values[schema+" host"], values[schema+" port"])
	}
	return &systemProxyEndpoints{
		launch: nativeLaunchProxyEndpoints{
			httpEndpoint:  read("org.gnome.system.proxy.http", model.OutboundProxyProtocolHTTP),
			httpsEndpoint: read("org.gnome.system.proxy.https", model.OutboundProxyProtocolHTTP),
		},
		socks: read("org.gnome.system.proxy.socks", model.OutboundProxyProtocolSOCKS5),
	}
}

// systemProxyCacheTTL 系统代理探测结果的缓存时长。
//
// 全局出站代理在每次请求时选路，若每次都执行 scutil / reg 子进程会显著拖慢请求。
// 系统代理设置变动对长连接影响很小，30s 足够及时。
const systemProxyCacheTTL = 30 * time.Second

type systemProxyDetectCall struct {
	done   chan struct{}
	result []model.NetworkProxyEndpoint
}

type systemProxyCache struct {
	mu      sync.Mutex
	entries []model.NetworkProxyEndpoint
	checked time.Time
	pending *systemProxyDetectCall
}

// InvalidateSystemProxyCache 让后续请求立即重新探测。旧请求可以等待原探测完成，
// 但切换配置前启动的结果不能覆盖新缓存。
func (r *Registry) InvalidateSystemProxyCache() {
	if r == nil {
		return
	}
	c := &r.systemProxy
	c.mu.Lock()
	c.checked = time.Time{}
	c.pending = nil
	c.mu.Unlock()
}

func (r *Registry) systemProxies() []model.NetworkProxyEndpoint {
	if r == nil {
		return detectNativeSystemProxies()
	}
	return r.systemProxy.load(detectNativeSystemProxies)
}

func (c *systemProxyCache) load(detect func() []model.NetworkProxyEndpoint) []model.NetworkProxyEndpoint {
	c.mu.Lock()
	if time.Since(c.checked) < systemProxyCacheTTL {
		cached := c.entries
		c.mu.Unlock()
		return cached
	}
	if pending := c.pending; pending != nil {
		c.mu.Unlock()
		<-pending.done
		return pending.result
	}
	call := &systemProxyDetectCall{done: make(chan struct{})}
	c.pending = call
	c.mu.Unlock()

	// 系统命令在锁外执行，多个请求可等待同一轮结果。
	call.result = detect()
	c.mu.Lock()
	if c.pending == call {
		c.entries = call.result
		c.checked = time.Now()
		c.pending = nil
	}
	c.mu.Unlock()
	close(call.done)
	return call.result
}
