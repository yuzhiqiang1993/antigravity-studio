package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestDesktopPreferencesUpgrade(t *testing.T) {
	dir := t.TempDir()
	if err := ImportDesktopPreferences(dir); err != nil {
		t.Fatal(err)
	}
	want := DefaultDesktopPreferences()
	if p, err := LoadDesktopPreferences(dir); err != nil || !reflect.DeepEqual(p, want) {
		t.Fatalf("首次使用应返回默认值：%+v %v", p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("未使用过渡版时不应创建文件")
	}
	want.ActivityListMode = "timeline"
	want.CardViewConfig.ShowRuntimeRow = false
	want.CardViewConfig.ShowWindowRequests = true
	want.CardViewConfig.ShowWindowTokens = true
	want.LastWorkspaceImportSource = filepath.Join(dir, "私有项目")
	snapshot := DesktopPreferenceSnapshot{
		Views: &want, TrayTab: "usage",
		Announcements: &DesktopAnnouncementHistory{Read: []string{"old:1", "old:1", "bad", "new:2"}, Popped: []string{"important:4"}, Quiet: true},
		ThemeMarks:    map[string]DesktopThemeMark{"alice/test": {Liked: true}, "community:pack": {Saved: true}, "../bad": {Saved: true}},
	}
	if err := SaveDesktopPreferenceSnapshot(dir, snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Announcements.Read) != 4 || len(snapshot.ThemeMarks) != 3 {
		t.Fatal("导出不应修改调用方的原始数据")
	}
	read := func(file string) string {
		t.Helper()
		path := filepath.Join(dir, file)
		info, err := os.Lstat(path)
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatalf("文件权限不正确 %s：%v", file, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := ImportDesktopPreferences(dir); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDesktopPreferences(dir); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("视图偏好不一致：%+v %v", got, err)
	}
	var h DesktopAnnouncementHistory
	if json.Unmarshal([]byte(read("announcements.v1.json")), &h) != nil || !slices.Equal(h.Read, []string{"old:1", "new:2"}) || !slices.Equal(h.Popped, []string{"important:4"}) || !h.Quiet {
		t.Fatalf("公告偏好不一致：%+v", h)
	}
	if read(".tray-tab") != "usage" || read("theme_marks.json") != `{"alice/test":{"liked":true},"community:pack":{"saved":true}}` {
		t.Fatal("主题或托盘格式不匹配")
	}
	// 原生切换偏好后，重新运行过渡版不应覆盖已存在的原生文件。
	if err := UpdateDesktopPreferences(dir, func(p *DesktopPreferences) { p.OverviewListMode = "timeline" }); err != nil {
		t.Fatal(err)
	}
	snapshot.TrayTab, snapshot.Announcements.Quiet = "dispatch", false
	snapshot.ThemeMarks["alice/test"] = DesktopThemeMark{Saved: true}
	if err := SaveDesktopPreferenceSnapshot(dir, snapshot); err != nil {
		t.Fatal(err)
	}
	if err := ImportDesktopPreferences(dir); err != nil {
		t.Fatal(err)
	}
	if read(".tray-tab") != "usage" || !strings.Contains(read("announcements.v1.json"), `"quiet":true`) || !strings.Contains(read("theme_marks.json"), `"liked":true`) || !strings.Contains(read(desktopPreferencesFile), `"overviewListMode":"timeline"`) {
		t.Fatal("迁移覆盖了已有偏好")
	}
	// 旧版带已移除 density 字段的偏好文件仍可平滑读取。
	if err := os.WriteFile(filepath.Join(dir, desktopPreferencesFile), []byte(`{"density":"detailed","activityListMode":"timeline","overviewListMode":"cluster"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDesktopPreferences(dir); err != nil || got.ActivityListMode != "timeline" || got.OverviewListMode != "cluster" {
		t.Fatalf("旧版偏好兼容读取失败：%+v %v", got, err)
	}
}

func TestDesktopPreferencesIsolation(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, update := range []func(*DesktopPreferences){
		func(p *DesktopPreferences) { p.ActivityListMode = "timeline" },
		func(p *DesktopPreferences) { p.RefreshBatchCheckAvailability = true },
		func(p *DesktopPreferences) {
			p.LastWorkspaceImportSource = "../untrusted"
			p.OverviewListMode = "unrecognized"
			p.SwitchRestartHosts = []string{"app", "cli", "app", "ide", "bad"}
		},
	} {
		wg.Go(func() {
			if err := UpdateDesktopPreferences(dir, update); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	p, err := LoadDesktopPreferences(dir)
	if err != nil || p.LastWorkspaceImportSource != "" || p.OverviewListMode != "cluster" || !p.RefreshBatchCheckAvailability || p.ActivityListMode != "timeline" || !slices.Equal(p.SwitchRestartHosts, []string{"app", "ide"}) {
		t.Fatalf("并发视图更新丢失或无效数据未过滤：%+v %v", p, err)
	}
	path := filepath.Join(dir, desktopSnapshotFile)
	for _, bad := range []string{`{"views":`, strings.Repeat("a", desktopSnapshotLimit+1)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if ImportDesktopPreferences(dir) == nil {
			t.Fatal("接受了损坏或超长的快照")
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, desktopPreferencesFile), path); err == nil {
		if ImportDesktopPreferences(dir) == nil || SaveDesktopPreferenceSnapshot(dir, DesktopPreferenceSnapshot{TrayTab: "dispatch"}) == nil {
			t.Fatal("不应读写符号链接快照")
		}
	}
}
