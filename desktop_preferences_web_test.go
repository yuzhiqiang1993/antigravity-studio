//go:build studio_webview && !mygo_nowebview

package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 只执行提取表达式，测试的 localStorage 全部在内存中构造，不加载浏览器或用户目录。
func TestDesktopPreferenceWebProjection(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("未安装 Node，跳过旧前端表达式测试")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "测试项目.code-workspace")
	encoded, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"darwin", "linux", "windows"} {
		t.Run(platform, func(t *testing.T) {
			expected := studioMainURL
			if platform == "windows" {
				expected = "http://mygo.localhost/"
			}
			script := `
const assert = require('node:assert/strict');
const mock = {
  'antigravity-accounts-view': JSON.stringify({state:{isCompactMode:true, refreshBatchCheckAvailability:true, searchQuery:'omitted'}}),
  'antigravity-activity-view': JSON.stringify({state:{density:'detailed', activityListMode:'timeline', expandedClusterKeys:{omitted:true}}}),
  'agy_studio_last_workspace_import_source': ` + string(encoded) + `,
  'studio:dismissed_announcements:v1':'["a:1"]',
  'studio:read_announcements:v2':'["a:1","b:2"]',
  'studio:auto_popup_announcements:v1':'["c:3"]',
  'studio:quiet_announcement_sidebar:v1':'1',
  'studio:theme_marks:v1':'{"alice/light":{"liked":true,"sync":{"liked":"pending"},"likePending":true}}',
  'studio.tray.activeTab':'usage',
};
let reads = 0;
const localStorage = Object.freeze({getItem(k) { assert.ok(Object.hasOwn(mock,k)); reads++; return mock[k] }});
const window = {}, location = {};
const read = () => ` + desktopPreferenceScript(platform) + `;
location.href = '` + expected + `';
assert.equal(read(), '');
window.top = window;
for (location.href of ['http://127.0.0.1:9245/', 'mygo://localhost.evil/', 'mygo://localhost/?tray=1', 'mygo://localhost/other', 'https://mygo.localhost/']) {
  assert.equal(read(), '');
}
assert.equal(reads, 0);
location.href = '` + expected + `';
const legacy = read();
assert.equal(reads, 9);
assert.deepEqual(JSON.parse(legacy).themeMarks, {'alice/light':{liked:true,saved:false}});
mock['antigravity-accounts-view'] = JSON.stringify({state:{isCompactMode:true, cardViewConfig:{density:'standard', showTierBadge:false, showDiagnostics:true, secret:'omitted'}}});
assert.deepEqual(JSON.parse(read()).views.cardViewConfig, {density:'standard', showTierBadge:false, showDiagnostics:true});
mock['studio:theme_marks:v1'] = 'x'.repeat(1048577);
mock['antigravity-activity-view'] = '{';
const partial = JSON.parse(read());
assert.deepEqual(partial.themeMarks, {});
assert.equal(partial.views.density, undefined);
assert.equal(partial.trayTab, 'usage');
process.stdout.write(legacy);`
			cmd := exec.Command(node, "-e", script)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("模拟提取失败：%v\n%s", err, out)
			}
			s, err := decodeDesktopPreferences(string(out))
			if err != nil || s.Views == nil || s.Announcements == nil || strings.Contains(string(out), "omitted") {
				t.Fatalf("非白名单字段或格式异常：%v", err)
			}
			p, card := s.Views, s.Views.CardViewConfig
			if !p.RefreshBatchCheckAvailability || p.RefreshSingleCheckAvailability || card.Density != "compact" || card.QuotaStyle != "bar" || card.ResetTime != "hidden" || card.FeatureModels != "hidden" || card.ShowRuntimeRow || !card.ShowSyncTime {
				t.Fatalf("旧版紧凑模式未正确转换：%+v", card)
			}
			if p.Density != "detailed" || p.ActivityListMode != "timeline" || p.OverviewListMode != "cluster" || p.LastWorkspaceImportSource != source || !s.Announcements.Quiet || s.TrayTab != "usage" {
				t.Fatal("视图、路径、公告或托盘偏好缺失")
			}
		})
	}
}
