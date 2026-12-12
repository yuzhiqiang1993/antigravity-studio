package byok

import (
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// BuildUpstreamURL 按 Provider 协议与配置拼装真实上游请求地址。
func BuildUpstreamURL(provider model.Provider, providerModelID string, stream bool) (string, error) {
	return network.BuildProviderUpstreamURL(provider, providerModelID, stream)
}

// BuildToolProbeURL 使用相同的上游路由，按工具探测的响应模式处理 Gemini 自定义端点。
func BuildToolProbeURL(provider model.Provider, providerModelID string, stream bool) (string, error) {
	return network.BuildProviderToolProbeURL(provider, providerModelID, stream)
}

// ApplyProviderAuth 按协议写入真实鉴权头，并叠加用户自定义 headers / header_overrides。
// 应用顺序：协议鉴权 -> headers -> headerOverrides（统一委托 pkg/network.ApplyProviderHeaders）。
func ApplyProviderAuth(header http.Header, provider model.Provider) {
	network.ApplyProviderHeaders(header, provider)
}
