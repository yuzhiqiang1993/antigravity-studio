package kit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// BrowserOptions 保存浏览器启动目标下拉框的有序键、展示文案与映射目标。
type BrowserOptions struct {
	Keys    []string
	Labels  map[string]string
	Targets map[string]model.BrowserLaunchTarget
	Bound   bool
}

// BrowserOptions 将浏览器环境快照转为可直接绑定 DialogSelect 的候选项；
// accountID 非空时自动匹配该账号的当前绑定，private 为 true 时隐藏具体环境与浏览器名。
func (p *Page) BrowserOptions(env model.BrowserEnvironmentSnapshot, accountID, accountEmail string, binding, private bool) *BrowserOptions {
	o := &BrowserOptions{
		Keys:    []string{""},
		Labels:  map[string]string{"": p.T("browserFollowGlobal")},
		Targets: map[string]model.BrowserLaunchTarget{},
	}
	var bound model.BrowserLaunchTarget
	if accountID != "" {
		bound, o.Bound = env.AccountBindings[accountID]
		if o.Bound {
			o.Labels[""] = p.T("browserQuickLinksFollowAccount", "email", p.Mask(accountEmail))
		}
	}
	add := func(label string, target model.BrowserLaunchTarget) {
		k := strconv.Itoa(len(o.Keys))
		o.Keys = append(o.Keys, k)
		o.Labels[k] = label
		o.Targets[k] = target
		if o.Bound && bound == target && !bound.NeedsConfirmation {
			o.Labels[""] = p.T("browserQuickLinksFollowAccount", "email", label)
		}
	}
	if binding {
		if o.Bound {
			add(p.T("browserFollowGlobal"), model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault})
		}
	} else {
		add(p.T("browserSystemDefault"), model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault})
	}
	name := func(kind, raw, email string, index int) string {
		if !private {
			return strings.Join(strings.Fields(raw), " ")
		}
		label := fmt.Sprintf("%s #%d", p.T(kind), index+1)
		if model.IsValidAccountEmail(email) {
			label += " · " + MaskEmail(strings.TrimSpace(email))
		}
		return label
	}
	for i, prof := range env.ManagedProfiles {
		if !prof.BrowserAvailable || prof.NeedsBrowser {
			continue
		}
		add(name("browserTabManaged", prof.BrowserName+" · "+prof.Name, prof.DetectedEmail, i),
			model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: prof.ID})
	}
	for i, prof := range env.SystemProfiles {
		add(name("browserTabSystem", prof.BrowserName+" · "+prof.DisplayName, prof.DetectedEmail, i),
			model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: prof.BrowserID, ProfileDirectory: prof.ProfileDirectory})
	}
	for i, b := range env.Browsers {
		if !b.Available {
			continue
		}
		mode := model.BrowserTargetSystemProfile
		if b.IsCustom {
			mode = model.BrowserTargetCustomBrowser
		}
		label := b.Name + " · " + p.T("browserTargetDefaultProfileHint")
		add(name("browserDialogTitle", label, "", i), model.BrowserLaunchTarget{Mode: mode, BrowserID: b.ID})
	}
	return o
}
