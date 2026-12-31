package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestModelsListMatchesCatalogOwnershipAndAliases(t *testing.T) {
	cfg := model.AppConfig{
		DisabledOfficialCatalogModelIDs: []string{"models/official-id"},
		ProviderModelBindings:           []model.ProviderModelBinding{{BindingID: "b1", CanonicalModelID: new("canonical-id")}},
		ModelRouteVariants: []model.ModelRouteVariant{
			{BindingID: new("b1"), VariantID: "v1", CatalogModelID: "local-1[128k]", RuntimeModelID: "old-slot", Enabled: true},
			{BindingID: new("b2"), VariantID: "v2", CatalogModelID: "local-2", Enabled: true},
		},
	}
	snap := model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{
		{DisplayName: "同名", CatalogModelID: "official-id", RuntimeModelID: "runtime", BaseModelID: "base"},
		{DisplayName: "常规", CatalogModelID: "official-2"},
	}}
	providers := []model.ControlBYOKProviderSummary{
		{ID: "p1", Name: "甲方", Enabled: true, Models: []model.ControlBYOKModelSummary{{BindingID: "b1", DisplayName: "同名", ProviderModelID: "shared-id", Enabled: true}}},
		{ID: "p2", Name: "乙方", Enabled: false, Models: []model.ControlBYOKModelSummary{{BindingID: "b2", DisplayName: "同名", ProviderModelID: "shared-id", Enabled: true}}},
	}
	const modified = `{"response":{"models":{
		"models/official-2":{},
		"local-1[128k]":{"bindingId":"b1","variantId":"v1","displayName":"同名 · 甲方","runtimeModelId":"actual-slot"},
		"local-2":{"bindingId":"other","variantId":"v2"}
	}}}`
	list := func(q string) modelsListResponse { return listLocalModels(q, &cfg, snap, modified, providers) }
	r := list("同名")
	if r.Total != 3 || !r.ModifiedCatalogAvailable || !r.OfficialCatalogCached || len(r.nextActions("同名")) == 0 {
		t.Fatalf("同名模型应列出全部候选 %+v", r)
	}
	if r.Models[0].Enabled || *r.Models[0].InModifiedCatalog || !*r.Models[1].InModifiedCatalog || *r.Models[2].InModifiedCatalog || *r.Models[2].ProviderEnabled {
		t.Fatalf("停用或绑定归属判断错误 %+v", r.Models)
	}
	for _, q := range []string{"b1", "p1", "甲方", "v1", "models/local-1", "canonical-id", "actual-slot", "同名 · 甲方"} {
		if found := list(q); found.Total != 1 || found.Models[0].BindingID != "b1" || found.Models[0].RuntimeModelID != "actual-slot" {
			t.Errorf("%q 匹配结果错误 %+v", q, found)
		}
	}
	if list("shared-id").Total != 2 || list("shared-").Total != 2 || list("runtime").Total != 1 || list("base").Total != 1 || !*list("official-2").Models[0].InModifiedCatalog {
		t.Fatal("服务商 ID、官方别名和目录键应支持精确优先与子串匹配")
	}
}

func TestModelsListSubstringMatchesModelIDsCaseInsensitive(t *testing.T) {
	snap := model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{
		{DisplayName: "Gemini Neon (Low)", CatalogModelID: "gemini-4-neon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M530"},
		{DisplayName: "Gemini Neon (Medium)", CatalogModelID: "gemini-4-neon-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M531"},
		{DisplayName: "Gemini Neon (High)", CatalogModelID: "gemini-4-neon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M532"},
		{DisplayName: "Gemini Neon (XHigh)", CatalogModelID: "gemini-4-neon-xhigh", RuntimeModelID: "MODEL_PLACEHOLDER_M533"},
		{DisplayName: "Gemini Argon (High)", CatalogModelID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M419"},
	}}
	list := func(q string) modelsListResponse { return listLocalModels(q, &model.AppConfig{}, snap, "", nil) }
	if r := list("gemini-4-neon"); r.Total != 4 {
		t.Fatalf("catalog_model_id 前缀查询应命中 4 条 neon，收到 %+v", r)
	}
	if r := list("GEMINI-4"); r.Total != 5 {
		t.Fatalf("不区分大小写的 catalog_model_id 子串查询应命中全部 5 条，收到 %+v", r)
	}
	if r := list("gemini-4-neon-high"); r.Total != 1 || r.Models[0].CatalogModelID != "gemini-4-neon-high" {
		t.Fatalf("精确 catalog_model_id 应优先且仅返回 1 条，收到 %+v", r)
	}
	if r := list("placeholder_m53"); r.Total != 4 {
		t.Fatalf("runtime_model_id 子串查询应命中 4 条，收到 %+v", r)
	}
}

func TestModelsListLimitsAndUnknownCatalog(t *testing.T) {
	var snap model.OfficialCatalogSnapshot
	for i := 0; i < modelsListLimit+1; i++ {
		snap.Models = append(snap.Models, model.OfficialCatalogModel{CatalogModelID: fmt.Sprintf("id-%d", i), DisplayName: "查找示例"})
	}
	snap.Models = append(snap.Models, model.OfficialCatalogModel{CatalogModelID: "查找", DisplayName: "另一个"})
	for _, raw := range []string{"", "{", `{"response":{}}`} {
		r := listLocalModels("", &model.AppConfig{}, snap, raw, nil)
		if !r.Truncated || r.Total != len(snap.Models) || len(r.Models) != modelsListLimit || r.ModifiedCatalogAvailable || r.Models[0].InModifiedCatalog != nil {
			t.Fatalf("缺失或无效的缓存不能据此断言未提供 %+v", r)
		}
	}
	r := listLocalModels("查找", &model.AppConfig{}, snap, `{"models":{}}`, nil)
	if !r.ModifiedCatalogAvailable || r.Truncated || r.Total != 1 || r.Models[0].CatalogModelID != "查找" || *r.Models[0].InModifiedCatalog {
		t.Fatalf("精确匹配不应被截断或误报 %+v", r)
	}
}

type modelsListTransport struct{ http.Handler }

func (tr modelsListTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	tr.ServeHTTP(w, req)
	return w.Result(), nil
}

func TestModelsListReadOnlyCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", root)
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", root)
	paths := store.NewAppDataPaths(root)
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	const key = "fixture-secret-key"
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.Providers = []model.Provider{{ID: "lab", Name: "https://guest:pass@example.invalid", APIKey: new(key), BaseURL: "https://secret.invalid", Enabled: true}}
		c.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "lab", ProviderModelID: "test/a+b", DisplayName: "误粘 " + key, Enabled: true,
			TokenLimits:       model.ModelTokenLimits{ContextWindow: new(int64(64000))},
			CompressionPolicy: &model.ModelCompressionPolicy{SessionSummaryPromptOverride: strings.Repeat("private-prompt", 100)},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, nil, nil, nil, nil, paths)
	defer service.CloseStudioService(svc)
	srv := NewServer(svc, paths.ControlStateFile(), root)
	srv.token = "fixture"
	if err := WriteStateFile(paths.ControlStateFile(), wire.StateFile{Port: 1, Token: srv.token}); err != nil {
		t.Fatal(err)
	}
	before := cfg.ReadOnlySnapshot()
	var out bytes.Buffer
	opts := []ClientOption{WithStatePath(paths.ControlStateFile()), WithAutoStart(false), func(c *Client) {
		c.httpClient.Transport = modelsListTransport{srv.authMiddleware(srv.buildMux())}
	}}
	code := RunCLI([]string{"models", "list", "--query", "test/a+b", "--json"}, &out, &out, nil, opts...)
	var env Envelope
	var r modelsListResponse
	if code != 0 || json.Unmarshal(out.Bytes(), &env) != nil || !env.OK || json.Unmarshal(env.Data, &r) != nil || r.Total != 1 {
		t.Fatalf("CLI 查询失败 %s", out.String())
	}
	client := NewClient(opts...)
	mcp, found := executeMCPTool(t.Context(), client, "studio_models_list", map[string]json.RawMessage{"query": json.RawMessage(`"test/a+b"`)})
	if !found || !mcp.OK || !bytes.Contains(mcp.Data, []byte(`"binding_id":"b"`)) {
		t.Fatalf("MCP 查询未匹配到同一绑定 %+v", mcp)
	}
	for _, suffix := range []string{"?query=", "?query=a&query=b", "?name=a", "?query=%zz"} {
		if env, status, _ := client.Do(t.Context(), http.MethodGet, wire.PathModelsList+suffix, nil); status != http.StatusBadRequest || env.OK {
			t.Errorf("无效筛选不应返回模型列表 %q", suffix)
		}
	}
	m := r.Models[0]
	if before != cfg.ReadOnlySnapshot() || m.BindingID != "b" || m.InModifiedCatalog != nil || m.VariantEnabled != nil || m.Context == nil || m.Context.WorkingLimit != 64000 {
		t.Fatalf("查询改写了配置或混淆了绑定、画像和目录状态 %+v", r)
	}
	for _, forbidden := range []string{key, "guest", "pass", ".invalid", "private-prompt", "api_key", "base_url"} {
		if strings.Contains(out.String(), forbidden) {
			t.Errorf("响应泄露了 %q", forbidden)
		}
	}
}
