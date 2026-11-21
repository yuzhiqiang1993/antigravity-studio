package quota

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// IsFatalAccountProbeError 判定响应是否属于账号级封号/禁用（如 ToS Violation / Project Suspended）。
func IsFatalAccountProbeError(body string, statusCode int) bool {
	if statusCode != http.StatusForbidden && statusCode != http.StatusBadRequest {
		return false
	}
	lower := strings.ToLower(body)
	fatalMarkers := []string{
		"tos_violation",
		"terms of service",
		"service has been disabled",
		"project_suspended",
		"consumer_suspended",
		"service_disabled",
		"billing_disabled",
		"account has been suspended",
		"account_disabled",
		"account_banned",
	}
	for _, marker := range fatalMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

var probeVersionRegex = regexp.MustCompile(`(?i)(\d+)(?:[._-](\d+))?([bkm])?`)

// selectProbeModel 从抓取到的模型列表中动态挑选最优轻量活跃文本模型作为探针：
// 剔除 Disabled、内部专用模型、非纯文本媒体模型，并避开稀缺 Argon 周配额池；无可用模型时返回 ""。
func selectProbeModel(modelQuotas []model.ModelQuotaInfo) string {
	reg := store.DefaultOfficialIdentityRegistry()
	hasAgentSortOrder := false
	for _, m := range modelQuotas {
		if m.AgentSortOrder != nil {
			hasAgentSortOrder = true
			break
		}
	}
	bestModel := ""
	bestScore := -1 << 30
	for _, m := range modelQuotas {
		rawID := strings.TrimSpace(m.ID)
		if m.Disabled || m.IsInternal || m.IsDeprecated || rawID == "" {
			continue
		}
		if m.IsRecommended != nil && !*m.IsRecommended {
			continue
		}
		if hasAgentSortOrder && m.AgentSortOrder == nil {
			continue
		}
		lowerRaw := strings.ToLower(rawID)
		if strings.HasSuffix(lowerRaw, "-disabled") {
			continue
		}
		scoreTarget := rawID
		isUnresolvedPlaceholder := false
		if strings.HasPrefix(lowerRaw, "model_placeholder_") {
			if canon, ok := reg.LookupPlaceholder(rawID); ok {
				scoreTarget = canon
			} else {
				isUnresolvedPlaceholder = true
			}
		}
		if reg.IsArgonIdentifier(rawID) || reg.IsArgonIdentifier(scoreTarget) ||
			(m.RuntimeModelID != "" && reg.IsArgonIdentifier(m.RuntimeModelID)) ||
			(m.Family != nil && strings.EqualFold(*m.Family, model.QuotaGroupGeminiArgon)) ||
			strings.Contains(strings.ToLower(m.DisplayName), "argon") {
			continue
		}
		if isProbeExcludedModel(lowerRaw) || isProbeExcludedModel(strings.ToLower(scoreTarget)) {
			continue
		}
		score := probeModelScore(scoreTarget)
		if !m.IsExhausted {
			score += 10
		}
		if isUnresolvedPlaceholder {
			score -= 500
		} else if scoreTarget != rawID {
			score -= 50
		}
		if score > bestScore || (score == bestScore && (bestModel == "" || rawID < bestModel)) {
			bestScore = score
			bestModel = rawID
		}
	}
	return bestModel
}

func isProbeExcludedModel(lower string) bool {
	for _, prefix := range []string{"tab_", "chat_", "internal_", "checkpointer", "summarizer"} {
		if strings.HasPrefix(lower, prefix) || strings.Contains(lower, "checkpointer") || strings.Contains(lower, "summarizer") {
			return true
		}
	}
	for _, media := range []string{"image", "imagen", "audio", "tts", "embedding", "veo", "live"} {
		if strings.Contains(lower, media) {
			return true
		}
	}
	return false
}

func probeModelScore(id string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := 0
	if strings.Contains(lower, "flash") {
		score += 1000
	} else if strings.Contains(lower, "pro") {
		score += 400
	}
	if strings.Contains(lower, "lite") {
		score += 20
	}
	if strings.Contains(lower, "gemini") {
		score += 200
	}
	if strings.Contains(lower, "thinking") || strings.Contains(lower, "max") || strings.Contains(lower, "ultra") {
		score -= 100
	}
	if !strings.HasPrefix(lower, "model_placeholder_") {
		score += probeVersionBonus(lower)
	}
	return score
}

func probeVersionBonus(lower string) int {
	for _, match := range probeVersionRegex.FindAllStringSubmatch(lower, -1) {
		if len(match) < 4 || match[3] != "" || len(match[1]) >= 8 {
			continue
		}
		major, err := strconv.Atoi(match[1])
		if err != nil || major <= 0 || major >= 20 {
			continue
		}
		minor := 0
		if match[2] != "" && len(match[2]) < 8 {
			if parsedMinor, err := strconv.Atoi(match[2]); err == nil && parsedMinor >= 0 && parsedMinor < 100 {
				minor = parsedMinor
			}
		}
		return major*100 + minor*10
	}
	return 0
}
