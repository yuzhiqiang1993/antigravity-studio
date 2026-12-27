package passwordbook

import (
	"net"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const maxProxyCandidates = 64

// 备选项只是加密条目中的地址，不触发网络探测或更改生效线路。
func normalizeCandidates(items []model.BrowserCustomProxy) ([]model.BrowserCustomProxy, error) {
	var out []model.BrowserCustomProxy
	for _, item := range items {
		if item.Protocol != model.OutboundProxyProtocolHTTP && item.Protocol != model.OutboundProxyProtocolSOCKS5 {
			return nil, ErrProfile
		}
		p, err := model.NormalizeBrowserCustomProxy(&item)
		if err != nil || len(p.Host) > 253 || strings.ContainsAny(p.Host, "#?%\x00") || strings.Contains(p.Host, ":") && net.ParseIP(p.Host) == nil {
			return nil, ErrProfile
		}
		p.Host = strings.ToLower(p.Host)
		if !slices.Contains(out, *p) {
			out = append(out, *p)
		}
		if len(out) > maxProxyCandidates {
			return nil, ErrProfile
		}
	}
	return out, nil
}

func (b *Book) ProxyCandidates(id string) ([]model.BrowserCustomProxy, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return nil, err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 {
		return nil, ErrStorage
	}
	return rows[i].Candidates, nil
}

func (b *Book) SetProxyCandidates(id string, items []model.BrowserCustomProxy) error {
	items, err := normalizeCandidates(items)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 {
		return ErrStorage
	}
	r := &rows[i]
	if slices.Equal(items, r.Candidates) {
		return nil
	}
	r.Candidates = items
	r.HasPassword = len(r.Password) > 0
	r.HasProxyCandidates = len(items) > 0
	if r.Empty() {
		return ErrPassword
	}
	return b.write(rows, b.data[:headerSize])
}
