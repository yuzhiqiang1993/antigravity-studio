package nodecheck

import (
	"context"
	"crypto/rand"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const maxNodes = 512

// Plan 只持有选中的本机入口和匿名探测所需依赖，不持有账号或网关的 HTTP 客户端。
type Plan struct {
	Direct        bool
	DirectAllowed func() bool
	Sources       []Source
	Kernel        string
	Ports         string
	GatewayPort   func() int
	Active        func() bool
	Regions       *network.AntigravityRegionCache
	Progress      func(model.NodeCheckSnapshot)
}

type run struct {
	Plan
	key            [32]byte
	state          model.NodeCheckSnapshot
	regionAttempts int
	startFailures  int
	probe          func(context.Context, Node, int, func() bool) (*Probe, error)
	countries      []string
	termsMu        sync.Mutex
	nextTerms      time.Time
	limited        bool
	waitExpired    bool
}

func (p Plan) Run(ctx context.Context) model.NodeCheckSnapshot {
	r := run{Plan: p, probe: newNodeProbe}
	return r.execute(ctx)
}

func (r *run) execute(ctx context.Context) model.NodeCheckSnapshot {
	rand.Read(r.key[:])
	nodes, failure := r.load(ctx)
	if failure != "" || ctx.Err() != nil {
		r.state.Error = failure
		return r.state
	}
	all, native, compat, errCode := r.prepare(ctx, nodes)
	if errCode != "" || ctx.Err() != nil {
		r.state.Error = errCode
		return r.state
	}
	r.state.Stage = "screening"
	r.state.Total = len(all)
	r.Progress(r.state)
	if failure := r.evaluate(ctx, native, false); failure != "" || ctx.Err() != nil {
		r.state.Error = failure
		return r.state
	}
	if failure := r.evaluate(ctx, compat, false); failure != "" || ctx.Err() != nil {
		if failure == "cleanup" || ctx.Err() != nil {
			r.state.Error = failure
			return r.state
		}
		r.skipKernel(compat)
	}
	if len(native) == 0 && !slices.ContainsFunc(compat, func(c *candidate) bool { return c.result.Status != "kernel" }) {
		if slices.ContainsFunc(all, func(c *candidate) bool { return c.result.Status == "kernel" }) {
			r.state.Error = "kernel"
		} else {
			r.state.Error = "unsupported"
		}
		r.state.Results = recommendations(all)
		return r.state
	}
	if len(r.countries) == 0 && r.regionAttempts > 0 {
		r.state.Error = "regions"
		r.state.Results = recommendations(all)
		return r.state
	}
	deep := shortlist(all)
	if len(deep) > 0 {
		r.state.Completed = 0
	}
	for batch := range slices.Chunk(deep, 8) {
		if ctx.Err() != nil {
			return r.state
		}
		r.state.Stage = "deep"
		r.state.Total = r.state.Completed + len(batch)
		r.Progress(r.state)
		// 排名顺序可以交错出现两种节点，不把原生节点配置交给兼容进程。
		var primary, fallback []*candidate
		for _, c := range batch {
			if c.node.dial != nil || c.node.Endpoint != "" {
				primary = append(primary, c)
			} else {
				fallback = append(fallback, c)
			}
		}
		if failure := r.evaluate(ctx, primary, true); failure != "" {
			r.state.Error = failure
			return r.state
		}
		if failure := r.evaluate(ctx, fallback, true); failure != "" {
			if failure == "cleanup" {
				r.state.Error = failure
				return r.state
			}
			r.skipKernel(fallback)
		}
		passed := 0
		for _, c := range batch {
			if c.result.Status == "passed" {
				passed++
			}
		}
		if passed >= 3 || r.waitExpired {
			break
		}
	}
	if ctx.Err() == nil {
		r.state.Results = recommendations(all)
	}
	return r.state
}

// 兼容组件只处理原生不能还原的配置。先验证组件，再决定是否用标准 TLS 兼容探测。
func (r *run) prepare(ctx context.Context, nodes []Node) (all, native, compat []*candidate, failure string) {
	checked, available := false, false
	for _, node := range nodes {
		if ctx.Err() != nil {
			return
		}
		c := &candidate{node: node, result: model.NodeCheckResult{Provider: node.Provider, Name: node.Name, Protocol: node.Protocol}}
		all = append(all, c)
		// 明文 VLESS 会直接暴露用户 UUID，匿名体检不能发送这种握手。
		if node.Protocol == "vless" && node.Proxy["tls"] != true {
			c.result.Status = "insecure_transport"
			r.state.Completed++
			continue
		}
		fp, _ := node.Proxy["client-fingerprint"].(string)
		hints := fp != "" || node.Proxy["skip-cert-verify"] == true
		if node.Endpoint == "" && (node.dial == nil || hints) && r.Kernel != "" {
			if !checked {
				code := r.checkKernel(ctx)
				if code == "cleanup" {
					return nil, nil, nil, code
				}
				checked, available = true, code == ""
			}
			if available {
				c.node.dial = nil
				compat = append(compat, c)
				continue
			}
		}
		if node.dial != nil || node.Endpoint != "" {
			c.result.Compatibility = hints
			native = append(native, c)
			continue
		}
		c.result.Status = "unsupported_protocol"
		if checked {
			c.result.Status = "kernel"
		}
		r.state.Completed++
	}
	return
}

func (r *run) checkKernel(ctx context.Context) string {
	// 先用假节点验证 stdin 和动态监听能力，不能把用户配置交给不兼容的程序。
	dummy := []Node{{Proxy: map[string]any{"type": "http", "server": "127.0.0.1", "port": 1}}}
	closeRun, err := StartMihomo(ctx, r.Kernel, dummy)
	if err == ErrKernelCleanup || (err == nil && closeRun() != nil) {
		return "cleanup"
	}
	if err != nil {
		return "kernel"
	}
	return ""
}

func (r *run) skipKernel(batch []*candidate) {
	for _, c := range batch {
		if c.result.Status == "" || (r.state.Stage == "deep" && c.result.Status == "candidate") {
			c.result.Status = "kernel"
			r.state.Completed++
		}
	}
	r.Progress(r.state)
}

func (r *run) evaluate(ctx context.Context, nodes []*candidate, deep bool) string {
	for batch := range slices.Chunk(nodes, 16) {
		if ctx.Err() != nil {
			return ""
		}
		if r.Direct && !r.DirectAllowed() {
			return "direct_blocked"
		}
		if failure := r.batch(ctx, batch, deep); failure != "" {
			return failure
		}
		if r.Direct && !r.DirectAllowed() {
			return "direct_blocked"
		}
	}
	return ""
}

func (r *run) load(ctx context.Context) ([]Node, string) {
	if r.Direct {
		if r.DirectAllowed == nil || !r.DirectAllowed() || len(r.Sources) != 0 || r.Ports != "" || r.Kernel != "" {
			return nil, "direct_blocked"
		}
		return []Node{{Protocol: "direct", dial: (&net.Dialer{Timeout: probeDialTimeout}).DialContext}}, ""
	}
	if len(r.Sources) == 0 {
		nodes := localPorts(r.Ports, r.GatewayPort())
		if len(nodes) == 0 {
			return nil, "ports"
		}
		return nodes, ""
	}
	var nodes []Node
	gateway := r.GatewayPort()
	for _, src := range r.Sources {
		if ctx.Err() != nil {
			break
		}
		items, skipped, notices, err := LoadProfile(src)
		if err != nil {
			r.state.Skipped++
			continue
		}
		r.state.Skipped += skipped
		r.state.Notices += notices
		for _, item := range items {
			host, port := item.server()
			if network.IsSelfProxyEndpoint(host, port, gateway) {
				r.state.Skipped++
				continue
			}
			nodes = append(nodes, item)
		}
		if len(nodes) >= maxNodes {
			r.state.Skipped += len(nodes) - maxNodes
			nodes = nodes[:maxNodes]
			break
		}
	}
	if len(nodes) == 0 {
		return nil, "profile"
	}
	for i := range nodes {
		nodes[i].dial = nativeDialer(nodes[i])
	}
	return nodes, ""
}

func localPorts(input string, gateway int) []Node {
	if len(input) > 32<<10 {
		return nil
	}
	var nodes []Node
	seen := map[string]bool{}
	for _, raw := range strings.Fields(input) {
		if _, err := strconv.ParseUint(raw, 10, 16); err == nil {
			raw = "http://127.0.0.1:" + raw
		}
		u, err := url.Parse(strings.TrimSuffix(raw, "/"))
		if err != nil || u.User != nil || u.ForceQuery || !validProbeProxy(u, gateway) {
			return nil
		}
		port, _ := strconv.Atoi(u.Port())
		u.Host = net.JoinHostPort(net.ParseIP(u.Hostname()).String(), strconv.Itoa(port))
		label := u.String()
		if !seen[label] {
			nodes = append(nodes, Node{Endpoint: label, Name: label, Protocol: u.Scheme})
			seen[label] = true
		}
		if len(nodes) > maxNodes {
			return nil
		}
	}
	return nodes
}

// 每批独立启动；端口池不启动进程。等待所有工作协程退出后才回收监听器。
func (r *run) batch(ctx context.Context, batch []*candidate, deep bool) (failure string) {
	nodes := make([]Node, len(batch))
	for i, c := range batch {
		nodes[i] = c.node
	}
	if nodes[0].Endpoint == "" && nodes[0].dial == nil {
		closeRun, err := StartMihomo(ctx, r.Kernel, nodes)
		if err != nil {
			if err == ErrKernelCleanup {
				return "cleanup"
			}
			if ctx.Err() != nil {
				return ""
			}
			// 一条配置无法解析时，缩小范围找出问题节点。限制连续失败次数，避免反复启动不兼容内核。
			r.startFailures++
			if err == context.DeadlineExceeded || r.startFailures >= 8 {
				return "kernel"
			}
			if len(batch) > 1 {
				mid := len(batch) / 2
				if failure := r.batch(ctx, batch[:mid], deep); failure != "" || ctx.Err() != nil {
					return failure
				}
				return r.batch(ctx, batch[mid:], deep)
			}
			batch[0].result.Status = "kernel"
			r.state.Completed++
			r.Progress(r.state)
			return ""
		}
		r.startFailures = 0
		defer func() {
			if closeRun() != nil {
				failure = "cleanup"
			}
		}()
	}
	if deep {
		for i, c := range batch {
			if ctx.Err() != nil {
				break
			}
			r.retest(ctx, nodes[i], c)
			r.state.Completed++
			r.Progress(r.state)
		}
		return ""
	}

	// 只在调度协程更新进度与结果统计。队列大小和在途请求均受限。
	done := make(chan *candidate, len(batch))
	sent, received := 0, 0
	for received < sent || (sent < len(batch) && ctx.Err() == nil) {
		parallel := 6
		if r.Active() {
			parallel = 2
		}
		for sent < len(batch) && sent-received < parallel && ctx.Err() == nil {
			i := sent
			sent++
			go func() {
				r.screen(ctx, nodes[i], batch[i])
				done <- batch[i]
			}()
		}
		if sent == received {
			break
		}
		c := <-done
		received++
		r.state.Completed++
		if c.result.Status == "candidate" {
			r.state.Qualified++
		}
		r.Progress(r.state)
	}
	return ""
}

func (r *run) screen(ctx context.Context, node Node, c *candidate) {
	probe, err := r.probe(ctx, node, r.GatewayPort(), r.DirectAllowed)
	if err != nil {
		c.result.Status = "unreachable"
		return
	}
	defer probe.Close()
	c.result.LatencyMS, c.result.Status = probe.Reach(ctx)
	if c.result.Status != "" {
		return
	}
	if !r.Direct {
		c.exit = probe.Exit(ctx, r.key[:])
	}
	r.checkRegion(ctx, probe, c)
}

// Terms 请求单独串行限频，遇到 429 本轮停止，不通过其他出口重试。
func (r *run) checkRegion(ctx context.Context, p *Probe, c *candidate) {
	r.termsMu.Lock()
	defer r.termsMu.Unlock()
	if len(r.countries) == 0 {
		if r.regionAttempts < 3 && ctx.Err() == nil {
			r.regionAttempts++
			r.countries = r.Regions.CountriesForCheck(ctx, p.client)
		}
		if len(r.countries) == 0 {
			c.result.Status = "region_unknown"
			return
		}
	}
	if r.limited {
		c.result.Status = "deferred"
		return
	}
	if wait := time.Until(r.nextTerms); wait > 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
	if ctx.Err() != nil {
		return
	}
	r.nextTerms = time.Now().Add(time.Second)
	code, country, limited := p.Region(ctx)
	if limited {
		r.limited = true
		c.result.Status = "region_limited"
		return
	}
	c.result.Region = code
	c.result.Status = regionStatus(code, country, r.countries)
	if code == "" && c.result.Status == "candidate" {
		c.result.Region = SafeLabel(country)
	}
}

func (r *run) retest(ctx context.Context, node Node, c *candidate) {
	if !r.waitIdle(ctx) {
		c.result.Status = "busy"
		return
	}
	p, err := r.probe(ctx, node, r.GatewayPort(), r.DirectAllowed)
	if err != nil {
		c.result.Status = "unreachable"
		return
	}
	defer p.Close()
	// 初筛已取得这条线路的地区。后续节点触发限流时仍可复测它，不重复访问 Terms。
	stats, failure := p.Deep(ctx, func() bool { return r.waitIdle(ctx) })
	c.result.Success, c.result.Transfers = stats.Success, stats.Transfers
	c.result.WorstMS, c.result.MeanMS = stats.WorstMS, stats.MeanMS
	c.result.BytesPerSec = stats.BytesPerSec
	if failure != "" {
		c.result.Status = failure
		return
	}
	if !r.Direct {
		if exit := p.Exit(ctx, r.key[:]); exit != "" {
			c.result.ExitChanged = c.exit != "" && c.exit != exit
			c.exit = exit
			if c.result.ExitChanged {
				c.result.Region = ""
				r.checkRegion(ctx, p, c)
				if c.result.Status != "candidate" {
					return
				}
			}
		}
	}
	c.result.Status = "passed"
}

// 深测串行。短暂的在途会话只推迟传输，持续繁忙也只等待一次，不为每个候选重复等待。
func (r *run) waitIdle(ctx context.Context) bool {
	if ctx.Err() != nil || r.waitExpired {
		return false
	}
	if !r.Active() {
		return true
	}
	r.state.Stage = "waiting"
	r.Progress(r.state)
	defer func() { r.state.Stage = "deep"; r.Progress(r.state) }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(time.Minute)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			r.waitExpired = true
			return false
		case <-tick.C:
			if !r.Active() {
				return true
			}
		}
	}
}
