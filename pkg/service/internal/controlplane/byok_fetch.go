package controlplane

import (
	"errors"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// FetchBYOKModels 仅刷新已保存服务商的运行时目录，外部控制面不返回原始报文或授权信息。
func FetchBYOKModels(s *Service, providerID string) ([]model.DiscoveredModelInfo, error) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return nil, errors.New("请指定服务商 ID")
	}
	for _, provider := range s.GetConfig().Providers {
		if provider.ID != providerID {
			continue
		}
		result := s.FetchProviderModels(provider)
		if result.ErrorMessage != "" || result.StatusCode < 200 || result.StatusCode >= 300 {
			return nil, errors.New("未能拉取上游模型目录，请核对地址和授权")
		}
		if result.Models == nil {
			return []model.DiscoveredModelInfo{}, nil
		}
		return result.Models, nil
	}
	return nil, errors.New("未找到指定的服务商")
}
