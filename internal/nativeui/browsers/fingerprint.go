package browsers

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func autoNumber(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func parseNumber(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return -1
	}
	return n
}

func (f *profileForm) override() (*model.BrowserFingerprintOverride, bool) {
	vendor, renderer := browser.ResolveFingerprintGPU(f.vendor.Get(), f.gpu.Get())
	ov, err := model.NormalizeBrowserFingerprintOverride(&model.BrowserFingerprintOverride{
		WebGLVendor: vendor, WebGLRenderer: renderer, HardwareConcurrency: parseNumber(f.cores.Get()),
		DeviceMemory: parseNumber(f.memory.Get()), WindowWidth: parseNumber(f.width.Get()), WindowHeight: parseNumber(f.height.Get()),
	})
	return ov, err == nil
}

func (f *profileForm) resetFingerprint(seed string) {
	f.seed.Set(seed)
	f.cores.Set("")
	f.memory.Set("")
	f.gpu.Set("")
	f.vendor.Set("")
	f.width.Set("")
	f.height.Set("")
}

// 无绑定的新环境还没有服务分配的 ID，不用名称虚构指纹。
func (f *profileForm) fingerprintPreview() browser.AccountFingerprintProfile {
	if !f.isolated.Get() || f.Private {
		return browser.AccountFingerprintProfile{}
	}
	m := f.req.profile
	seed := browser.ResolveFingerprintSeed(f.seed.Get(), f.e.accounts[f.account.Get()].email, f.directory.Get(), m.DetectedEmail, m.ID)
	if seed == "" {
		return browser.AccountFingerprintProfile{}
	}
	ov, valid := f.override()
	if !valid {
		return browser.AccountFingerprintProfile{}
	}
	return browser.ApplyFingerprintOverride(browser.DeriveAccountFingerprint(seed), ov)
}

func (f *profileForm) fingerprintSummary(fp browser.AccountFingerprintProfile) string {
	if !f.isolated.Get() {
		return f.T("browserFormFingerprintOffHint")
	}
	if _, valid := f.override(); !valid {
		return f.T("browserFormFingerprintViewport") + "  640–3840 × 480–2160"
	}
	label := f.T("browserFingerprintModeIsolated")
	if fp.FingerprintID != "" {
		label = join(f.visible(browser.FormatFingerprintSummary(fp), label), fmt.Sprintf("%d×%d", fp.WindowWidth, fp.WindowHeight))
	}
	return join(label, f.localeSummary())
}

func (f *profileForm) fingerprintSettings() {
	open := ui.NewSignal(true)
	preview := ui.NewMemo(f.fingerprintPreview)
	summary := ui.NewMemo(func() string { return f.fingerprintSummary(preview.Get()) })
	ui.Column().Style(sectionStyle).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			label := f.T("browserFormFingerprintTitle")
			ui.ButtonBase().Label(label).Expanded(func() bool { return f.isolated.Get() && open.Get() }).
				Disabled(func() bool { return !f.isolated.Get() }).DimDisabled(false).Style(interactive, flex, s.Gap(10)).
				OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Box().Style(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.NoShrink(true),
					s.Background(s.Palette.Text.Alpha(.06)), s.TextColor(s.Palette.TextMuted), s.When(f.isolated, s.Background(statusOK.Alpha(.13)), s.TextColor(statusOK))).Children(func() { kit.Icon("fingerprint-pattern", 14) })
				ui.Column().Style(flex).Children(func() {
					ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text(label).Style(strong, s.FontSize(12), s.LineHeight(1.5))
						ui.Show(f.isolated, func() {
							kit.Icon("chevron-right", 12).Style(s.TextColor(secondary), s.When(open, s.Rotate(90)), s.When(motionAllowed, feedback))
						})
					})
					ui.Text(summary).Style(mono, s.LineHeight(1.5), s.TextColor(secondary)).Tooltip(summary)
				})
			})
			ui.Row().Style(s.Gap(4)).Children(func() {
				ui.Show(f.isolated, func() {
					tool(f.T("browserFormFingerprintRandomize"), 28, func() { kit.Icon("dices", 14) }).OnClick(func() { f.resetFingerprint("fp-" + rand.Text()[:10]) })
					tool(f.T("browserFormFingerprintResetAuto"), 28, func() { kit.Icon("rotate-ccw", 13) }).OnClick(func() { f.resetFingerprint("") })
				})
				f.fingerprintMode(open)
			})
		})
		ui.Show(func() bool { return f.isolated.Get() && open.Get() }, func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				separator()
				columns(8, s.Tracks(s.Fr(1), s.Fixed(138), s.Fixed(138)), func() {
					f.gpuField(preview)
					f.numberField("browserFormFingerprintCores", f.cores, preview, []string{"", "8", "10", "12", "14", "16"}, "C")
					f.numberField("browserFormFingerprintMemory", f.memory, preview, []string{"", "8", "16", "32"}, "G")
				})
				pair(func() {
					ui.Text(f.T("browserFormFingerprintViewport")).Style(caption, s.FontSize(10.5))
					ui.Row().Style(s.Gap(6)).Children(func() {
						f.input(f.width, "browserFormFingerprintViewport", "").Placeholder(func() string { return cmp.Or(autoNumber(preview.Get().WindowWidth), "1280") }).Style(flex)
						ui.Text("×").Style(caption)
						f.input(f.height, "browserFormFingerprintViewport", "").Placeholder(func() string { return cmp.Or(autoNumber(preview.Get().WindowHeight), "800") }).Style(flex)
					})
				}, func() { f.field(f.seed, "browserFormFingerprintSeed", "browserFormFingerprintSeedPlaceholder") })
			})
		})
	})
}

func (f *profileForm) fingerprintMode(open *ui.Signal[bool]) {
	mode := ui.NewSignal(0)
	ui.Watch(f.isolated.Get, func(isolated, _ bool) {
		if isolated {
			mode.Set(1)
		} else {
			mode.Set(0)
		}
	})
	labels := []string{f.T("browserFingerprintModeNative"), f.T("browserFingerprintModeIsolated")}
	bar := kit.Segmented(mode, labels...)
	compactSegments(bar, labels, 32)
	bar.Label(f.T("browserFieldFingerprintMode")).OnChange(func() {
		f.isolated.Set(mode.Peek() == 1)
		open.Set(true)
	})
}

func (f *profileForm) gpuField(preview *ui.Memo[browser.AccountFingerprintProfile]) {
	presets := []string{"RTX 3060", "RTX 3070", "RTX 4060", "RTX 4070", "Intel Iris Xe"}
	if runtime.GOOS == "darwin" {
		presets = []string{"Apple M1", "Apple M1 Pro", "Apple M2", "Apple M2 Pro", "Apple M3", "Apple M3 Pro", "Apple M4"}
	}
	values := []string{""}
	labels := map[string]string{"": f.T("browserFormFingerprintAuto")}
	for _, name := range presets {
		_, renderer := browser.ResolveFingerprintGPU("", name)
		values = append(values, renderer)
		labels[renderer] = name
	}
	if value := f.gpu.Peek(); labels[value] == "" {
		values = append(values, value)
		labels[value] = f.visible(value, f.T("browserCustomBadge"))
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(f.T("browserFormFingerprintGPU")).Style(caption, s.FontSize(10.5))
		kit.DialogSelect(f.gpu, values, func(value string) string {
			if value == "" {
				return fmt.Sprintf("%s (%s)", f.T("browserFormFingerprintAuto"), cmp.Or(preview.Get().WebGLShortName, "-"))
			}
			return labels[value]
		}).Style(fieldStyle, s.Width(s.Fill), s.Font("monospace")).Label(f.T("browserFormFingerprintGPU")).OnChange(func() {
			f.vendor.Set("")
		})
	})
}

func (f *profileForm) numberField(key string, value *ui.Signal[string], preview *ui.Memo[browser.AccountFingerprintProfile], options []string, unit string) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(f.T(key)).Style(caption, s.FontSize(10.5))
		kit.DialogSelect(value, options, func(n string) string {
			if n == "" {
				actual := preview.Get().HardwareConcurrency
				if value == f.memory {
					actual = preview.Get().DeviceMemory
				}
				return fmt.Sprintf("%s (%s%s)", f.T("browserFormFingerprintAuto"), cmp.Or(autoNumber(int(actual)), "-"), unit)
			}
			return n + unit
		}).Style(fieldStyle, s.Width(s.Fill), s.PaddingX(8), s.Font("monospace")).Label(f.T(key))
	})
}
