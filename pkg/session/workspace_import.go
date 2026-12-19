package session

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const codeWorkspaceExt = ".code-workspace"

type appProjectSummary struct {
	ID           string
	Name         string
	Folders      []string
	SessionCount int
}

type rawCodeWorkspace struct {
	Folders []struct {
		Path string `json:"path"`
		URI  string `json:"uri"`
		Name string `json:"name"`
	} `json:"folders"`
}

// AppProjectsDir 返回 Antigravity App 原生项目配置目录（~/.gemini/config/projects）。
func AppProjectsDir(sharedRuntimeDir string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(sharedRuntimeDir)), "config", "projects")
}

// ScanCodeWorkspaceImport 扫描单个 .code-workspace 文件或包含工作区文件的目录，
// 结合现有 App 原生项目与历史主会话数生成智能匹配预览。
func ScanCodeWorkspaceImport(sharedRuntimeDir, sourcePath string) (model.WorkspaceImportScanResult, error) {
	cleaned, err := normalizeLocalAbsPath(sourcePath)
	if err != nil {
		return model.WorkspaceImportScanResult{}, err
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return model.WorkspaceImportScanResult{}, fmt.Errorf("无法访问目标路径: %w", err)
	}

	result := model.WorkspaceImportScanResult{
		SourcePath:  cleaned,
		IsDirectory: info.IsDir(),
		Items:       []model.WorkspaceImportCandidate{},
		Warnings:    []string{},
	}

	files, err := collectCodeWorkspaceFiles(cleaned, info.IsDir())
	if err != nil {
		return result, err
	}
	if len(files) == 0 {
		result.Warnings = append(result.Warnings, "未找到任何 .code-workspace 工作区文件")
		return result, nil
	}

	sessionCounts := loadProjectSessionCounts(sharedRuntimeDir)
	projects := loadExistingAppProjects(AppProjectsDir(sharedRuntimeDir), sessionCounts)
	for _, wsFile := range files {
		result.Items = append(result.Items, buildWorkspaceCandidate(wsFile, projects))
	}
	return result, nil
}

func collectCodeWorkspaceFiles(sourcePath string, isDir bool) ([]string, error) {
	if !isDir {
		if !strings.HasSuffix(strings.ToLower(sourcePath), codeWorkspaceExt) {
			return nil, fmt.Errorf("请选择 .code-workspace 工作区文件")
		}
		return []string{sourcePath}, nil
	}
	entries, err := os.ReadDir(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("读取工作区目录失败: %w", err)
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), codeWorkspaceExt) {
			files = append(files, filepath.Join(sourcePath, entry.Name()))
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(filepath.Base(files[i])) < strings.ToLower(filepath.Base(files[j]))
	})
	return files, nil
}

func buildWorkspaceCandidate(wsFile string, projects []appProjectSummary) model.WorkspaceImportCandidate {
	displayName := workspaceDisplayName(wsFile)
	cand := model.WorkspaceImportCandidate{
		WorkspaceFile:     wsFile,
		DisplayName:       displayName,
		Folders:           []model.WorkspaceImportFolder{},
		MissingFolders:    []string{},
		Candidates:        []model.WorkspaceImportTargetCandidate{},
		RecommendedAction: model.WorkspaceImportActionInvalid,
	}

	folders, missing, err := parseCodeWorkspaceFolders(wsFile)
	if err != nil {
		cand.ParseError = err.Error()
		return cand
	}
	cand.Folders = folders
	cand.MissingFolders = missing
	var validPaths []string
	for _, f := range folders {
		if f.Exists {
			validPaths = append(validPaths, f.Path)
		}
	}
	cand.ValidFolderCount = len(validPaths)
	if len(validPaths) == 0 {
		cand.ParseError = "工作区中没有可用的本地目录"
		return cand
	}

	targets := matchProjectCandidates(validPaths, projects)
	cand.Candidates = targets
	if len(targets) == 0 {
		cand.RecommendedAction = model.WorkspaceImportActionCreate
		return cand
	}
	best := targets[0]
	cand.RecommendedProjectID = best.ProjectID
	if best.ExactMatch {
		cand.RecommendedAction = model.WorkspaceImportActionUpToDate
	} else {
		cand.RecommendedAction = model.WorkspaceImportActionUpdate
	}
	return cand
}

func parseCodeWorkspaceFolders(wsFile string) ([]model.WorkspaceImportFolder, []string, error) {
	raw, err := os.ReadFile(wsFile)
	if err != nil {
		return nil, nil, fmt.Errorf("读取文件失败: %w", err)
	}
	cleaned := stripJSONC(raw)
	var doc rawCodeWorkspace
	if err := json.Unmarshal(cleaned, &doc); err != nil {
		return nil, nil, fmt.Errorf("解析工作区 JSON 失败: %w", err)
	}

	baseDir := filepath.Dir(wsFile)
	seen := make(map[string]bool, len(doc.Folders))
	folders := make([]model.WorkspaceImportFolder, 0, len(doc.Folders))
	var missing []string

	for _, entry := range doc.Folders {
		resolved, ok := resolveWorkspaceFolderEntry(baseDir, entry.Path, entry.URI)
		if !ok {
			continue
		}
		key := pathCompareKey(resolved)
		if seen[key] {
			continue
		}
		seen[key] = true

		fi, statErr := os.Stat(resolved)
		exists := statErr == nil && fi.IsDir()
		isGit := false
		if exists {
			_, gitErr := os.Stat(filepath.Join(resolved, ".git"))
			isGit = gitErr == nil
		} else {
			missing = append(missing, resolved)
		}
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			name = filepath.Base(resolved)
		}
		folders = append(folders, model.WorkspaceImportFolder{
			Path:      resolved,
			Name:      name,
			Exists:    exists,
			IsGitRepo: isGit,
		})
	}
	return folders, missing, nil
}

func resolveWorkspaceFolderEntry(baseDir, rawPath, rawURI string) (string, bool) {
	raw := strings.TrimSpace(rawPath)
	if raw == "" {
		raw = strings.TrimSpace(rawURI)
	}
	if raw == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(raw), "file:") {
		decoded, err := fileURIToLocalPath(raw)
		if err != nil {
			return "", false
		}
		return decoded, true
	}
	if strings.Contains(raw, "://") {
		return "", false
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(baseDir, raw)
	}
	abs, err := normalizeLocalAbsPath(raw)
	if err != nil {
		return "", false
	}
	return abs, true
}

func matchProjectCandidates(wsPaths []string, projects []appProjectSummary) []model.WorkspaceImportTargetCandidate {
	wsKeys := make([]string, len(wsPaths))
	wsSet := make(map[string]bool, len(wsPaths))
	for i, p := range wsPaths {
		k := pathCompareKey(p)
		wsKeys[i] = k
		wsSet[k] = true
	}
	firstKey := wsKeys[0]

	var matches []model.WorkspaceImportTargetCandidate
	for _, proj := range projects {
		if len(proj.Folders) == 0 {
			continue
		}
		projKeys := make([]string, len(proj.Folders))
		projSet := make(map[string]bool, len(proj.Folders))
		for i, p := range proj.Folders {
			k := pathCompareKey(p)
			projKeys[i] = k
			projSet[k] = true
		}

		overlap := 0
		for k := range wsSet {
			if projSet[k] {
				overlap++
			}
		}
		if overlap == 0 {
			continue
		}

		exact := len(wsKeys) == len(projKeys)
		if exact {
			for i := range wsKeys {
				if wsKeys[i] != projKeys[i] {
					exact = false
					break
				}
			}
		}

		var added []string
		for i, k := range wsKeys {
			if !projSet[k] {
				added = append(added, wsPaths[i])
			}
		}
		var removed []string
		for i, k := range projKeys {
			if !wsSet[k] {
				removed = append(removed, proj.Folders[i])
			}
		}
		if added == nil {
			added = []string{}
		}
		if removed == nil {
			removed = []string{}
		}

		matches = append(matches, model.WorkspaceImportTargetCandidate{
			ProjectID:        proj.ID,
			ProjectName:      proj.Name,
			FolderCount:      len(proj.Folders),
			OverlapCount:     overlap,
			FirstFolderMatch: projKeys[0] == firstKey,
			SessionCount:     proj.SessionCount,
			ExactMatch:       exact,
			AddedFolders:     added,
			RemovedFolders:   removed,
		})
	}

	sortTargetCandidates(matches)
	return matches
}

func sortTargetCandidates(matches []model.WorkspaceImportTargetCandidate) {
	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.ExactMatch != b.ExactMatch {
			return a.ExactMatch
		}
		// 实测策略：优先原地升级“首目录命中且带着历史会话”的项目，免迁会话库即可保留全部旧会话。
		aPrimary := a.FirstFolderMatch && a.SessionCount > 0
		bPrimary := b.FirstFolderMatch && b.SessionCount > 0
		if aPrimary != bPrimary {
			return aPrimary
		}
		if (a.SessionCount > 0) != (b.SessionCount > 0) {
			return a.SessionCount > 0
		}
		if a.OverlapCount != b.OverlapCount {
			return a.OverlapCount > b.OverlapCount
		}
		if a.SessionCount != b.SessionCount {
			return a.SessionCount > b.SessionCount
		}
		if a.FirstFolderMatch != b.FirstFolderMatch {
			return a.FirstFolderMatch
		}
		return strings.ToLower(a.ProjectName) < strings.ToLower(b.ProjectName)
	})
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
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return appProjectSummary{}, false
	}
	if _, hasSidecar := top["sidecar"]; hasSidecar {
		return appProjectSummary{}, false
	}

	var parsed struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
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

func workspaceDisplayName(wsFile string) string {
	base := filepath.Base(wsFile)
	if len(base) > len(codeWorkspaceExt) && strings.HasSuffix(strings.ToLower(base), codeWorkspaceExt) {
		return base[:len(base)-len(codeWorkspaceExt)]
	}
	return base
}

func normalizeLocalAbsPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("路径不能为空")
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "file:") {
		return fileURIToLocalPath(trimmed)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("无效路径: %w", err)
	}
	cleaned := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		vol := filepath.VolumeName(cleaned)
		cleaned = strings.ToUpper(vol) + cleaned[len(vol):]
	}
	return cleaned, nil
}

func fileURIToLocalPath(rawURI string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", fmt.Errorf("无效 file URI: %q", rawURI)
	}
	p := filepath.FromSlash(u.Path)
	if runtime.GOOS == "windows" {
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			p = filepath.FromSlash("//" + u.Host + u.Path)
		} else if len(p) >= 3 && p[0] == filepath.Separator && p[2] == ':' {
			p = p[1:]
		}
	}
	return normalizeLocalAbsPath(p)
}

func localPathToFileURI(dir string) string {
	return WorkspaceFileURI(filepath.Clean(dir))
}

// WorkspaceFileURI 把已解析的工作区路径编码为本机 file URI，保留 UNC 共享主机。
func WorkspaceFileURI(dir string) string {
	slash := filepath.ToSlash(dir)
	if runtime.GOOS == "windows" {
		if rest, ok := strings.CutPrefix(slash, "//"); ok {
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) == 2 {
				return (&url.URL{Scheme: "file", Host: parts[0], Path: "/" + parts[1]}).String()
			}
		}
	}
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func pathCompareKey(p string) string {
	cleaned := filepath.Clean(p)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

// stripJSONC 去除 JSONC 中的单行/多行注释及对象/数组尾逗号，保留字符串内部字符不变。
func stripJSONC(raw []byte) []byte {
	out := make([]byte, len(raw))
	copy(out, raw)
	inStr := false
	for i := 0; i < len(out); i++ {
		if inStr {
			if out[i] == '\\' && i+1 < len(out) {
				i++
			} else if out[i] == '"' {
				inStr = false
			}
			continue
		}
		if out[i] == '"' {
			inStr = true
			continue
		}
		if out[i] == '/' && i+1 < len(out) {
			if out[i+1] == '/' {
				for i < len(out) && out[i] != '\n' {
					if out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
			if out[i+1] == '*' {
				out[i], out[i+1] = ' ', ' '
				i += 2
				for i < len(out) {
					if out[i] == '*' && i+1 < len(out) && out[i+1] == '/' {
						out[i], out[i+1] = ' ', ' '
						i++
						break
					}
					if out[i] != '\n' && out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
		}
	}

	inStr = false
	for i := 0; i < len(out); i++ {
		if inStr {
			if out[i] == '\\' && i+1 < len(out) {
				i++
			} else if out[i] == '"' {
				inStr = false
			}
			continue
		}
		if out[i] == '"' {
			inStr = true
			continue
		}
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && (out[j] == ' ' || out[j] == '\t' || out[j] == '\r' || out[j] == '\n') {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
	return out
}
