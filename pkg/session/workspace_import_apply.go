package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ApplyCodeWorkspaceImports 按用户确认列表将 .code-workspace 写入 Antigravity App 原生项目配置。
// 更新已有项目时自动备份原文件至 backupBaseDir，并严格保留原项目 ID、名称、权限、设置、分支与未知资源。
func ApplyCodeWorkspaceImports(
	sharedRuntimeDir string,
	backupBaseDir string,
	items []model.WorkspaceImportItemRequest,
	writeAtomic func(path string, data []byte, disallowSymlinks bool) error,
) (model.WorkspaceImportApplyResult, error) {
	result := model.WorkspaceImportApplyResult{
		Applied: make([]model.WorkspaceImportAppliedItem, 0, len(items)),
	}
	if len(items) == 0 {
		return result, nil
	}

	projectsDir := AppProjectsDir(sharedRuntimeDir)
	if err := os.MkdirAll(projectsDir, 0755); err != nil {
		return result, fmt.Errorf("创建项目目录失败: %w", err)
	}

	now := time.Now().UTC()
	var batchBackupDir string
	ensureBackupDir := func() (string, error) {
		if batchBackupDir != "" {
			return batchBackupDir, nil
		}
		if strings.TrimSpace(backupBaseDir) == "" {
			return "", nil
		}
		dir := filepath.Join(backupBaseDir, now.Format("20060102-150405"))
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", fmt.Errorf("创建回滚备份目录失败: %w", err)
		}
		batchBackupDir = dir
		result.BackupDir = dir
		return dir, nil
	}

	for _, req := range items {
		applied := applySingleWorkspaceImport(projectsDir, req, now, ensureBackupDir, writeAtomic)
		if applied.Error != "" {
			result.Failed++
		} else {
			result.Succeeded++
		}
		result.Applied = append(result.Applied, applied)
	}
	return result, nil
}

func applySingleWorkspaceImport(
	projectsDir string,
	req model.WorkspaceImportItemRequest,
	now time.Time,
	ensureBackupDir func() (string, error),
	writeAtomic func(path string, data []byte, disallowSymlinks bool) error,
) model.WorkspaceImportAppliedItem {
	out := model.WorkspaceImportAppliedItem{
		WorkspaceFile: req.WorkspaceFile,
		Action:        req.Action,
	}

	wsFile, err := normalizeLocalAbsPath(req.WorkspaceFile)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.WorkspaceFile = wsFile

	folders, _, err := parseCodeWorkspaceFolders(wsFile)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	validFolders := make([]model.WorkspaceImportFolder, 0, len(folders))
	for _, f := range folders {
		if f.Exists {
			validFolders = append(validFolders, f)
		}
	}
	if len(validFolders) == 0 {
		out.Error = "工作区中没有可用的本地目录"
		return out
	}
	out.FolderCount = len(validFolders)

	switch req.Action {
	case model.WorkspaceImportActionUpdate:
		return applyUpdateExistingProject(projectsDir, req, validFolders, now, ensureBackupDir, writeAtomic, out)
	case model.WorkspaceImportActionCreate:
		return applyCreateNewProject(projectsDir, wsFile, req, validFolders, now, writeAtomic, out)
	default:
		out.Error = fmt.Sprintf("不支持的导入动作: %q", req.Action)
		return out
	}
}

func applyUpdateExistingProject(
	projectsDir string,
	req model.WorkspaceImportItemRequest,
	folders []model.WorkspaceImportFolder,
	now time.Time,
	ensureBackupDir func() (string, error),
	writeAtomic func(path string, data []byte, disallowSymlinks bool) error,
	out model.WorkspaceImportAppliedItem,
) model.WorkspaceImportAppliedItem {
	projectID := strings.TrimSpace(req.TargetProjectID)
	if !isSafeProjectID(projectID) {
		out.Error = fmt.Sprintf("无效目标项目 ID: %q", projectID)
		return out
	}
	targetPath := filepath.Join(projectsDir, projectID+".json")
	rawOriginal, err := os.ReadFile(targetPath)
	if err != nil {
		out.Error = fmt.Sprintf("读取目标项目配置失败: %v", err)
		return out
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(rawOriginal, &top); err != nil {
		out.Error = fmt.Sprintf("解析目标项目配置失败: %v", err)
		return out
	}
	if _, hasSidecar := top["sidecar"]; hasSidecar {
		out.Error = "禁止修改系统 Sidecar 项目"
		return out
	}

	// 写前隔离备份原文件，避免在 ~/.gemini/config/projects 内残留备份文件。
	if backupDir, err := ensureBackupDir(); err != nil {
		out.Error = err.Error()
		return out
	} else if backupDir != "" {
		backupPath := filepath.Join(backupDir, projectID+".json")
		if err := writeAtomic(backupPath, rawOriginal, true); err != nil {
			out.Error = fmt.Sprintf("写入回滚备份失败: %v", err)
			return out
		}
		out.BackupPath = backupPath
	}

	updatedResources, err := mergeProjectResourcesPreserving(top["projectResources"], folders)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	top["projectResources"] = updatedResources
	tsRaw, _ := json.Marshal(now.Format(time.RFC3339Nano))
	top["updatedAt"] = tsRaw

	var projectName string
	if nameRaw, ok := top["name"]; ok {
		_ = json.Unmarshal(nameRaw, &projectName)
	}
	if strings.TrimSpace(projectName) == "" {
		projectName = workspaceDisplayName(out.WorkspaceFile)
	}

	payload, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		out.Error = fmt.Sprintf("序列化项目配置失败: %v", err)
		return out
	}
	payload = append(payload, '\n')
	if err := writeAtomic(targetPath, payload, true); err != nil {
		out.Error = fmt.Sprintf("写入项目配置失败: %v", err)
		return out
	}

	out.ProjectID = projectID
	out.ProjectName = projectName
	return out
}

func applyCreateNewProject(
	projectsDir, wsFile string,
	req model.WorkspaceImportItemRequest,
	folders []model.WorkspaceImportFolder,
	now time.Time,
	writeAtomic func(path string, data []byte, disallowSymlinks bool) error,
	out model.WorkspaceImportAppliedItem,
) model.WorkspaceImportAppliedItem {
	projectName := strings.TrimSpace(req.ProjectName)
	if projectName == "" {
		projectName = workspaceDisplayName(wsFile)
	}
	projectID := uuid.NewString()
	resources := make([]json.RawMessage, 0, len(folders))
	for _, f := range folders {
		resources = append(resources, marshalNativeFolderResource(f))
	}

	doc := struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		ProjectResources struct {
			Resources []json.RawMessage `json:"resources"`
		} `json:"projectResources"`
		Settings        map[string]any `json:"settings"`
		UpdatedAt       string         `json:"updatedAt"`
		IsWorkspaceOnly bool           `json:"isWorkspaceOnly"`
	}{
		ID:              projectID,
		Name:            projectName,
		Settings:        map[string]any{},
		UpdatedAt:       now.Format(time.RFC3339Nano),
		IsWorkspaceOnly: false,
	}
	doc.ProjectResources.Resources = resources

	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		out.Error = fmt.Sprintf("序列化新建项目失败: %v", err)
		return out
	}
	payload = append(payload, '\n')

	targetPath := filepath.Join(projectsDir, projectID+".json")
	if err := writeAtomic(targetPath, payload, true); err != nil {
		out.Error = fmt.Sprintf("写入新建项目失败: %v", err)
		return out
	}

	out.ProjectID = projectID
	out.ProjectName = projectName
	return out
}

// mergeProjectResourcesPreserving 按工作区顺序重建 resources：
// 1. 已存在的目录复用原 JSON 条目（保留 defaultBranch 等扩展字段）；
// 2. 非本地目录的未知资源类型（如未来云端资源）追加保留在末尾，不静默丢失。
func mergeProjectResourcesPreserving(rawProjectResources json.RawMessage, folders []model.WorkspaceImportFolder) (json.RawMessage, error) {
	wrapper := make(map[string]json.RawMessage)
	if len(rawProjectResources) > 0 {
		_ = json.Unmarshal(rawProjectResources, &wrapper)
	}

	existingByKey := make(map[string]json.RawMessage)
	var unknownResources []json.RawMessage
	if resRaw, ok := wrapper["resources"]; ok && len(resRaw) > 0 {
		var oldList []json.RawMessage
		if json.Unmarshal(resRaw, &oldList) == nil {
			for _, item := range oldList {
				if key, isLocal := extractLocalResourceKey(item); isLocal {
					if _, dup := existingByKey[key]; !dup {
						existingByKey[key] = item
					}
				} else {
					unknownResources = append(unknownResources, item)
				}
			}
		}
	}

	nextList := make([]json.RawMessage, 0, len(folders)+len(unknownResources))
	for _, f := range folders {
		key := pathCompareKey(f.Path)
		if preserved, ok := existingByKey[key]; ok {
			nextList = append(nextList, preserved)
		} else {
			nextList = append(nextList, marshalNativeFolderResource(f))
		}
	}
	nextList = append(nextList, unknownResources...)

	listBytes, err := json.Marshal(nextList)
	if err != nil {
		return nil, fmt.Errorf("序列化项目目录列表失败: %w", err)
	}
	wrapper["resources"] = listBytes
	outBytes, err := json.Marshal(wrapper)
	if err != nil {
		return nil, fmt.Errorf("序列化 projectResources 失败: %w", err)
	}
	return outBytes, nil
}

func extractLocalResourceKey(item json.RawMessage) (string, bool) {
	var probe struct {
		FolderURI string `json:"folderUri"`
		GitFolder *struct {
			FolderURI string `json:"folderUri"`
		} `json:"gitFolder"`
	}
	if json.Unmarshal(item, &probe) != nil {
		return "", false
	}
	uri := strings.TrimSpace(probe.FolderURI)
	if uri == "" && probe.GitFolder != nil {
		uri = strings.TrimSpace(probe.GitFolder.FolderURI)
	}
	if uri == "" {
		return "", false
	}
	p, err := fileURIToLocalPath(uri)
	if err != nil {
		return "", false
	}
	return pathCompareKey(p), true
}

func marshalNativeFolderResource(f model.WorkspaceImportFolder) json.RawMessage {
	uri := localPathToFileURI(f.Path)
	if f.IsGitRepo {
		raw, _ := json.Marshal(map[string]any{
			"gitFolder": map[string]string{
				"folderUri": uri,
			},
		})
		return raw
	}
	raw, _ := json.Marshal(map[string]string{
		"folderUri": uri,
	})
	return raw
}

func isSafeProjectID(id string) bool {
	if id == "" || id == "outside-of-project" || id == "default-cli-project" {
		return false
	}
	if strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return false
	}
	for _, r := range id {
		isValid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !isValid {
			return false
		}
	}
	return true
}
