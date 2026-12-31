package activity

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestExportBoundaries(t *testing.T) {
	l := &model.ActivityLog{
		ID: "req_1234567890123_0123456789abcdef", Path: "/v1/messages?key=hidden-param", Method: "POST", StatusCode: 429,
		SessionTitle: new("private-title"), SessionID: new("private-session"), RoutedAccountEmail: new("private@example.test"), ProviderName: new("private-name"),
		ErrorMessage: new("failure Bearer hidden-credential"), ExtraMetadataJSON: new(`{"request_trace":{"attempts":[{"account_id":"private-account","start_ms":12,"failure":"quota_exhausted","retry":"private-retry","decision":"private-decision"},{"account_id":"private-other","failure":"private-failure"},{"account_id":"private-account"}]},"byok_diagnostics":{"post_attempts":2,"retry_reasons":["private-reason","historical_media"],"prefix":{"reset_reason":"private-reset"}},"apiKey":"hidden-meta"}`),
	}
	p := &model.ActivityPayload{LogID: l.ID, RequestHeadersJSON: new(`{"X-Api-Key":"hidden-key","User-Agent":"client","Authorization":"Bearer hidden-auth"}`),
		RequestBody:         new(`{"items":[{"access_token":"hidden-token"}],"nested":"{\"refreshToken\":\"hidden-nested\"}","message":"it's fine"}`),
		ResponseHeadersJSON: new(`{"Set-Cookie":"hidden-cookie"}`), ResponseBody: new(`{"password":"hidden-truncated`)}
	safe := safePayload(p)
	if !strings.Contains(*p.RequestBody, "hidden-token") {
		t.Fatal("modified source payload")
	}
	debug, err := debugDocument(l, safe)
	if err != nil || !json.Valid(debug) || strings.Contains(string(debug), "hidden-") || !strings.Contains(string(debug), "private-title") {
		t.Fatal("debug document did not separate secrets from ordinary fields")
	}
	cmd, _ := curlCommand(l, safe, 8328)
	if strings.Contains(cmd, "hidden-") || !strings.Contains(cmd, `it'\''s fine`) || !strings.Contains(cmd, "127.0.0.1:8328/v1/messages") {
		t.Fatal("invalid curl redaction or quoting")
	}
	diag, err := diagnostics(parse(l))
	if err != nil || !json.Valid(diag) || strings.Contains(string(diag), "private") || strings.Contains(string(diag), "hidden-") || !strings.Contains(string(diag), "historical_media") {
		t.Fatal("unsafe diagnostic projection")
	}
	if !strings.Contains(string(diag), "quota_exhausted") || strings.Count(string(diag), `"account_slot": 1`) != 2 || !strings.Contains(string(diag), `"account_slot": 2`) {
		t.Fatal("missing anonymized trace")
	}
	if safeID.MatchString(l.ID+";other") || !safeID.MatchString(l.ID) {
		t.Fatal("unsafe failure prompt ID")
	}
	dir := t.TempDir()
	path, err := writeDocument(dir, debug)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != string(debug) {
		t.Fatal("incomplete export")
	}
}

func TestSpeedsAndCoverage(t *testing.T) {
	r := parse(&model.ActivityLog{StatusCode: 200, DurationMs: 1567, SpeedMetricsVersion: new(model.SpeedMetricsVersionGeneration), TokensPerSecond: new(45.0),
		InputTokens: new(1), OutputTokens: new(20), CacheReadTokens: new(8), CacheWriteTokens: new(1), ExtraMetadataJSON: new(`{"usage_complete":false}`),
		ModelIdentityJSON: new(`{"generations":[{"cache_reported":true,"input":2,"cache_read":6,"cache_write":2},{"cache_reported":false,"input":100}]}`)})
	if r.cacheHit() != "60%" || r.throughput() != 0 || rate(r.speed()) != "≈45.0 t/s" || duration(float64(r.DurationMs)) != "1.57 s" {
		t.Fatal("invalid cache or rate")
	}
	r.SpeedMetricsVersion = new(1)
	if rate(r.speed()) != missing || measured(15, 0) != missing {
		t.Fatal("unobserved sample displayed")
	}
	if v, approx := primary(20, 2, 40, 2); v != 20 || approx {
		t.Fatal("primary P50 did not favor exact on tie")
	}
	unknown := &stat{TotalRequests: 40}
	fast := &stat{TotalRequests: 3, ExactP50Tps: new(12.0), ExactSampleCount: 1}
	slow := &stat{TotalRequests: 4, EstimatedP50Tps: new(9.0), EstimatedSampleCount: 5}
	if !slices.Equal(rank([]*stat{unknown, slow, fast}, 2), []*stat{fast, slow, unknown}) {
		t.Fatal("missing samples must rank last")
	}
}

func TestPrivateDetailAndGrouping(t *testing.T) {
	var a *screen
	log := model.ActivityLog{ID: "req_1234567890123_0123456789abcdef", Timestamp: time.Now().UnixMilli(), StatusCode: 429,
		ModelID: new("model-A"), SessionID: new("private-root::child"), SessionTitle: new("private-title"), ClientSource: new("app"),
		RoutedAccountEmail: new("private@example.test"), ErrorMessage: new("private-error"), IsSubagent: true, ExtraMetadataJSON: new(`{"request_trace":{"attempts":[{"start_ms":1,"wait_ms":2,"status":429,"account_id":"private-account","failure":"quota_exhausted"}]},"tool_calls":[{"name":"run_command","target":"private-target"}]}`)}
	page := &model.ActivityPage{Page: 1, PageSize: 50, Total: 2, TotalPages: 1, Items: []model.ActivityLog{log, {ID: "b", StatusCode: 200, SessionID: new("private-root"), ClientSource: new("app"), ModelID: new("model-B")}}}
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "en-US", true, nil))
		a.traceEmails = ui.NewSignalFunc(map[string]string{"private-account": "private-email@example.test"}, nil)
		a.data = ui.NewSignal(page)
		a.prefs = ui.NewSignal(preferences{debug: true, auto: true, retention: 7})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			a.toolbar()
			a.results()
			a.footer()
			ui.DialogFor(a.selected, a.detailDialog)
		})
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(a.T("activityClusterCount", "count", "2")) {
		t.Fatal("parent and child were not grouped")
	}
	click(t, tt, "model-A")
	if !tt.HasText(a.T("activityFailureLimited")) || tt.HasText(a.T("activityDetailDebugSection")) {
		t.Fatal("private error panel incorrect")
	}
	click(t, tt, a.T("activityDetailCopySanitizedDiag"))
	if !json.Valid([]byte(tt.Clipboard())) || !strings.Contains(tt.Clipboard(), "account_slot") || strings.Contains(tt.Clipboard(), "private-") {
		t.Fatal("private clipboard data")
	}
	for _, tab := range []string{"activityDetailPurposeSection", "activityDetailTimingTitle", "activityDetailTokenSection"} {
		click(t, tt, a.T(tab))
		if strings.Contains(strings.Join(tt.Texts(), " "), "private-") {
			t.Fatal("sensitive text in tab", tab)
		}
	}
	click(t, tt, a.T("commonClose"))
	if a.selected.Peek() != nil {
		t.Fatal("dialog not closed")
	}
	if len(tt.OwnedWrites()) > 0 || len(tt.Untracked()) > 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
}

func TestFiltersKeepHiddenSelections(t *testing.T) {
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "en-US", false, nil))
		q := *initialQuery(20)
		q.Models = []string{"older"}
		q.Page = 4
		f := &model.ActivityFilterFacets{Models: []model.ActivityFilterFacet{{Key: "model-A", Count: 2}, {Key: "model-B", Count: 1}}, CompressionStates: []model.ActivityFilterFacet{{Key: "agent_monitoring", Count: 3}}}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { a.filterBody(q, f) })
	}, 800, 540)
	defer tt.Close()
	tt.Frame()
	click(t, tt, a.T("activityFilterModels")+"  (1)")
	click(t, tt, "model-B")
	click(t, tt, a.T("activityFilterPurpose"))
	click(t, tt, a.T("activityContextAgentMonitoringDesc"))
	click(t, tt, a.T("commonApply"))
	q := a.query.Peek()
	if !slices.Equal(q.Models, []string{"model-B", "older"}) || q.Page != 1 || len(q.ExcludeCompressionStates) > 0 || !slices.Equal(q.CompressionStates, []string{"agent_monitoring"}) {
		t.Fatal("incorrect filter", q)
	}
}

func TestNativeControlsAndTransientUpdates(t *testing.T) {
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.prefs = ui.NewSignal(preferences{auto: true, transient: true, retention: 7})
		a.data = ui.NewSignal(&model.ActivityPage{Page: 1, PageSize: 50, TotalPages: 3, Total: 150})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			a.toolbar()
			a.results()
			a.footer()
			ui.Dialog(a.dates, a.dateDialog)
		})
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	click(t, tt, a.T("usageTimeRangeCustom"))
	click(t, tt, a.T("usageFollowNowLabel"))
	click(t, tt, a.T("commonApply"))
	if a.query.Peek().TimeRange != "custom" || followsNow(a.query.Peek()) {
		t.Fatal("custom range should suspend follow")
	}
	click(t, tt, a.T("activityTimeAll"))
	click(t, tt, a.T("hostThemeNextPage"))
	if a.query.Peek().Page != 2 || a.query.Peek().CustomRange != nil {
		t.Fatal("page navigation")
	}
	click(t, tt, a.T("activityAutoScrollResumeFirstPage"))
	if a.query.Peek().Page != 1 || !a.prefs.Peek().auto {
		t.Fatal("resume live")
	}
	l := model.ActivityLog{ID: "tx", Timestamp: time.Now().UnixMilli(), ModelID: new("transient-model")}
	a.temporary(l)
	tt.Frame()
	if !tt.HasText("transient-model") {
		t.Fatal("missed transient event")
	}
	l.StatusCode = 200
	a.temporary(l)
	l.StatusCode = 0
	a.temporary(l)
	if len(a.live.Peek()) != 1 || a.live.Peek()[0].StatusCode != 200 {
		t.Fatal("late pending update replaced terminal record")
	}
	click(t, tt, a.T("activitySearchPlaceholder"))
	tt.Type("query")
	tt.Advance(250 * time.Millisecond)
	if a.query.Peek().Search != "query" || tt.HasText("transient-model") {
		t.Fatal("search did not isolate filtered results")
	}
	if len(tt.OwnedWrites()) != 0 {
		t.Fatal(tt.OwnedWrites())
	}
}

func TestLatencySelectionAndModes(t *testing.T) {
	var a *screen
	stats := &model.ModelLatencyOverview{Models: []stat{
		{ModelID: "A", TotalRequests: 4, CompletedCount: 2, SampleCount: 2, AverageFirstTokenMs: 200, AverageDurationMs: 1200, ExactP50Tps: new(9.0), ExactSampleCount: 1},
		{ModelID: "B", TotalRequests: 1, CompletedCount: 1, SampleCount: 1, AverageFirstTokenMs: 700, AverageDurationMs: 1750, EstimatedP50Tps: new(29.0), EstimatedSampleCount: 1},
	}}
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "en-US", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { a.latencyReport(stats) })
	}, 930, 475)
	defer tt.Close()
	tt.Frame()
	click(t, tt, a.T("activityModelLatencyViewCompare"))
	if !tt.HasText("P95") {
		t.Fatal("comparison did not show distribution")
	}
	click(t, tt, a.T("activityModelLatencyViewBest"))
	if !tt.HasText(a.T("activityModelLatencyBestFastestTps")) {
		t.Fatal("best view unavailable")
	}
	click(t, tt, a.T("activityModelLatencyFilterClear"))
	if !tt.HasText(a.T("activityModelLatencyFilterEmpty")) {
		t.Fatal("empty selection")
	}
	click(t, tt, "B")
	if !tt.HasText("≈29.0 t/s") || tt.HasExactText("9.0 t/s") {
		t.Fatal("unselected model in comparison")
	}
	if len(tt.OwnedWrites()) > 0 || len(tt.Untracked()) > 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}

func TestMountAndContextSnapshot(t *testing.T) {
	// 空服务不接触本机存储，只验证挂载、卸载和窗口时钟清理。
	var page *kit.Page
	tt := ui.NewTester(func() {
		page = kit.NewPage(nil, nil, "zh-CN", false, nil)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { View(page) })
	}, 1080, 700)
	tt.Frame()
	if !tt.HasText(page.T("activityLoadingLogs")) || len(tt.OwnedWrites()) != 0 || len(tt.Untracked()) != 0 {
		t.Error("mount", tt.OwnedWrites(), tt.Untracked())
	}
	tt.Close()
	if page.Ctx.Err() == nil {
		t.Fatal("orphaned activity task context")
	}
	logs := []model.ActivityLog{
		{ModelID: new("saved"), ExtraMetadataJSON: new(`{"context_breakdown":{"total_tokens":40,"context_limit":200}}`)},
		{ModelID: new("fallback"), InputTokens: new(60), CacheReadTokens: new(10), CacheWriteTokens: new(5)},
	}
	if !slices.Equal(contextIDs(logs), []string{"fallback"}) {
		t.Fatal("unnecessary context lookups")
	}
	for i, expected := range []string{"20%", "75%"} {
		r := parse(&logs[i])
		r.resolveContext(map[string]model.EffectiveContextProfile{"saved": {WorkingLimit: 100}, "fallback": {WorkingLimit: 100}})
		if contextText(r.context()) != expected {
			t.Fatal("incorrect context limit precedence")
		}
	}
}

func TestDebugProjectionAndClearCancellation(t *testing.T) {
	const body = `{ "empty": null, "usage": 12345678901234567890, "text": "line\nnext" }`
	if redact(body) != body {
		t.Fatal("ordinary raw JSON changed")
	}
	if strings.Contains(redact(`{"x-user-token":"sensitive","items":[{"\u0061piKey":"sensitive"}]}`), "sensitive") {
		t.Fatal("escaped credential field leaked")
	}
	if strings.Contains(clean(`Authorization: Bearer opaque`), "opaque") {
		t.Fatal("header in text leaked")
	}
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.data = ui.NewSignal(&model.ActivityPage{Page: 1, PageSize: 50, Total: 1, TotalPages: 1})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			a.footer()
			a.payloadPart(a.T("activityDetailRequestBody"), body)
		})
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	click(t, tt, a.T("activityPayloadRaw"))
	click(t, tt, a.T("activityPayloadCopySection"))
	if tt.Clipboard() != body {
		t.Fatal("raw copy altered the payload")
	}
	click(t, tt, a.T("activityClearLogsButton"))
	if !tt.HasText(a.T("activityClearAllConfirmMessage")) {
		t.Fatal("no destructive warning")
	}
	click(t, tt, a.T("commonCancel"))
	if a.data.Peek().Total != 1 || tt.HasText(a.T("activityClearAllConfirmMessage")) {
		t.Fatal("cancel changed data or left modal open")
	}
}

func TestLargePayloadExpansion(t *testing.T) {
	body := "{" + strings.Repeat(" ", 63999) + "}"
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			a.payloadPart(a.T("activityDetailRequestBody"), body)
		})
	}, 1360, 3700)
	defer tt.Close()
	tt.Frame()
	click(t, tt, a.T("activityPayloadShowFull", "count", "64001"))
	click(t, tt, a.T("activityPayloadRaw"))
	click(t, tt, a.T("activityPayloadPretty"))
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}

func TestTimelineOnlyAttributesMeasuredPhases(t *testing.T) {
	a := &screen{Page: &kit.Page{Lang: "en-US"}}
	r := parse(&model.ActivityLog{DurationMs: 2000, StatusCode: 200, ExtraMetadataJSON: new(`{"request_trace":{"selection_ms":10,"attempts":[
		{"status":429,"start_ms":30,"wait_ms":10,"network":{"dns_ms":0,"tls_ms":30}},
		{"status":200,"start_ms":420,"wait_ms":1300,"network":{"tcp_ms":4,"reused":true,"wait_first_byte_ms":1200}}
	]}}`)})
	trace := timelineFor(r)
	if len(trace.Attempts) != 2 || trace.Attempts[0].Network.DNSMs == nil || trace.Attempts[0].Network.TLSMs != nil || trace.Attempts[1].Network.TCPMs != nil {
		t.Fatal("missing or reused phase treated as measured")
	}
	prep, delivery, hint := a.traceSummary(r, trace)
	if !strings.HasSuffix(prep, "20 ms") || !strings.HasSuffix(delivery, "280 ms") || !strings.Contains(hint, "60%") {
		t.Fatalf("misattributed latency %q %q %q", prep, delivery, hint)
	}
	trace.Omitted = 1
	trace.Attempts[1].Network = nil
	if _, delivery, hint := a.traceSummary(r, trace); delivery != "" || hint != "" {
		t.Fatal("invented timing for omitted attempts")
	}
}
