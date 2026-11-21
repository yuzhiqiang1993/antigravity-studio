package service

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type textSupport uint8

const (
	textUnknown textSupport = iota
	textUnsupported
	textSupported
)

func reportedTextSupport(modalities []string) textSupport {
	if len(modalities) == 0 {
		return textUnknown
	}
	if optimizeContains(modalities, "text") {
		return textSupported
	}
	return textUnsupported
}

type listedModel struct {
	input, output textSupport
}

// 只保留不可变的 ID、文本模态摘要及来源摘要，不持有原始报文或凭据，也不落盘。
type providerModelListing struct {
	source [sha256.Size]byte
	models map[string]listedModel
}

func providerListingSource(p model.Provider) ([sha256.Size]byte, bool) {
	var fileHash [sha256.Size]byte
	if p.CredentialsFile != nil && strings.TrimSpace(*p.CredentialsFile) != "" {
		// 同路径换钥也属于不同来源；无法再读取时不能沿用旧目录。
		path := strings.TrimSpace(*p.CredentialsFile)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return [sha256.Size]byte{}, false
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return [sha256.Size]byte{}, false
		}
		fileHash = sha256.Sum256(body)
	}
	// 草稿探测后可以改名、调整超时再保存；其余字段（含协议、端点、项目及鉴权）必须匹配。
	p.Name, p.Enabled = "", false
	p.ConnectTimeoutMs, p.RequestTimeoutMs, p.StreamIdleTimeoutMs, p.MaxRetries, p.RetryDelayMs = 0, 0, 0, 0, 0
	data, err := json.Marshal(struct {
		Provider model.Provider
		FileHash [sha256.Size]byte
	}{p, fileHash})
	return sha256.Sum256(data), err == nil
}

func (s *StudioService) beginProviderModelListing(p model.Provider) func(model.ProviderModelCatalogResult) {
	// 立即撤回旧清单。只有最后开始的探测能发布；慢响应不能复活已失败/过期的目录。
	pending := new(providerModelListing)
	s.catalogState.providerListings.Store(p.ID, pending)
	source, valid := providerListingSource(p)
	return func(result model.ProviderModelCatalogResult) {
		if valid && p.CredentialsFile != nil {
			// 凭据文件可能在网络请求期间被替换。
			now, ok := providerListingSource(p)
			valid = ok && now == source
		}
		if !valid || p.ID == "" || result.ErrorMessage != "" || result.StatusCode < 200 || result.StatusCode >= 300 || len(result.Models) == 0 {
			s.catalogState.providerListings.CompareAndDelete(p.ID, pending)
			return
		}
		models := make(map[string]listedModel, len(result.Models))
		for _, m := range result.Models {
			models[m.ID] = listedModel{input: reportedTextSupport(m.InputModalities), output: reportedTextSupport(m.OutputModalities)}
		}
		s.catalogState.providerListings.CompareAndSwap(p.ID, pending, &providerModelListing{source: source, models: models})
	}
}

func (s *StudioService) listedProviderModels(p model.Provider) map[string]listedModel {
	entry, ok := s.catalogState.providerListings.Load(p.ID)
	if !ok {
		return nil
	}
	listing := entry.(*providerModelListing)
	if listing.models != nil {
		if source, valid := providerListingSource(p); valid && source == listing.source {
			return listing.models
		}
	}
	return nil
}
