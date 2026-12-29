package providers

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Listings 只保留每个服务商最后启动的探测结果，不缓存原始凭据。
type Listings struct {
	entries sync.Map
}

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
	if model.ContainsTrimmedFold(modalities, "text") {
		return textSupported
	}
	return textUnsupported
}

type ListedModel struct {
	input, output textSupport
}

// 只保留不可变的 ID、文本模态摘要及来源摘要，不持有原始报文或凭据，也不落盘。
type providerModelListing struct {
	source [sha256.Size]byte
	models map[string]ListedModel
}

// 凭据可能在检查后被替换或继续写入，校验同一打开文件并限制实际散列长度。
func credentialFileDigest(path string) ([sha256.Size]byte, bool) {
	const credentialLimit = 1 << 20
	var digest [sha256.Size]byte
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > credentialLimit {
		return digest, false
	}
	file, err := os.Open(path)
	if err != nil {
		return digest, false
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
		return digest, false
	}
	hasher := sha256.New()
	n, err := io.Copy(hasher, io.LimitReader(file, credentialLimit+1))
	if err != nil || n > credentialLimit {
		return digest, false
	}
	hasher.Sum(digest[:0])
	return digest, true
}

func providerListingSource(p model.Provider) ([sha256.Size]byte, bool) {
	var fileHash [sha256.Size]byte
	if p.CredentialsFile != nil && strings.TrimSpace(*p.CredentialsFile) != "" {
		// 同路径换钥也属于不同来源；无法再读取时不能沿用旧目录。
		path := strings.TrimSpace(*p.CredentialsFile)
		var ok bool
		fileHash, ok = credentialFileDigest(path)
		if !ok {
			return [sha256.Size]byte{}, false
		}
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

func (c *Listings) beginProviderModelListing(p model.Provider) func(model.ProviderModelCatalogResult) {
	// 立即撤回旧清单。只有最后开始的探测能发布；慢响应不能复活已失败/过期的目录。
	pending := new(providerModelListing)
	c.entries.Store(p.ID, pending)
	source, valid := providerListingSource(p)
	return func(result model.ProviderModelCatalogResult) {
		if valid && p.CredentialsFile != nil {
			// 凭据文件可能在网络请求期间被替换。
			now, ok := providerListingSource(p)
			valid = ok && now == source
		}
		if !valid || p.ID == "" || result.ErrorMessage != "" || result.StatusCode < 200 || result.StatusCode >= 300 || len(result.Models) == 0 {
			// 保留空记录，避免刷新失败被误当成刚启动、尚未获取过目录。
			return
		}
		models := make(map[string]ListedModel, len(result.Models))
		for _, m := range result.Models {
			models[m.ID] = ListedModel{input: reportedTextSupport(m.InputModalities), output: reportedTextSupport(m.OutputModalities)}
		}
		c.entries.CompareAndSwap(p.ID, pending, &providerModelListing{source: source, models: models})
	}
}

// Models 只有本次运行尚未探测过该服务商时才返回 nil。
// 探测中、失败或来源变化均返回空表，禁止继续使用旧绑定。
func (c *Listings) Models(p model.Provider) map[string]ListedModel {
	entry, ok := c.entries.Load(p.ID)
	if !ok {
		return nil
	}
	listing := entry.(*providerModelListing)
	if listing.models != nil {
		if source, valid := providerListingSource(p); valid && source == listing.source {
			return listing.models
		}
	}
	return map[string]ListedModel{}
}

func (c *Listings) Clear() { c.entries.Clear() }

func (m ListedModel) RejectsText() bool {
	return m.input == textUnsupported || m.output == textUnsupported
}
func (m ListedModel) ReportsTextInput() bool  { return m.input == textSupported }
func (m ListedModel) ReportsTextOutput() bool { return m.output == textSupported }
