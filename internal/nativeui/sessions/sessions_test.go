package sessions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func sampleCatalog() *catalog {
	return indexCatalog(model.SessionCatalogResult{Items: []model.SessionItem{
		{ID: "main-001", Title: "Alpha", WorkspacePath: "/work/client", WorkspacePaths: []string{"/work/shared/"}, SourceHosts: []string{model.SessionSourceStandaloneApp, model.SessionSourceIDE}, SourceInferredHosts: []string{model.SessionSourceIDE}, SubagentCount: 2, StepCount: 4, SizeBytes: 120},
		{ID: "main-002", Title: "Beta", WorkspacePath: "/work/server", SourceType: model.SessionSourceCLI, IsEmpty: true},
		{ID: "main-003", Title: "Gamma", WorkspacePath: "/work/server/", SourceType: model.SessionSourceVSCode, IsPinned: true, IsEmpty: true},
		{ID: "child-01", Title: "Child", IsSubagent: true},
	}})
}

func TestFilterScopeAndCleanup(t *testing.T) {
	c := sampleCatalog()
	r := filter{workspace: "/work/shared", query: " ALPHA ", source: 2}.apply(c, 0, nil)
	if len(r.items) != 1 || r.facets != [5]int{1, 1, 1, 0, 0} || r.size != 120 || r.items[0].toApp() {
		t.Fatalf("多宿主、多目录筛选错误 %+v", r)
	}
	g := groups(filter{order: "sessionsSortTitle"}.apply(c, 0, nil).items)
	if len(g) != 2 || g[0].items[0].ID != "main-003" || len(g[0].items) != 2 || !g[0].items[1].toApp() {
		t.Fatal("分组、置顶或接力方向错误")
	}
	rule := cleanupRule{enabled: [4]bool{false, true, false, true}, calls: 3, protect: true}
	if p := rule.preview(c.items, 0, nil); p.guarded != 1 || len(p.hits) != 1 || p.hits[0].ID != "main-002" {
		t.Fatalf("保护项或预览错误 %+v", p)
	}
	for _, item := range []model.SessionItem{{}, {StepCount: 4}, {StepCount: 1, ModelCallCount: 4}, {StepCount: 1, TotalTokens: 50_000}, {StepCount: 1, ContextTokens: 30_000}, {StepCount: 1, SizeBytes: 1 << 20}, {StepCount: 1, IsPinned: true}, {StepCount: 1, SubagentCount: 1}, {IsEmpty: true, ActiveSubagentCount: 1}} {
		if rule.matches(&entry{SessionItem: &item}, 0, nil) {
			t.Fatalf("误选受保护或高投入的会话 %+v", item)
		}
	}
	rule.all = true
	if rule.matches(&entry{SessionItem: &model.SessionItem{StepCount: 1}}, 0, nil) || !rule.matches(&entry{SessionItem: &model.SessionItem{IsEmpty: true}}, 0, nil) {
		t.Fatal("同时匹配时未检查所有已选规则")
	}
}

func TestImportConflictAndPartialRetry(t *testing.T) {
	c := model.WorkspaceImportCandidate{WorkspaceFile: "a.code-workspace", DisplayName: "A", ValidFolderCount: 1, RecommendedAction: model.WorkspaceImportActionUpdate, RecommendedProjectID: "old", Candidates: []model.WorkspaceImportTargetCandidate{{ProjectID: "old", ProjectName: "Shared"}, {ProjectID: "synced", ExactMatch: true}}}
	b := c
	b.WorkspaceFile = "b.code-workspace"
	rows := importRows([]model.WorkspaceImportCandidate{c, b, {RecommendedAction: model.WorkspaceImportActionInvalid}})
	if p := planImports(rows); len(p.conflicts) != 1 || p.conflicts[0] != "Shared" {
		t.Fatal("未识别同步目标冲突")
	}
	rows[1].project.Set("synced")
	if p := planImports(rows); len(p.conflicts) != 0 || p.pending != 1 || p.synced != 1 {
		t.Fatal("不应重写已一致项目")
	}
	rows[1].project.Set("")
	rows[1].name.Set("  New ")
	rows[0].completed.Set(true)
	p := planImports(rows)
	if len(p.requests) != 1 || p.requests[0].ProjectName != "New" || p.requests[0].Action != model.WorkspaceImportActionCreate || p.requests[0].TargetProjectID != "" {
		t.Fatalf("重试重复写入已成功项目或误覆盖 %+v", p.requests)
	}
}

func TestReadOnlyMessagesAndPagination(t *testing.T) {
	id := "local-001"
	dir := filepath.Join(t.TempDir(), id)
	logs := filepath.Join(dir, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	var raw strings.Builder
	raw.WriteString(`{"type":"SYSTEM_MESSAGE","content":"hidden"}` + "\n" + `{"type":"USER_INPUT","content":"<USER_REQUEST>first</USER_REQUEST><ADDITIONAL_METADATA>hidden</ADDITIONAL_METADATA>"}` + "\n")
	raw.WriteString(`{"type":"PLANNER_RESPONSE","content":"<think>hidden</think>second", "tool_calls":[{"args":"hidden"}]}` + "\n")
	raw.WriteString(`{"type":"TOOL_RESULT","content":"hidden"}` + "\n" + `{"type":"USER_INPUT","content":"refresh_token=hidden"}` + "\n")
	for i := 3; i <= messagesPerPage; i++ {
		fmt.Fprintf(&raw, "{\"role\":\"assistant\",\"content\":\"step %d\"}\n", i)
	}
	if err := os.WriteFile(filepath.Join(logs, "transcript_full.jsonl"), []byte(raw.String()), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := readMessages(t.Context(), id, dir, 0, "")
	if err != nil || len(p.items) != messagesPerPage || p.items[0].text != "first" || p.items[1].text != "second" || p.next == 0 {
		t.Fatalf("第一页解析错误 %v", err)
	}
	p2, err := readMessages(t.Context(), id, dir, p.next, "")
	if err != nil || len(p2.items) != 1 || p2.items[0].text != fmt.Sprint("step ", messagesPerPage) || p2.next != 0 {
		t.Fatalf("分页有遗漏或重复 %v", err)
	}
	if hits, err := readMessages(t.Context(), id, dir, 0, "hidden"); err != nil || len(hits.items) > 0 {
		t.Fatal("敏感或非对话字段进入搜索结果")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readMessages(ctx, id, dir, 0, ""); !errors.Is(err, context.Canceled) {
		t.Fatal("取消后仍在扫描")
	}
	if _, err := readMessages(t.Context(), "other-001", dir, 0, ""); err == nil {
		t.Fatal("错误会话目录未拒绝")
	}
}

func mountTest(t *testing.T, private bool) (*screen, *ui.Tester) {
	t.Helper()
	var v *screen
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "zh-CN", private, nil)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(13), s.Gap(12)).Children(func() {
			v = newScreen(p, sampleCatalog())
			v.mount()
		})
	}, 1080, 700)
	t.Cleanup(tt.Close)
	t.Cleanup(func() {
		if u := tt.OwnedWrites(); len(u) > 0 {
			t.Errorf("渲染期间更新信号 %v", u)
		}
		if u := tt.StaticEffects(); len(u) > 0 {
			t.Errorf("静态订阅 %v", u)
		}
	})
	tt.Frame()
	return v, tt
}

func TestNativeSelectionAndConfirmation(t *testing.T) {
	v, tt := mountTest(t, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v, %q", label, err, tt.Texts())
		}
	}
	if !tt.HasText("Alpha") || tt.HasText("Child") {
		t.Fatalf("主会话渲染错误 %q", tt.Texts())
	}
	click(v.T("sessionsBatchMode"))
	click("Alpha")
	if !v.selected.PeekHas("main-001") {
		t.Fatal("单选会话失败")
	}
	click(v.T("sessionsBatchSelectAll"))
	if v.selected.PeekLen() != 3 {
		t.Fatal("全选失败")
	}
	click(v.T("sessionsSearchPlaceholder"))
	tt.Type("Alpha")
	if v.selected.PeekLen() != 1 || tt.HasText("Gamma") {
		t.Fatalf("筛选后仍有隐藏选择 %q", tt.Texts())
	}
	click(v.count("sessionsBatchDeleteCount", 1))
	if !tt.HasText(v.count("sessionsDeleteSubagentsWarning", 2)) || !tt.HasText(v.T("sessionsDeleteSharedWarning")) {
		t.Fatal("缺失删除范围警告")
	}
	click(v.T("commonCancel"))
	if v.selected.PeekLen() != 1 {
		t.Fatal("取消确认丢失选择")
	}
	click(v.T("sessionsBatchModeExit"))
	click(v.T("sessionsClearFilter"))
	click(v.T("sessionsQuickFilter"))
	click(v.count("sessionsCleanupSelectMatched", 1))
	if !v.batch.Peek() || !v.selected.PeekHas("main-002") {
		t.Fatal("清理预览与实际勾选不一致")
	}
	click(v.count("sessionsBatchDeleteCount", 1))
	v.trackLive([]model.ActiveSessionNodeState{{SessionID: "main-002::request", FlowPhase: model.PhaseStreamingBack}})
	tt.Frame()
	click(v.count("sessionsBatchDeleteConfirmAction", 1))
	if v.editStatus.Peek() != "" {
		t.Fatal("确认后仍执行了过时的删除操作")
	}
	if v.selected.PeekLen() != 0 || len(v.shown.Peek().items) != 0 {
		t.Fatal("清理选择未及时排除新启动的会话")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("未跟踪的信号 %v", u)
	}
}

func TestNativePrivacy(t *testing.T) {
	v, tt := mountTest(t, true)
	v.layout.Set(1)
	v.setTree("main-001", &treeState{data: &model.SessionSubagentTree{Nodes: []model.SessionSubagentNode{{ID: "child-01", Task: "private task", Role: "private role", Status: "streaming", ActionLabel: "private action"}}}})
	tt.Frame()
	for _, key := range []string{"Alpha", "/work/", "client", "main-001", "private", "child-01"} {
		if tt.HasText(key) {
			t.Fatalf("隐私模式泄露 %q", key)
		}
	}
	if !tt.HasText(v.T("sessionsSubagentStatusStreaming")) {
		t.Fatal("子代理状态没有更新")
	}
}

func TestCompactTranscriptRestoresMatchingPublicContent(t *testing.T) {
	id := "local-002"
	dir := filepath.Join(t.TempDir(), id)
	logs := filepath.Join(dir, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"transcript.jsonl": `{"step_index":0,"type":"USER_INPUT","content":"short","truncated_fields":["content"]}
{"step_index":2,"type":"MODEL","content":"reply","truncated_fields":["content"]}`,
		"transcript_full.jsonl": `{"step_index":0,"type":"USER_INPUT","content":"complete request"}
{"step_index":2,"type":"TOOL_RESULT","content":"sensitive"}`,
	} {
		if err := os.WriteFile(filepath.Join(logs, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := readMessages(t.Context(), id, dir, 0, "")
	if err != nil || len(p.items) != 2 || p.items[0].text != "complete request" || p.items[1].text != "reply" || !p.skipped {
		t.Fatalf("完整日志匹配错误 %v", err)
	}
}

func TestAgentParentOrder(t *testing.T) {
	tree := &model.SessionSubagentTree{SessionID: "root", Nodes: []model.SessionSubagentNode{
		{ID: "child", ParentID: "first"}, {ID: "first", ParentID: "root"}, {ID: "second", ParentID: "root"},
		{ID: "left", ParentID: "right"}, {ID: "right", ParentID: "left"},
	}}
	rows := orderedAgents(tree)
	if len(rows) != len(tree.Nodes) || rows[0].ID != "first" || rows[1].ID != "child" || rows[2].ID != "second" {
		t.Fatal("父子会话错位或异常谱系丢失")
	}
}

func TestSecondaryDialogsAndMoveCancellation(t *testing.T) {
	v, tt := mountTest(t, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v, %q", label, err, tt.Texts())
		}
	}
	click(v.T("sessionsAllProjects"))
	click("/work/shared")
	if !tt.HasText("Alpha") || tt.HasText("Beta") {
		t.Fatal("附属工作区筛选错误")
	}
	click(v.T("sessionsActions"))
	click(v.T("sessionsMoveWorkspace"))
	click("/work/server")
	click(v.T("commonConfirm"))
	if !tt.HasText("→ /work/server") {
		t.Fatalf("迁移没有显示目标确认 %q", tt.Texts())
	}
	click(v.T("commonCancel"))
	if !tt.HasText(v.T("sessionsSelectTargetWorkspace")) {
		t.Fatal("取消确认丢失迁移草稿")
	}
	click(v.T("commonCancel"))
	click(v.T("sessionsActions"))
	click(v.T("sessionsHandoffToCLI"))
	if !tt.HasText(v.T("sessionsHandoffSubmitCLI")) {
		t.Fatal("接力方向错误")
	}
	click(v.T("commonCancel"))
	click(v.T("sessionsActions"))
	click(v.T("sessionsRenameAiHint"))
	click(v.T("commonClear"))
	tt.Type("Gamma")
	click(v.T("sessionsRenameRestoreOriginal"))
	if !tt.HasText(v.T("sessionsRenameOriginalLabel", "original", "Alpha")) {
		t.Fatal("未显示原始标题")
	}
	click(v.T("commonCancel"))
	click(v.T("sessionsImportWorkspaceAction"))
	if !tt.HasText(v.T("sessionsImportWorkspacePickFileInitial")) {
		t.Fatal("导入弹窗缺少单文件入口")
	}
	click(v.T("commonCancel"))
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("未跟踪的信号 %v", u)
	}
	if u := tt.DisposedMemos(); len(u) > 0 {
		t.Fatalf("读取已回收的派生值 %v", u)
	}
}

func TestNativeLocalizedActionsFit(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			var v *screen
			tt := ui.NewTester(func() {
				p := kit.NewPage(nil, nil, lang, false, nil)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(13), s.Gap(12)).Children(func() {
					v = newScreen(p, sampleCatalog())
					v.mount()
				})
			}, 1080, 700)
			defer tt.Close()
			tt.Frame()
			for _, key := range []string{"sessionsActions", "sessionsImportWorkspaceAction", "sessionsBatchMode", "sessionsQuickFilter"} {
				r, ok := tt.Find(v.T(key))
				if !ok || r.Empty() || r.X < 0 || r.X+r.W > 1080 || r.Y+r.H > 700 {
					t.Errorf("操作不可见 %s %+v", key, r)
				}
			}
			if err := tt.Click(v.T("sessionsQuickFilter")); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click(v.count("sessionsCleanupSelectMatched", 1)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeMessageSearch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "main-001")
	logs := filepath.Join(dir, ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	content := `{"type":"USER_INPUT","content":"task-description"}
{"type":"MODEL","content":"public reply"}`
	if err := os.WriteFile(filepath.Join(logs, "transcript.jsonl"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		v, tt := mountTest(t, false)
		// 只使用空服务的任务生命周期，正文从测试目录加载，禁止扫描宿主目录。
		v.Svc = &service.StudioService{}
		v.data.Peek().items[0].BrainPath = dir
		v.open("messages", v.data.Peek().items[0])
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		if !tt.HasText("task-description") || !tt.HasText("public reply") {
			t.Fatalf("未显示真实转录 %q", tt.Texts())
		}
		tt.Type("irrelevant")
		tt.Key(0, ui.KeyEscape)
		tt.Type("reply")
		tt.Advance(300 * time.Millisecond)
		synctest.Wait()
		tt.Frame()
		if tt.HasText("task-description") || !tt.HasText("public reply") {
			t.Fatalf("搜索错误 %q", tt.Texts())
		}
		if err := tt.Click(v.T("commonClose")); err != nil {
			t.Fatal(err)
		}
		if tt.HasText("public reply") {
			t.Fatal("关闭对话框后正文仍显示")
		}
	})
}

func TestMessageSearchRestoresPage(t *testing.T) {
	first := strings.Repeat(`{"role":"user","content":"first page"}`+"\n", messagesPerPage)
	id, dir := transcriptFixture(t, first+`{"role":"assistant","content":"second page"}`, "")
	synctest.Test(t, func(t *testing.T) {
		v, tt := mountTest(t, false)
		v.Svc = &service.StudioService{}
		v.data.Set(indexCatalog(model.SessionCatalogResult{Items: []model.SessionItem{{ID: id, Title: "Demo", BrainPath: dir}}}))
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Type("Demo")
		tt.Key(0, ui.KeyEnter)
		wait := func(want string) {
			t.Helper()
			tt.Advance(300 * time.Millisecond)
			synctest.Wait()
			tt.Frame()
			if !tt.HasText(want) || v.query.Peek() != "Demo" {
				t.Fatalf("未显示 %q，或弹窗修改了列表筛选", want)
			}
		}
		wait("first page")
		if err := tt.Click(v.T("hostThemeNextPage")); err != nil {
			t.Fatal(err)
		}
		wait("second page")
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Type("absent")
		wait(v.T("activityFilterNoMatches"))
		if err := tt.Click(v.T("sessionsClearFilter")); err != nil {
			t.Fatal(err)
		}
		wait("second page")
	})
}

func TestImportPreviewAndCancel(t *testing.T) {
	rows := importRows([]model.WorkspaceImportCandidate{{WorkspaceFile: "/work/team.code-workspace", DisplayName: "Team", ValidFolderCount: 1,
		Folders: []model.WorkspaceImportFolder{{Path: "/work/lib", Exists: true}}, MissingFolders: []string{"/work/missing"},
		RecommendedAction: model.WorkspaceImportActionUpdate, RecommendedProjectID: "target",
		Candidates: []model.WorkspaceImportTargetCandidate{{ProjectID: "target", ProjectName: "Shared", RemovedFolders: []string{"/work/prior"}, AddedFolders: []string{"/work/lib"}}},
	}})
	var w *importer
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "zh-CN", false, nil)
		w = &importer{screen: newScreen(p, &catalog{}), scanning: ui.NewSignal(false)}
		w.plan = ui.NewMemo(func() *importPlan { return planImports(w.rows.Get()) })
		ui.Column().Style(s.Width(860), s.Height(530), s.Gap(12)).Children(func() { w.listImports(); w.footer() })
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	w.rows.Set(rows)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v, %q", label, err, tt.Texts())
		}
	}
	click(rows[0].WorkspaceFile)
	for _, text := range []string{"/work/prior", "/work/lib", "/work/missing"} {
		if !tt.HasText(text) {
			t.Fatal("差异详情缺少目录", text)
		}
	}
	click(w.T("sessionsImportWorkspaceColTarget"))
	click(w.T("sessionsImportWorkspaceTriggerCreate", "name", "Team"))
	if !tt.HasText(w.T("sessionsImportWorkspaceDetailRenameLabel")) || tt.HasText("/work/prior") {
		t.Fatal("切换新建项目后未刷新差异")
	}
	click(w.T("sessionsImportWorkspaceSelectAll"))
	if len(w.plan.Peek().requests) != 0 {
		t.Fatal("取消全选未生效")
	}
	click(w.T("sessionsImportWorkspaceSelectAll"))
	click(w.count("sessionsImportWorkspaceSubmitCount", 1))
	if !tt.HasText(w.T("sessionsImportWorkspaceSubmit")) {
		t.Fatal("缺少写入前确认")
	}
	click(w.T("commonCancel"))
	if p := w.plan.Peek(); len(p.requests) != 1 || p.requests[0].Action != model.WorkspaceImportActionCreate || w.editStatus.Peek() != "" {
		t.Fatal("取消同步后草稿或写入状态错误")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("未跟踪的信号 %v", u)
	}
}
