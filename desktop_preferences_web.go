//go:build studio_webview && !mygo_nowebview

package main

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const studioMainURL = "mygo://localhost/"

type desktopPreferenceBridge struct {
	request func()
	stop    func()
}

// 仅正式版主窗口保留这条过渡路径。开发服务器、托盘窗口和原生窗口不参与。
func (a *desktopApp) bindDesktopPreferences(win *mygo.Window, opts mygo.WindowOptions) *desktopPreferenceBridge {
	noop := func() {}
	b := &desktopPreferenceBridge{request: noop, stop: noop}
	page := win.Page()
	if page == nil || opts.StateKey != "main" || opts.Title != model.AppName || mygo.IsDev() || !mygo.App.IsPackaged() || mygo.App.Name() != model.AppName {
		return b
	}
	dir := a.paths.RootDir()
	ctx, cancel := context.WithCancel(context.Background())
	background, stopBackground := context.WithCancel(ctx)
	var busy atomic.Bool
	var save sync.Mutex
	capture := func(parent context.Context) {
		if parent.Err() != nil || a.mainWindowPtr.Load() != win || page.URL() != studioMainURL {
			return
		}
		deadline, done := context.WithTimeout(parent, 250*time.Millisecond)
		defer done()
		result, err := page.EvalContext(deadline, desktopPreferenceScript(runtime.GOOS))
		text, ok := result.(string)
		if err != nil || !ok || text == "" || len(text) > 2<<20 || deadline.Err() != nil || page.URL() != studioMainURL {
			return
		}
		snapshot, err := decodeDesktopPreferences(text)
		if err != nil {
			return
		}
		save.Lock()
		defer save.Unlock()
		if deadline.Err() == nil && a.mainWindowPtr.Load() == win {
			_ = store.SaveDesktopPreferenceSnapshot(dir, snapshot)
		}
	}
	b.request = func() {
		if background.Err() != nil || !busy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer busy.Store(false)
			capture(background)
		}()
	}
	offBlur, offHide, offFocus := win.OnBlur(b.request), win.OnHide(b.request), win.OnFocus(b.request)
	offQuit := mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		// 升级交接前再读一次，旧异步回调不能回写更早的状态。系统注销不延迟退出。
		if !e.SessionEnding && background.Err() == nil {
			stopBackground()
			capture(ctx)
		}
	})
	b.stop = sync.OnceFunc(func() {
		cancel()
		offBlur()
		offHide()
		offFocus()
		offQuit()
		// 已进入原子写入的任务先完成，之后的回调看到已取消的上下文就会返回。
		save.Lock()
		save.Unlock()
	})
	win.OnClosed(b.stop)
	return b
}

func decodeDesktopPreferences(text string) (store.DesktopPreferenceSnapshot, error) {
	// JS 明确返回 views:null 表示该页没有可迁移的视图偏好。缺失字段继承原版默认值。
	defaults := store.DefaultDesktopPreferences()
	snapshot := store.DesktopPreferenceSnapshot{Views: &defaults}
	err := json.Unmarshal([]byte(text), &snapshot)
	return snapshot, err
}

// WebView2 在页面中把 MyGo 应用协议映射到 http://mygo.localhost/，Page.URL() 对外仍返回应用协议。
func desktopPreferenceScript(platform string) string {
	address := studioMainURL
	if platform == "windows" {
		address = "http://mygo.localhost/"
	}
	return strings.Replace(readDesktopPreferencesJS, "__MAIN_URL__", address, 1)
}

// 固定键逐个读取，先在页面内投影允许的字段。无关状态、主题缓存及待上传标记不跨桥。
const readDesktopPreferencesJS = `(() => {
  if (window !== window.top || location.href !== '__MAIN_URL__') return '';
  const get = (key, limit) => {
    const value = localStorage.getItem(key);
    return value !== null && value.length <= limit ? value : null;
  };
  const read = (key, limit) => {
    const value = get(key, limit);
    try { return JSON.parse(value); } catch { return null; }
  };
  const pick = (out, source, names, type) => {
    for (const k of names) if (typeof source[k] === type) out[k] = source[k];
  };
  const accounts = read('antigravity-accounts-view', 16384)?.state;
  const activity = read('antigravity-activity-view', 4096)?.state;
  const source = get('agy_studio_last_workspace_import_source', 4096);
  const views = accounts || activity || source ? {} : null;
  if (accounts) {
    pick(views, accounts, ['refreshBatchCheckAvailability', 'refreshSingleCheckAvailability'], 'boolean');
    const card = accounts.cardViewConfig;
    if (card) {
      const out = views.cardViewConfig = {};
      pick(out, card, ['density', 'quotaStyle', 'resetTime', 'featureModels', 'noteMode'], 'string');
      pick(out, card, ['showTierBadge', 'showRuntimeRow', 'showCustomTags', 'showProxy', 'showBankedReset', 'showSyncTime', 'showDiagnostics'], 'boolean');
    } else if (accounts.isCompactMode === true) {
      views.cardViewConfig = {density:'compact', quotaStyle:'bar', resetTime:'hidden', featureModels:'hidden', showRuntimeRow:false};
    }
  }
  if (activity) pick(views, activity, ['density', 'activityListMode', 'overviewListMode'], 'string');
  if (source) views.lastWorkspaceImportSource = source;
  const old = read('studio:dismissed_announcements:v1', 65536);
  const current = read('studio:read_announcements:v2', 65536);
  const shown = read('studio:auto_popup_announcements:v1', 65536);
  const quiet = get('studio:quiet_announcement_sidebar:v1', 1);
  const tokens = a => Array.isArray(a) ? a.filter(t => typeof t === 'string' && t.length <= 192).slice(-80) : [];
  const announcements = old || current || shown || quiet ? {
    read: [...tokens(old), ...tokens(current)], popped: tokens(shown), quiet: quiet === '1'
  } : null;
  const marks = read('studio:theme_marks:v1', 1048576);
  const themeMarks = Object.create(null);
  if (marks) {
    const entries = Object.entries(marks);
    for (const [id, mark] of entries.length <= 4096 ? entries : []) {
      if (id.length <= 160 && (mark?.liked === true || mark?.saved === true)) {
        themeMarks[id] = {liked: mark.liked === true, saved: mark.saved === true};
      }
    }
  }
  const trayTab = get('studio.tray.activeTab', 8);
  return JSON.stringify({views, announcements, themeMarks, trayTab});
})()`
