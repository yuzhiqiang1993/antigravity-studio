package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Service 复用桌面实例的配置快照、目录和网络策略测试模型及维护路由。
type Service struct {
	Listings     *Listings
	Accounts     *store.AccountStore
	Config       *store.ConfigStore
	Clients      *network.Registry
	Probe        *catalog.Probe
	Identities   *store.OfficialIdentityRegistry
	Tasks        *lifecycle.Group
	GatewayPort  func() int
	Window       func() *mygo.Window
	Update       func(func(*model.AppConfig) error) error
	UserAgent    func() string
	RefreshToken func(context.Context, string) (string, error)
}

const modelProbeTimeout = 25 * time.Second

// TestProviderModelInline 用「尚未保存」的供应商配置测试单个模型。
//
// 供「添加供应商」向导使用：此时 Provider 还没落库，无法按 ID 查找，
// 因此直接接受内联配置并复用 network.TestProviderModelWithClient 的真实探测。
func (s *Service) TestProviderModelInline(provider model.Provider, modelID string) *model.ModelTestResult {
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), modelProbeTimeout)
	defer cancel()
	return network.TestProviderModelWithClient(ctx, s.Clients, provider, modelID, network.ProviderModelProbeOptions{})
}

// FetchProviderModels 探测供应商真实模型列表（只读探测，不写入配置）。
//
// 按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *Service) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), 20*time.Second)
	defer cancel()
	finish := s.Listings.beginProviderModelListing(provider)
	result := catalog.FetchProviderModels(ctx, provider, s.Clients)
	finish(result)
	return result
}

// =========================================================================
// 4. 模型矩阵与 BYOK (Models & BYOK Matrix)
// =========================================================================

// GetOfficialCatalog 返回解析后的官方模型目录完整快照，并附带后端权威方案 A 上下文画像。
func (s *Service) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	if s.Probe == nil {
		return model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{}}
	}
	snap, identityModels := s.Probe.ReadOnlySnapshot()
	if len(snap.Models) == 0 {
		return snap
	}
	var cfgPtr *model.AppConfig
	if s.Config != nil {
		cfgPtr = s.Config.ReadOnlySnapshot()
	}
	visibleModels := snap.Models
	models := slices.Clone(visibleModels)
	for i := range models {
		m := models[i]
		candidates := []string{
			m.RuntimeModelID,
			m.CatalogModelID,
			m.ProviderModelID,
			m.CanonicalModelID,
			m.BaseModelID,
		}
		profile := requestctx.ResolveModelContextProfileWithCatalogModels(s.Identities, candidates, cfgPtr, visibleModels, identityModels)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			models[i].EffectiveContextProfile = &model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	snap.Models = models
	return snap
}

// ResolveModelContextProfiles 使用后端 proxy.ResolveModelContextProfile 权威逻辑批量解析指定模型 ID 的上下文画像。
func (s *Service) ResolveModelContextProfiles(modelIDs []string) map[string]model.EffectiveContextProfile {
	result := make(map[string]model.EffectiveContextProfile, len(modelIDs))
	if len(modelIDs) == 0 {
		return result
	}
	var cfgPtr *model.AppConfig
	if s.Config != nil {
		cfgPtr = s.Config.ReadOnlySnapshot()
	}
	var visibleModels, identityModels []model.OfficialCatalogModel
	if s.Probe != nil {
		snapshot, identities := s.Probe.ReadOnlySnapshot()
		visibleModels, identityModels = snapshot.Models, identities
	}
	for _, rawID := range modelIDs {
		trimmed := strings.TrimSpace(rawID)
		if trimmed == "" {
			continue
		}
		if _, exists := result[trimmed]; exists {
			continue
		}
		profile := requestctx.ResolveModelContextProfileWithCatalogModels(s.Identities, []string{trimmed}, cfgPtr, visibleModels, identityModels)
		if profile.WorkingLimit > 0 || profile.PhysicalLimit > 0 || profile.CompressionThreshold > 0 {
			result[trimmed] = model.EffectiveContextProfile{
				WorkingLimit:         profile.WorkingLimit,
				PhysicalLimit:        profile.PhysicalLimit,
				CompressionThreshold: profile.CompressionThreshold,
				LimitKind:            profile.LimitKind,
			}
		}
	}
	return result
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
func (s *Service) GetOfficialCatalogRaw() string {
	if s.Probe == nil {
		return ""
	}
	raw := s.Probe.RawBody()
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(raw), "", "  "); err != nil {
		return raw
	}
	return buf.String()
}

// GetOfficialCatalogModified 返回经本地注入处理后的官方目录 JSON 报文（格式化后）
//
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *Service) GetOfficialCatalogModified() string {
	if s.Probe == nil {
		return ""
	}
	source := s.Probe.Source()
	cfg := s.Config.Get()
	modified, err := s.Probe.ModifiedCatalogForSource(source, &cfg, s.GatewayPort())
	if err != nil {
		return ""
	}
	return modified
}

// GetProviderPresets 获取详细的服务商全元数据模板（含协议、基地址与标签）
func (s *Service) GetProviderPresets() []model.ProviderPresetTemplate {
	return model.AllProviderPresets
}

// SelectGoogleCredentialsFile 打开系统文件选择器选取 Google 服务账号凭据文件并校验；
// 返回路径与项目 ID、服务账号邮箱等非敏感摘要，取消选择时返回 nil。
func (s *Service) SelectGoogleCredentialsFile(title string) (*model.GoogleCredentialsFileInfo, error) {
	win := s.Window()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || len(paths) == 0 || paths[0] == "" {
		return nil, err
	}
	return s.InspectGoogleCredentialsFile(paths[0])
}

// InspectGoogleCredentialsFile 校验指定路径的服务账号凭据文件并返回非敏感摘要（不含私钥）。
func (s *Service) InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error) {
	account, err := network.LoadGoogleCredentialsFile(path)
	if err != nil {
		return nil, err
	}
	return &model.GoogleCredentialsFileInfo{
		Path:        strings.TrimSpace(path),
		ProjectID:   account.ProjectID,
		ClientEmail: account.ClientEmail,
	}, nil
}
