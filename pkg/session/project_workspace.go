package session

// WorkspaceProject 是宿主项目配置里用于匹配工作区目录的字段。
type WorkspaceProject struct {
	ID               string `json:"id"`
	ProjectResources struct {
		Resources []struct {
			FolderURI string `json:"folderUri"`
			GitFolder *struct {
				FolderURI string `json:"folderUri"`
			} `json:"gitFolder"`
		} `json:"resources"`
	} `json:"projectResources"`
}

// WorkspaceProjectMatch 用 normalize 折叠资源目录。命中 workspace 时 exclusive 表示该项目只包含这一个目录。
func WorkspaceProjectMatch(project WorkspaceProject, workspace string, normalize func(string) (string, error)) (matched, exclusive bool) {
	unique := make(map[string]bool)
	for _, resource := range project.ProjectResources.Resources {
		folders := []string{resource.FolderURI}
		if resource.GitFolder != nil {
			folders = append(folders, resource.GitFolder.FolderURI)
		}
		for _, folder := range folders {
			if folder == "" {
				continue
			}
			normalized, err := normalize(folder)
			if err != nil {
				continue
			}
			unique[normalized] = true
		}
	}
	if !unique[workspace] {
		return false, false
	}
	return true, len(unique) == 1
}
