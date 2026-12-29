// Package experiments 提供已接入本地网关的宿主实验开关面板。
package experiments

import (
	"maps"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type item struct {
	key                           string
	flags                         []string
	inverted, restart, highImpact bool
}

type group struct {
	key   string
	items []item
}

// 与 pkg/model.HostExperimentCatalog 保持单一真源。推荐组只置顶，不自动启用。
var groups = func() []group {
	catalog := model.HostExperimentCatalog()
	out := make([]group, 0, len(catalog))
	for _, cg := range catalog {
		g := group{key: cg.I18nKey, items: make([]item, 0, len(cg.Items))}
		for _, ci := range cg.Items {
			g.items = append(g.items, item{key: ci.I18nKey, flags: ci.Flags, inverted: ci.Inverted, restart: ci.Restart, highImpact: ci.HighImpact})
		}
		out = append(out, g)
	}
	return out
}()

var allItems = func() []item {
	var items []item
	for _, g := range groups {
		items = append(items, g.items...)
	}
	return items
}()

func (i item) selected(cfg model.HostExperimentsConfig) bool {
	expected := !i.inverted
	for _, key := range i.flags {
		// 反向开关要求显式写入 false，缺失键意味着跟随宿主默认值。
		if value, ok := cfg.Overrides[key]; !ok || value != expected {
			return false
		}
	}
	return true
}

func countSelected(cfg model.HostExperimentsConfig, items []item) int {
	n := 0
	for _, i := range items {
		if i.selected(cfg) {
			n++
		}
	}
	return n
}

func (i item) matches(q, title, description string) bool {
	if q == "" || strings.Contains(strings.ToLower(title), q) || strings.Contains(strings.ToLower(description), q) {
		return true
	}
	for _, flag := range i.flags {
		if strings.Contains(flag, q) {
			return true
		}
	}
	return false
}

// 暂停期间编辑只更新保存名单，继续保持暂停。
func updated(cfg model.HostExperimentsConfig, items []item, enable bool) model.HostExperimentsConfig {
	next := maps.Clone(cfg.Overrides)
	if next == nil {
		next = make(map[string]bool)
	}
	for _, item := range items {
		for _, flag := range item.flags {
			if enable {
				next[flag] = !item.inverted
			} else {
				delete(next, flag)
			}
		}
	}
	return model.HostExperimentsConfig{Enabled: len(next) > 0 && (cfg.Enabled || len(cfg.Overrides) == 0), Overrides: next}
}
