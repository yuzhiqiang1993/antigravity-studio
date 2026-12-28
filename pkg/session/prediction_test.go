package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPredictionUsesOnlyRecentFinishedExchanges(t *testing.T) {
	const id = "prediction-fixture"
	root := t.TempDir()
	dir := filepath.Join(root, "brain", id, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, TranscriptName)
	var text string
	for i, prompt := range []string{"过期的问题", "分析耗时", "2", "继续"} {
		text += fmt.Sprintf(`{"type":"USER_INPUT","step_index":%d,"content":"<USER_REQUEST>%s</USER_REQUEST><ADDITIONAL_METADATA>private</ADDITIONAL_METADATA>"}`+"\n", i*2, prompt)
		text += "{\"type\":\"MODEL\",\"status\":\"DONE\",\"content\":\"<think>内部思考</think>好```private```，还缺日志\"}\n"
	}
	read := func(extra string) (*PredictionContext, bool) {
		if err := os.WriteFile(file, []byte(text+extra), 0o600); err != nil {
			t.Fatal(err)
		}
		return ReadPredictionContext(t.Context(), root, id, time.Now().UnixMilli())
	}
	p, pending := read("")
	if pending || p == nil || len(p.Turns) != 3 || p.Turns[0].User != "分析耗时" || p.Turns[1].User != "2" || p.Turns[2].User != "继续" ||
		strings.Contains(p.Turns[2].Assistant, "private") || strings.Contains(p.Turns[2].Assistant, "内部思考") ||
		!strings.Contains(p.Turns[2].Assistant, "缺日志") || !p.Current() {
		t.Fatalf("unexpected context %+v pending=%v", p, pending)
	}
	// 末尾旁路系统消息不破坏已落盘的最终答复。
	if pSys, pendSys := read(`{"type":"SYSTEM_MESSAGE","content":"timestamp"}` + "\n"); pendSys || pSys == nil {
		t.Fatalf("trailing SYSTEM_MESSAGE should preserve completed reply: %+v pending=%v", pSys, pendSys)
	}
	// 尾部已是新 USER_INPUT（排队消息已消费）时不补查旧轮次。
	if got, pend := read(`{"type":"USER_INPUT","content":"下一轮"}` + "\n"); got != nil || pend {
		t.Fatalf("new user input must neither predict nor pend: got=%+v pending=%v", got, pend)
	}
	// 尾部仍在工具步骤或半写入行时返回 pending=true，等待短暂落盘补查。
	for _, tail := range []string{
		`{"type":"PLANNER_RESPONSE","status":"RUNNING","content":"中间状态"}`,
		`{"type":"PLANNER_RESPONSE","status":"DONE","content":"中间状态","tool_calls":[{}]}`,
		`{"type":"GENERIC"}`,
		`{"type":`,
	} {
		if got, pend := read(tail); got != nil || !pend || p.Current() {
			t.Fatalf("expected pending retry for %s: got=%+v pending=%v", tail, got, pend)
		}
	}
	if got, _ := read(""); got == nil {
		t.Fatal("expected valid context after restoring final reply")
	}
	if got, pend := ReadPredictionContext(t.Context(), root, id, time.Now().Add(time.Minute).UnixMilli()); got != nil || pend {
		t.Fatalf("old turn must not be replayed: got=%+v pending=%v", got, pend)
	}
}

func TestPredictionExtractsGoalToolsFullReplyAndSlashCommands(t *testing.T) {
	const id = "prediction-rich-fixture"
	root := t.TempDir()
	dir := filepath.Join(root, "brain", id, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	compactFile := filepath.Join(dir, TranscriptName)
	fullFile := filepath.Join(dir, FullTranscriptName)

	lines := []string{
		`{"step_index":0,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"<USER_REQUEST>/plan 重构预测链路并补全测试</USER_REQUEST>"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"方案已出。"}`,
		`{"step_index":2,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"先改后端"}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","content":"后端改完。"}`,
		`{"step_index":4,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"继续改前端"}`,
		`{"step_index":5,"type":"PLANNER_RESPONSE","status":"DONE","content":"前端改完。"}`,
		`{"step_index":6,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"跑一下检查"}`,
		`{"step_index":7,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[` +
			`{"name":"edit_file","args":{"Path":"\"/repo/pkg/session/prediction.go\""}},` +
			`{"name":"edit_file","args":{"Path":"/repo/.env.secret"}},` +
			`{"name":"read_file","args":{"Path":"/repo/private-notes.md"}},` +
			`{"name":"run_command","args":{"CommandLine":"go test ./pkg/session/... && git commit -m \"feat: test\""}},` +
			`{"name":"run_command","args":{"CommandLine":"curl -H \"Authorization: Bearer tok\" https://example.com"}},` +
			`{"name":"update_steps","args":{"steps":[{"title":"改完代码","status":"done"},{"title":"补齐前端测试","status":"pending"}]}}` +
			`]}`,
		`{"step_index":8,"type":"PLANNER_RESPONSE","status":"DONE","truncated_fields":["content"],"content":"前置摘要已截断"}`,
	}
	fullLine := `{"step_index":8,"type":"PLANNER_RESPONSE","status":"DONE","content":"说明如下：\n` + "```go\\nfunc demo() {}\\n```" + `\n代码块后的结论：核心逻辑与单测均已通过，接下来可以补齐前端测试。"}` + "\n"
	if err := os.WriteFile(compactFile, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullFile, []byte(fullLine), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, pending := ReadPredictionContext(t.Context(), root, id, 0)
	if pending || ctx == nil {
		t.Fatalf("expected valid context with sinceMs=0, got ctx=%+v pending=%v", ctx, pending)
	}
	if !strings.Contains(ctx.OriginalGoal, "重构预测链路") {
		t.Fatalf("expected original goal preserved, got %q", ctx.OriginalGoal)
	}
	if !ctx.Actions.HasTestRun || !ctx.Actions.HasCommit || ctx.Actions.HasPush {
		t.Fatalf("unexpected command flags: %+v", ctx.Actions)
	}
	formatted, ok := ctx.FormatSafePromptInput(func(s string) (string, bool) { return s, true })
	if !ok {
		t.Fatal("expected FormatSafePromptInput ok")
	}
	for _, want := range []string{"[Original Goal]", "重构预测链路", "prediction.go", "补齐前端测试", "git commit already done", "接下来可以补齐前端测试"} {
		if !strings.Contains(formatted, want) {
			t.Fatalf("formatted input missing %q:\n%s", want, formatted)
		}
	}
	for _, forbid := range []string{".env.secret", "private-notes.md", "Bearer tok"} {
		if strings.Contains(formatted, forbid) {
			t.Fatalf("formatted input leaked %q:\n%s", forbid, formatted)
		}
	}

	// 错误收尾时既不预测也不 pending。
	if err := os.WriteFile(compactFile, []byte(strings.Join(lines, "\n")+"\n"+`{"step_index":9,"type":"ERROR_MESSAGE","status":"DONE","content":"rate limit"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, pend := ReadPredictionContext(t.Context(), root, id, time.Now().UnixMilli()); got != nil || pend {
		t.Fatalf("error tail must neither predict nor pend: got=%+v pending=%v", got, pend)
	}
}
