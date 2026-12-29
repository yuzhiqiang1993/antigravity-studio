package pool

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// selectorRegistry 按注册顺序保存策略实现；同策略再次注册时原位替换。
type selectorRegistry struct {
	ordered    []AccountSelector
	byStrategy map[model.AccountSelectionStrategy]AccountSelector
	fallback   model.AccountSelectionStrategy
}

func newSelectorRegistry(fallback model.AccountSelectionStrategy, selectors ...AccountSelector) *selectorRegistry {
	r := &selectorRegistry{
		byStrategy: make(map[model.AccountSelectionStrategy]AccountSelector, len(selectors)),
		fallback:   fallback,
	}
	for _, selector := range selectors {
		r.Register(selector)
	}
	return r
}

func (r *selectorRegistry) Register(selector AccountSelector) {
	if r == nil || selector == nil || selector.Strategy() == "" {
		return
	}
	strategy := selector.Strategy()
	if _, exists := r.byStrategy[strategy]; exists {
		for i, registered := range r.ordered {
			if registered.Strategy() == strategy {
				r.ordered[i] = selector
				break
			}
		}
	} else {
		r.ordered = append(r.ordered, selector)
	}
	r.byStrategy[strategy] = selector
}

func (r *selectorRegistry) Get(strategy model.AccountSelectionStrategy) AccountSelector {
	if r == nil {
		return nil
	}
	if selector := r.byStrategy[strategy]; selector != nil {
		return selector
	}
	return r.byStrategy[r.fallback]
}

func (r *selectorRegistry) ClearAll() {
	if r == nil {
		return
	}
	for _, selector := range r.ordered {
		if state, ok := selector.(selectorStateCleaner); ok {
			state.Clear()
		}
	}
}

func (r *selectorRegistry) ClearExcept(active model.AccountSelectionStrategy, keepExtras ...model.AccountSelectionStrategy) {
	if r == nil {
		return
	}
	keep := map[model.AccountSelectionStrategy]bool{active: true}
	if active == model.StrategyRoundRobin {
		keep[model.StrategyStickySession] = true
	}
	for _, extra := range keepExtras {
		if extra == "" {
			continue
		}
		keep[extra] = true
		if extra == model.StrategyRoundRobin {
			keep[model.StrategyStickySession] = true
		}
	}
	for _, selector := range r.ordered {
		// RR uses sticky bindings for parent/subagent affinity even though its main requests rotate.
		if keep[selector.Strategy()] {
			continue
		}
		if state, ok := selector.(selectorStateCleaner); ok {
			state.Clear()
		}
	}
}

func (r *selectorRegistry) FindServingAccount(preferred model.AccountSelectionStrategy, hostID string, families ...string) string {
	if r == nil || hostID == "" {
		return ""
	}
	lookup := func(selector AccountSelector) string {
		state, ok := selector.(selectorServingLookup)
		if !ok {
			return ""
		}
		seenFamilies := make(map[string]bool, len(families))
		for _, family := range families {
			if family == "" || seenFamilies[family] {
				continue
			}
			seenFamilies[family] = true
			if accountID := state.GetServingAccount(hostID, family); accountID != "" {
				return accountID
			}
		}
		return ""
	}

	preferredSelector := r.byStrategy[preferred]
	if preferredSelector != nil {
		if accountID := lookup(preferredSelector); accountID != "" {
			return accountID
		}
	}
	for _, selector := range r.ordered {
		if selector.Strategy() == preferred {
			continue
		}
		if accountID := lookup(selector); accountID != "" {
			return accountID
		}
	}
	return ""
}

// 可选能力由需要状态的策略自行实现；无状态新策略只需实现 AccountSelector。
type selectorStateCleaner interface {
	Clear()
}

type selectorThresholdsSetter interface {
	SetQuotaThresholds(model.QuotaThresholds)
}

type selectorServingLookup interface {
	GetServingAccount(hostID, family string) string
}

type selectorServingEditor interface {
	GetServingMap() map[string]string
	SetServingAccount(hostID, family, servingID string)
}

type selectorServingReporter interface {
	GetHostServingAccounts() map[string]string
	GetAllServingAccountIDs() []string
	GetActiveRelayAssignments() []model.RelayServingAssignment
}

type selectorSessionBindings interface {
	GetBoundAccount(sessionID, family string) (string, bool)
	CurrentBindings() map[string]string
	InvalidateAccount(accountID string)
}
