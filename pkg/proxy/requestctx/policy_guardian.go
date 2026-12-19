package requestctx

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// PolicyGuardianPurposeSubtype 标识 Antigravity App 新版工具调用安全审查（PolicyGuardian）的用途子类型。
const PolicyGuardianPurposeSubtype = "policy_guardian"

type policyGuardianToolWrapper struct {
	FunctionDeclarations []struct {
		Name string `json:"name"`
	} `json:"functionDeclarations"`
	FunctionDeclarationsSnake []struct {
		Name string `json:"name"`
	} `json:"function_declarations"`
}

type policyGuardianPayload struct {
	SystemInstruction      json.RawMessage             `json:"systemInstruction"`
	SystemInstructionSnake json.RawMessage             `json:"system_instruction"`
	Tools                  []policyGuardianToolWrapper `json:"tools"`
	Contents               []promptContentItem         `json:"contents"`
	Labels                 map[string]string           `json:"labels"`
}

type policyGuardianEnvelope struct {
	Request policyGuardianPayload `json:"request"`
	policyGuardianPayload
}

// detectPolicyGuardianInfo 从结构化请求字段（tools / systemInstruction / 首条 user 消息）识别新版 PolicyGuardian，
// 避免普通主对话正文讨论安全审查关键词时发生误判。
func detectPolicyGuardianInfo(bodyBytes, snippet []byte) (RequestPurposeInfo, bool) {
	if !jsonwire.ContainsFoldASCII(bodyBytes, `"submit_verdict"`) &&
		!jsonwire.ContainsFoldASCII(bodyBytes, "command safety adjudicator") {
		return RequestPurposeInfo{}, false
	}

	var env policyGuardianEnvelope
	if json.Unmarshal(bodyBytes, &env) != nil {
		return RequestPurposeInfo{}, false
	}

	sysText := parsePolicyGuardianSystem(&env)
	sysLower := strings.ToLower(strings.TrimSpace(sysText))
	hasSubmitVerdict := hasPolicyGuardianTool(&env)
	firstUserText := firstPolicyGuardianUserText(&env)

	isAdjudicatorSys := strings.HasPrefix(sysLower, "you are a command safety adjudicator")
	isAdjudicatorPair := hasSubmitVerdict && (strings.Contains(sysLower, "command safety adjudicator") ||
		strings.Contains(sysLower, "submit_verdict") ||
		strings.Contains(firstUserText, "Classify the following command."))

	if !isAdjudicatorSys && !isAdjudicatorPair {
		return RequestPurposeInfo{}, false
	}

	info := RequestPurposeInfo{
		CompressionState:  CompressionStateAgentMonitoring,
		PurposeSubtype:    PolicyGuardianPurposeSubtype,
		PendingTool:       "run_command",
		PendingTarget:     extractPolicyGuardianCommand(firstUserText),
		GuardianCascadeID: extractPolicyGuardianCascadeID(&env),
	}
	extractStepInfoFromRequest(bodyBytes, snippet, &info)
	return info, true
}

func parsePolicyGuardianSystem(env *policyGuardianEnvelope) string {
	for _, raw := range []json.RawMessage{
		env.Request.SystemInstruction,
		env.Request.SystemInstructionSnake,
		env.SystemInstruction,
		env.SystemInstructionSnake,
	} {
		if text := parseSystemInstructionRaw(raw); text != "" {
			return text
		}
	}
	return ""
}

func hasPolicyGuardianTool(env *policyGuardianEnvelope) bool {
	check := func(tools []policyGuardianToolWrapper) bool {
		for _, wrapper := range tools {
			for _, decl := range wrapper.FunctionDeclarations {
				if strings.EqualFold(strings.TrimSpace(decl.Name), "submit_verdict") {
					return true
				}
			}
			for _, decl := range wrapper.FunctionDeclarationsSnake {
				if strings.EqualFold(strings.TrimSpace(decl.Name), "submit_verdict") {
					return true
				}
			}
		}
		return false
	}
	return check(env.Request.Tools) || check(env.Tools)
}

func firstPolicyGuardianUserText(env *policyGuardianEnvelope) string {
	contents := env.Request.Contents
	if len(contents) == 0 {
		contents = env.Contents
	}
	for _, item := range contents {
		if item.Role != "" && !strings.EqualFold(item.Role, "user") {
			continue
		}
		var sb strings.Builder
		for _, part := range item.Parts {
			if part.Text != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(part.Text)
			}
		}
		if sb.Len() > 0 {
			return sb.String()
		}
	}
	return ""
}

func extractPolicyGuardianCommand(text string) string {
	start := strings.Index(text, "<command>")
	if start < 0 {
		return ""
	}
	rest := text[start+len("<command>"):]
	if end := strings.Index(rest, "</command>"); end >= 0 {
		rest = rest[:end]
	}
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return truncateRunes(trimmed, 56)
		}
	}
	return ""
}

func extractPolicyGuardianCascadeID(env *policyGuardianEnvelope) string {
	for _, labels := range []map[string]string{env.Request.Labels, env.Labels} {
		if id := strings.TrimSpace(labels["cascade_id"]); id != "" {
			return id
		}
	}
	return ""
}
