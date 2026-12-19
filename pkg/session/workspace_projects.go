package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

type appProjectSummary struct {
	ID           string
	Name         string
	Folders      []string
	SessionCount int
}

func loadExistingAppProjects(projectsDir string, sessionCounts map[string]int) []appProjectSummary {
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil
	}
	var out []appProjectSummary
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(projectsDir, entry.Name()))
		if err != nil {
			continue
		}
		proj, ok := parseAppProjectSummary(raw, sessionCounts)
		if ok {
			out = append(out, proj)
		}
	}
	return out
}

func parseAppProjectSummary(raw []byte, sessionCounts map[string]int) (appProjectSummary, bool) {
	var parsed struct {
		Sidecar          json.RawMessage `json:"sidecar"`
		ID               string          `json:"id"`
		Name             string          `json:"name"`
		ProjectResources struct {
			Resources []struct {
				FolderURI string `json:"folderUri"`
				GitFolder *struct {
					FolderURI string `json:"folderUri"`
				} `json:"gitFolder"`
			} `json:"resources"`
		} `json:"projectResources"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return appProjectSummary{}, false
	}
	// 旧格式只排除精确的 sidecar 键（包括 null）。结构体解码还会匹配 Sidecar，
	// 仅在命中该字段时核对原始键，普通项目无需再次解析整份配置。
	if parsed.Sidecar != nil && jsonwire.ViewObject(raw)["sidecar"] != nil {
		return appProjectSummary{}, false
	}
	id := strings.TrimSpace(parsed.ID)
	if id == "" || id == "outside-of-project" || id == "default-cli-project" {
		return appProjectSummary{}, false
	}

	var folders []string
	seen := make(map[string]bool)
	for _, res := range parsed.ProjectResources.Resources {
		uri := strings.TrimSpace(res.FolderURI)
		if uri == "" && res.GitFolder != nil {
			uri = strings.TrimSpace(res.GitFolder.FolderURI)
		}
		if uri == "" {
			continue
		}
		p, err := fileURIToLocalPath(uri)
		if err != nil {
			continue
		}
		key := pathCompareKey(p)
		if !seen[key] {
			seen[key] = true
			folders = append(folders, p)
		}
	}
	if len(folders) == 0 {
		return appProjectSummary{}, false
	}

	name := strings.TrimSpace(parsed.Name)
	if name == "" {
		name = filepath.Base(folders[0])
	}
	return appProjectSummary{
		ID:           id,
		Name:         name,
		Folders:      folders,
		SessionCount: sessionCounts[id],
	}, true
}

func loadProjectSessionCounts(sharedRuntimeDir string) map[string]int {
	counts := make(map[string]int)
	dbPath := filepath.Join(sharedRuntimeDir, SummaryDBName)
	if !FileExists(dbPath) {
		return counts
	}
	db, err := OpenReadOnlySQLite(dbPath)
	if err != nil {
		return counts
	}
	defer db.Close()

	cols, err := querySummaryDBColumnsWithErr(db)
	if err != nil || !cols["project_id"] {
		return counts
	}
	query := "SELECT project_id, COUNT(1) FROM conversation_summaries WHERE project_id IS NOT NULL AND project_id != ''"
	if cols["parent_conversation_id"] {
		query += " AND (parent_conversation_id IS NULL OR parent_conversation_id = '')"
	}
	query += " GROUP BY project_id"

	rows, err := db.Query(query)
	if err != nil {
		return counts
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var cnt int
		if rows.Scan(&pid, &cnt) == nil && pid != "" {
			counts[pid] = cnt
		}
	}
	return counts
}
