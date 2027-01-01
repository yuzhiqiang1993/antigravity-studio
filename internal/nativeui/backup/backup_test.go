package backup

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestTargetSecretsStayWithService(t *testing.T) {
	_, nas := selectedPreset(model.SyncBackendWebDAV, "nas")
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendWebDAV, Preset: nas.id, Endpoint: "https://dav.example.invalid/path", Username: "owner", Scope: model.DefaultSyncScopeConfig()}
	status := model.SyncTargetStatus{Configured: true, HasPassphrase: true, HasSecret: true, Config: cfg}
	f := newTargetForm(status, nas)
	r := f.request(status, "NAS")
	if !r.KeepExistingSecret || !r.KeepExistingPassphrase || r.Config.WebDAVCompatibility == nil || !*r.Config.WebDAVCompatibility || !r.TestConnection {
		t.Fatal("保存原配置应保留凭据和 NAS 默认兼容模式")
	}
	f.endpoint.Set("https://elsewhere.example.invalid/path")
	if f.request(status, "NAS").KeepExistingSecret {
		t.Fatal("切换 WebDAV 主机后不应复用密钥")
	}
	f.changePass.Set(true)
	f.pass.Set("new-pass")
	r = f.request(status, "NAS")
	if !r.ChangePassphrase || r.Passphrase != "new-pass" || r.KeepExistingPassphrase {
		t.Fatal("改密请求不正确")
	}
	f.encrypted.Set(false)
	r = f.request(status, "NAS")
	if r.Config.EncryptionMode != model.SyncEncryptionNone || r.KeepExistingPassphrase || r.Passphrase != "" || r.ChangePassphrase {
		t.Fatal("明文模式不可携带同步口令或改密标志")
	}
	msg := cleanError(errors.New("Get https://dav.example.invalid/?access_token=private new-pass HTTP 403: remote-body"), "new-pass")
	if strings.Contains(msg, "private") || strings.Contains(msg, "new-pass") || strings.Contains(msg, "remote-body") || !strings.Contains(msg, "403") {
		t.Fatal("错误详情未脱敏或丢失 HTTP 状态")
	}
}

func TestEditedStorageIdentityClearsDraftSecret(t *testing.T) {
	_, dav := selectedPreset(model.SyncBackendWebDAV, "nas")
	f := newTargetForm(model.SyncTargetStatus{}, dav)
	tt := ui.NewTester(func() {
		w := newWorkspace(kit.NewPage(nil, nil, model.LanguageChinese, false, nil))
		ui.Column().Style(s.Width(s.Fill)).Children(func() { w.backendFields(f, model.SyncTargetStatus{}) })
	}, 650, 650)
	defer tt.Close()
	tt.Frame()
	for _, key := range []string{"backupFieldEndpointWebDAV", "backupFieldWebDAVUser"} {
		f.secret.Set("draft")
		tt.Frame()
		f.inputs[key].Focus()
		tt.Type("x")
		tt.Frame()
		if f.secret.Peek() != "" {
			t.Fatal("修改同步服务或用户后仍携带原密码", key)
		}
	}
}

func TestRestoreScopeAndBrowserDiff(t *testing.T) {
	f := newRestoreForm(true)
	result := &model.EncryptedBackupInspectResult{FilePath: "selected.agysync", HasAccounts: true, HasBYOK: true, AccountsTombstoned: 1, BrowserCount: 1}
	f.scope.accounts.Set(true)
	f.scope.byok.Set(true)
	if r := f.request(result); r.ApplyTombstones || r.IncludeAccountProxy || r.IncludeAccountBrowser || r.UseVaultPassphrase {
		t.Fatal("恢复额外项目必须显式勾选，明文包不传口令")
	}
	f.deletions.Set(true)
	f.scope.browser.Set(true)
	f.scope.proxy.Set(true)
	result.Encrypted = true
	if r := f.request(result); !r.ApplyTombstones || !r.IncludeAccountProxy || !r.IncludeAccountBrowser || !r.UseVaultPassphrase {
		t.Fatal("未使用用户选定的恢复范围")
	}
	f.scope.accounts.Set(false)
	if r := f.request(result); r.ImportAccounts || !r.ImportBYOK || r.ApplyTombstones || r.IncludeAccountProxy || r.IncludeAccountBrowser {
		t.Fatal("单独恢复 BYOK 不应更改账号")
	}
	f.reset()
	if f.deletions.Peek() || f.scope.proxy.Peek() || f.scope.browser.Peek() {
		t.Fatal("重新预览不应沿用删除或覆盖选择")
	}
	rows := diffRows(nil, []model.SyncAccountDiffItem{
		{Action: model.SyncActionUpToDate, BrowserAction: model.SyncActionDeleteLocal},
		{Action: model.SyncActionUpToDate, BrowserAction: model.SyncActionConflict},
		{Action: model.SyncActionUpToDate},
	})
	changed := filterRows(rows, "", 1)
	if len(changed) != 2 || changed[0].action != model.SyncActionConflict || changed[1].action != model.SyncActionUpdateLocal {
		t.Fatal("浏览器冲突应排在前面，解绑应显示为更新账号")
	}
}

// 使用无窗口测试器，只挂载控件，不连接本机服务、不调用系统选择器。
func mountControls(t *testing.T, lang string, private bool, data *assets) (*workspace, *ui.Tester) {
	t.Helper()
	var w *workspace
	tt := ui.NewTester(func() {
		page := kit.NewPage(nil, nil, lang, private, nil)
		w = newWorkspace(page)
		w.data.Set(data)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.FontSize(13)).Children(w.render)
	}, 1080, 700)
	t.Cleanup(tt.Close)
	return w, tt
}

// Windows 原生窗口控制区固定在窗口坐标，应用缩放不能再次放大或缩小它。
func TestSyncButtonClearsWindowControls(t *testing.T) {
	full := ui.NewSignal(false)
	var w *workspace
	tt := ui.NewTester(func() {
		kit.BindWindowsCaption(full)
		w = newWorkspace(kit.NewPage(nil, nil, model.LanguageChinese, false, nil))
		w.data = ui.NewSignal(&assets{status: model.SyncTargetStatus{Configured: true}})
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 24, 0, 252)).Children(func() {
			w.Header("backupPageTitle", w.subtitle, w.primaryActions)
		})
	}, 1384, 811)
	defer tt.Close()
	check := func(right, zoom float32) {
		t.Helper()
		r, ok := tt.Find(w.T("backupStartSync"))
		gap := 1384 - r.X - r.W - right
		if !ok || r.W <= 0 || r.H <= 0 || gap < 24*zoom-1 || gap > 24*zoom+1 {
			t.Fatalf("窗口按钮宽 %g，缩放 %g，开始同步 %v，间距 %g", right, zoom, r, gap)
		}
	}
	check(138, 1) // 首帧标题栏数据尚未到达。
	for _, zoom := range []float32{.75, 1.25, 1.5, 2} {
		tt.SetZoom(zoom)
		check(138, zoom)
		tt.SetTitleBar(ui.TitleBar{Right: 156, Height: 36, Bottom: 36})
		check(156, zoom)
		full.Set(true)
		tt.Frame()
		check(0, zoom)
		tt.SetTitleBar(ui.TitleBar{})
		full.Set(false)
		tt.Frame()
		check(138, zoom)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式错误 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestConflictChoicesAreIndependent(t *testing.T) {
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, DisplayName: "private-target", Scope: model.SyncScopeConfig{Accounts: true, BYOK: true, IncludeAccountBrowser: true}}
	data := &assets{status: model.SyncTargetStatus{Configured: true, Config: cfg, LocalAccountCount: 1, LastSyncAt: 1, LastSyncMachine: "private-machine"}, accounts: []accountRow{{email: "example@example.invalid", note: "private-note", tags: "private-tag"}}}
	w, tt := mountControls(t, model.LanguageChinese, true, data)
	if !tt.HasText(w.Mask(data.accounts[0].email)) {
		t.Fatal("账号明细没有渲染掩码邮箱")
	}
	for _, n := range tt.AccessAll() {
		if text := n.Name + n.Value + n.Description; strings.Contains(text, "private-") || strings.Contains(text, "example@example.invalid") {
			t.Fatal("隐私模式泄露本机明细")
		}
	}
	p := &service.DesktopSyncPreview{SyncPreviewResult: model.SyncPreviewResult{Encrypted: true, Scope: cfg.Scope, BrowserConflicts: 1, BYOK: model.SyncBYOKPreview{Conflict: true}, HasChanges: true}}
	w.plan.Set(&p.SyncPreviewResult)
	w.review.Set(p)
	tt.Frame()
	assertDisabled := func(want bool) {
		t.Helper()
		n, ok := tt.AccessByRole(ui.RoleButton, w.T("backupConfirmSubmit"))
		if !ok || n.Offscreen || n.Disabled != want {
			t.Fatalf("同步按钮预期 disabled=%t，实际 disabled=%t，可见=%t", want, n.Disabled, ok && !n.Offscreen)
		}
	}
	assertDisabled(true)
	if err := tt.Click(w.T("backupBrowserUseLocal")); err != nil {
		t.Fatal(err)
	}
	assertDisabled(true)
	if err := tt.Click(w.T("backupConfirmConflictUseRemote")); err != nil {
		t.Fatal(err)
	}
	assertDisabled(false)
	w.invalidate()
	tt.Frame()
	if tt.HasText(w.T("backupConfirmTitle")) {
		t.Fatal("预览失效后仍可确认")
	}
	if err := tt.Click(w.T("backupTabByok") + "  0 · 0"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(w.T("backupByokRowRoutes")) || !tt.HasText(w.T("backupByokNoProviders")) {
		t.Fatal("切换 BYOK 明细未生效")
	}
}

func TestTargetFieldsAndPlainExportConfirmation(t *testing.T) {
	w, tt := mountControls(t, model.LanguageEnglish, false, &assets{status: model.SyncTargetStatus{Config: model.SyncTargetConfig{Scope: model.DefaultSyncScopeConfig()}}})
	if err := tt.Click(w.T("backupBackendS3")); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"backupFieldAccessKey", "backupFieldSecretKey", "backupFieldPassphrase"} {
		n, ok := tt.AccessByRole(ui.RoleTextField, w.T(key))
		if !ok || !n.Password {
			t.Fatalf("%s 未使用密码输入框", key)
		}
	}
	if err := tt.Click(w.T("backupTestBtn")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(w.T("backupFieldEndpointS3") + " · " + w.T("commonNotSet")) {
		t.Fatal("预设地址未填写时应在本地提示对应字段")
	}
	if err := tt.Click(w.T("backupBackendWebDAV")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(w.T("backupWebDAVCompatibility")) {
		t.Fatal("切换同步介质没有更新表单")
	}
	if err := tt.Click(w.T("backupPresetLabel")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(w.T("backupPresetNas")); err != nil {
		t.Fatal(err)
	}
	if n, ok := tt.AccessByRole(ui.RoleCheckBox, w.T("backupWebDAVCompatibility")); !ok || !n.Checked {
		t.Fatal("NAS 预设未启用兼容模式")
	}
	if err := tt.Click(w.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	w.exporting.Set(true)
	tt.Frame()
	if err := tt.Click(w.T("backupExportEnableEncryption")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(w.T("backupExportSubmit")); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, w.T("commonConfirm")); !ok {
		t.Fatal("未弹出明文导出二次确认")
	}
	if err := tt.Click(w.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(w.T("backupExportPlainWarning")) {
		t.Fatal("取消确认后应保留导出草稿")
	}
	if issues := tt.Untracked(); len(issues) > 0 {
		t.Errorf("未跟踪的读取 %v", issues)
	}
}

func TestNewFileDropsPreviewAndTombstones(t *testing.T) {
	w, tt := mountControls(t, model.LanguageChinese, false, &assets{})
	f := newRestoreForm(false)
	f.path.Set("first.agysync")
	f.scope.accounts.Set(true)
	f.preview.Set(&service.DesktopBackupPreview{EncryptedBackupInspectResult: model.EncryptedBackupInspectResult{FilePath: f.path.Peek(), HasAccounts: true, AccountsTombstoned: 1, Accounts: []model.SyncAccountDiffItem{{Email: "sample@example.invalid", Action: model.SyncActionDeleteLocal}}}})
	w.importing.Set(f)
	tt.Frame()
	if !tt.HasText(w.T("backupActionSkipped")) {
		t.Fatal("未勾选删除时，预览应显示跳过")
	}
	if err := tt.Click(w.T("backupImportApplyTombstones") + " · 1"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(w.T("backupActionDeleteLocal")) {
		t.Fatal("勾选删除后未更新删除预览")
	}
	if err := tt.Click(w.T("backupImportSubmit")); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, w.T("commonConfirm")); !ok {
		t.Fatal("未要求确认恢复")
	}
	if err := tt.Click(w.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus(w.T("backupImportFilePlaceholder")); err != nil {
		t.Fatal(err)
	}
	tt.Type("2")
	if f.preview.Peek() != nil || f.deletions.Peek() || tt.HasText(w.T("backupImportSubmit")) {
		t.Fatal("修改备份路径后仍沿用上一份备份的恢复计划")
	}
}

func TestUnavailableStoreStillOffersOfflineActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p *kit.Page
		tt := ui.NewTester(func() {
			p = kit.NewPage(&service.StudioService{}, nil, model.LanguageEnglish, true, nil)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() { View(p) })
		}, 1080, 700)
		defer tt.Close()
		synctest.Wait()
		tt.Frame()
		if !tt.HasText(p.T("backupLoadFailed", "error", p.T("commonError"))) {
			t.Fatal("未展示本机读取失败状态")
		}
		if err := tt.Click(p.T("backupOfflineImport")); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(p.T("backupImportTitle")) {
			t.Fatal("未进入离线恢复")
		}
	})
}

func TestDialogActionsRemainVisible(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			w, tt := mountControls(t, lang, false, &assets{status: model.SyncTargetStatus{Config: model.SyncTargetConfig{Scope: model.DefaultSyncScopeConfig()}}})
			check := func(key string) {
				t.Helper()
				n, ok := tt.AccessByRole(ui.RoleButton, w.T(key))
				if !ok || n.Offscreen || n.Bounds.H < 24 || n.Bounds.W+1 < n.UnclippedBounds.W {
					t.Errorf("%s 不完整，边界 %v / %v", key, n.Bounds, n.UnclippedBounds)
				}
			}
			w.target.Set(model.SyncBackendGitHub)
			tt.Frame()
			check("backupTestBtn")
			check("backupSaveAndTestBtn")
			w.target.Set("")
			w.exporting.Set(true)
			tt.Frame()
			check("backupExportSubmit")
			w.exporting.Set(false)
			w.importing.Set(newRestoreForm(false))
			tt.Frame()
			check("backupImportInspectBtn")
			check("backupImportPickFile")
		})
	}
}

func TestTargetDraftValidationAndRecovery(t *testing.T) {
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, Preset: "syncthing", LocalPath: "/samples/storage", Scope: model.DefaultSyncScopeConfig()}
	w, tt := mountControls(t, model.LanguageChinese, false, &assets{status: model.SyncTargetStatus{Config: cfg, Configured: true, HasPassphrase: true}})
	tt.SetReduceMotion(true)
	tt.Resize(540, 520)
	w.target.Set(cfg.Backend)
	tt.Frame()
	checkSave := func(disabled bool) {
		t.Helper()
		n, ok := tt.AccessByRole(ui.RoleButton, w.T("backupSaveAndTestBtn"))
		if !ok || n.Offscreen || n.Disabled != disabled {
			t.Fatalf("保存按钮异常 %+v", n)
		}
	}
	click := func(key string) {
		t.Helper()
		if err := tt.Click(w.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	checkSave(true)
	click("backupFieldLocalPath")
	tt.Type("new")
	checkSave(false)
	click("backupBackendS3")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(w.T("commonDiscardChanges")) {
		t.Fatal("其他预设的草稿未受保护")
	}
	click("commonCancel")
	checkSave(true)
	click("backupTestBtn")
	if !tt.Focused(w.T("backupFieldEndpointS3")) {
		t.Fatal("测试失败未定位第一个问题字段")
	}
	click("backupBackendLocal")
	checkSave(false)
	if input, ok := tt.AccessByRole(ui.RoleTextField, w.T("backupFieldLocalPath")); !ok || !strings.Contains(input.Value, "new") {
		t.Fatal("切换存储丢失草稿")
	}
	next := *w.data.Peek()
	next.status.Config.LocalPath = "/samples/updated"
	w.data.Set(&next)
	tt.Frame()
	checkSave(true)
	click("commonReload")
	click("commonDiscardChanges")
	tt.Frame()
	if input, ok := tt.AccessByRole(ui.RoleTextField, w.T("backupFieldLocalPath")); !ok || input.Value != next.status.Config.LocalPath {
		t.Fatalf("重载未显示外部更新 %+v", input)
	}
}
