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
