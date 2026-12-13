package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network/nodecheck"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// RunNodeCheckSupervisor 仅供桌面自启动的监护子进程使用，不注册为 RPC。
func RunNodeCheckSupervisor() bool { return nodecheck.RunSupervisor() }

type nodeCheckCoordinator struct {
	mu              sync.Mutex
	hydrated        bool
	profiles        map[string]nodecheck.Source
	kernels         map[string]model.NodeCheckKernel
	automaticKernel string
	manualProfiles  []nodecheck.Source
	manualKernels   []string
	cancel          context.CancelFunc
	snapshot        model.NodeCheckSnapshot
	lastEvent       time.Time
}

const maxPersistedNodeCheckBytes = 4 << 20

func (n *nodeCheckCoordinator) hydrateLocked(paths *store.AppDataPaths) {
	if n.hydrated {
		return
	}
	n.hydrated = true
	if n.snapshot.RunID != 0 || paths == nil {
		return
	}
	raw, err := os.ReadFile(paths.NodeCheckSnapshotFile())
	if err != nil || len(raw) == 0 || len(raw) > maxPersistedNodeCheckBytes {
		return
	}
	var saved model.NodeCheckSnapshot
	if json.Unmarshal(raw, &saved) != nil || saved.Stage != "completed" || len(saved.Results) == 0 {
		return
	}
	if saved.RunID < 1 {
		saved.RunID = 1
	}
	if saved.Revision < 1 {
		saved.Revision = 1
	}
	saved.Error = ""
	n.snapshot = saved
}

func persistNodeCheckSnapshot(paths *store.AppDataPaths, snapshot model.NodeCheckSnapshot) {
	if paths == nil || snapshot.Stage != "completed" || len(snapshot.Results) == 0 {
		return
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		log.Printf("[NodeCheck] 序列化脱敏体检结果失败: %v", err)
		return
	}
	if err := store.WriteFileAtomically(paths.NodeCheckSnapshotFile(), payload, true); err != nil {
		log.Printf("[NodeCheck] 写入脱敏体检结果失败: %v", err)
	}
}

func (n *nodeCheckCoordinator) addProfile(source nodecheck.Source) model.NodeCheckSource {
	if n.profiles == nil {
		n.profiles = make(map[string]nodecheck.Source)
	}
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("profile:"+source.Path)).String()
	n.profiles[id] = source
	return model.NodeCheckSource{ID: id, Label: source.Label, Client: source.Client}
}

func (n *nodeCheckCoordinator) addKernel(path string) model.NodeCheckKernel {
	if n.kernels == nil {
		n.kernels = make(map[string]model.NodeCheckKernel)
	}
	item := model.NodeCheckKernel{ID: uuid.NewSHA1(uuid.NameSpaceURL, []byte("kernel:"+path)).String(), Path: path, Automatic: nodecheck.AutomaticKernel(path)}
	n.kernels[item.ID] = item
	return item
}

func (s *StudioService) nodeCheckDirectAllowed() bool {
	if s.configStore == nil {
		return false
	}
	cfg := s.configStore.ReadOnlySnapshot()
	return cfg != nil && network.NodeCheckDirectAllowed(cfg.OutboundProxy, s.gatewayPort())
}

// DiscoverNodeSources 只查找本机配置和内核，不执行内核或更新订阅。
func (s *StudioService) DiscoverNodeSources() model.NodeCheckSources {
	profiles, kernels := nodecheck.Discover(s.operationContext(), store.ReadFlClashProfileLabels)
	direct := s.nodeCheckDirectAllowed()
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	n.profiles = nil
	n.kernels = nil
	n.automaticKernel = ""
	out := model.NodeCheckSources{DirectAllowed: direct, Profiles: []model.NodeCheckSource{}, Kernels: []model.NodeCheckKernel{}}
	seen := map[string]bool{}
	for _, source := range append(profiles, n.manualProfiles...) {
		if !seen[source.Path] {
			seen[source.Path] = true
			out.Profiles = append(out.Profiles, n.addProfile(source))
		}
	}
	for _, path := range append(kernels, n.manualKernels...) {
		if !seen[path] && nodecheck.ValidKernel(path) {
			seen[path] = true
			item := n.addKernel(path)
			if item.Automatic && n.automaticKernel == "" {
				n.automaticKernel = path
			}
			out.Kernels = append(out.Kernels, item)
		}
	}
	return out
}

func (s *StudioService) pickNodeFile(title string, filters []mygo.FileFilter) (string, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Filters: filters})
	if err != nil {
		return "", errors.New("file selection failed")
	}
	if len(paths) == 0 || paths[0] == "" {
		return "", nil
	}
	path, err := filepath.EvalSymlinks(paths[0])
	if err != nil {
		return "", errors.New("invalid local file")
	}
	return path, nil
}

// SelectNodeConfig 通过系统选择器追加一个本地 YAML 配置。
func (s *StudioService) SelectNodeConfig() (*model.NodeCheckSource, error) {
	path, err := s.pickNodeFile("Clash / Mihomo", []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yaml", "yml"}}})
	if err != nil || path == "" {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid local profile")
	}
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	for id, src := range n.profiles {
		if src.Path == path {
			return &model.NodeCheckSource{ID: id, Label: src.Label, Client: src.Client}, nil
		}
	}
	src := nodecheck.ManualSource(path)
	n.manualProfiles = append(n.manualProfiles, src)
	item := n.addProfile(src)
	return &item, nil
}

// SelectNodeKernel 手选独立内核，直到用户开始体检才执行。
func (s *StudioService) SelectNodeKernel() (*model.NodeCheckKernel, error) {
	path, err := s.pickNodeFile("Mihomo", nil)
	if err != nil || path == "" {
		return nil, err
	}
	if !nodecheck.ValidKernel(path) {
		return nil, errors.New("invalid local kernel")
	}
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	if !slices.Contains(n.manualKernels, path) {
		n.manualKernels = append(n.manualKernels, path)
	}
	item := n.addKernel(path)
	return &item, nil
}

// StartNodeCheck 从直连、本地配置或本机端口中选择一种检查，失败不切换出站方式。
func (s *StudioService) StartNodeCheck(req model.NodeCheckRequest) (model.NodeCheckSnapshot, error) {
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hydrateLocked(s.paths)
	if n.cancel != nil || n.snapshot.Error == "cleanup" {
		return n.snapshot, errors.New("node check unavailable")
	}
	plan := nodecheck.Plan{
		Direct: req.Direct, DirectAllowed: s.nodeCheckDirectAllowed,
		Ports: strings.TrimSpace(req.Ports), GatewayPort: s.gatewayPort, Regions: &s.antigravityRegions,
		Active: func() bool {
			return s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil && s.proxyServer.GetInFlightRegistry().ActiveCount() > 0
		},
	}
	if req.Direct || plan.Ports != "" {
		if len(req.SourceIDs) != 0 || req.KernelID != "" || (req.Direct && plan.Ports != "") {
			return n.snapshot, errors.New("mixed node sources")
		}
	} else {
		if req.KernelID != "" {
			plan.Kernel = n.kernels[req.KernelID].Path
			if !nodecheck.ValidKernel(plan.Kernel) {
				return n.snapshot, errors.New("invalid local kernel")
			}
		} else if n.automaticKernel != "" && nodecheck.AutomaticKernel(n.automaticKernel) {
			plan.Kernel = n.automaticKernel
		}
		if len(req.SourceIDs) == 0 || len(req.SourceIDs) > 512 {
			return n.snapshot, errors.New("invalid node source")
		}
		seen := map[string]bool{}
		for _, id := range req.SourceIDs {
			source, ok := n.profiles[id]
			if !ok || seen[id] {
				return n.snapshot, errors.New("invalid node source")
			}
			seen[id] = true
			plan.Sources = append(plan.Sources, source)
		}
	}
	ctx, cancel := context.WithCancel(s.operationContext())
	plan.Progress = func(p model.NodeCheckSnapshot) { s.reportNodeCheck(p, false) }
	if !s.spawnBackground(true, false, func(context.Context) {
		defer cancel()
		result := plan.Run(ctx)
		s.reportNodeCheck(result, true)
	}) {
		cancel()
		return n.snapshot, errors.New("node check unavailable")
	}
	n.cancel = cancel
	n.snapshot = model.NodeCheckSnapshot{RunID: n.snapshot.RunID + 1, Revision: 1, Stage: "preparing", Results: []model.NodeCheckResult{}}
	return n.snapshot, nil
}

func (s *StudioService) reportNodeCheck(next model.NodeCheckSnapshot, final bool) {
	n := &s.nodeChecks
	n.mu.Lock()
	prev := n.snapshot
	if !final && prev.Stage == "cancelling" {
		n.mu.Unlock()
		return
	}
	if final {
		n.cancel = nil
		next.Active = nil
		next.Recent = nil
		switch {
		case next.Error == "cleanup":
			next.Stage = "failed"
		case prev.Stage == "cancelling" || s.lifecycle.isClosed():
			next.Stage, next.Error, next.Results = "cancelled", "", nil
		case next.Error != "":
			next.Stage = "failed"
		default:
			next.Stage = "completed"
			next.CheckedAt = time.Now().UnixMilli()
		}
	}
	if next.Results == nil {
		next.Results = []model.NodeCheckResult{}
	}
	next.RunID, next.Revision = prev.RunID, prev.Revision+1
	n.snapshot = next
	shouldPersist := final && next.Stage == "completed" && len(next.Results) > 0
	send := final || next.Stage != prev.Stage || next.Completed != prev.Completed || time.Since(n.lastEvent) >= 150*time.Millisecond
	if send {
		n.lastEvent = time.Now()
	}
	n.mu.Unlock()
	if shouldPersist {
		persistNodeCheckSnapshot(s.paths, next)
	}
	if send && s.eventBus != nil {
		emitToMainWindow(s.eventBus, MyGoEventNodeCheckProgress, next)
	}
}

// CancelNodeCheck 只取消指定任务，待临时进程回收后发布终态。
func (s *StudioService) CancelNodeCheck(runID int64) model.NodeCheckSnapshot {
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.snapshot.RunID == runID && n.cancel != nil && n.snapshot.Stage != "cancelling" {
		n.snapshot.Stage = "cancelling"
		n.snapshot.Revision++
		n.cancel()
	}
	return n.snapshot
}

// GetNodeCheckSnapshot 恢复当前任务或最近一次已完成并持久化的脱敏结果，不触发探测。
func (s *StudioService) GetNodeCheckSnapshot() model.NodeCheckSnapshot {
	n := &s.nodeChecks
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hydrateLocked(s.paths)
	if n.snapshot.RunID == 0 {
		return model.NodeCheckSnapshot{Stage: "idle", Results: []model.NodeCheckResult{}}
	}
	return n.snapshot
}
