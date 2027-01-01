package backup

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (w *workspace) subtitle() {
	size := ui.Current().Size()
	ui.Show(func() bool { return size.Get().Width >= 640 }, func() {
		ui.Dynamic(func() {
			data := w.data.Get()
			text, encrypted := w.T("backupNotConfiguredSubtitle"), true
			if data != nil && data.status.Configured {
				cfg := data.status.Config
				encrypted = cfg.EncryptionMode != model.SyncEncryptionNone
				text = w.targetName(cfg.Backend, cfg.DisplayName) + " · " + w.encryptionLabel(encrypted)
			}
			ui.Row().Style(s.Gap(6), s.Grow(10), s.Basis(0), s.MinWidth(0), s.MaxWidth(395), s.Overflow(s.Clip)).Children(func() {
				lockIcon(encrypted, 12)
				ui.Text(text).Style(secondary, s.SingleLine(true)).Tooltip(text)
			})
		})
	})
}

func (w *workspace) primaryActions() {
	ui.Row().Style(s.Height(60), s.Align(s.Center), s.Gap(8)).Children(w.headerButtons)
}

func (w *workspace) headerButtons() {
	w.PrivacyIcon()
	w.AIAssistButton("sync")
	configured := func() bool { data := w.data.Get(); return data != nil && data.status.Configured }
	ui.Show(configured, func() {
		busyButton(w.label(syncKey, "backupStartSync", "backupSyncing"), true, syncIcon, func() bool { return w.checking.Get() || w.Busy(syncKey) }, func() { w.preview(true) }).Disabled(w.syncBlocked)
	}, func() {
		button(w.T("backupConfigureStorage"), true, func() { kit.Icon("settings-2", 14) }, func() { w.preview(true) }).Disabled(w.unavailable)
	})
}

func (w *workspace) syncBlocked() bool {
	data := w.data.Get()
	return w.blocked() || w.loading.Get() || data == nil || !data.status.Config.Scope.HasAnySelection()
}

func (w *workspace) unavailable() bool { return w.data.Get() == nil || w.blocked() }

func (w *workspace) rail() {
	// 离线备份始终可用，只有存储目标和同步范围参与滚动。
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Padding(12, 16), s.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			data := w.data.Get()
			if data != nil && data.status.Configured {
				w.connected(data.status, w.plan.Get())
			} else {
				w.targets()
			}
		})
		w.scopeControls()
	})
	ui.Column().Style(s.NoShrink(true), s.Padding(0, 16, 12)).Children(w.offline)
}

func (w *workspace) scopeControls() {
	// 本地写入回执与额度刷新只更新值，保留勾选项的键盘焦点。
	f := newScope(w.status().Config.Scope)
	syncScope := func(data *assets) {
		if data == nil {
			return
		}
		scope := data.status.Config.Scope
		f.accounts.Set(scope.Accounts)
		f.creds.Set(scope.IncludesAccountCredentials())
		f.proxy.Set(scope.IncludeAccountProxy)
		f.browser.Set(scope.IncludeAccountBrowser)
		f.passwordBook.Set(scope.PasswordBook)
		f.passwordSecrets.Set(scope.IncludesPasswordSecrets())
		f.browserProfiles.Set(scope.BrowserProfiles)
		f.byok.Set(scope.BYOK)
	}
	ui.Watch(w.data.Get, func(data, _ *assets) { syncScope(data) })
	change := func() {
		next := f.value()
		syncScope(w.data.Peek()) // 保存成功后由回读更新，失败保留上次范围。
		w.saveScope(next)
	}
	ui.Column().Style(s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.65)), s.PaddingTop(10)).Disabled(w.unavailable).DimDisabled(false).Children(func() {
		ui.Text(w.T("backupRailScopeTitle")).Style(sectionTitle)
		w.scopeModules(f, change)
		w.scopeWarning(f)
	})
}

func (w *workspace) scopeModules(f scopeFields, change func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		scopeRow(f.accounts, w.T("backupScopeAccountsTitle"), func() string {
			count := 0
			if data := w.data.Get(); data != nil {
				count = data.status.LocalAccountCount
			}
			if plan := w.plan.Get(); plan != nil && plan.Scope.Accounts {
				count = len(plan.Accounts)
			}
			return w.T("backupScopeAccountsSub", "total", strconv.Itoa(count))
		}, change)
		ui.Show(f.accounts, func() {
			ui.Column().Style(s.MarginLeft(4), s.PaddingLeft(10), s.BorderWidth(0, 0, 0, 2), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Gap(2)).Children(func() {
				scopeOption(f.creds, w.T("backupSyncCredsToggle"), w.T("backupSyncCredsTooltip"), change)
				scopeOption(f.proxy, w.T("backupSyncProxyToggle"), w.T("backupSyncProxyTooltip"), change)
				scopeOption(f.browser, w.T("backupBrowserToggle"), w.T("backupBrowserHint"), change)
			})
		})
	})
	ui.Column().Style(s.Gap(6)).Children(func() {
		scopeRow(f.passwordBook, w.T("backupScopePasswordBookTitle"), func() string {
			if data := w.data.Get(); data != nil {
				if data.status.LocalPasswordBookLocked {
					return w.T("backupScopePasswordBookLocked")
				}
				return w.T("backupScopePasswordBookSub", "total", strconv.Itoa(data.status.LocalPasswordBookCount))
			}
			return w.T("backupScopePasswordBookSub", "total", "0")
		}, change)
		ui.Show(f.passwordBook, func() {
			ui.Column().Style(s.MarginLeft(4), s.PaddingLeft(10), s.BorderWidth(0, 0, 0, 2), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Gap(2)).Children(func() {
				scopeOption(f.passwordSecrets, w.T("backupPasswordSecretsToggle"), w.T("backupPasswordSecretsTooltip"), change)
			})
		})
	})
	scopeRow(f.browserProfiles, w.T("backupScopeBrowserProfilesTitle"), func() string {
		count := 0
		if data := w.data.Get(); data != nil {
			count = data.status.LocalBrowserProfileCount
		}
		return w.T("backupScopeBrowserProfilesSub", "total", strconv.Itoa(count))
	}, change)
	scopeRow(f.byok, w.T("backupScopeByokTitle"), func() string {
		if data := w.data.Get(); data != nil {
			st := data.status
			return w.byokCount(st.LocalProviderCount, routes(st.LocalVariantCount, st.LocalBindingCount))
		}
		return w.byokCount(0, 0)
	}, change)
}

func scopeRow(value *ui.Signal[bool], title string, detail func() string, change func()) {
	kit.CheckCard(value, title).Style(s.Width(s.Fill), s.Padding(6, 10)).OnChange(change).Children(func() {
		kit.CheckMark(value.Get)
		ui.Column().Style(cell(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.LineHeight(1.5))
			ui.Text(detail).Style(secondary, s.FontSize(11.5), s.LineHeight(1.5))
		})
	})
}

func scopeOption(value *ui.Signal[bool], title, hint string, change func()) {
	ui.CheckboxBase(value).Group().Label(title).OnChange(change).Tooltip(hint).TooltipPlacement(ui.Placement{Side: ui.SideRight}).
		Style(s.Width(s.Fill), s.Gap(8), s.MinHeight(24), s.Align(s.Center), s.Cursor(s.CursorPointer)).Children(func() {
		kit.CheckMark(value.Get)
		ui.Text(title).Style(cell(1), s.FontSize(12), s.TextColor(variant))
		kit.Icon("info", 12).Style(s.TextColor(s.Palette.TextMuted))
	})
}

func (w *workspace) railHeading(key string, edit func()) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		ui.Text(w.T(key)).Style(sectionTitle, cell(1))
		// 保留原生页的手动刷新，避免占用顶栏主操作的位置。
		kit.IconButtonSized("refresh-cw", w.T("commonRefresh"), 12, w.refresh).Style(s.Width(22), s.Height(22), s.MarginY(-3), noMotion).Disabled(func() bool { return w.busy() || w.loading.Get() })
		if edit != nil {
			textButton(w.T("backupEditTarget"), edit).Disabled(w.blocked)
		}
	})
}

func (w *workspace) targets() {
	ui.Column().Style(s.Gap(8)).Children(func() {
		w.railHeading("backupRailTargetTitle", nil)
		ui.Column().Style(s.Gap(4)).Children(func() {
			for _, item := range targets {
				local := item.backend == model.SyncBackendLocal
				title, hint := w.T(item.title), w.T(item.hint)
				ui.ButtonBase().Group().Label(title).Tooltip(hint).TooltipPlacement(ui.Placement{Side: ui.SideRight}).Disabled(w.unavailable).OnClick(func() { w.target.Set(item.backend) }).Style(
					s.Width(s.Fill), s.Gap(10), s.Radius(12), s.Padding(5, 10), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Background(s.Transparent),
					s.Dynamic(func() s.Attr {
						c := kit.Colors()
						return s.Of(s.When(local, s.Background(c.Surface), s.BorderColor(c.Border.Mix(c.Primary, .34))),
							s.Hover(s.Background(c.Surface), s.BorderColor(c.Primary.Alpha(.55))), s.Pressed(s.Background(c.Container)))
					}), feedback).Children(func() {
					ui.Box().Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
						c := kit.Colors()
						return s.Of(s.Background(c.Card), s.TextColor(c.VariantText), s.When(local, s.Background(c.Container), s.TextColor(c.OnContainer)))
					})).Children(func() {
						switch item.backend {
						case model.SyncBackendLocal:
							kit.Icon("folder-sync", 15)
						case model.SyncBackendS3:
							kit.Icon("cloud", 15)
						case model.SyncBackendWebDAV:
							kit.Icon("hard-drive", 15)
						default:
							kit.Icon("git-branch", 15)
						}
					})
					ui.Column().Style(cell(1), s.Gap(0), s.LineHeight(1.5)).Children(func() {
						ui.Row().Style(s.Gap(6)).Children(func() {
							ui.Text(title).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.FontSize(13))
							if local {
								ui.Text(w.T("backupQuickConnectRecommended")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.MaxWidth(s.Percent(50)), s.SingleLine(true))
							}
						})
						ui.Text(hint).Style(secondary, s.FontSize(11.5), s.LineHeight(1.5), s.SingleLine(true))
					})
					kit.Icon("chevron-right", 14).Style(s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Accent)), s.When(kit.MotionEnabled, s.GroupHover(s.X(2))), feedback)
				})
			}
		})
	})
}

func (w *workspace) connected(st model.SyncTargetStatus, plan *model.SyncPreviewResult) {
	cfg := st.Config
	name := w.targetName(cfg.Backend, cfg.DisplayName)
	encrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	last := w.T("backupNeverSynced")
	if st.LastSyncAt > 0 {
		last = w.T("backupLastSyncAt", "time", w.timestamp(st.LastSyncAt))
		if !w.Private && st.LastSyncMachine != "" {
			last = w.T("backupLastSyncWithMachine", "time", w.timestamp(st.LastSyncAt), "machine", st.LastSyncMachine)
		}
	}
	ui.Column().Style(s.Gap(8)).Children(func() {
		w.railHeading("backupRailConnectedTitle", func() { w.target.Set(cfg.Backend) })
		ui.Column().Style(formCard, s.Background(surface), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(4), secondary, s.FontSize(11.5), s.LineHeight(1.5)).Children(func() {
				ui.Row().Style(s.Gap(6)).Children(func() {
					dot(8, success)
					ui.Text(name).Style(s.MinWidth(0), s.FontWeight(s.Semibold), s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(2), s.BreakAll(true)).TooltipTruncated()
				})
				ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
					lockIcon(encrypted, 11)
					ui.Text(w.encryptionLabel(encrypted))
					if st.LocalPendingChanges > 0 {
						ui.Text(" · "+w.T("backupPendingChangesBadge", "count", strconv.Itoa(st.LocalPendingChanges))).Style(s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold))
					}
				})
				ui.Text(last).Style(s.SingleLine(true)).Tooltip(last)
				if st.LastSyncSummary != "" {
					msg := w.Mask(st.LastSyncSummary)
					ui.Text(msg).Style(s.SingleLine(true)).Tooltip(msg)
				}
				if plan != nil {
					ui.Text(w.T("backupFooterEstimate", "size", bytesLabel(plan.EstimatedPayloadBytes))).Style(s.TextColor(kit.TitleColor), s.FontSize(11))
				}
			})
			busyButton(func() string {
				if w.checking.Get() {
					return w.T("backupCheckingDiff")
				}
				return w.T("backupCheckDiff")
			}, false, func() { kit.Icon("arrow-right-left", 14) }, w.checking.Get, func() { w.preview(false) }).Disabled(w.syncBlocked).Style(s.Width(s.Fill))
			if plan != nil {
				w.planDetails(plan)
			}
		})
	})
}

func (w *workspace) planDetails(plan *model.SyncPreviewResult) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		if !plan.HasChanges && !plan.BYOK.Conflict && plan.BrowserConflicts == 0 {
			kit.Muted(w.T("backupConfirmNoChanges"))
		} else {
			if plan.Scope.Accounts {
				kit.Muted(w.accountSummary(plan))
			}
			if plan.Scope.IncludeAccountBrowser {
				kit.Muted(w.browserSummary(plan))
			}
			if plan.Scope.PasswordBook && plan.PasswordBook.Summary != "" {
				kit.Muted(w.Mask(plan.PasswordBook.Summary))
			}
			if plan.Scope.BrowserProfiles && plan.BrowserBundle.Summary != "" {
				kit.Muted(w.Mask(plan.BrowserBundle.Summary))
			}
			if plan.Scope.BYOK && plan.BYOK.Conflict {
				kit.Muted(w.T("backupConfirmConflictTitle"))
			} else if plan.Scope.BYOK && plan.BYOK.Summary != "" {
				kit.Muted(w.Mask(plan.BYOK.Summary))
			}
		}
		w.warnings(plan.Warnings, plan.BYOK.SkippedCredentialsFiles...)
	})
}

func (w *workspace) offline() {
	ui.Column().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Padding(12, 0, 0, 0), s.Gap(8)).Children(func() {
		ui.Text(w.T("backupOfflineSectionTitle")).Style(sectionTitle)
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			fit := s.Of(s.Grow(1), s.Basis(95), s.MinWidth(0), s.Height(30), s.Padding(0, 8), s.Gap(4))
			button(w.T("backupOfflineImport"), false, func() { kit.Icon("upload", 13) }, func() { w.importing.Set(newRestoreForm(w.status().HasPassphrase)) }).Disabled(w.busy).Style(fit)
			button(w.T("backupOfflineExport"), false, func() { kit.Icon("download", 13) }, func() { w.exporting.Set(true) }).Disabled(w.busy).Style(fit)
		})
		ui.Text(w.T("backupRailSafetyNote")).Style(secondary, s.FontSize(11), s.LineHeight(1.5), s.MaxLines(2)).TooltipTruncated()
		ui.Dynamic(func() {
			if data := w.data.Get(); data != nil && data.status.LastBackupDir != "" {
				path := data.status.LastBackupDir
				ui.Row().Style(s.Gap(4), s.TextColor(kit.TitleColor)).Children(func() {
					kit.Icon("folder-open", 12)
					textButton(w.T("backupOpenRollbackDir"), func() {
						svc := w.Svc
						w.Do("backup.reveal", func() error { return svc.RevealInFileManager(path) }, nil)
					}).Style(s.FontSize(11))
				})
			}
		})
	})
}
