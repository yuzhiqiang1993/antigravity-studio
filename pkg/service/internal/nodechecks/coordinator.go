package nodechecks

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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network/nodecheck"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Coordinator 管理本次运行的来源、内核、取消与最后一次完整报告。
type Coordinator struct {
	Paths       *store.AppDataPaths
	Tasks       *lifecycle.Group
	Config      *store.ConfigStore
	Clients     *network.Registry
	Regions     *network.AntigravityRegionCache
	Window      func() *mygo.Window
	GatewayPort func() int
	Active      func() bool
	Emit        func(model.NodeCheckSnapshot)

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

func (n *Coordinator) hydrateLocked(paths *store.AppDataPaths) {
	if n.hydrated {
		return
	}
	n.hydrated = true
	if n.snapshot.RunID != 0 || paths == nil {
		return
	}
	file, err := os.Open(paths.NodeCheckSnapshotFile())
	if err != nil {
		return
	}
	defer file.Close()
	raw, exceeded, err := limitio.Read(file, maxPersistedNodeCheckBytes)
	if err != nil || exceeded || len(raw) == 0 {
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

func (n *Coordinator) addProfile(source nodecheck.Source) model.NodeCheckSource {
	if n.profiles == nil {
		n.profiles = make(map[string]nodecheck.Source)
	}
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("profile:"+source.Path)).String()
	n.profiles[id] = source
	return model.NodeCheckSource{ID: id, Label: source.Label, Client: source.Client}
}

func (n *Coordinator) addKernel(path string) model.NodeCheckKernel {
	if n.kernels == nil {
		n.kernels = make(map[string]model.NodeCheckKernel)
	}
	item := model.NodeCheckKernel{ID: uuid.NewSHA1(uuid.NameSpaceURL, []byte("kernel:"+path)).String(), Path: path, Automatic: nodecheck.AutomaticKernel(path)}
	n.kernels[item.ID] = item
	return item
}

func (n *Coordinator) directAllowed() bool {
	if n.Config == nil {
		return false
	}
	cfg := n.Config.ReadOnlySnapshot()
	return cfg != nil && n.Clients.NodeCheckDirectAllowed(cfg.OutboundProxy, n.GatewayPort())
}

// DiscoverNodeSources 只查找本机配置和内核，不执行内核或更新订阅。
func (n *Coordinator) DiscoverNodeSources() model.NodeCheckSources {
	profiles, kernels := nodecheck.Discover(n.Tasks.OperationContext(), nodecheck.ReadFlClashProfileLabels)
	direct := n.directAllowed()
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

func (n *Coordinator) pickNodeFile(title string, filters []mygo.FileFilter) (string, error) {
	win := n.Window()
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
func (n *Coordinator) SelectNodeConfig() (*model.NodeCheckSource, error) {
	path, err := n.pickNodeFile("Clash / Mihomo", []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yaml", "yml"}}})
	if err != nil || path == "" {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid local profile")
	}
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
func (n *Coordinator) SelectNodeKernel() (*model.NodeCheckKernel, error) {
	path, err := n.pickNodeFile("Mihomo", nil)
	if err != nil || path == "" {
		return nil, err
	}
	if !nodecheck.ValidKernel(path) {
		return nil, errors.New("invalid local kernel")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if !slices.Contains(n.manualKernels, path) {
		n.manualKernels = append(n.manualKernels, path)
	}
	item := n.addKernel(path)
	return &item, nil
}

// StartNodeCheck 从直连、本地配置或本机端口中选择一种检查，失败不切换出站方式。
func (n *Coordinator) StartNodeCheck(req model.NodeCheckRequest) (model.NodeCheckSnapshot, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hydrateLocked(n.Paths)
	if n.cancel != nil || n.snapshot.Error == "cleanup" {
		return n.snapshot, errors.New("node check unavailable")
	}
	plan := nodecheck.Plan{
		Direct: req.Direct, DirectAllowed: n.directAllowed,
		Ports: strings.TrimSpace(req.Ports), GatewayPort: n.GatewayPort, Regions: n.Regions,
		Active: n.Active,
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
	ctx, cancel := context.WithCancel(n.Tasks.OperationContext())
	plan.Progress = func(p model.NodeCheckSnapshot) { n.report(p, false) }
	if !n.Tasks.Spawn(true, false, func(context.Context) {
		defer cancel()
		result := plan.Run(ctx)
		n.report(result, true)
	}) {
		cancel()
		return n.snapshot, errors.New("node check unavailable")
	}
	n.cancel = cancel
	n.snapshot = model.NodeCheckSnapshot{RunID: n.snapshot.RunID + 1, Revision: 1, Stage: "preparing", Results: []model.NodeCheckResult{}}
	return n.snapshot, nil
}

func (n *Coordinator) report(next model.NodeCheckSnapshot, final bool) {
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
		case prev.Stage == "cancelling" || n.Tasks.IsClosed():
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
		persistNodeCheckSnapshot(n.Paths, next)
	}
	if send && n.Emit != nil {
		n.Emit(next)
	}
}

// CancelNodeCheck 只取消指定任务，待临时进程回收后发布终态。
func (n *Coordinator) CancelNodeCheck(runID int64) model.NodeCheckSnapshot {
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
func (n *Coordinator) GetNodeCheckSnapshot() model.NodeCheckSnapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hydrateLocked(n.Paths)
	if n.snapshot.RunID == 0 {
		return model.NodeCheckSnapshot{Stage: "idle", Results: []model.NodeCheckResult{}}
	}
	return n.snapshot
}
