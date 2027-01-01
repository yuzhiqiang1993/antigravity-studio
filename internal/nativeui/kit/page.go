// Package kit 管理一个已挂载原生视图的任务、通知、交互反馈与共享样式。
package kit

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Page 的 UI 状态仅在主线程读写。Lang 和 Private 随视图挂载固定，避免后台持有响应式对象。
type Page struct {
	Destination
	Prefs               *store.DesktopPreferences
	SavePreferences     func()
	preferencesRevision *ui.Signal[int]
	Sidebar             *ui.Signal[[]string]
	BeforeLeave         func(func())
	// 只在同一路由切换隐私时交接本地快照。订阅、任务和控件仍由新页面独立持有。
	RebindPrivacy  func(*Page)
	MainScroll     *ui.ScrollState
	PrivacyScale   *ui.Animated
	ContentWidth   func() float32
	Jump           func(string, Destination)
	RequestClose   func()
	QuotaEntry     func(*Page, *model.QuotaValueEstimateReport, int, string) string
	Svc            *service.StudioService
	Lang           string
	Private        bool
	Ctx            context.Context
	Navigate       func(string)
	Network        *ui.Signal[*model.CurrentNetworkStatus]
	Fullscreen     *ui.Signal[bool]
	NetworkVisible *ui.Signal[bool]
	NetworkView    func(*Page)
	Spotlight      *ui.Signal[SpotlightMark]

	window  *ui.Context
	bus     *service.EventBus
	busy    *ui.Set[string]
	reads   map[string]*readTask
	confirm *ui.Signal[*confirmation]
}

// Destination 只携带本次跨页跳转的初始筛选条件，不持久化。
type Destination struct {
	PasswordAccountID                 string
	ComposerSetting                   string
	BrowserTab                        bool
	QuotaValue, DataSettings          bool
	QuotaFamily, QuotaTier, SessionID string
}

// BodySize 在新容器首帧尚无测量结果时，沿用外层工作区宽度，避免闪过单列布局。
func (p *Page) BodySize(el ui.Element) ui.Reader[ui.Size] {
	size := el.Size()
	if p.ContentWidth == nil {
		return size
	}
	return ui.NewMemo(func() ui.Size {
		v := size.Get()
		if v.Width == 0 {
			v.Width = p.ContentWidth()
		}
		return v
	})
}

func (p *Page) OpenQuotaValue(family, tier string) {
	p.Jump("usage", Destination{QuotaValue: true, QuotaFamily: family, QuotaTier: tier})
}

func (p *Page) OpenSession(id string) {
	p.Jump("sessions", Destination{SessionID: id})
}

type confirmation struct {
	title, detail, dangerLabel string
	run                        func()
}
type readTask struct {
	work func() error
	done func(error)
	next *readTask
}

func NewPage(svc *service.StudioService, bus *service.EventBus, lang string, private bool, navigate func(string)) *Page {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	p := &Page{
		Svc: svc, Lang: model.NormalizeStudioLanguage(lang), Private: private, Ctx: ctx, Navigate: navigate,
		Prefs: new(store.DefaultDesktopPreferences()), SavePreferences: func() {}, preferencesRevision: ui.NewSignal(0),
		Sidebar: ui.NewSignalFunc(store.DefaultSidebar(), slices.Equal[[]string]),
		bus:     bus, window: ui.Current(), busy: ui.NewSet[string](), reads: make(map[string]*readTask),
		confirm: ui.NewSignal[*confirmation](nil), Spotlight: ui.NewSignal(SpotlightMark{}),
	}
	p.Jump = func(id string, _ Destination) {
		if navigate != nil {
			navigate(id)
		}
	}
	p.mountConfirmation()
	return p
}

func (p *Page) T(key string, pairs ...string) string { return locale.Text(p.Lang, key, pairs...) }

func (p *Page) BrowserChoices() (model.BrowserEnvironmentSnapshot, error) {
	return service.DesktopBrowserEnvironment(p.Svc, p.Ctx, false)
}

func (p *Page) BrowserSetupPrompt() model.LocalControlPromptTemplate {
	return service.DesktopBrowserPrompt(p.Lang)
}

func (p *Page) ControlPrompt(id string) model.LocalControlPromptTemplate {
	return service.DesktopControlPrompt(p.Lang, id)
}

// CopyText 统一向系统剪贴板写入文本并处理页面卸载取消、失败提示与成功通知。
func (p *Page) CopyText(text, successKey string, done ...func()) {
	WriteClipboardThen(ui.Current(), text, func(err error) {
		if p.Ctx.Err() != nil {
			return
		}
		if err != nil {
			p.Error(errors.New(p.T("commonCopyFailed")))
			return
		}
		if successKey != "" {
			p.Toast(p.T(successKey))
		}
		for _, fn := range done {
			if fn != nil {
				fn()
			}
		}
	})
}

// CopyControlPrompt 复制指定场景的通用 AI 配置提示词（不含本机路径或账号隐私数据）。
func (p *Page) CopyControlPrompt(id string) {
	tpl := p.ControlPrompt(id)
	if strings.TrimSpace(tpl.Prompt) == "" {
		p.Error(errors.New(p.T("commonCopyEmpty")))
		return
	}
	p.CopyText(tpl.Prompt, "welcomeAiPromptCopied")
}

// AIAssistButton 渲染轻量「AI 帮我配」图标按钮，点击复制对应场景的通用配置提示词。
func (p *Page) AIAssistButton(id string) ui.Element {
	tpl := p.ControlPrompt(id)
	label := p.T("browserAiAssistBtn")
	if tpl.Title != "" {
		label += " · " + tpl.Title
	}
	return IconButton("sparkles", label, func() { p.CopyControlPrompt(id) })
}

// UsageStats 与托盘共用原生请求入口，视图离开时可独立于整个服务取消。
func (p *Page) UsageStats(ctx context.Context, period string, custom *model.CustomDateRange, filters *model.UsageFilter, mode model.UsageRefresh) (*model.UsageStats, error) {
	return service.DesktopUsageStats(p.Svc, ctx, period, custom, filters, mode)
}

func (p *Page) BrowserDetails(ctx context.Context) (model.BrowserEnvironmentSnapshot, error) {
	return service.DesktopBrowserEnvironment(p.Svc, ctx, true)
}

// 非 JSON、截断体或日志自由文本中发现疑似凭据时，隐藏整段，避免泄露剩余片段。
func SafeMessage(raw string) string {
	return redact.SafeMessage(raw)
}

// SafeError 当 err 包含疑似凭据时返回仅含 marker 的脱敏错误。
func SafeError(err error, marker string) error {
	return redact.SafeError(err, marker)
}

// ContainsCredential 判断文本是否包含疑似凭据、密钥、鉴权头或带用户信息的 URL。
func ContainsCredential(raw string) bool { return redact.ContainsCredential(raw) }

// IsSecretFieldName 判断 JSON/Header 字段名是否属于敏感凭据字段。
func IsSecretFieldName(name string) bool { return redact.IsSecretFieldName(name) }

// RedactTextWithMarker 将自由文本中的疑似凭据片段替换为指定标记。
func RedactTextWithMarker(raw, marker string) string { return redact.TextWithMarker(raw, marker) }

// PublicEndpoint 剥离 URL 中的用户信息、查询串和锚点，仅保留合法 scheme 的公开部分。
func PublicEndpoint(raw string, keepPath bool, allowedSchemes ...string) string {
	return redact.PublicEndpoint(raw, keepPath, allowedSchemes...)
}

// SanitizeInlineURLs 剥离文本中内嵌 URL 的敏感部分并替换剩余疑似凭据片段。
func SanitizeInlineURLs(raw, marker string) string { return redact.SanitizeInlineURLs(raw, marker) }

var email = regexp.MustCompile("(?i)[a-z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-z0-9-]+(?:\\.[a-z0-9-]+)*")

func (p *Page) Mask(text string) string {
	if !p.Private {
		return text
	}
	return MaskEmails(text)
}

func MaskEmails(text string) string {
	return email.ReplaceAllStringFunc(text, MaskEmail)
}

// MaskEmail 保留域名和可区分同前缀账号的尾号。短用户名至少隐藏一个字符。
func MaskEmail(addr string) string {
	if addr == "" {
		return ""
	}
	user, domain, _ := strings.Cut(addr, "@")
	if user == "" || domain == "" || strings.ContainsAny(domain, "@ \t\n\r") {
		return "***"
	}
	if strings.Contains(user, "***") {
		return addr
	}
	name := []rune(user)
	n := len(name)
	head, tail := min(2, n/2), min(2, (n-1)/2)
	if n >= 10 {
		head, tail = 4, 3
	} else if n >= 7 {
		head, tail = 3, 2
	}
	return string(name[:head]) + "***" + string(name[n-tail:]) + "@" + domain
}

// Post 在窗口和页面均有效时才执行回调。任务完成与卸载并发时需在主线程再次检查。
func (p *Page) Post(fn func()) {
	if p.Ctx.Err() != nil {
		return
	}
	p.window.Post(func() {
		if p.Ctx.Err() == nil {
			fn()
		}
	})
}

// Load 对同一查询至多保留一次在途读取和最后一次待执行读取。
func (p *Page) Load(key string, work func() error, done func(error)) {
	if p.Ctx.Err() != nil {
		return
	}
	task := &readTask{work: work, done: done}
	if running := p.reads[key]; running != nil {
		running.next = task
		return
	}
	p.reads[key] = task
	if !service.RunDesktopTask(p.Svc, p.Ctx, func() {
		err := work()
		p.Post(func() {
			delete(p.reads, key)
			if next := task.next; next != nil {
				p.Load(key, next.work, next.done)
				return
			}
			if done != nil {
				done(err)
			} else if err != nil {
				p.Error(err)
			}
		})
	}) {
		delete(p.reads, key)
	}
}

func (p *Page) Busy(key string) bool { return p.busy.Has(key) }

// Do 同键写操作防重入，失败保留用户当前输入。
func (p *Page) Do(key string, work func() error, done func()) {
	if p.Ctx.Err() != nil || p.busy.PeekHas(key) {
		return
	}
	p.busy.Add(key)
	if !service.RunDesktopTask(p.Svc, p.Ctx, func() {
		err := work()
		p.Post(func() {
			p.busy.Delete(key)
			if err != nil {
				p.Error(err)
				return
			}
			if done != nil {
				done()
			}
		})
	}) {
		p.busy.Delete(key)
	}
}

func (p *Page) Toast(text string) {
	if text != "" && p.Ctx.Err() == nil {
		p.window.Toast(p.Mask(SafeMessage(text)))
	}
}

func (p *Page) Error(err error) {
	if err == nil || errors.Is(err, context.Canceled) || p.Ctx.Err() != nil {
		return
	}
	msg := SafeMessage(err.Error())
	if p.Private {
		msg = ""
	}
	p.window.AddToast(ui.Toast{Title: p.T("commonError"), Description: msg, Type: "error"})
}

func (p *Page) Confirm(title, detail string, action func()) {
	p.confirm.Set(&confirmation{title: p.Mask(title), detail: p.Mask(detail), run: action})
}

// ConfirmDanger 让删除、清空和批量停用的按钮明确写出操作，初始焦点仍在取消。
func (p *Page) ConfirmDanger(title, detail, label string, action func()) {
	p.confirm.Set(&confirmation{title: p.Mask(title), detail: p.Mask(detail), dangerLabel: p.Mask(label), run: action})
}

// ConfirmDiscard 只有明确选择放弃更改才会执行后续动作。
func (p *Page) ConfirmDiscard(detail string, action func()) {
	p.ConfirmDanger(p.T("providerDiscardConfirmTitle"), detail, p.T("commonDiscardChanges"), action)
}

// Child 给局部视图单独的取消和异步任务作用域。
func (p *Page) Child() *Page {
	child := NewPage(p.Svc, p.bus, p.Lang, p.Private, p.Navigate)
	child.Jump = p.Jump
	child.SharePreferences(p)
	child.ContentWidth = p.ContentWidth
	child.Network, child.NetworkVisible, child.Fullscreen = p.Network, p.NetworkVisible, p.Fullscreen
	child.Spotlight = p.Spotlight
	return child
}

// 两个列表分别记住按会话或时间流水展示模式。
func (p *Page) SaveListMode(timeline, overview bool) {
	mode := "cluster"
	if timeline {
		mode = "timeline"
	}
	if overview {
		p.Prefs.OverviewListMode = mode
	} else {
		p.Prefs.ActivityListMode = mode
	}
	p.SavePreferences()
}
