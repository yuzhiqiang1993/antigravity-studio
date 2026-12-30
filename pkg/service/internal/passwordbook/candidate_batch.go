package passwordbook

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

var (
	ErrCandidateTarget   = errors.New("unknown or ambiguous candidate account")
	ErrCandidateConflict = errors.New("candidate missing or replacement already present")
)

type CandidateRequest struct {
	Accounts []string `json:"accounts"`
	Proxies  []string `json:"proxies,omitempty"`
	From     string   `json:"from,omitempty"`
	Confirm  bool     `json:"confirm,omitempty"`
}

// CandidateResult 只返回本机备选。非本机的历史记录保留在原列表中。
type CandidateResult struct {
	AccountID  string                     `json:"account_id,omitempty"`
	EntryID    string                     `json:"entry_id,omitempty"`
	Candidates []model.BrowserCustomProxy `json:"candidates"`
	OtherCount int                        `json:"other_count,omitempty"`
	Changed    bool                       `json:"changed"`
}

func localCandidate(raw string) (model.BrowserCustomProxy, error) {
	protocol, addr, full := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), "://")
	host := model.LoopbackIPv4
	if full {
		var err error
		host, addr, err = net.SplitHostPort(addr)
		if err != nil || !model.IsLoopbackHost(host) || protocol != "http" && protocol != "socks5" {
			return model.BrowserCustomProxy{}, ErrProfile
		}
	} else {
		protocol, addr = "http", protocol
	}
	port, err := strconv.ParseUint(addr, 10, 16)
	if err != nil || port == 0 {
		return model.BrowserCustomProxy{}, ErrProfile
	}
	return model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocol(protocol), Host: host, Port: int(port)}, nil
}

func (req CandidateRequest) parse(action string, gateway int) (items []model.BrowserCustomProxy, from model.BrowserCustomProxy, err error) {
	switch action {
	case "list":
		if len(req.Proxies) != 0 || req.From != "" || req.Confirm {
			err = ErrProfile
		}
		return
	case "add", "delete":
		if len(req.Proxies) == 0 || req.From != "" {
			return nil, from, ErrProfile
		}
	case "update":
		from, err = localCandidate(req.From)
		if err != nil || len(req.Proxies) != 1 {
			return nil, from, ErrProfile
		}
	default:
		return nil, from, ErrProfile
	}
	for _, raw := range req.Proxies {
		item, e := localCandidate(raw)
		if e != nil || action != "delete" && item.Port == gateway {
			return nil, from, ErrProfile
		}
		if !slices.Contains(items, item) {
			items = append(items, item)
		}
		if len(items) > maxProxyCandidates {
			return nil, from, ErrProfile
		}
	}
	return items, from, nil
}

// 与密码本界面按邮箱关联的规则一致；也支持已存在的独立密码本条目（按 entry ID 或邮箱匹配）。
func candidateAccounts(targets []string, accounts []model.AccountInfo, rows []record) ([]Entry, error) {
	if len(targets) == 0 {
		return nil, ErrCandidateTarget
	}
	var result []Entry
	seen := map[string]string{}
	for _, raw := range targets {
		target := strings.TrimSpace(raw)
		e, err := resolveCandidateTarget(target, accounts, rows)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(e.Email)
		identity := e.AccountID
		if identity == "" {
			identity = "entry:" + e.ID
		}
		if prev, ok := seen[key]; ok {
			if prev != identity {
				return nil, ErrCandidateTarget
			}
			continue
		}
		seen[key] = identity
		result = append(result, e)
	}
	return result, nil
}

func resolveCandidateTarget(target string, accounts []model.AccountInfo, rows []record) (Entry, error) {
	if target == "" {
		return Entry{}, ErrCandidateTarget
	}
	var e Entry
	for i := range accounts {
		a := &accounts[i]
		email := strings.TrimSpace(a.Profile.Email)
		if a.ID != target && !strings.EqualFold(email, target) {
			continue
		}
		if e.AccountID != "" || a.ID == "" || !model.IsValidAccountEmail(email) {
			return Entry{}, ErrCandidateTarget
		}
		e = Entry{AccountID: a.ID, Email: email}
	}
	if e.AccountID != "" {
		return e, nil
	}
	for i := range rows {
		r := rows[i]
		email := strings.TrimSpace(r.Email)
		if r.ID != target && !strings.EqualFold(email, target) {
			continue
		}
		if e.ID != "" || r.ID == "" || !model.IsValidAccountEmail(email) {
			return Entry{}, ErrCandidateTarget
		}
		e = Entry{ID: r.ID, AccountID: r.AccountID, Email: email}
	}
	if e.ID == "" {
		return Entry{}, ErrCandidateTarget
	}
	return e, nil
}

func changeCandidates(action string, current, items []model.BrowserCustomProxy, from model.BrowserCustomProxy) ([]model.BrowserCustomProxy, error) {
	switch action {
	case "list":
		return current, nil
	case "add":
		return normalizeCandidates(append(slices.Clone(current), items...))
	case "update":
		i := slices.Index(current, from)
		if i < 0 || from != items[0] && slices.Contains(current, items[0]) {
			return nil, ErrCandidateConflict
		}
		next := slices.Clone(current)
		next[i] = items[0]
		return next, nil
	case "delete":
		for _, p := range items {
			if !slices.Contains(current, p) {
				return nil, ErrCandidateConflict
			}
		}
		return slices.DeleteFunc(slices.Clone(current), func(p model.BrowserCustomProxy) bool { return slices.Contains(items, p) }), nil
	}
	return nil, ErrProfile
}

func candidateRow(rows []record, target Entry) (int, error) {
	idx := -1
	for i, r := range rows {
		if target.AccountID == "" && target.ID != "" {
			if r.ID == target.ID {
				return i, nil
			}
			continue
		}
		sameEmail := strings.EqualFold(strings.TrimSpace(r.Email), target.Email)
		if !sameEmail && r.AccountID != target.AccountID {
			continue
		}
		if !sameEmail || idx >= 0 || r.AccountID != "" && r.AccountID != target.AccountID {
			return -1, ErrCandidateTarget
		}
		idx = i
	}
	return idx, nil
}

// ApplyCandidates 使用短生命周期会话，整批校验完成后只提交一次。并发修改由 write 的密文比对拦截。
func ApplyCandidates(ctx context.Context, paths *store.AppDataPaths, accounts []model.AccountInfo, gateway int, action string, req CandidateRequest, master string) ([]CandidateResult, error) {
	items, from, err := req.parse(action, gateway)
	if err != nil {
		return nil, err
	}
	if len(req.Accounts) == 0 {
		return nil, ErrCandidateTarget
	}
	b := New(paths)
	defer b.Lock()
	exists, protected, err := b.InspectFile()
	if err != nil {
		return nil, err
	}
	var rows []record
	if exists {
		if err = b.openForOperation(ctx, master, protected, false); err != nil {
			return nil, err
		}
		rows, err = b.records()
		if err != nil {
			return nil, err
		}
		defer wipe(rows)
	}
	targets, err := candidateAccounts(req.Accounts, accounts, rows)
	if err != nil {
		return nil, err
	}
	var results []CandidateResult
	changed := false
	for _, target := range targets {
		i, err := candidateRow(rows, target)
		if err != nil {
			return nil, err
		}
		var prev []model.BrowserCustomProxy
		if i >= 0 {
			prev = rows[i].Candidates
		}
		next, err := changeCandidates(action, prev, items, from)
		if err != nil {
			return nil, err
		}
		result := CandidateResult{AccountID: target.AccountID, EntryID: target.ID, Changed: !slices.Equal(prev, next), Candidates: []model.BrowserCustomProxy{}}
		if i >= 0 && result.EntryID == "" {
			result.EntryID = rows[i].ID
		}
		for _, p := range next {
			if model.IsLoopbackHost(p.Host) && (p.Protocol == "http" || p.Protocol == "socks5") {
				result.Candidates = append(result.Candidates, p)
			} else {
				result.OtherCount++
			}
		}
		results = append(results, result)
		if !result.Changed {
			continue
		}
		changed = true
		if i < 0 {
			target.ID = uuid.NewString()
			i = len(rows)
			rows = append(rows, record{Entry: target})
			results[len(results)-1].EntryID = target.ID
		}
		r := &rows[i]
		r.Candidates = next
		r.HasPassword, r.HasProxyCandidates = len(r.Password) > 0, len(next) > 0
		// 仅有备选的空壳不留空记录。其他资料和浏览器绑定一律保留。
		if r.Empty() && len(r.Seed) == 0 {
			rows = slices.Delete(rows, i, i+1)
		}
	}
	if changed {
		if err = b.writeCandidateBatch(ctx, rows); err != nil {
			return nil, err
		}
	}
	return results, nil
}

// 首次追加也只写最终记录，不先创建空密码本。若另一会话已抢先创建，回收本次的设备密钥。
func (b *Book) writeCandidateBatch(ctx context.Context, rows []record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.data != nil {
		return b.write(rows, b.data[:headerSize])
	}
	key, header, err := createDeviceKey()
	if err != nil {
		return err
	}
	b.key = key
	if err := b.write(rows, header); err != nil {
		removeDeviceKey(header)
		return err
	}
	return nil
}
