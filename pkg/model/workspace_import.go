package model

// WorkspaceImportAction 定义单条 .code-workspace 的导入动作。
const (
	WorkspaceImportActionUpdate   = "update"
	WorkspaceImportActionCreate   = "create"
	WorkspaceImportActionUpToDate = "up_to_date"
	WorkspaceImportActionInvalid  = "invalid"
)

// WorkspaceImportFolder 描述 .code-workspace 解析后的单个本地目录条目。
type WorkspaceImportFolder struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Exists    bool   `json:"exists"`
	IsGitRepo bool   `json:"is_git_repo"`
}

// WorkspaceImportTargetCandidate 描述可原地升级的已有 Antigravity App 原生项目候选。
type WorkspaceImportTargetCandidate struct {
	ProjectID        string   `json:"project_id"`
	ProjectName      string   `json:"project_name"`
	FolderCount      int      `json:"folder_count"`
	OverlapCount     int      `json:"overlap_count"`
	FirstFolderMatch bool     `json:"first_folder_match"`
	SessionCount     int      `json:"session_count"`
	ExactMatch       bool     `json:"exact_match"`
	AddedFolders     []string `json:"added_folders"`
	RemovedFolders   []string `json:"removed_folders"`
}

// WorkspaceImportCandidate 描述单个 .code-workspace 文件的扫描、目录校验与推荐方案。
type WorkspaceImportCandidate struct {
	WorkspaceFile        string                           `json:"workspace_file"`
	DisplayName          string                           `json:"display_name"`
	Folders              []WorkspaceImportFolder          `json:"folders"`
	ValidFolderCount     int                              `json:"valid_folder_count"`
	MissingFolders       []string                         `json:"missing_folders"`
	RecommendedAction    string                           `json:"recommended_action"`
	RecommendedProjectID string                           `json:"recommended_project_id,omitempty"`
	Candidates           []WorkspaceImportTargetCandidate `json:"candidates"`
	ParseError           string                           `json:"parse_error,omitempty"`
}

// WorkspaceImportScanResult 是扫描单个文件或目录后的汇总预览结果。
type WorkspaceImportScanResult struct {
	SourcePath  string                     `json:"source_path"`
	IsDirectory bool                       `json:"is_directory"`
	Items       []WorkspaceImportCandidate `json:"items"`
	Warnings    []string                   `json:"warnings"`
}

// WorkspaceImportItemRequest 表示用户确认后提交的单条工作区同步请求。
type WorkspaceImportItemRequest struct {
	WorkspaceFile   string `json:"workspace_file"`
	Action          string `json:"action"`
	TargetProjectID string `json:"target_project_id,omitempty"`
	ProjectName     string `json:"project_name,omitempty"`
}

// WorkspaceImportAppliedItem 表示单条工作区同步的执行结果。
type WorkspaceImportAppliedItem struct {
	WorkspaceFile string `json:"workspace_file"`
	Action        string `json:"action"`
	ProjectID     string `json:"project_id"`
	ProjectName   string `json:"project_name"`
	FolderCount   int    `json:"folder_count"`
	BackupPath    string `json:"backup_path,omitempty"`
	Error         string `json:"error,omitempty"`
}

// WorkspaceImportApplyResult 表示整批工作区导入的执行汇总。
type WorkspaceImportApplyResult struct {
	Applied   []WorkspaceImportAppliedItem `json:"applied"`
	Succeeded int                          `json:"succeeded"`
	Failed    int                          `json:"failed"`
	BackupDir string                       `json:"backup_dir,omitempty"`
}
