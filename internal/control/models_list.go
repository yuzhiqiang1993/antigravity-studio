package control

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const modelsListLimit = 40

type modelsListResponse struct {
	OfficialCatalogCached    bool          `json:"official_catalog_cached"`
	ModifiedCatalogAvailable bool          `json:"modified_catalog_available"`
	Total                    int           `json:"total"`
	Truncated                bool          `json:"truncated"`
	Models                   []listedModel `json:"models"`
}

// Enabled 只表示官方模型或 BYOK 绑定的开关。目录缺失时不能推断是否已提供。
type listedModel struct {
	Source            string                         `json:"source"`
	DisplayName       string                         `json:"display_name"`
	CatalogModelID    string                         `json:"catalog_model_id,omitempty"`
	RuntimeModelID    string                         `json:"runtime_model_id,omitempty"`
	ProviderModelID   string                         `json:"provider_model_id,omitempty"`
	ProviderID        string                         `json:"provider_id,omitempty"`
	ProviderName      string                         `json:"provider_name,omitempty"`
	BindingID         string                         `json:"binding_id,omitempty"`
	VariantID         string                         `json:"variant_id,omitempty"`
	Enabled           bool                           `json:"enabled"`
	ProviderEnabled   *bool                          `json:"provider_enabled,omitempty"`
	VariantEnabled    *bool                          `json:"variant_enabled,omitempty"`
	InModifiedCatalog *bool                          `json:"in_modified_catalog"`
	ReplacementID     string                         `json:"replacement_catalog_model_id,omitempty"`
	Context           *model.EffectiveContextProfile `json:"effective_context_profile,omitempty"`
}

func (c *cliContext) cmdModelsList(args []string) int {
	fs := newQuietFlagSet("models list")
	q := url.Values{}
	fs.Func("query", "模型名称、ID、别名或服务商", func(v string) error { q.Add("query", strings.TrimSpace(v)); return nil })
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || !validModelQuery(q) {
		return c.emitArgError("用法：studioctl models list [--query NAME] --json")
	}
	path := pathModelsList
	if len(q) != 0 {
		path += "?" + q.Encode()
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}

func validModelQuery(q url.Values) bool {
	query := strings.TrimSpace(q.Get("query"))
	return len(q) == 0 || len(q) == 1 && len(q["query"]) == 1 && query != "" && utf8.RuneCountInString(query) <= 128
}

func (s *Server) handleModelsList(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !validModelQuery(q) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "仅支持一个非空 query，最多 128 个字符。查询全部时请省略该参数。")
		return
	}
	query := strings.TrimSpace(q.Get("query"))
	svc := s.studioService
	cfg := svc.GetConfig()
	result := listLocalModels(query, &cfg, svc.GetOfficialCatalog(), svc.GetOfficialCatalogModified(), service.BuildControlBYOKProviders(svc))
	var ids []string
	for _, m := range result.Models {
		if m.Source == "byok" {
			ids = append(ids, model.FirstNonEmpty(m.VariantID, m.BindingID))
		}
	}
	// 只解析本页的确切变体或绑定，避免同名服务商模型串用上下文画像。
	profiles := svc.ResolveModelContextProfiles(ids)
	for i, m := range result.Models {
		if profile, ok := profiles[model.FirstNonEmpty(m.VariantID, m.BindingID)]; ok {
			result.Models[i].Context = &profile
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true, Data: responseData(result),
		Warnings:    []string{"仅依据 Studio 本机配置和缓存，未验证客户端是否显示或上游是否可调用。"},
		NextActions: result.nextActions(query),
	})
}

// 只解码修改后目录的归属和展示字段，保留空字典与不可用目录的区别。
type modifiedModel struct {
	BindingID      string `json:"bindingId"`
	VariantID      string `json:"variantId"`
	RuntimeModelID string `json:"runtimeModelId"`
	DisplayName    string `json:"displayName"`
}

func modifiedModels(raw string) map[string]*modifiedModel {
	type catalog struct {
		Models map[string]*modifiedModel `json:"models"`
	}
	var doc struct {
		catalog
		Response *catalog `json:"response"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &doc) != nil {
		return nil
	}
	if doc.Response != nil {
		doc.catalog = *doc.Response
	}
	for key, entry := range doc.Models {
		if id := model.NormalizeModelID(key); id != key && doc.Models[id] == nil {
			doc.Models[id] = entry
		}
	}
	return doc.Models
}

func listLocalModels(query string, cfg *model.AppConfig, snap model.OfficialCatalogSnapshot, raw string, providers []model.ControlBYOKProviderSummary) modelsListResponse {
	modified := modifiedModels(raw)
	result := modelsListResponse{
		OfficialCatalogCached: len(snap.Models) > 0, ModifiedCatalogAvailable: modified != nil, Models: []listedModel{},
	}
	// 精确 ID 和同名候选优先于名称子串，即使它们排在返回上限之后。
	exact := false
	add := func(m listedModel, name string, aliases ...string) {
		entry := modified[m.CatalogModelID]
		present := entry != nil && entry.BindingID == m.BindingID && entry.VariantID == m.VariantID && m.CatalogModelID != ""
		if modified != nil {
			m.InModifiedCatalog = new(present)
		}
		originalName := m.DisplayName
		if present && m.Source == "byok" {
			m.RuntimeModelID = model.FirstNonEmptyTrimmed(entry.RuntimeModelID, m.RuntimeModelID)
			m.DisplayName = model.FirstNonEmptyTrimmed(entry.DisplayName, m.DisplayName)
		}
		if query != "" {
			full, partial := m.matches(query, aliases, name, originalName)
			if !full && (exact || !partial) {
				return
			}
			if full && !exact {
				exact, result.Total, result.Models = true, 0, result.Models[:0]
			}
		}
		result.Total++
		if len(result.Models) < modelsListLimit {
			m.sanitize(cfg.Providers)
			result.Models = append(result.Models, m)
		}
	}
	disabled := make(map[string]bool)
	for _, id := range cfg.DisabledOfficialCatalogModelIDs {
		disabled[model.NormalizeModelID(id)] = true
	}
	for _, m := range snap.Models {
		id := model.NormalizeModelID(m.CatalogModelID)
		add(listedModel{
			Source: "official", DisplayName: m.DisplayName, CatalogModelID: id, RuntimeModelID: m.RuntimeModelID,
			ProviderModelID: m.ProviderModelID, ProviderName: model.FirstNonEmpty(m.ProviderVendor, m.CatalogAPIProvider),
			Enabled: !disabled[id], ReplacementID: m.ReplacementCatalogID, Context: m.EffectiveContextProfile,
		}, m.CatalogAPIProvider, m.CanonicalModelID, m.BaseModelID)
		delete(disabled, id)
	}
	// 即使没有当前来源的缓存，本地停用名单仍然是有效线索。
	for _, rawID := range cfg.DisabledOfficialCatalogModelIDs {
		if id := model.NormalizeModelID(rawID); id != "" && disabled[id] {
			add(listedModel{Source: "official", CatalogModelID: id, DisplayName: id}, "")
			delete(disabled, id)
		}
	}
	variants := make(map[string][]model.ModelRouteVariant)
	for _, v := range cfg.ModelRouteVariants {
		if v.BindingID != nil && v.Kind != model.ModelVariantTiered {
			variants[*v.BindingID] = append(variants[*v.BindingID], v)
		}
	}
	canonical := make(map[string]string)
	for _, b := range cfg.ProviderModelBindings {
		canonical[b.BindingID] = model.StringOrEmpty(b.CanonicalModelID)
	}
	for _, p := range providers {
		for _, b := range p.Models {
			m := listedModel{
				Source: "byok", DisplayName: b.DisplayName, ProviderID: p.ID, ProviderName: p.Name,
				ProviderEnabled: &p.Enabled, BindingID: b.BindingID, ProviderModelID: b.ProviderModelID, Enabled: b.Enabled,
			}
			if len(variants[b.BindingID]) == 0 {
				add(m, "", canonical[b.BindingID])
			}
			for _, v := range variants[b.BindingID] {
				m.CatalogModelID, m.RuntimeModelID = model.CatalogKey(v), model.EffectiveRuntimeModelID(v)
				m.VariantID, m.VariantEnabled = v.VariantID, &v.Enabled
				m.DisplayName = model.FirstNonEmptyTrimmed(v.DisplayName, b.DisplayName)
				add(m, b.DisplayName, append(model.AcceptedIDs(v), canonical[b.BindingID])...)
			}
		}
	}
	result.Truncated = result.Total > len(result.Models)
	return result
}

func (m listedModel) matches(query string, aliases []string, names ...string) (exact, partial bool) {
	id := model.NormalizeModelID(query)
	lowerID := strings.ToLower(id)
	if id != "" {
		// 内部绑定/变体/服务商 ID 仅做精确匹配；模型目录、运行时、上游 ID 及别名同时支持不区分大小写的子串检索。
		for _, key := range []string{m.BindingID, m.VariantID, m.ProviderID} {
			if strings.EqualFold(model.NormalizeModelID(key), id) {
				return true, false
			}
		}
		for _, key := range append(aliases, m.CatalogModelID, m.RuntimeModelID, m.ProviderModelID) {
			norm := model.NormalizeModelID(key)
			if strings.EqualFold(norm, id) {
				return true, false
			}
			partial = partial || (norm != "" && strings.Contains(strings.ToLower(norm), lowerID))
		}
	}
	lower := strings.ToLower(query)
	for _, label := range append(names, m.DisplayName, m.ProviderName) {
		if strings.EqualFold(label, query) {
			return true, false
		}
		partial = partial || strings.Contains(strings.ToLower(label), lower)
	}
	return false, partial
}

// 名称和 ID 可由用户填写，误粘的 URL、令牌、报文和长文本不进入控制面。
var unsafeModelLabel = regexp.MustCompile(`(?i)://|[?&={}"\x00-\x1f]|:[^\s/]+@|\b(bearer\s|sk-|AIza|ya29\.|1//|api[_-]?key\b|access_token\b|refresh_token\b)`)

func (m *listedModel) sanitize(providers []model.Provider) {
	for _, field := range []*string{&m.DisplayName, &m.CatalogModelID, &m.RuntimeModelID, &m.ProviderModelID, &m.ProviderID, &m.ProviderName, &m.BindingID, &m.VariantID, &m.ReplacementID} {
		value := strings.TrimSpace(*field)
		if utf8.RuneCountInString(value) > 128 || unsafeModelLabel.MatchString(value) {
			value = ""
		}
		for i := range providers {
			if key := strings.TrimSpace(model.StringOrEmpty(providers[i].APIKey)); key != "" && strings.Contains(value, key) {
				value = ""
				break
			}
		}
		*field = value
	}
}

func (r modelsListResponse) nextActions(query string) []string {
	var actions []string
	if !r.OfficialCatalogCached || !r.ModifiedCatalogAvailable {
		actions = append(actions, "本机目录缓存不完整，请在模型页核对所选宿主和账号，刷新官方目录后再查。")
	}
	switch {
	case r.Total == 0:
		actions = append(actions, "本机未找到匹配项，请核对模型 ID 或别名。第三方模型还需在服务商下保存绑定。")
	case r.Truncated || query != "" && r.Total > 1:
		actions = append(actions, "有多个候选，请核对服务商和档位，用精确 catalog_model_id 或 binding_id 再查。")
	case r.Total == 1:
		m := r.Models[0]
		switch {
		case !m.Enabled:
			actions = append(actions, "模型已停用，请先在模型页核对该模型的开关。")
		case m.ProviderEnabled != nil && !*m.ProviderEnabled:
			actions = append(actions, "服务商已停用，请核对服务商开关。")
		case m.Source == "byok" && (m.VariantEnabled == nil || !*m.VariantEnabled):
			actions = append(actions, "该绑定缺少已启用的路由变体，请在服务商下核对模型绑定和档位。")
		case m.ReplacementID != "":
			actions = append(actions, "官方已标记替代模型，请按 replacement_catalog_model_id 查询。")
		case m.InModifiedCatalog != nil && !*m.InModifiedCatalog:
			actions = append(actions, "修改后目录中没有该项，请核对目录来源及模型路由。")
		case m.InModifiedCatalog != nil:
			actions = append(actions, "本机修改后目录已包含该项，请用 studioctl host status --json 核对目标宿主接入情况，再刷新客户端模型列表。")
		}
	}
	return actions
}
