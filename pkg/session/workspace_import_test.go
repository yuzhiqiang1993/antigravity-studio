package session

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func writeTestAtomic(path string, data []byte, _ bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func setupWorkspaceImportFixture(t *testing.T) (sharedRuntimeDir, projectsDir, wsDir string) {
	t.Helper()
	root := t.TempDir()
	sharedRuntimeDir = filepath.Join(root, ".gemini", "antigravity")
	projectsDir = filepath.Join(root, ".gemini", "config", "projects")
	wsDir = filepath.Join(root, "workspaces")
	for _, d := range []string{sharedRuntimeDir, projectsDir, wsDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	return sharedRuntimeDir, projectsDir, wsDir
}

func seedSummarySessionCounts(t *testing.T, sharedRuntimeDir string, counts map[string]int) {
	t.Helper()
	dbPath := filepath.Join(sharedRuntimeDir, SummaryDBName)
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE conversation_summaries (
		conversation_id TEXT PRIMARY KEY,
		project_id TEXT,
		parent_conversation_id TEXT
	)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	idx := 0
	for pid, n := range counts {
		for i := 0; i < n; i++ {
			idx++
			if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?, ?, '')`,
				"conv-"+pid+"-"+string(rune('a'+i)), pid); err != nil {
				t.Fatalf("insert main session: %v", err)
			}
		}
		// 子代理不应计入主会话数量
		if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?, ?, 'parent-1')`,
			"sub-"+pid, pid); err != nil {
			t.Fatalf("insert subagent: %v", err)
		}
	}
}

func TestCodeWorkspaceImportScanRankingAndJSONC(t *testing.T) {
	sharedDir, projectsDir, wsDir := setupWorkspaceImportFixture(t)

	repoMain := filepath.Join(wsDir, "..", "repos", "KFC_Android")
	dirDocs := filepath.Join(wsDir, "..", "repos", "server 配置")
	dirShared := filepath.Join(wsDir, "..", "repos", "shared")
	for _, d := range []string{repoMain, dirDocs, dirShared} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repoMain, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	// JSONC 含 UTF-8 BOM、注释、尾逗号、重复目录、中文空格路径与缺失目录。
	wsContent := "\uFEFF" + `{
		// 注释测试
		"folders": [
			{ "name": "主工程", "path": "../repos/KFC_Android" },
			/* 多行注释 */
			{ "path": "../repos/server 配置" },
			{ "path": "../repos/shared" },
			{ "path": "../repos/KFC_Android" },
			{ "path": "../repos/missing-dir" },
		],
		"settings": {"url": "https://example.invalid/a//b", "text": "\"/* 原文 */\""},
	}`
	wsFile := filepath.Join(wsDir, "SUPERKFC.code-workspace")
	if err := os.WriteFile(wsFile, []byte(wsContent), 0600); err != nil {
		t.Fatalf("write workspace: %v", err)
	}

	// 首目录有历史会话的项目 A 应优先于重合目录更多的 B，Sidecar 项目不参与匹配。
	for _, project := range []workspaceProjectFixture{
		{ID: "proj-kfc-sessions", Name: "KFC_Android", Resources: fixtureResources{
			{GitFolder: map[string]string{"folderUri": localPathToFileURI(repoMain), "defaultBranch": "master"}},
		}},
		{ID: "proj-kfc-empty", Name: "kfc", Resources: fixtureResources{
			{FolderURI: localPathToFileURI(dirShared)}, {FolderURI: localPathToFileURI(dirDocs)},
		}},
		{ID: "proj-sidecar", Name: "swarm/board", Sidecar: map[string]string{"sidecarId": "swarm/board"}, Resources: fixtureResources{
			{FolderURI: localPathToFileURI(repoMain)},
		}},
	} {
		project.write(t, projectsDir)
	}
	seedSummarySessionCounts(t, sharedDir, map[string]int{"proj-kfc-sessions": 5})

	scan, err := ScanCodeWorkspaceImport(sharedDir, wsDir)
	if err != nil {
		t.Fatalf("ScanCodeWorkspaceImport: %v", err)
	}
	if !scan.IsDirectory || len(scan.Items) != 1 {
		t.Fatalf("unexpected scan result: %+v", scan)
	}
	item := scan.Items[0]
	if item.DisplayName != "SUPERKFC" || item.ValidFolderCount != 3 || len(item.MissingFolders) != 1 {
		t.Fatalf("unexpected parsed folders: valid=%d missing=%v folders=%+v", item.ValidFolderCount, item.MissingFolders, item.Folders)
	}
	if !item.Folders[0].IsGitRepo || item.Folders[1].IsGitRepo {
		t.Fatalf("unexpected git detection: %+v", item.Folders)
	}
	if item.RecommendedAction != model.WorkspaceImportActionUpdate || item.RecommendedProjectID != "proj-kfc-sessions" {
		t.Fatalf("expected session-backed project recommended first, got action=%s id=%s candidates=%+v",
			item.RecommendedAction, item.RecommendedProjectID, item.Candidates)
	}
	if len(item.Candidates) != 2 || item.Candidates[0].SessionCount != 5 || item.Candidates[1].ProjectID != "proj-kfc-empty" {
		t.Fatalf("unexpected candidate ordering (sidecar must be filtered): %+v", item.Candidates)
	}
}

func TestCodeWorkspaceImportApplyPreservesFieldsAndBacksUp(t *testing.T) {
	sharedDir, projectsDir, wsDir := setupWorkspaceImportFixture(t)
	backupBase := filepath.Join(t.TempDir(), "backups")

	repoA := filepath.Join(wsDir, "repo-a")
	dirB := filepath.Join(wsDir, "docs")
	for _, d := range []string{repoA, dirB} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repoA, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	wsFile := filepath.Join(wsDir, "D3App.code-workspace")
	wsJSON := `{"folders":[{"path":"./repo-a"},{"path":"./docs"}]}`
	if err := os.WriteFile(wsFile, []byte(wsJSON), 0600); err != nil {
		t.Fatalf("write ws: %v", err)
	}

	// 构造带权限设置、会话列表、defaultBranch 和未知云资源的原项目
	existingID := "027ac74a-75d9-4402-9cf9-26b668658a0e"
	original := workspaceProjectFixture{
		ID: existingID, Name: "D3App_store", Resources: fixtureResources{
			{GitFolder: map[string]string{"folderUri": localPathToFileURI(repoA), "defaultBranch": "release"}},
			{CloudRepo: map[string]string{"url": "https://example.invalid/repo"}},
		},
		Grants:    map[string]bool{"v2Migrated": true},
		Settings:  json.RawMessage(`{"fileAccessPolicy":"AGENT_SETTING_POLICY_ALLOW","sandboxMode":false}`),
		Extension: "keep-me",
	}
	origPath, origBytes := original.write(t, projectsDir)

	res, err := ApplyCodeWorkspaceImports(sharedDir, backupBase, []model.WorkspaceImportItemRequest{
		{
			WorkspaceFile:   wsFile,
			Action:          model.WorkspaceImportActionUpdate,
			TargetProjectID: existingID,
		},
		{
			WorkspaceFile: wsFile,
			Action:        model.WorkspaceImportActionCreate,
			ProjectName:   "D3App_New",
		},
		{
			WorkspaceFile:   wsFile,
			Action:          model.WorkspaceImportActionUpdate,
			TargetProjectID: "../escape",
		},
	}, writeTestAtomic)
	if err != nil {
		t.Fatalf("ApplyCodeWorkspaceImports: %v", err)
	}
	if res.Succeeded != 2 || res.Failed != 1 || res.BackupDir == "" {
		t.Fatalf("unexpected apply counts: %+v", res)
	}
	if res.Applied[2].Error == "" {
		t.Fatalf("expected path traversal rejection")
	}

	// 验证备份文件与原文件字节完全一致
	bakBytes, err := os.ReadFile(res.Applied[0].BackupPath)
	if err != nil || string(bakBytes) != string(origBytes) {
		t.Fatalf("backup mismatch: err=%v", err)
	}

	// 验证更新后的原项目完整保留扩展字段、权限、defaultBranch 和未知云资源
	updatedBytes, err := os.ReadFile(origPath)
	if err != nil {
		t.Fatalf("read updated project: %v", err)
	}
	var updated jsonwire.Object
	if err := json.Unmarshal(updatedBytes, &updated); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if updated.Text("customExtensionField") != "keep-me" || updated.Text("name") != "D3App_store" {
		t.Fatalf("lost preserved top-level fields: %+v", updated)
	}
	settings := updated.Object("settings")
	if settings.Text("fileAccessPolicy") != "AGENT_SETTING_POLICY_ALLOW" {
		t.Fatalf("lost settings: %+v", settings)
	}
	pr := updated.Object("projectResources").Objects("resources")
	if len(pr) != 3 {
		t.Fatalf("expected 2 local folders + 1 preserved unknown resource, got %d: %+v", len(pr), pr)
	}
	firstGit := pr[0].Object("gitFolder")
	if firstGit.Text("defaultBranch") != "release" {
		t.Fatalf("lost defaultBranch on existing gitFolder: %+v", firstGit)
	}
	if _, hasCloud := pr[2]["cloudRepo"]; !hasCloud {
		t.Fatalf("lost unknown resource entry: %+v", pr[2])
	}

	// 再次扫描应将已同步原项目识别为 ExactMatch / up_to_date
	rescan, err := ScanCodeWorkspaceImport(sharedDir, wsFile)
	if err != nil {
		t.Fatalf("rescan: %v", err)
	}
	if len(rescan.Items) != 1 || rescan.Items[0].RecommendedAction != model.WorkspaceImportActionUpToDate {
		t.Fatalf("expected up_to_date after sync, got: %+v", rescan.Items)
	}
}

func BenchmarkAppProjectSummary(b *testing.B) {
	root := b.TempDir()
	uri, _ := json.Marshal(WorkspaceFileURI(root))
	raw := []byte(`{"id":"project","name":"Example","projectResources":{"resources":[{"folderUri":` + string(uri) + `}]},"editorState":"` + strings.Repeat("x", 32<<10) + `"}`)
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for b.Loop() {
		project, ok := parseAppProjectSummary(raw, nil)
		if !ok || len(project.Folders) != 1 {
			b.Fatal("invalid project")
		}
	}
}

func TestProjectSummaryExactSidecarKey(t *testing.T) {
	uri, err := json.Marshal(WorkspaceFileURI(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		extra    string
		accepted bool
	}{
		{`"sidecar":null`, false},
		{`"s\u0069decar":{}`, false},
		{`"Sidecar":{}`, true},
		{`"metadata":{"sidecar":true}`, true},
	} {
		raw := []byte(`{"id":"project","projectResources":{"resources":[{"folderUri":` + string(uri) + `}]},` + tc.extra + `}`)
		if _, ok := parseAppProjectSummary(raw, nil); ok != tc.accepted {
			t.Fatalf("%s: got %v", tc.extra, ok)
		}
	}
}

type fixtureResources []struct {
	FolderURI string            `json:"folderUri,omitempty"`
	GitFolder map[string]string `json:"gitFolder,omitempty"`
	CloudRepo map[string]string `json:"cloudRepo,omitempty"`
}

type workspaceProjectFixture struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Resources fixtureResources  `json:"-"`
	Grants    map[string]bool   `json:"permissionGrants,omitempty"`
	Settings  json.RawMessage   `json:"settings,omitempty"`
	Extension string            `json:"customExtensionField,omitempty"`
	Sidecar   map[string]string `json:"sidecar,omitempty"`
}

func (p workspaceProjectFixture) write(t *testing.T, dir string) (string, []byte) {
	t.Helper()
	path := filepath.Join(dir, p.ID+".json")
	raw, err := json.MarshalIndent(struct {
		workspaceProjectFixture
		Resources map[string]fixtureResources `json:"projectResources"`
	}{p, map[string]fixtureResources{"resources": p.Resources}}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path, raw
}
