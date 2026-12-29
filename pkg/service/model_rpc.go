package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
)

func (s *StudioService) providers() *providers.Service {
	if s != nil && s.providersSvc != nil {
		return s.providersSvc
	}
	return s.buildProvidersService()
}

func (s *StudioService) buildProvidersService() *providers.Service {
	return &providers.Service{
		Listings: &s.listings, Accounts: s.accountStore, Config: s.configStore,
		Clients: s.clientRegistry, Probe: s.catalogProbe, Identities: s.identities, Tasks: &s.lifecycle,
		GatewayPort: s.gatewayPort, Window: s.window, UserAgent: s.officialUserAgentProvider,
		Update: s.updateConfigAndWakePoller,
		RefreshToken: func(ctx context.Context, token string) (string, error) {
			return s.accounts().RefreshToken(ctx, token)
		},
	}
}

// TestProviderModelInline 用「尚未保存」的供应商配置测试单个模型。
//
// 供「添加供应商」向导使用：此时 Provider 还没落库，无法按 ID 查找，
// 因此直接接受内联配置并复用 network.TestProviderModelWithClient 的真实探测。
func (s *StudioService) TestProviderModelInline(provider model.Provider, modelID string) *model.ModelTestResult {
	return s.providers().TestProviderModelInline(provider, modelID)
}

// FetchProviderModels 探测供应商真实模型列表（只读探测，不写入配置）。
//
// 按协议选择端点与鉴权头，
// 返回上游真实返回的模型及其元数据；失败时在结果里带回原因与原始报文。
func (s *StudioService) FetchProviderModels(provider model.Provider) model.ProviderModelCatalogResult {
	return s.providers().FetchProviderModels(provider)
}

// GetOfficialCatalog 返回解析后的官方模型目录完整快照，并附带后端权威方案 A 上下文画像。
func (s *StudioService) GetOfficialCatalog() model.OfficialCatalogSnapshot {
	return s.providers().GetOfficialCatalog()
}

// ResolveModelContextProfiles 使用后端 proxy.ResolveModelContextProfile 权威逻辑批量解析指定模型 ID 的上下文画像。
func (s *StudioService) ResolveModelContextProfiles(modelIDs []string) map[string]model.EffectiveContextProfile {
	return s.providers().ResolveModelContextProfiles(modelIDs)
}

// GetOfficialCatalogRaw 返回最近一次拉取的官方目录原始 JSON 报文（格式化后）
func (s *StudioService) GetOfficialCatalogRaw() string {
	return s.providers().GetOfficialCatalogRaw()
}

// GetOfficialCatalogModified 返回经本地注入处理后的官方目录 JSON 报文（格式化后）
//
//   - 剔除用户已禁用的官方模型；
//   - 注入官方模型压缩策略；
//   - 注入自定义虚拟模型与上游；
//   - 把官方 URL 重写为本地代理端口。
func (s *StudioService) GetOfficialCatalogModified() string {
	return s.providers().GetOfficialCatalogModified()
}

// GetProviderPresets 获取详细的服务商全元数据模板（含协议、基地址与标签）
func (s *StudioService) GetProviderPresets() []model.ProviderPresetTemplate {
	return s.providers().GetProviderPresets()
}

// SelectGoogleCredentialsFile 打开系统文件选择器选取 Google 服务账号凭据文件并校验；
// 返回路径与项目 ID、服务账号邮箱等非敏感摘要，取消选择时返回 nil。
func (s *StudioService) SelectGoogleCredentialsFile(title string) (*model.GoogleCredentialsFileInfo, error) {
	return s.providers().SelectGoogleCredentialsFile(title)
}

// InspectGoogleCredentialsFile 校验指定路径的服务账号凭据文件并返回非敏感摘要（不含私钥）。
func (s *StudioService) InspectGoogleCredentialsFile(path string) (*model.GoogleCredentialsFileInfo, error) {
	return s.providers().InspectGoogleCredentialsFile(path)
}

// TestProviderModels 并发测试指定服务商下的所有已绑定模型，包含停用绑定。
// Enabled 仅约束正式路由；连通性探测不改变绑定或路由的启停状态。
func (s *StudioService) TestProviderModels(providerID string) ([]model.ModelTestResult, error) {
	return s.providers().TestProviderModels(providerID)
}

// TestModelConnection 测试模型连通性。CheckTools 启用单个 BYOK 模型的两轮工具探测；CheckFast 核验 Fast 服务档位。
func (s *StudioService) TestModelConnection(req model.TestModelRequest) (*model.TestModelResult, error) {
	return s.providers().TestModelConnection(req)
}

// DeleteProviderConfig 从 config.v2.json 删除指定的 Provider 配置
func (s *StudioService) DeleteProviderConfig(providerID string) error {
	return s.providers().DeleteProviderConfig(providerID)
}

// SaveProviderWithBindings 保存服务商配置及其绑定的全部模型
func (s *StudioService) SaveProviderWithBindings(provider model.ProviderConfig, bindings []model.ProviderModelBinding) error {
	return s.providers().SaveProviderWithBindings(provider, bindings)
}

// SaveSingleProviderModel 仅编辑目标模型；服务商配置、兄弟模型和开关状态均以锁内的当前配置为准。
func (s *StudioService) SaveSingleProviderModel(binding model.ProviderModelBinding) error {
	return s.providers().SaveSingleProviderModel(binding)
}

var ErrProviderChanged = providers.ErrProviderChanged

// SaveProviderWithBindingsIfCurrent 为原生编辑器核对整个服务商的初始快照，保留旧 RPC 契约。
func SaveProviderWithBindingsIfCurrent(s *StudioService, p model.Provider, bindings []model.ProviderModelBinding, before *model.Provider, original []model.ProviderModelBinding) error {
	return s.providers().SaveProviderWithBindingsIfCurrent(p, bindings, &providers.ProviderSnapshot{Provider: before, Bindings: original})
}

// SaveSingleProviderModelIfCurrent 在提交时核对原生单模型编辑或 Fast 开关的基线。
func SaveSingleProviderModelIfCurrent(s *StudioService, protocol string, before, binding model.ProviderModelBinding) error {
	return s.providers().SaveSingleProviderModelIfCurrent(binding, &before, protocol)
}

// ToggleOfficialModelGroup 批量切换官方模型分组的禁用状态
func (s *StudioService) ToggleOfficialModelGroup(modelIDs []string, enable bool) error {
	return s.providers().ToggleOfficialModelGroup(modelIDs, enable)
}

// ToggleCustomModel 切换单个自定义模型的启用状态
func (s *StudioService) ToggleCustomModel(bindingID string) error {
	return s.providers().ToggleCustomModel(bindingID)
}

// DeleteSingleModel 删除单个自定义模型及其关联路由与压缩策略
func (s *StudioService) DeleteSingleModel(bindingID string) error {
	return s.providers().DeleteSingleModel(bindingID)
}

// SaveCompressionPolicy 保存策略；绑定级 nil 表示恢复默认，其它目标的 nil 表示移除指派。
func (s *StudioService) SaveCompressionPolicy(targetType string, targetID string, policy *model.ModelCompressionPolicy) error {
	return s.providers().SaveCompressionPolicy(targetType, targetID, policy)
}
