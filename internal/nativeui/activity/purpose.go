package activity

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type byokInfo struct {
	Posts   int         `json:"post_attempts"`
	Rounds  int         `json:"generations"`
	Reports int         `json:"usage_reports"`
	Reasons []string    `json:"retry_reasons,omitempty"`
	Prefix  *prefixInfo `json:"prefix,omitempty"`
}

type prefixInfo struct {
	First        bool   `json:"first,omitempty"`
	Mode         bool   `json:"mode_changed,omitempty"`
	System       bool   `json:"system_changed,omitempty"`
	Tools        bool   `json:"tools_changed,omitempty"`
	Declarations bool   `json:"tool_declarations_changed,omitempty"`
	Permissions  bool   `json:"tool_permissions_changed,omitempty"`
	Shorter      bool   `json:"shortened,omitempty"`
	Reset        string `json:"reset_reason,omitempty"`
	Matched      int    `json:"matched"`
	Compared     int    `json:"compared"`
}

var retryKeys = map[string]string{
	"historical_media": "activityRetryMedia", "thought_signature": "activityRetrySignature",
	"unsupported_parameters": "activityRetryParameters", "tool_correction": "activityRetryTool",
}
var resetKeys = map[string]string{
	"rewind": "activityPrefixRewind", "history_reset": "activityPrefixReset", "system_shift": "activityPrefixSystemReset",
	"update_limit": "activityPrefixUpdateLimit", "capability_changed": "activityPrefixCapability",
}

func (a *screen) byok(b *byokInfo) {
	if b.Posts <= 0 || b.Rounds < 0 || b.Reports < 0 {
		return
	}
	a.field("activityByokCalls", a.T("activityByokCounts", "posts", strconv.Itoa(b.Posts), "rounds", strconv.Itoa(b.Rounds), "reports", strconv.Itoa(b.Reports)))
	var reasons []string
	for _, reason := range b.Reasons {
		if key := retryKeys[reason]; key != "" {
			reasons = append(reasons, a.T(key))
		}
	}
	a.field("activityRetryReasons", strings.Join(reasons, " → "))
	p := b.Prefix
	if p == nil {
		return
	}
	var changes []string
	for _, item := range []struct {
		enabled bool
		key     string
	}{
		{p.First, "activityPrefixFirst"}, {p.Mode, "activityPrefixMode"}, {p.System, "activityPrefixSystem"},
		{p.Declarations && p.Permissions || !p.Declarations && !p.Permissions && p.Tools, "activityPrefixTools"},
		{p.Declarations && !p.Permissions, "activityPrefixToolDecls"}, {p.Permissions && !p.Declarations, "activityPrefixToolPerms"},
		{p.Shorter, "activityPrefixShorter"}, {resetKeys[p.Reset] != "", resetKeys[p.Reset]},
	} {
		if item.enabled {
			changes = append(changes, a.T(item.key))
		}
	}
	if p.Compared > 0 && p.Matched >= 0 && p.Matched <= p.Compared {
		changes = append(changes, a.T("activityPrefixMatch", "matched", strconv.Itoa(p.Matched), "compared", strconv.Itoa(p.Compared)))
	}
	a.field("activityByokPrefix", strings.Join(changes, " · "))
}

func (a *screen) purposeDetails(r *record) {
	var raw map[string]json.RawMessage
	_ = json.Unmarshal([]byte(text(r.ExtraMetadataJSON)), &raw)
	str := func(k string) string {
		var v string
		_ = json.Unmarshal(raw[k], &v)
		return clean(strings.TrimSpace(v))
	}
	state := text(r.CompressionState)
	label := a.purpose(state)
	if state == "" || state == "none" {
		label = a.action(r)
	}
	triggers := map[string]string{
		"prompt_prediction": "activityPromptPredictionTrigger", "prompt_optimize": "activityPromptOptimizeTrigger",
		"agent_monitoring": "activityTriggerSafetyEvaluation", "title_generation": "activityTriggerTitleGeneration",
		"chapter_title": "activityTriggerChapterTitle", "compression_task": "activityTriggerCompression",
		"web_search": "activityTriggerWebSearch", "terminal_classifier": "activityTriggerTerminal", "image_generation": "activityTriggerImageGeneration",
	}
	trigger := triggers[state]
	if state == "title_generation" && (str("purpose_subtype") == "studio_session_title" || str("title_generation_operation_id") != "" || r.Path == "/studio/session-title") {
		label, trigger = a.T("activityContextStudioTitleGenDesc"), "activitySessionTitleTrigger"
	}
	if state == "agent_monitoring" && r.meta.SecondReview {
		label = a.purpose("agent_review")
	}
	a.field("activityDetailPurposeType", label)
	if trigger != "" {
		a.field("activityDetailTriggerReason", a.T(trigger))
	}
	if state == "prompt_optimize" {
		kit.Muted(a.T("activityPromptOptimizeResultHint"))
	}
	if trigger == "activitySessionTitleTrigger" {
		kit.Muted(a.T("activitySessionTitleResultHint"))
	}
	if r.CheckpointIndex != nil {
		kit.Muted(a.T("activityCheckpointIndex", "index", tokens(r.CheckpointIndex)))
	}
	if !a.Private {
		for _, f := range [][2]string{
			{"pending_tool", "activityDetailToolCall"}, {"pending_target", "activityDetailInspectTarget"}, {"step_title", "activityDetailSessionStep"},
			{"prompt_optimize_operation_id", "activityPromptOptimizeOperationId"}, {"prompt_prediction_operation_id", "activityPromptPredictionOperationId"},
			{"title_generation_operation_id", "activitySessionTitleOperationId"}, {"generated_title", "activityDetailGeneratedTitle"},
			{"search_query", "activityDetailSearchQuery"}, {"verdict", "activityDetailVerdict"}, {"reason", "activityDetailReasonDesc"},
			{"subagent_type_name", "activitySubagentType"}, {"subagent_role", "activitySubagentRole"},
			{"subagent_task", "activityDetailSubagentTask"}, {"subagent_policy_match", "activitySubagentPolicy"},
			{"compression_task_log_id", "activityDetailCompressionLinkedTask"},
		} {
			a.field(f[1], str(f[0]))
		}
		if r.IsSubagent {
			a.field("activityDetailParentSession", clean(r.root()))
		}
	}
	a.purposeMetrics(raw)
	if state == "image_generation" {
		mode := map[string]string{"text2img": "activityImageModeText2Img", "img2img": "activityImageModeImg2Img"}[str("image_mode")]
		if mode != "" {
			kit.Muted(a.T(mode))
		}
		a.field("activityDetailImageSpec", strings.TrimSpace(str("image_aspect_ratio")+" "+str("generated_image_mime_type")))
	}
}

func (a *screen) purposeMetrics(raw map[string]json.RawMessage) {
	num := func(k string) *int {
		var n *int
		if json.Unmarshal(raw[k], &n) != nil || n == nil || *n < 0 {
			return nil
		}
		return n
	}
	score := func(key string) *float64 {
		var n *float64
		if json.Unmarshal(raw[key], &n) != nil || n == nil || *n < 0 || *n > 10 {
			return nil
		}
		return n
	}
	if sev := score("severity"); sev != nil {
		key := "activityVerdictPassed"
		if *sev > 3 {
			key = "activityVerdictReview"
		}
		a.field("activityDetailVerdict", a.T(key))
		a.field("activityVerdictRisk", fmt.Sprintf("%g/10", *sev))
		if confidence := score("confidence"); confidence != nil {
			a.field("activityVerdictConfidence", fmt.Sprintf("%g/10", *confidence))
		}
	}
	before, after := num("compression_before_tokens"), num("compression_after_tokens")
	if before != nil {
		label := a.detailTokenInt(before)
		if string(raw["compression_before_estimated"]) == "true" {
			label += "  ·  " + a.T("activityCompressionEstimated")
		}
		a.field("activityDetailCompressionBefore", label)
		if after == nil {
			kit.Muted(a.T("activityDetailCompressionAwaiting"))
		}
	}
	if after != nil {
		a.field("activityDetailCompressionAfter", a.detailTokenInt(after))
	}
	if n := num("compression_summary_tokens"); n != nil {
		a.field("activityDetailCompressionSummaryOut", a.detailTokenInt(n))
	}
	saved := num("compression_saved_tokens")
	if saved == nil && before != nil && after != nil && *before >= *after {
		saved = new(*before - *after)
	}
	if saved != nil {
		label := a.detailTokenInt(saved)
		if before != nil && *before > 0 {
			label += "  ·  " + percent(100*float64(*saved)/float64(*before))
		}
		a.field("activityDetailCompressionReleased", label)
	}
	if n := num("generated_image_count"); n != nil {
		kit.Muted(a.T("activityImageOutputCount", "count", tokens(n)))
	}
}

func (a *screen) tools(r *record) {
	calls := r.meta.ToolCalls
	if len(calls) == 0 && text(r.ToolCallName) != "" {
		calls = []model.ActivityToolCall{{Name: text(r.ToolCallName)}}
	}
	if len(calls) == 0 {
		return
	}
	kit.Muted(a.T("activityToolCount", "count", strconv.Itoa(len(calls))))
	for i, call := range calls {
		label := model.ResolveToolActionLabelForLang(call.Name, a.Lang)
		target := clean(cmp.Or(call.Target, call.Summary))
		ui.Row().Style(line).Children(func() {
			ui.Text(fmt.Sprintf("%d  %s", i+1, label)).Style(s.Width(172))
			if a.Private {
				return
			}
			ui.Text(clean(call.Name)).Style(s.Grow(1), s.BreakAll(true), s.TextColor(s.Palette.Accent)).Selectable()
			if target != "" {
				key := "activityCopyTarget"
				if call.Name == "run_command" {
					key = "activityCopyCommand"
				}
				a.copyButton(key, "tool:"+r.ID+":"+strconv.Itoa(i), func() string { return target })
			}
		})
		if !a.Private && target != "" {
			codeBlock(target)
		}
		if !a.Private && call.Summary != "" && call.Summary != call.Target && call.Target != "" {
			kit.Muted(clean(call.Summary))
		}
	}
}
