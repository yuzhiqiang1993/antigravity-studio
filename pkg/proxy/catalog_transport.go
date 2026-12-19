package proxy

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
)

type catalogFetch struct {
	s                                   *Server
	r                                   *http.Request
	fullURL                             string
	body                                []byte
	useHostIdentity                     bool
	incomingToken, catalogIncomingToken string
	hostAccount                         *model.AccountInfo
}

func (f *catalogFetch) selectAccounts() (*model.AccountInfo, *model.AccountInfo) {
	f.hostAccount = f.s.controlPlaneAccount(f.r, f.incomingToken)
	f.catalogIncomingToken = f.incomingToken
	var activeAppAccount *model.AccountInfo
	if !f.useHostIdentity {
		activeAppAccount = f.s.findActiveAppAccount()
	}
	return f.hostAccount, activeAppAccount
}

func (f *catalogFetch) fetch(w http.ResponseWriter, catalogAccount *model.AccountInfo) ([]byte, int, *model.AccountInfo, bool) {
	r, s := f.r, f.s
	tokenRefreshed := false
	catalogIncomingToken := f.catalogIncomingToken
	var respBody []byte
	var respStatus int
	for attempt := 0; attempt < 2; attempt++ {
		upstreamReq, buildErr := newOfficialUpstreamRequest(r, f.fullURL, f.body)
		if buildErr != nil {
			break
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		// 删除入站压缩协商头，交由 Go http.Transport 自动协商 gzip 并透明解压，避免发送非标准的 identity。
		upstreamReq.Header.Del(model.HeaderAcceptEncoding)

		token := s.resolveUpstreamBearerToken(r.Context(), catalogAccount, catalogAccount, catalogIncomingToken, false, false, tokenRefreshed)
		if token == "" && f.incomingToken != "" {
			token = f.incomingToken
		}
		if f.useHostIdentity && token == "" {
			http.Error(w, "宿主未提供可用凭据", http.StatusBadGateway)
			return nil, 0, nil, false
		}
		if token != "" {
			upstreamReq.Header.Set(model.HeaderAuthorization, model.BearerPrefix+token)
			if token != f.incomingToken {
				tokenRefreshed = true
			}
		}

		client := s.apiHTTPClient(catalogAccount)
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if f.useHostIdentity && attempt == 0 && r.Context().Err() == nil {
				continue
			}
			break
		}
		data, readErr := readLimitedBody(resp.Body, maxOfficialCatalogBytes)
		_ = resp.Body.Close()
		if readErr != nil {
			http.Error(w, "读取上游模型目录失败: "+readErr.Error(), http.StatusBadGateway)
			return nil, 0, nil, false
		}
		respStatus = resp.StatusCode
		respBody = data

		if respStatus == http.StatusUnauthorized && attempt == 0 {
			if refreshedAcc, ok := s.recoverFromUnauthorized(r.Context(), catalogAccount, false); ok {
				catalogAccount = refreshedAcc
				tokenRefreshed = true
				continue
			}
		}
		if f.useHostIdentity && attempt == 0 && r.Context().Err() == nil && ShouldRetryUpstream(respStatus) {
			continue
		}
		break
	}
	return respBody, respStatus, catalogAccount, true
}

var (
	officialDefaultVersionRegex     = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)
	officialDefaultPlaceholderRegex = regexp.MustCompile(`(?i)\bm\d+\b`)
)

// resolveOfficialDefaultModelID 按动态优先级解析缺失 model 时的官方默认模型：
// DefaultAgentModelID -> TierGroups 首可用文本模型 -> 最高分非内部文本模型。
func (s *Server) resolveOfficialDefaultModelID(cfg *model.AppConfig) string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil || !probe.HasData() {
		return ""
	}

	disabled := make(map[string]struct{})
	if cfg != nil {
		for _, id := range cfg.DisabledOfficialCatalogModelIDs {
			if norm := strings.ToLower(model.NormalizeModelID(id)); norm != "" {
				disabled[norm] = struct{}{}
			}
		}
	}

	snapshot := probe.Snapshot()
	candidates := make(map[string]model.OfficialCatalogModel, len(snapshot.Models))
	ordered := make([]model.OfficialCatalogModel, 0, len(snapshot.Models))
	for _, m := range snapshot.Models {
		norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID))
		if norm == "" || m.IsDeprecated || !isEligibleOfficialDefaultModel(m) {
			continue
		}
		if _, skip := disabled[norm]; skip {
			continue
		}
		candidates[norm] = m
		ordered = append(ordered, m)
	}
	if len(ordered) == 0 {
		return ""
	}

	if def := strings.ToLower(model.NormalizeModelID(snapshot.DefaultAgentModelID)); def != "" {
		if m, ok := candidates[def]; ok {
			return m.CatalogModelID
		}
	}

	if len(snapshot.TierGroups) > 0 {
		groupKeys := make([]string, 0, len(snapshot.TierGroups))
		for k := range snapshot.TierGroups {
			groupKeys = append(groupKeys, k)
		}
		slices.Sort(groupKeys)
		for _, groupKey := range groupKeys {
			for _, id := range snapshot.TierGroups[groupKey] {
				if m, ok := candidates[strings.ToLower(model.NormalizeModelID(id))]; ok {
					return m.CatalogModelID
				}
			}
		}
	}

	best := ordered[0]
	bestScore := scoreOfficialDefaultModel(best)
	for _, candidate := range ordered[1:] {
		if score := scoreOfficialDefaultModel(candidate); score > bestScore {
			best = candidate
			bestScore = score
		}
	}
	return best.CatalogModelID
}

func isEligibleOfficialDefaultModel(m model.OfficialCatalogModel) bool {
	if m.RawExtra != nil {
		if disabled, ok := m.RawExtra["disabled"].(bool); ok && disabled {
			return false
		}
		if internal, ok := m.RawExtra["isInternal"].(bool); ok && internal {
			return false
		}
		if internalSnake, ok := m.RawExtra["is_internal"].(bool); ok && internalSnake {
			return false
		}
	}
	norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID))
	if norm == "" ||
		strings.HasPrefix(norm, "tab_") ||
		strings.HasPrefix(norm, "chat_") ||
		strings.HasPrefix(norm, "internal_") ||
		byok.IsOfficialImageModelID(norm) ||
		strings.Contains(norm, "tts") ||
		strings.Contains(norm, "whisper") ||
		strings.Contains(norm, "embedding") {
		return false
	}
	if len(m.Roles) > 0 && !slices.Contains(m.Roles, "agent") {
		hasChatCapableRole := false
		for _, role := range m.Roles {
			switch strings.ToLower(strings.TrimSpace(role)) {
			case "command", "chat", "completion":
				hasChatCapableRole = true
			}
		}
		if !hasChatCapableRole {
			return false
		}
	}
	return true
}

func scoreOfficialDefaultModel(m model.OfficialCatalogModel) int {
	score := 0
	if m.IsRecommended {
		score += 10_000
	}
	if slices.Contains(m.Roles, "agent") {
		score += 5_000
	}
	source := m.CanonicalModelID
	if strings.TrimSpace(source) == "" {
		source = m.CatalogModelID
	}
	cleaned := officialDefaultPlaceholderRegex.ReplaceAllString(strings.ToLower(source), " ")
	for _, match := range officialDefaultVersionRegex.FindAllStringSubmatch(cleaned, -1) {
		if len(match[1]) >= 8 {
			continue
		}
		major, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		minor := 0
		if match[2] != "" && len(match[2]) < 8 {
			if v, err := strconv.Atoi(match[2]); err == nil {
				minor = v
			}
		}
		if verScore := major*100 + minor*10; verScore > 0 {
			score += verScore
			break
		}
	}
	return score
}
