package browsers

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type editRequest struct {
	profile              model.ManagedBrowserProfileView
	accountID, browserID string
}

type profileForm struct {
	*screen
	e                                               *environment
	req                                             *editRequest
	kernels                                         []string
	originalAccount                                 string
	name, kernel, account, directory, note, args    *ui.Signal[string]
	mode, protocol, host, port                      *ui.Signal[string]
	tzMode, timezone, language                      *ui.Signal[string]
	isolated                                        *ui.Signal[bool]
	manualFlag                                      *ui.Signal[bool]
	seed, gpu, vendor, cores, memory, width, height *ui.Signal[string]
}

func (b *screen) form(req *editRequest) *profileForm {
	e, m := b.data.Peek(), req.profile
	var ids []string
	for _, k := range e.Browsers {
		if !k.Available || !k.SupportsProfiles {
			continue
		}
		if m.NeedsBrowser && m.BrowserEngine != "" && m.BrowserEngine != k.Engine {
			continue
		}
		ids = append(ids, k.ID)
	}
	kernel, name, id := m.BrowserID, m.Name, ""
	if len(m.BoundAccountIDs) == 1 {
		id = m.BoundAccountIDs[0]
	}
	if m.NeedsBrowser {
		kernel = ""
	}
	if m.ID == "" {
		kernel = req.browserID
		if kernel == "" && len(ids) != 0 {
			kernel = ids[0]
		}
		if req.accountID != "" {
			name, _, _ = strings.Cut(e.accounts[req.accountID].email, "@")
		}
	}
	cp := model.BrowserCustomProxy{Host: model.LoopbackIPv4, Port: model.DefaultOutboundProxyPort, Protocol: model.OutboundProxyProtocolHTTP}
	if m.CustomProxy != nil {
		cp = *m.CustomProxy
	}
	var ov model.BrowserFingerprintOverride
	if m.FingerprintOverride != nil {
		ov = *m.FingerprintOverride
	}
	f := &profileForm{
		screen: b, e: e, req: req, kernels: ids, originalAccount: id,
		name: ui.NewSignal(name), kernel: ui.NewSignal(kernel), account: ui.NewSignal(cmp.Or(req.accountID, id)),
		directory: ui.NewSignal(m.DirectoryPath), note: ui.NewSignal(m.Note), args: ui.NewSignal(m.ExtraArgs),
		mode: ui.NewSignal(model.NormalizeBrowserProxyMode(m.ProxyMode)), protocol: ui.NewSignal(cp.Protocol),
		host: ui.NewSignal(cp.Host), port: ui.NewSignal(strconv.Itoa(cp.Port)),
		tzMode: ui.NewSignal(model.NormalizeBrowserTimezoneMode(m.TimezoneMode)), timezone: ui.NewSignal(m.Timezone), language: ui.NewSignal(m.Language),
		isolated: ui.NewSignal(model.NormalizeBrowserFingerprintMode(m.FingerprintMode) != model.BrowserFingerprintModeOff),
		seed:     ui.NewSignal(m.FingerprintSeed), gpu: ui.NewSignal(ov.WebGLRenderer), vendor: ui.NewSignal(ov.WebGLVendor),
		cores:  ui.NewSignal(autoNumber(ov.HardwareConcurrency)),
		memory: ui.NewSignal(autoNumber(ov.DeviceMemory)), width: ui.NewSignal(autoNumber(ov.WindowWidth)), height: ui.NewSignal(autoNumber(ov.WindowHeight)),
	}
	return f
}

func (f *profileForm) gecko() bool {
	if i, ok := f.e.kernels[f.kernel.Get()]; ok {
		return f.e.Browsers[i].Engine == model.BrowserEngineGecko
	}
	return f.req.profile.BrowserEngine == model.BrowserEngineGecko
}

func (b *screen) profileEditor(req *editRequest) {
	f := b.form(req)
	creating := req.profile.ID == ""
	title := b.T("browserEditManagedTitle")
	if creating {
		title = b.T("browserCreateManagedTitle")
	}
	cancel := func() { b.editor.Set(nil) }
	issue := ui.NewMemo(func() string { _, msg := f.payload(); return msg })
	blocked := func() bool { return b.busy() || issue.Get() != "" }
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 10),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.42))).Children(func() {
			tool(b.T("browserFormBack"), 28, func() { kit.Icon("arrow-left", 15) }).Style(s.Radius(7)).Disabled(b.busy).OnClick(cancel)
			ui.Text(title).Style(strong, s.FontSize(15))
			if !creating && req.profile.Name != "" {
				ui.Text("·").Style(subtle)
				ui.Text(b.managedName(f.e, req.profile)).Style(subtle, flex, s.FontSize(12.5)).TruncateMiddle().TooltipTruncated()
			}
			if req.profile.IsRunning {
				badge(b.T("browserRunningBadge"), statusOK)
			}
		})
		if len(f.kernels) == 0 && (creating || req.profile.NeedsBrowser) {
			text := b.T("browserNoSupportedBrowsers")
			if req.profile.NeedsBrowser {
				text = b.T("browserRelinkMissing")
			}
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Padding(16, 0), s.Gap(12)).Children(func() {
				warningRow(text)
				ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.End)).Children(func() {
					action(b.T("commonCancel"), outlined, nil).OnClick(cancel)
					action(b.T("browserKernelAddBtn"), primary, func() { kit.Icon("plus", 13) }).OnClick(func() { cancel(); b.switchTab(kernelTab) })
				})
			})
			return
		}
		ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Center), s.Padding(14, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(780), s.Gap(12)).Children(func() {
				ui.Column().Style(sectionStyle, s.Padding(16), s.Gap(12)).Children(func() { f.identity() })
				ui.Show(func() bool { return !f.gecko() }, f.fingerprintSettings)
				f.advancedDrawer()
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.PaddingTop(10),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(780), s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					if strings.TrimSpace(f.name.Get()) == "" {
						return ""
					}
					return issue.Get()
				}).Style(warning, flex, s.FontSize(11.5), s.MaxLines(2))
				action(b.T("commonCancel"), outlined, nil).Disabled(b.busy).OnClick(cancel)
				if creating {
					b.submitAction("browserActionCreate", neutral, nil).Disabled(blocked).OnClick(func() { f.submit(false) })
					b.submitAction("browserActionCreateAndOpen", primary, func() { kit.Icon("external-link", 13) }).Disabled(blocked).OnClick(func() { f.submit(true) })
				} else {
					b.submitAction("browserActionSave", primary, nil).Disabled(blocked).OnClick(func() { f.submit(false) })
				}
			})
		})
	})
}

func warningRow(text string) {
	ui.Row().Style(s.Gap(6), s.Padding(6, 10), s.Background(s.LightDark(s.Hex("#fbf0d9"), s.Hex("#331c08")).Alpha(.42)), s.Radius(8), s.TextColor(statusWarning)).Children(func() {
		kit.Icon("triangle-alert", 12)
		ui.Text(text).Style(flex, s.FontSize(11), s.LineHeight(1.45))
	})
}

func pair(left, right func()) {
	columns(8, s.Repeat(2, s.Fr(1)), func() {
		ui.Column().Style(s.Gap(4)).Children(left)
		ui.Column().Style(s.Gap(4)).Children(right)
	})
}

func (f *profileForm) identity() {
	m := f.req.profile
	columns(10, s.Repeat(2, s.Fr(1)), func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(f.T("browserFieldName")).Style(caption)
			f.input(f.name, "browserFieldName", "browserFieldNamePlaceholder").Style(s.Width(s.Fill), s.Height(36), s.FontSize(12)).Focus()
		})
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(f.T("browserFieldBrowser")).Style(caption)
			locked := m.ID != "" && !m.NeedsBrowser
			btn := ui.ButtonBase().Label(f.T("browserFieldBrowser")).Disabled(locked).Style(interactive, outlined, fieldStyle, s.Height(36), s.PaddingX(12), s.Gap(8), s.Disabled(s.Opacity(.8)))
			if locked {
				btn.Tooltip(f.T("browserFieldBrowserLockedTooltip"))
			}
			btn.Children(func() {
				ui.Dynamic(func() {
					id := f.kernel.Get()
					name := f.kernelName(f.e, id)
					if id == "" {
						name = f.T("browserRelinkBadge")
					}
					engine := m.BrowserEngine
					if i, ok := f.e.kernels[id]; ok {
						engine = f.e.Browsers[i].Engine
					}
					f.brand(id, engine, 14, false)
					ui.Text(name).Style(flex, s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium)).TruncateMiddle().TooltipTruncated()
				})
				if locked {
					kit.Icon("lock", 12)
				} else {
					kit.Icon("chevron-down", 13)
				}
			}).PopoverMenuButton(func(menu *ui.Menu) {
				kit.StyleMenu(menu)
				for _, id := range f.kernels {
					menuAction(menu, f.kernelName(f.e, id), func() { f.brand(id, f.e.Browsers[f.e.kernels[id]].Engine, 14, false) }).Radio(f.kernel.Peek() == id).OnClick(func() { f.kernel.Set(id) })
				}
			}, kit.MenuOptions(240, 260, false))
		})
	})
	if m.NeedsBrowser {
		ui.Show(func() bool { return f.kernel.Get() == "" }, func() { warningRow(f.T("browserRelinkHint")) })
	}
	if len(m.BoundAccountIDs) > 1 {
		// 多账号共用的环境只能逐个修改绑定，不能整组覆盖。
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(f.boundNames(f.e, m.BoundAccountIDs)).Style(strong, flex).TooltipTruncated()
			action(f.T("browserActionBindAccount"), outlined, nil).Style(xs).OnClick(func() { f.editor.Set(nil); f.switchTab(accountTab) })
		})
		f.proxySettings()
		return
	}
	columns(10, s.Repeat(2, s.Fr(1)), func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(f.T("browserFieldBindAccount")).Style(caption)
			kit.DialogSelect(f.account, append([]string{""}, f.e.ids...), func(id string) string { return f.accountName(f.e, id) }).
				Style(fieldStyle, s.Height(36), s.FontSize(12), s.Width(s.Fill)).Disabled(f.req.accountID != "").Label(f.T("browserFieldBindAccount")).OnChange(func() {
				if m.ID == "" && strings.TrimSpace(f.name.Peek()) == "" {
					name, _, _ := strings.Cut(f.e.accounts[f.account.Peek()].email, "@")
					f.name.Set(name)
				}
			})
		})
		f.proxyFieldControl()
	})
	f.proxyManualRow()
}

func (f *profileForm) advancedDrawer() {
	open := ui.NewSignal(false)
	ui.Column().Style(sectionStyle, s.Padding(10, 14), s.Gap(8), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.24) })).Children(func() {
		label := f.T("browserFormAdvancedToggle")
		ui.ButtonBase().Label(label).Expanded(open).Style(interactive, s.Gap(6), s.TextColor(s.Palette.TextMuted)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			chevron(open)
			ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Text(func() string {
				dir := f.visible(f.directory.Get(), "")
				if dir != "" {
					dir = shortPath(dir)
				}
				return cmp.Or(join(dir, f.localeSummary()), f.T("browserFormAdvancedSummary"))
			}).Style(mono, flex, s.TextAlign(s.End))
		})
		ui.Show(open, f.advanced)
	})
}

func (f *profileForm) advanced() {
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			if f.req.profile.ID == "" {
				ui.Text(f.T("browserFieldExternalDir")).Style(caption)
				ui.Row().Style(s.Gap(6)).Children(func() {
					f.input(f.directory, "browserFieldExternalDir", "browserFormDirAutoHint").Style(flex)
					action(f.T("browserPickDirectory"), outlined, func() { kit.Icon("folder-open", 13) }).Disabled(f.busy).OnClick(func() {
						f.pickPath(false, f.T("browserFieldExternalDir"), func(path string) {
							f.directory.Set(path)
							if strings.TrimSpace(f.name.Peek()) == "" {
								f.name.Set(filepath.Base(path))
							}
						})
					})
				})
			} else {
				path := f.directory.Peek()
				ui.Text(f.T("browserAccountSpecDirectory")).Style(caption)
				ui.Row().Style(s.Gap(8), s.Radius(8), s.Padding(6, 10), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
					text := f.visible(path, "•••")
					ui.Text(shortPath(text)).Style(mono, flex, s.FontSize(11)).TruncateMiddle().Tooltip(text)
					action(f.T("browserFormRevealFolder"), textAction, func() { kit.Icon("folder-open", 12) }).Style(xs).Disabled(path == "").OnClick(func() { f.reveal(path) })
				})
			}
		})
		ui.Show(func() bool { return !f.gecko() }, f.regionSettings)
		columns(8, s.Repeat(2, s.Fr(1)), func() {
			ui.Show(func() bool { return !f.gecko() }, func() { f.field(f.language, "browserFieldLanguage", "browserFieldLanguagePlaceholder") })
			f.field(f.note, "browserFieldNote", "browserFieldNotePlaceholder")
		})
		f.field(f.args, "browserFieldExtraArgs", "browserFieldExtraArgsPlaceholder")
	})
}

func (f *profileForm) payload() (model.CreateManagedBrowserProfileRequest, string) {
	r := model.CreateManagedBrowserProfileRequest{
		Name: strings.TrimSpace(f.name.Get()), BrowserID: f.kernel.Get(), BindAccountID: f.account.Get(),
		Note: strings.TrimSpace(f.note.Get()), DirectoryPath: strings.TrimSpace(f.directory.Get()), ExtraArgs: strings.TrimSpace(f.args.Get()),
		ProxyMode: f.mode.Get(), TimezoneMode: f.tzMode.Get(), Timezone: strings.TrimSpace(f.timezone.Get()), Language: strings.TrimSpace(f.language.Get()),
		FingerprintMode: model.BrowserFingerprintModeOff, FingerprintSeed: strings.TrimSpace(f.seed.Get()),
	}
	if r.BrowserID == "" {
		return r, f.T("browserRelinkHint")
	}
	if r.Name == "" {
		return r, f.T("browserFieldNamePlaceholder")
	}
	if f.req.profile.ID == "" && r.DirectoryPath != "" && !filepath.IsAbs(r.DirectoryPath) {
		return r, f.T("browserPickDirectory")
	}
	if _, err := model.ParseHostLaunchArgs(r.ExtraArgs); err != nil {
		return r, f.T("browserFieldExtraArgsPlaceholder")
	}
	if f.gecko() {
		if f.req.profile.ID == "" {
			r.ProxyMode, r.TimezoneMode = model.BrowserProxyModeSystem, model.BrowserTimezoneModeSystem
			r.Timezone, r.Language, r.FingerprintSeed = "", "", ""
		} else {
			m := f.req.profile
			r.TimezoneMode, r.Timezone, r.Language = m.TimezoneMode, m.Timezone, m.Language
			r.FingerprintMode, r.FingerprintSeed, r.FingerprintOverride = m.FingerprintMode, m.FingerprintSeed, m.FingerprintOverride
			r.CustomProxy = m.CustomProxy
		}
		return r, ""
	}
	if r.ProxyMode == model.BrowserProxyModeCustom {
		cp, msg := f.customProxy()
		if msg != "" {
			return r, msg
		}
		r.CustomProxy = cp
	}
	if r.TimezoneMode == model.BrowserTimezoneModeCustom {
		if _, err := model.ValidateBrowserTimezone(r.Timezone); err != nil {
			return r, f.T("browserFieldTimezonePlaceholder")
		}
	}
	if _, err := model.ValidateBrowserLanguage(r.Language); err != nil {
		return r, f.T("browserFieldLanguagePlaceholder")
	}
	_, seedErr := model.ValidateBrowserFingerprintSeed(r.FingerprintSeed)
	var valid bool
	r.FingerprintOverride, valid = f.override()
	if !f.isolated.Get() {
		if seedErr != nil || !valid {
			r.FingerprintSeed, r.FingerprintOverride = f.req.profile.FingerprintSeed, f.req.profile.FingerprintOverride
		}
		return r, ""
	}
	r.FingerprintMode = model.BrowserFingerprintModeIsolated
	if seedErr != nil {
		return r, f.T("browserFormFingerprintSeed") + " ≤ 128 B"
	}
	if !valid {
		return r, f.T("browserFormFingerprintViewport") + "  640–3840 × 480–2160"
	}
	return r, ""
}

func (f *profileForm) updateRequest(r model.CreateManagedBrowserProfileRequest) model.UpdateManagedBrowserProfileRequest {
	m := f.req.profile
	update := model.UpdateManagedBrowserProfileRequest{
		ID: m.ID, Name: r.Name, ProxyMode: r.ProxyMode, CustomProxy: r.CustomProxy, TimezoneMode: r.TimezoneMode,
		Timezone: r.Timezone, Language: r.Language, FingerprintMode: r.FingerprintMode, FingerprintSeed: r.FingerprintSeed,
		FingerprintOverride: r.FingerprintOverride, Note: r.Note, ExtraArgs: r.ExtraArgs,
	}
	if m.NeedsBrowser {
		update.BrowserID = r.BrowserID
	}
	if len(m.BoundAccountIDs) <= 1 && r.BindAccountID != f.originalAccount {
		update.UpdateBinding, update.BindAccountID = true, r.BindAccountID
	}
	return update
}

func (f *profileForm) submit(open bool) {
	r, issue := f.payload()
	if issue != "" {
		f.Toast(issue)
		return
	}
	old, next := f.originalAccount, r.BindAccountID
	apply := func() { f.persist(r, open) }
	if next != old && (old != "" || f.e.binding(next).Mode != model.BrowserTargetSystemDefault) {
		detail := f.accountName(f.e, old) + " → " + f.accountName(f.e, next)
		if next != "" {
			detail += "\n" + f.targetName(f.e, f.e.binding(next)) + " → " + f.visible(r.Name, f.T("browserManagedBadge"))
		}
		f.Confirm(f.T("browserAccountActionSaveBind"), detail, apply)
		return
	}
	apply()
}

// 再次核对已收到的配置变更，尤其是编辑时新增的共用账号，避免提交旧草稿清掉新绑定。
func (f *profileForm) stale(id string) bool {
	latest := f.data.Peek()
	if id != "" && id != f.originalAccount {
		if _, ok := latest.accounts[id]; !ok || latest.binding(id) != f.e.binding(id) {
			return true
		}
	}
	m := f.req.profile
	if m.ID == "" {
		return latest.ProfilesRootDir != f.e.ProfilesRootDir
	}
	i, ok := latest.profiles[m.ID]
	if !ok {
		return true
	}
	current := latest.ManagedProfiles[i]
	return current.UpdatedAt != m.UpdatedAt || current.DirectoryPath != m.DirectoryPath ||
		(id != f.originalAccount && !slices.Equal(current.BoundAccountIDs, m.BoundAccountIDs))
}

func (f *profileForm) persist(r model.CreateManagedBrowserProfileRequest, open bool) {
	if f.stale(r.BindAccountID) {
		f.Toast(f.T("accountsRelayConfigStale"))
		return
	}
	svc := f.Svc
	creating := f.req.profile.ID == ""
	update := f.updateRequest(r)
	var result model.ManagedBrowserProfile
	f.Do(writeKey, func() error {
		var err error
		if creating {
			result, err = svc.CreateManagedBrowserProfile(r)
		} else {
			result, err = svc.UpdateManagedBrowserProfile(update)
		}
		return err
	}, func() {
		if f.editor.Peek() == f.req {
			f.editor.Set(nil)
		}
		message := "browserToastUpdated"
		if creating {
			message = "browserToastCreated"
			f.tab.Set(managedTab)
			f.query.Set("")
		}
		f.Toast(f.T(message, "name", f.visible(result.Name, f.T("browserManagedBadge"))))
		if creating && open {
			t := managedTarget(result.ID)
			f.launch(r.BindAccountID, &t, "")
		}
		f.refresh()
	})
}
