package nodecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestLocalPortsOnly(t *testing.T) {
	nodes := localPorts("7890\nhttp://127.0.0.1:7890/\nsocks5://[::1]:7891", 8456)
	if len(nodes) != 2 || nodes[0].Name != "http://127.0.0.1:7890" || nodes[1].Protocol != "socks5" {
		t.Fatalf("unexpected ports: %+v", nodes)
	}
	for _, invalid := range []string{"8456", "0", "65536", "https://example.org/sub", "http://user:pass@127.0.0.1:123", "http://192.0.2.1:1234", "http://127.0.0.1:123/?url=secret"} {
		if len(localPorts("7891\n"+invalid, 8456)) != 0 {
			t.Error("invalid endpoint accepted")
		}
	}
}

func TestNodeCheckRecommendations(t *testing.T) {
	newCandidate := func(name, exit, transport string, worst int64) *candidate {
		return &candidate{node: Node{Transport: transport}, exit: exit, result: model.NodeCheckResult{Provider: "青山", Name: name, Status: "passed", Success: probeRounds, Transfers: transferRounds, WorstMS: worst}}
	}
	missed := newCandidate("断流", "Z", "udp", 1)
	missed.result.Transfers = 1
	missed.result.Status = "transfer"
	all := []*candidate{missed, newCandidate("主力", "A", "udp", 100), newCandidate("别名", "A", "udp", 102), newCandidate("同协议", "B", "udp", 110), newCandidate("互补", "C", "tcp", 120), newCandidate("更慢", "D", "tcp", 400)}
	result := recommendations(all)
	for i, name := range []string{"主力", "互补", "同协议", "别名", "更慢"} {
		if result[i].Name != name || result[i].Rank != i+1 {
			t.Fatalf("rank %d: %+v", i+1, result[i])
		}
	}
	if result[5].Name != "断流" || result[5].Rank != 0 {
		t.Fatalf("failed node should not be ranked: %+v", result[5])
	}
	if result[0].ExitGroup != result[3].ExitGroup {
		t.Error("same exit not grouped")
	}
	if got := recommendations([]*candidate{missed, newCandidate("唯一", "A", "udp", 99)}); got[0].Rank != 1 || got[1].Rank != 0 {
		t.Fatalf("unsafe backfill: %+v", got)
	}
}

func TestRegionEligibility(t *testing.T) {
	for _, c := range []struct{ code, country, want string }{
		{"KR", "Korea", "candidate"}, {"", "Andorra", "candidate"}, {"", "Unknown", "region_unknown"},
		{"HK", "Hong Kong", "unsupported"}, {"US", "United States", "region_unknown"},
	} {
		if got := regionStatus(c.code, c.country, []string{"South Korea", "Andorra", "United States (supported territories)"}); got != c.want {
			t.Errorf("region %q: %s", c.country, got)
		}
	}
	if regionStatus("JP", "Japan", nil) != "region_unknown" {
		t.Fatal("missing FAQ treated as an exclusion")
	}
}

func testFAQ() string {
	var b strings.Builder
	b.WriteString(`<h2 id="what-is-google-antigravitys-geographical-availability">Regions</h2>`)
	for group := range 5 {
		b.WriteString("<details><summary>Region (30 countries and territories)</summary>")
		for i := range 30 {
			if group == 0 && i == 0 {
				b.WriteString("<li>Japan</li>")
			} else {
				fmt.Fprintf(&b, "<li>Place %d %d</li>", group, i)
			}
		}
		b.WriteString("</details>")
	}
	return b.String() + "<h2>Other</h2>"
}

// Exercise profile → isolated helper → both phases → sanitized recommendation with no external traffic.
func TestNodeCheckRecommendsProviderAndNode(t *testing.T) {
	file := filepath.Join(t.TempDir(), "123.yaml")
	data := []byte("proxies:\n- {name: 东京 03, type: ss, server: private.example, port: 443, cipher: 2022-blake3-aes-128-gcm, password: fake-secret}\n")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	var phases []string
	var faqCalls int
	r := run{Plan: Plan{
		Kernel: testFakeKernelPath(t), Sources: []Source{{Path: file, Label: "青山机场"}},
		GatewayPort: func() int { return 8321 }, Active: func() bool { return false }, Regions: &network.AntigravityRegionCache{},
		Progress: func(p model.NodeCheckSnapshot) { phases = append(phases, p.Stage) },
	}}
	r.probe = func(_ context.Context, node Node, gateway int, _ func() bool) (*Probe, error) {
		if !strings.HasPrefix(node.Endpoint, "http://nodecheck:") {
			t.Fatal("missing protected listener")
		}
		return fakeProbe(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "antigravity.google":
				faqCalls++
				return probeResponse(200, testFAQ()), nil
			case "api64.ipify.org":
				return probeResponse(200, "203.0.113.2"), nil
			case "policies.google.com":
				return probeResponse(200, "Country version: Japan<"), nil
			case "speed.cloudflare.com":
				return probeResponse(200, strings.Repeat("a", transferBytes)), nil
			default:
				return probeResponse(404, `{"error":{"code":404}}`), nil
			}
		}), nil
	}
	result := r.execute(context.Background())
	if result.Error != "" || result.Qualified != 1 || len(result.Results) != 1 || faqCalls != 1 || len(phases) < 4 {
		t.Fatalf("unexpected snapshot: %+v %v", result, phases)
	}
	rec := result.Results[0]
	if rec.Provider != "青山机场" || rec.Name != "东京 03" || rec.Rank != 1 || rec.Region != "JP" || rec.Success != probeRounds || rec.Transfers != transferRounds {
		t.Fatalf("recommendation: %+v", rec)
	}
	raw, _ := json.Marshal(result)
	for _, s := range []string{"fake-secret", "private.example", "203.0.113.2", "nodecheck:", file} {
		if strings.Contains(string(raw), s) {
			t.Fatal("sensitive probe data in snapshot")
		}
	}
}

func TestNodeCheckDirectAndNativeWithoutKernel(t *testing.T) {
	file := filepath.Join(t.TempDir(), "123.yaml")
	if err := os.WriteFile(file, []byte(`proxies:
- {name: 回环, type: ss, server: 127.0.0.1, port: 8321, cipher: aes-256-gcm, password: fake-password}
- {name: 东京 01, type: ss, server: test.invalid, port: 443, cipher: aes-256-gcm, password: fake-password}
- {name: 东京 02, type: vmess, server: test.invalid, port: 443, cipher: auto, uuid: 00112233-4455-6677-8899-aabbccddeeff}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, direct := range []bool{true, false} {
		t.Run(fmt.Sprintf("direct=%v", direct), func(t *testing.T) {
			r := run{Plan: Plan{Direct: direct, DirectAllowed: func() bool { return direct }, GatewayPort: func() int { return 8321 }, Active: func() bool { return false }, Regions: &network.AntigravityRegionCache{}, Progress: func(model.NodeCheckSnapshot) {}}}
			if !direct {
				r.Sources = []Source{{Path: file, Label: "Provider"}}
			}
			r.probe = func(ctx context.Context, node Node, gateway int, policy func() bool) (*Probe, error) {
				if node.dial == nil || node.Endpoint != "" || (node.Protocol == "direct") != direct {
					t.Error("wrong route")
				}
				return fakeProbe(func(req *http.Request) (*http.Response, error) {
					switch req.URL.Host {
					case "antigravity.google":
						return probeResponse(200, testFAQ()), nil
					case "policies.google.com":
						return probeResponse(200, "Country version: Japan<"), nil
					case "speed.cloudflare.com":
						return probeResponse(200, strings.Repeat("a", transferBytes)), nil
					case "api64.ipify.org":
						if direct {
							t.Error("direct check sent an unnecessary IP lookup")
						}
						return probeResponse(200, "203.0.113.4"), nil
					default:
						return probeResponse(404, `{"error":{"code":404}}`), nil
					}
				}), nil
			}
			result := r.execute(t.Context())
			if result.Error != "" || result.Qualified != 1 || len(result.Results) == 0 || result.Results[0].Rank != 1 {
				t.Fatalf("unexpected result: %+v", result)
			}
			first := result.Results[0]
			if direct {
				if first.Protocol != "direct" || first.Provider != "" || first.Name != "" || first.ExitGroup != "" {
					t.Fatalf("invented provider: %+v", first)
				}
			} else if result.Skipped != 1 || first.Name != "东京 01" || first.Provider != "Provider" || len(result.Results) != 2 || result.Results[1].Status != "unsupported_protocol" {
				t.Fatalf("unexpected native results: %+v", result.Results)
			}
		})
	}
}

func TestNodeCheckDirectCannotBeImplicit(t *testing.T) {
	for _, plan := range []Plan{
		{Direct: true},
		{Direct: true, DirectAllowed: func() bool { return false }},
		{Direct: true, DirectAllowed: func() bool { return true }, Ports: "7890"},
	} {
		if got := plan.Run(t.Context()); got.Error != "direct_blocked" || len(got.Results) != 0 {
			t.Fatalf("unexpected direct route: %+v", got)
		}
	}
}

func TestNodeCheckUnsupportedIsNotNetworkFailure(t *testing.T) {
	path := writeProfileFixture(t, t.TempDir(), "nodes.yaml", `proxies:
  - {name: "套餐到期", type: vmess}
  - {name: "Neutral", type: anytls, server: node.invalid, port: 443, password: fake-password}
  - {name: "Plain", type: vless, server: node.invalid, port: 80, uuid: 00112233-4455-6677-8899-aabbccddeeff, tls: false}
`)
	plan := Plan{Sources: []Source{{Path: path, Label: "Fixture"}}, GatewayPort: func() int { return 8321 }, Progress: func(model.NodeCheckSnapshot) {}}
	result := plan.Run(t.Context())
	if result.Error != "unsupported" || result.Notices != 1 || result.Skipped != 0 || len(result.Results) != 2 ||
		result.Results[0].Status != "unsupported_protocol" || result.Results[1].Status != "insecure_transport" {
		t.Fatalf("missing unmeasured details: %+v", result)
	}
}

func TestNodeCheckRetainsConfirmedCandidateAfterRegionLimit(t *testing.T) {
	termsCalls := 0
	fake := func() *Probe {
		return fakeProbe(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "policies.google.com":
				termsCalls++
				if termsCalls == 1 {
					return probeResponse(200, "Country version: Japan<"), nil
				}
				return probeResponse(429, ""), nil
			case "api64.ipify.org":
				return probeResponse(200, "203.0.113.17"), nil
			case "speed.cloudflare.com":
				return probeResponse(200, strings.Repeat("a", transferBytes)), nil
			default:
				return probeResponse(404, `{"error":{"code":404}}`), nil
			}
		})
	}
	r := run{Plan: Plan{Active: func() bool { return false }, GatewayPort: func() int { return 8321 }}, countries: []string{"Japan"}}
	r.probe = func(context.Context, Node, int, func() bool) (*Probe, error) { return fake(), nil }
	a, b, c := &candidate{}, &candidate{}, &candidate{}
	r.checkRegion(t.Context(), fake(), a)
	r.nextTerms = time.Time{}
	r.checkRegion(t.Context(), fake(), b)
	r.checkRegion(t.Context(), fake(), c)
	if a.result.Status != "candidate" || b.result.Status != "region_limited" || c.result.Status != "deferred" {
		t.Fatal("region limit crossed routes")
	}
	r.retest(t.Context(), Node{}, a)
	if a.result.Status != "passed" || a.result.Success != probeRounds || a.result.Transfers != transferRounds || termsCalls != 2 {
		t.Fatalf("confirmed candidate was lost: %+v", a.result)
	}
	a.exit = "previous"
	a.result.Status = "candidate"
	r.retest(t.Context(), Node{}, a)
	if !a.result.ExitChanged || a.result.Status != "deferred" || a.result.Region != "" {
		t.Fatalf("changed exit not revalidated: %+v", a.result)
	}
}

func TestNodeCheckWaitForActiveSession(t *testing.T) {
	active := true
	var stages []string
	r := run{Plan: Plan{Active: func() bool { return active }, Progress: func(s model.NodeCheckSnapshot) { stages = append(stages, s.Stage); active = false }}}
	if !r.waitIdle(t.Context()) || strings.Join(stages, ",") != "waiting,deep" {
		t.Fatalf("did not resume: %v", stages)
	}
	active = true
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.Progress = func(s model.NodeCheckSnapshot) {
		if s.Stage == "waiting" {
			cancel()
		}
	}
	if r.waitIdle(ctx) {
		t.Fatal("continued after cancellation")
	}
}

func TestNodeCheckConcurrentRegionLookupsAndExitCache(t *testing.T) {
	exitByPort := map[string]string{
		"http://127.0.0.1:17001": "203.0.113.1",
		"http://127.0.0.1:17002": "203.0.113.2",
		"http://127.0.0.1:17003": "203.0.113.3",
		"http://127.0.0.1:17004": "203.0.113.1",
	}
	var termsCalls atomic.Int32
	var secondaryReachCalls atomic.Int32
	allArrived := make(chan struct{})
	var closeOnce sync.Once

	r := run{
		Plan: Plan{
			Ports:       "17001 17002 17003 17004",
			GatewayPort: func() int { return 8321 },
			Active:      func() bool { return false },
			Regions:     &network.AntigravityRegionCache{},
			Progress:    func(model.NodeCheckSnapshot) {},
		},
		countries: []string{"Japan"},
	}
	r.probe = func(_ context.Context, node Node, _ int, _ func() bool) (*Probe, error) {
		exitIP := exitByPort[node.Endpoint]
		return fakeProbe(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "cloudcode-pa.googleapis.com":
				secondaryReachCalls.Add(1)
				return probeResponse(404, `{"error":{"code":404}}`), nil
			case "api64.ipify.org":
				return probeResponse(200, exitIP), nil
			case "policies.google.com":
				if termsCalls.Add(1) >= 3 {
					closeOnce.Do(func() { close(allArrived) })
				}
				select {
				case <-allArrived:
				case <-time.After(3 * time.Second):
					t.Errorf("region lookups did not run concurrently")
				}
				return probeResponse(200, "Country version: Japan<"), nil
			case "speed.cloudflare.com":
				return probeResponse(200, strings.Repeat("a", transferBytes)), nil
			default:
				return probeResponse(404, `{"error":{"code":404}}`), nil
			}
		}), nil
	}

	result := r.execute(t.Context())
	if result.Error != "" || result.Qualified != 4 {
		t.Fatalf("unexpected snapshot: %+v", result)
	}
	if got := termsCalls.Load(); got != 3 {
		t.Fatalf("expected 3 deduplicated region lookups (4 nodes, 3 exits), got %d", got)
	}
	if got := secondaryReachCalls.Load(); got != 0 {
		t.Fatalf("screening should skip secondary reach URL, got %d calls", got)
	}
}

func TestNodeCheckDeepRetestParallelRequestsSerializedTransfer(t *testing.T) {
	var firstRoundArrived atomic.Int32
	firstRoundRelease := make(chan struct{})
	var releaseOnce sync.Once

	var activeTransfers atomic.Int32
	var maxTransfers atomic.Int32

	r := run{
		Plan: Plan{
			GatewayPort: func() int { return 8321 },
			Active:      func() bool { return false },
			Progress:    func(model.NodeCheckSnapshot) {},
		},
		countries: []string{"Japan"},
	}
	r.probe = func(_ context.Context, node Node, _ int, _ func() bool) (*Probe, error) {
		var nodeSeenFirst atomic.Bool
		return fakeProbe(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "daily-cloudcode-pa.googleapis.com":
				if nodeSeenFirst.CompareAndSwap(false, true) {
					if firstRoundArrived.Add(1) >= 4 {
						releaseOnce.Do(func() { close(firstRoundRelease) })
					}
					select {
					case <-firstRoundRelease:
					case <-time.After(3 * time.Second):
						t.Errorf("deep short requests did not run concurrently")
					}
				}
				return probeResponse(404, `{"error":{"code":404}}`), nil
			case "speed.cloudflare.com":
				cur := activeTransfers.Add(1)
				for {
					prev := maxTransfers.Load()
					if cur <= prev || maxTransfers.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
				activeTransfers.Add(-1)
				return probeResponse(200, strings.Repeat("a", transferBytes)), nil
			case "api64.ipify.org":
				return probeResponse(200, "203.0.113.99"), nil
			default:
				return probeResponse(404, `{"error":{"code":404}}`), nil
			}
		}), nil
	}

	batch := make([]*candidate, 4)
	nodes := make([]Node, 4)
	for i := range 4 {
		nodes[i] = Node{Endpoint: fmt.Sprintf("http://127.0.0.1:%d", 17101+i), Name: fmt.Sprintf("Node-%d", i+1), Protocol: "http"}
		batch[i] = &candidate{node: nodes[i], result: model.NodeCheckResult{Name: nodes[i].Name, Status: "candidate"}}
	}

	if failure := r.runDeepBatch(t.Context(), batch, nodes); failure != "" {
		t.Fatalf("unexpected failure: %s", failure)
	}
	if maxTransfers.Load() != 1 {
		t.Fatalf("expected transfer concurrency strictly 1, got %d", maxTransfers.Load())
	}
	for _, c := range batch {
		if c.result.Status != "passed" || c.result.Success != probeRounds || c.result.Transfers != transferRounds {
			t.Fatalf("candidate did not pass deep retest: %+v", c.result)
		}
	}
}
