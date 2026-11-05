package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// SessionWorkspaceSyncStatus reports read-only verification, not a host reload.
// A host is pending if any of its endpoints cannot confirm the target metadata.
type SessionWorkspaceSyncStatus struct {
	SyncedHosts  []string `json:"synced_hosts"`
	PendingHosts []string `json:"pending_hosts"`
	Warnings     []string `json:"warnings"`
}

type sessionWorkspaceMetadata struct {
	WorkspaceURIs []string `json:"workspaceUris"`
	ProjectID     string   `json:"projectId"`
}

var errSessionWorkspaceNotFound = errors.New("conversation not found")

// SessionTitleWorkspace is the persisted workspace snapshot used to reject
// title writes from a stale host that would overwrite newer session metadata.
type SessionTitleWorkspace struct {
	WorkspaceURIs []string
	ProjectID     string
	HasProjectID  bool
}

func (c *ConnectRPCHandler) readNativeSessionTitle(ctx context.Context, endpoint *ActiveLSEndpoint, id string) (string, error) {
	var reply struct {
		Summaries map[string]struct {
			Summary     string `json:"summary"`
			Annotations struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := c.readSessionWorkspaceRPC(ctx, endpoint, "GetAllCascadeTrajectories", struct{}{}, &reply); err != nil {
		return "", err
	}
	item, exists := reply.Summaries[id]
	if !exists {
		return "", errSessionWorkspaceNotFound
	}
	if strings.TrimSpace(item.Annotations.Title) != "" {
		return item.Annotations.Title, nil
	}
	return item.Summary, nil
}

func matchesTitleWorkspace(actual *sessionWorkspaceMetadata, expected []SessionTitleWorkspace) bool {
	projectID := actual.ProjectID
	if projectID == "outside-of-project" {
		projectID = ""
	}
	for _, want := range expected {
		wantedID := want.ProjectID
		if wantedID == "outside-of-project" {
			wantedID = ""
		}
		if want.HasProjectID && projectID != wantedID {
			continue
		}
		if len(actual.WorkspaceURIs) != len(want.WorkspaceURIs) {
			continue
		}
		matched := true
		for i, uri := range actual.WorkspaceURIs {
			a, ae := normalizeSessionWorkspaceURI(uri)
			b, be := normalizeSessionWorkspaceURI(want.WorkspaceURIs[i])
			if ae != nil || be != nil || a != b {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// RenameSharedSessionTitle updates and reads back the native title on every
// confirmed endpoint that can see this conversation, regardless of its origin.
func (c *ConnectRPCHandler) RenameSharedSessionTitle(ctx context.Context, id, title string, expected ...SessionTitleWorkspace) (int, error) {
	if !session.IsValidSessionID(id) || strings.TrimSpace(title) == "" {
		return 0, errors.New("invalid session ID or empty title")
	}
	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	confirmed := 0
	for _, candidate := range candidates {
		endpoint, metadata, err := c.sessionWorkspaceConversation(ctx, candidate, id)
		if errors.Is(err, errSessionWorkspaceNotFound) {
			continue
		}
		if err == nil {
			var actual string
			actual, err = c.readNativeSessionTitle(ctx, endpoint, id)
			if err == nil && actual == title {
				confirmed++
				continue
			}
		}
		if err == nil && len(expected) > 0 && !matchesTitleWorkspace(metadata, expected) {
			err = errors.New("宿主仍持有旧工作区缓存；标题已保存，请先重载宿主以免覆盖新的会话归属")
		}
		if err == nil {
			err = c.readSessionWorkspaceRPC(ctx, endpoint, "UpdateConversationAnnotations", map[string]any{"cascade_id": id, "annotations": map[string]string{"title": title}, "merge_annotations": true}, &struct{}{})
		}
		if err == nil {
			var actual string
			actual, err = c.readNativeSessionTitle(ctx, endpoint, id)
			if err == nil && actual != title {
				err = errors.New("native conversation title was not confirmed after rename")
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s PID %d: %w", candidate.HostType, candidate.PID, err))
		} else {
			confirmed++
		}
	}
	return confirmed, errors.Join(append(failures, ctx.Err())...)
}

// ResolveSessionWorkspaceProject finds an existing, exact-directory project on
// every confirmed endpoint that can see the conversation. Offline/not-found
// conversations fall back to any reachable endpoint; uncertain endpoints are errors.
func (c *ConnectRPCHandler) ResolveSessionWorkspaceProject(ctx context.Context, sessionID, workspace string) (string, error) {
	target, err := sessionWorkspaceTarget(sessionID, workspace)
	if err != nil {
		return "", err
	}
	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil {
		return "", err
	}
	var projectID string
	var failures []error
	var fallbackEndpoints []*ActiveLSEndpoint
	for _, cand := range candidates {
		endpoint, err := c.resolveCandidateEndpoint(ctx, cand)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s PID %d: %w", cand.HostType, cand.PID, err))
			continue
		}
		_, err = c.readConversationMetadataFromEndpoint(ctx, endpoint, sessionID)
		if errors.Is(err, errSessionWorkspaceNotFound) {
			fallbackEndpoints = append(fallbackEndpoints, endpoint)
			continue
		}
		if err == nil {
			var id string
			id, err = c.sessionWorkspaceProject(ctx, endpoint, target)
			if err == nil {
				if projectID != "" && projectID != id {
					err = errors.New("conflicting project IDs for the target workspace across endpoints")
				} else {
					projectID = id
				}
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s PID %d: %w", cand.HostType, cand.PID, err))
		}
	}
	if projectID == "" && len(failures) == 0 {
		for _, endpoint := range fallbackEndpoints {
			if id, err := c.sessionWorkspaceProject(ctx, endpoint, target); err == nil && id != "" {
				if projectID != "" && projectID != id {
					return "", errors.New("conflicting project IDs for the target workspace across endpoints")
				}
				projectID = id
			}
		}
	}
	if err := errors.Join(append(failures, ctx.Err())...); err != nil {
		return "", err
	}
	return projectID, nil
}

// BroadcastSessionSummaryUpdate pushes the rewritten CascadeTrajectorySummary to
// all active language_server endpoints via JetboxWriteSummary so their in-memory
// summary store updates immediately and does not overwrite disk on host restart.
func (c *ConnectRPCHandler) BroadcastSessionSummaryUpdate(ctx context.Context, sessionID string, rawSummary []byte) int {
	if !session.IsValidSessionID(sessionID) || len(rawSummary) == 0 {
		return 0
	}
	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil || len(candidates) == 0 {
		return 0
	}
	codec := &ProtobufCodec{}
	payload := append(codec.EncodeStringField(1, sessionID), codec.EncodeLengthDelimited(2, rawSummary)...)
	delivered := 0
	for _, cand := range candidates {
		endpoint, err := c.resolveCandidateEndpoint(ctx, cand)
		if err != nil || endpoint == nil {
			continue
		}
		if err := c.writeSessionWorkspaceProtoRPC(ctx, endpoint, "JetboxWriteSummary", payload); err == nil {
			delivered++
		}
	}
	return delivered
}

// CheckSessionWorkspace checks all visible hosts, independent of the session's
// original source. It never updates annotations or restarts a host.
func (c *ConnectRPCHandler) CheckSessionWorkspace(ctx context.Context, sessionID, workspace, projectID string) (*SessionWorkspaceSyncStatus, error) {
	target, err := sessionWorkspaceTarget(sessionID, workspace)
	if err != nil {
		return nil, err
	}
	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil {
		return nil, err
	}
	status := &SessionWorkspaceSyncStatus{SyncedHosts: []string{}, PendingHosts: []string{}, Warnings: []string{}}
	pending := make(map[string]bool)
	for _, cand := range candidates {
		_, metadata, err := c.sessionWorkspaceConversation(ctx, cand, sessionID)
		if errors.Is(err, errSessionWorkspaceNotFound) {
			continue
		}
		if err == nil {
			// A single target directory must replace the complete previous list,
			// not merely occur somewhere in a stale multi-root workspace.
			if len(metadata.WorkspaceURIs) != 1 {
				err = errors.New("conversation workspace URI list does not match the target")
			} else if uri, normalizeErr := normalizeSessionWorkspaceURI(metadata.WorkspaceURIs[0]); normalizeErr != nil || uri != target {
				err = errors.New("conversation workspace URI does not match the target")
			} else if projectID != "" && metadata.ProjectID != projectID {
				err = errors.New("conversation project ID does not match the target")
			}
		}
		pending[cand.HostType] = pending[cand.HostType] || err != nil
		if err != nil {
			status.Warnings = append(status.Warnings, fmt.Sprintf("%s PID %d: %s", cand.HostType, cand.PID, err))
		}
	}
	for host, isPending := range pending {
		if isPending {
			status.PendingHosts = append(status.PendingHosts, host)
		} else {
			status.SyncedHosts = append(status.SyncedHosts, host)
		}
	}
	sort.Strings(status.SyncedHosts)
	sort.Strings(status.PendingHosts)
	return status, ctx.Err()
}

func (c *ConnectRPCHandler) sessionWorkspaceCandidates(ctx context.Context) ([]LSCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	candidates, err := c.DiscoverLanguageServers(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("session workspace endpoint discovery failed")
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].HostType != candidates[j].HostType {
			return candidates[i].HostType < candidates[j].HostType
		}
		return candidates[i].PID < candidates[j].PID
	})
	return candidates, nil
}

func (c *ConnectRPCHandler) resolveCandidateEndpoint(ctx context.Context, cand LSCandidate) (*ActiveLSEndpoint, error) {
	endpoint, err := c.verifiedCachedEndpoint(ctx, cand, time.Now())
	if err != nil {
		return nil, errors.New("endpoint listener verification failed")
	}
	if endpoint == nil {
		endpoint, err = c.ResolveActiveEndpoint(ctx, cand)
		if err != nil {
			return nil, errors.New("endpoint probe failed")
		}
		c.mu.Lock()
		c.endpointCache[cand.PID] = *endpoint
		c.mu.Unlock()
	}
	return endpoint, nil
}

func (c *ConnectRPCHandler) readConversationMetadataFromEndpoint(ctx context.Context, endpoint *ActiveLSEndpoint, id string) (*sessionWorkspaceMetadata, error) {
	var response struct {
		Metadata *sessionWorkspaceMetadata `json:"metadata"`
	}
	if err := c.readSessionWorkspaceRPC(ctx, endpoint, "GetConversationMetadata", map[string]string{"conversation_id": id}, &response); err != nil {
		return nil, err
	}
	if response.Metadata == nil {
		return nil, errors.New("GetConversationMetadata returned no metadata")
	}
	return response.Metadata, nil
}

func (c *ConnectRPCHandler) sessionWorkspaceConversation(ctx context.Context, cand LSCandidate, id string) (*ActiveLSEndpoint, *sessionWorkspaceMetadata, error) {
	endpoint, err := c.resolveCandidateEndpoint(ctx, cand)
	if err != nil {
		return nil, nil, err
	}
	metadata, err := c.readConversationMetadataFromEndpoint(ctx, endpoint, id)
	if err != nil {
		return nil, nil, err
	}
	return endpoint, metadata, nil
}

func (c *ConnectRPCHandler) sessionWorkspaceProject(ctx context.Context, endpoint *ActiveLSEndpoint, target string) (string, error) {
	var listed struct {
		ProjectIDs []string `json:"projectIds"`
	}
	if err := c.readSessionWorkspaceRPC(ctx, endpoint, "ListProjects", struct{}{}, &listed); err != nil {
		return "", err
	}
	if len(listed.ProjectIDs) == 0 {
		return "", errors.New("no existing project matches the target workspace")
	}
	ids := make(map[string]bool, len(listed.ProjectIDs))
	for _, id := range listed.ProjectIDs {
		if id == "" {
			return "", errors.New("ListProjects returned an empty project ID")
		}
		ids[id] = false
	}
	var read struct {
		Projects []struct {
			ID               string `json:"id"`
			ProjectResources struct {
				Resources []struct {
					FolderURI string `json:"folderUri"`
					GitFolder *struct {
						FolderURI string `json:"folderUri"`
					} `json:"gitFolder"`
				} `json:"resources"`
			} `json:"projectResources"`
		} `json:"projects"`
	}
	if err := c.readSessionWorkspaceRPC(ctx, endpoint, "ReadProjects", map[string]any{"ids": listed.ProjectIDs}, &read); err != nil {
		return "", err
	}
	var singleMatches []string
	var multiMatches []string
	for _, project := range read.Projects {
		if _, ok := ids[project.ID]; !ok {
			return "", errors.New("ReadProjects returned an unlisted project ID")
		}
		ids[project.ID] = true
		uniqueURIs := make(map[string]bool)
		for _, resource := range project.ProjectResources.Resources {
			folders := []string{resource.FolderURI}
			if resource.GitFolder != nil {
				folders = append(folders, resource.GitFolder.FolderURI)
			}
			for _, folder := range folders {
				if folder == "" {
					continue
				}
				uri, err := normalizeSessionWorkspaceURI(folder)
				if err != nil {
					continue
				}
				uniqueURIs[uri] = true
			}
		}
		if uniqueURIs[target] {
			if len(uniqueURIs) == 1 {
				singleMatches = append(singleMatches, project.ID)
			} else {
				multiMatches = append(multiMatches, project.ID)
			}
		}
	}
	for _, found := range ids {
		if !found {
			return "", errors.New("ReadProjects did not return every listed project")
		}
	}
	// Prefer an exact single-folder project over historical multi-folder projects.
	if len(singleMatches) == 1 {
		return singleMatches[0], nil
	}
	if len(singleMatches) > 1 {
		return "", errors.New("multiple projects match the target workspace directory")
	}
	if len(multiMatches) == 1 {
		return multiMatches[0], nil
	}
	if len(multiMatches) > 1 {
		return "", errors.New("multiple projects match the target workspace directory")
	}
	return "", errors.New("no existing project matches the target workspace")
}

func (c *ConnectRPCHandler) writeSessionWorkspaceProtoRPC(ctx context.Context, endpoint *ActiveLSEndpoint, method string, payload []byte) error {
	target := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", endpoint.Protocol, endpoint.Port, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/proto")
	req.Header.Set("Connect-Protocol-Version", "1")
	if endpoint.CSRFToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", endpoint.CSRFToken)
		req.Header.Set("X-CSRF-Token", endpoint.CSRFToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", method, resp.StatusCode)
	}
	return nil
}

// Keep both successful and error JSON bounded. Only the Connect not_found code
// proves absence; a bare HTTP 404 can mean an unsupported RPC route instead.
func (c *ConnectRPCHandler) readSessionWorkspaceRPC(ctx context.Context, endpoint *ActiveLSEndpoint, method string, payload, result any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%s request encoding failed", method)
	}
	target := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/%s", endpoint.Protocol, endpoint.Port, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%s request construction failed", method)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if endpoint.CSRFToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", endpoint.CSRFToken)
		req.Header.Set("X-CSRF-Token", endpoint.CSRFToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s request failed", method)
	}
	defer resp.Body.Close()
	const maxJSON = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil || len(data) > maxJSON {
		return fmt.Errorf("%s response unreadable or exceeds 4 MiB", method)
	}
	if resp.StatusCode != http.StatusOK {
		var rpcError struct {
			Code string `json:"code"`
		}
		if resp.StatusCode == http.StatusNotFound && json.Unmarshal(data, &rpcError) == nil && rpcError.Code == "not_found" && method == "GetConversationMetadata" {
			return errSessionWorkspaceNotFound
		}
		return fmt.Errorf("%s returned HTTP %d", method, resp.StatusCode)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("%s returned invalid JSON", method)
	}
	return nil
}

func sessionWorkspaceTarget(id, workspace string) (string, error) {
	if !session.IsValidSessionID(id) {
		return "", errors.New("invalid session ID")
	}
	dir := workspace
	if strings.HasPrefix(strings.ToLower(workspace), "file:") {
		var err error
		dir, err = sessionWorkspaceURIPath(workspace)
		if err != nil {
			return "", err
		}
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("workspace must be an absolute directory path or local file URI")
	}
	dir = filepath.Clean(dir)
	if err := scopedCheckDir(dir); err != nil {
		return "", errors.New("workspace must be an existing real directory")
	}
	return canonicalSessionWorkspaceURI(dir), nil
}

func normalizeSessionWorkspaceURI(raw string) (string, error) {
	dir, err := sessionWorkspaceURIPath(raw)
	if err != nil {
		return "", err
	}
	return canonicalSessionWorkspaceURI(dir), nil
}

func sessionWorkspaceURIPath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "file") || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("invalid workspace file URI")
	}
	dir := filepath.FromSlash(u.Path)
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		if runtime.GOOS != "windows" || strings.ContainsAny(u.Host, ":\\") {
			return "", errors.New("workspace file URI is not local")
		}
		dir = `\\` + u.Host + dir
	} else if runtime.GOOS == "windows" && len(dir) >= 3 && dir[0] == '\\' && dir[2] == ':' {
		dir = dir[1:]
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("workspace file URI must have an absolute path")
	}
	return filepath.Clean(dir), nil
}

func canonicalSessionWorkspaceURI(dir string) string {
	dir = filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(dir)
		dir = strings.ToUpper(volume) + dir[len(volume):]
	}
	// The legacy helper trims whitespace; exact matching must retain directory names.
	if uri := toWorkspaceFileURI(dir); uri != "" && dir == strings.TrimSpace(dir) {
		return uri
	}
	slash := filepath.ToSlash(dir)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}
