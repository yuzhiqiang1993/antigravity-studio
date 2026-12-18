package session

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSessionHandoffCloneDBPreservesSourceAndRewritesDualUUID(t *testing.T) {
	root := t.TempDir()
	oldCID := "11111111-1111-4111-8111-111111111111"
	oldTID := "22222222-2222-4222-8222-222222222222"
	newCID := "33333333-3333-4333-8333-333333333333"
	newTID := "44444444-4444-4444-8444-444444444444"

	srcDBPath := filepath.Join(root, "src", "conversations", oldCID+".db")
	dstDBPath := filepath.Join(root, "dst", "conversations", newCID+".db")
	if err := os.MkdirAll(filepath.Dir(srcDBPath), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// 构造 WAL 模式源会话库，验证 VACUUM INTO 能安全合入 WAL 且零修改源文件
	srcDB, err := sql.Open("sqlite", srcDBPath)
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	stmts := []string{
		`PRAGMA journal_mode=WAL`,
		`CREATE TABLE trajectory_meta (trajectory_id text PRIMARY KEY, cascade_id text, trajectory_type integer, source integer)`,
		`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob)`,
		`CREATE TABLE steps (idx integer PRIMARY KEY, step_type integer DEFAULT 0, status integer DEFAULT 0, has_subtrajectory numeric DEFAULT false, metadata blob, error_details blob, permissions blob, task_details blob, render_info blob, step_payload blob, step_format integer DEFAULT 0)`,
		`CREATE TABLE gen_metadata (idx integer PRIMARY KEY, data blob, size integer DEFAULT 0)`,
	}
	for _, s := range stmts {
		if _, err := srcDB.Exec(s); err != nil {
			t.Fatalf("exec %s: %v", s, err)
		}
	}
	if _, err := srcDB.Exec(`INSERT INTO trajectory_meta VALUES (?, ?, 4, 17)`, oldTID, oldCID); err != nil {
		t.Fatalf("insert meta: %v", err)
	}
	if _, err := srcDB.Exec(`INSERT INTO trajectory_metadata_blob VALUES ('main', ?)`, []byte("meta-"+oldCID)); err != nil {
		t.Fatalf("insert meta blob: %v", err)
	}
	if _, err := srcDB.Exec(`INSERT INTO steps (idx, metadata, step_payload) VALUES (0, ?, ?)`, []byte("step-"+oldCID), []byte("tid-"+oldTID)); err != nil {
		t.Fatalf("insert step: %v", err)
	}
	if _, err := srcDB.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (0, ?)`, []byte("gen-"+oldCID+"-"+oldTID)); err != nil {
		t.Fatalf("insert gen: %v", err)
	}
	_ = srcDB.Close()

	origInfo, err := os.Stat(srcDBPath)
	if err != nil {
		t.Fatalf("stat src: %v", err)
	}

	gotOldTID, stepCount, err := CloneConversationDBForHandoff(srcDBPath, dstDBPath, oldCID, newCID, newTID, 1)
	if err != nil {
		t.Fatalf("CloneConversationDBForHandoff: %v", err)
	}
	if gotOldTID != oldTID || stepCount != 1 {
		t.Fatalf("unexpected clone result: oldTID=%q steps=%d", gotOldTID, stepCount)
	}

	// 验证目标库全部表完成 36 字节双 UUID 替换且 source=1
	dstDB, err := OpenReadOnlySQLite(dstDBPath)
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer dstDB.Close()

	var tid, cid string
	var src int
	if err := dstDB.QueryRow("SELECT trajectory_id, cascade_id, source FROM trajectory_meta").Scan(&tid, &cid, &src); err != nil {
		t.Fatalf("query dst meta: %v", err)
	}
	if tid != newTID || cid != newCID || src != 1 {
		t.Fatalf("unexpected dst trajectory_meta: tid=%s cid=%s src=%d", tid, cid, src)
	}
	var blob, stepMeta, stepPayload, genData []byte
	_ = dstDB.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id='main'").Scan(&blob)
	_ = dstDB.QueryRow("SELECT metadata, step_payload FROM steps WHERE idx=0").Scan(&stepMeta, &stepPayload)
	_ = dstDB.QueryRow("SELECT data FROM gen_metadata WHERE idx=0").Scan(&genData)
	if string(blob) != "meta-"+newCID || string(stepMeta) != "step-"+newCID || string(stepPayload) != "tid-"+newTID || string(genData) != "gen-"+newCID+"-"+newTID {
		t.Fatalf("UUID rewrite mismatch: blob=%q meta=%q payload=%q gen=%q", blob, stepMeta, stepPayload, genData)
	}

	// 验证源库依然保留旧 UUID 且未被改动
	afterInfo, _ := os.Stat(srcDBPath)
	if !afterInfo.ModTime().Equal(origInfo.ModTime()) || afterInfo.Size() != origInfo.Size() {
		t.Fatalf("source DB was modified during read-only clone")
	}
}

func TestSessionHandoffSummaryProjectsAndBrainCopy(t *testing.T) {
	sharedDir, projectsDir, _ := setupWorkspaceImportFixture(t)
	seedSummarySessionCounts(t, sharedDir, map[string]int{"proj-a": 3})

	repoDir := filepath.Join(t.TempDir(), "studio")
	_ = os.MkdirAll(repoDir, 0755)
	projDoc := map[string]any{
		"id":   "proj-a",
		"name": "Studio Project",
		"projectResources": map[string]any{
			"resources": []any{map[string]any{"folderUri": localPathToFileURI(repoDir)}},
		},
	}
	raw, _ := json.Marshal(projDoc)
	_ = os.WriteFile(filepath.Join(projectsDir, "proj-a.json"), raw, 0600)

	projects := ListAppHandoffProjects(sharedDir)
	if len(projects) != 1 || projects[0].ProjectID != "proj-a" || projects[0].SessionCount != 3 {
		t.Fatalf("unexpected projects: %+v", projects)
	}

	// 验证 brain 安全拷贝与注解标题落盘
	srcBrain := filepath.Join(t.TempDir(), "brain-src")
	dstBrain := filepath.Join(t.TempDir(), "brain-dst")
	_ = os.MkdirAll(filepath.Join(srcBrain, "sub"), 0755)
	_ = os.WriteFile(filepath.Join(srcBrain, "sub", "note.md"), []byte("hello"), 0600)
	if err := CopySessionBrainDir(srcBrain, dstBrain); err != nil {
		t.Fatalf("CopySessionBrainDir: %v", err)
	}
	copied, err := os.ReadFile(filepath.Join(dstBrain, "sub", "note.md"))
	if err != nil || string(copied) != "hello" {
		t.Fatalf("brain copy mismatch: %q %v", copied, err)
	}

	if err := WriteAnnotationTitleFile(sharedDir, "33333333-3333-4333-8333-333333333333", `Title "A"`, writeTestAtomic); err != nil {
		t.Fatalf("WriteAnnotationTitleFile: %v", err)
	}
	ann, err := os.ReadFile(filepath.Join(sharedDir, "annotations", "33333333-3333-4333-8333-333333333333.pbtxt"))
	if err != nil || !strings.Contains(string(ann), `title: "Title \"A\""`) {
		t.Fatalf("unexpected annotation: %q %v", ann, err)
	}
}
