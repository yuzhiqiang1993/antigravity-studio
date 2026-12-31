package sessions

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

// EnrichUsage 为用量统计回填会话标题与所属项目目录，
// 先将子代理归并至父会话并剔除会话页不可见的幽灵/临时/墓碑会话，再基于同一份真实主会话集合聚合项目明细，
// 确保「按项目」与「按会话」的会话数、列表与展开下钻 100% 一致，最后收敛下发会话上限。
func (s *Service) EnrichUsage(ctx context.Context, stats *model.UsageStats, yield func(context.Context) error) error {
	if stats == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	if stats.SessionBuckets == nil {
		stats.SessionBuckets = []model.UsageSessionBucket{}
	}
	hasRoots := s != nil && (s.Paths != nil || len(s.RootsOverride) > 0)
	if len(stats.SessionBuckets) > 0 && hasRoots {
		lookup := usageLookup{ctx: ctx, service: s, yield: yield}
		metaMap, err := lookup.applyUsageSessionMetadata(stats.SessionBuckets)
		if err != nil {
			return err
		}
		stats.SessionBuckets = filterAndMergeCatalogSessions(stats.SessionBuckets, metaMap)
	}
	// 基于截断前的全量真实主会话聚合项目，既保项目统计准确，又避免孤立的后台临时请求制造空壳「未关联项目」。
	stats.ProjectBuckets = aggregateUsageProjects(stats.SessionBuckets)
	if len(stats.SessionBuckets) > maxUsageSessionBuckets {
		sortUsageSessionsForLimit(stats.SessionBuckets)
		stats.SessionBuckets = stats.SessionBuckets[:maxUsageSessionBuckets]
	}
	return ctx.Err()
}

// 按宿主复用索引和查库上限，批间只让行，不截断待归并的完整会话集合。
type usageLookup struct {
	ctx     context.Context
	service *Service
	yield   func(context.Context) error
}

func (q usageLookup) checkpoint(i int) error {
	if i > 0 && i%64 == 0 && q.yield != nil {
		return q.yield(q.ctx)
	}
	return q.ctx.Err()
}

func (q usageLookup) applyUsageSessionMetadata(buckets []model.UsageSessionBucket) (map[string]usageSessionMeta, error) {
	ids := make([]string, 0, len(buckets))
	seen := make(map[string]bool, len(buckets))
	for i := range buckets {
		if err := q.ctx.Err(); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(buckets[i].ID)
		if id == "" || seen[id] || !session.IsValidSessionID(id) {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}

	metaMap, err := q.lookupUsageSessionMetaBatch(ids)
	if err != nil {
		return nil, err
	}
	if err := q.resolveMissingUsageParentMeta(ids, metaMap); err != nil {
		return nil, err
	}

	for i := range buckets {
		if err := q.ctx.Err(); err != nil {
			return nil, err
		}
		b := &buckets[i]
		meta, ok := metaMap[b.ID]
		if !ok {
			if b.Title != "" {
				b.Title = cleanSessionDisplayTitle(b.Title)
			}
			continue
		}
		if meta.title != "" {
			b.Title = meta.title
		} else if b.Title != "" {
			b.Title = cleanSessionDisplayTitle(b.Title)
		}
		if meta.workspacePath != "" {
			b.WorkspacePath = meta.workspacePath
			b.WorkspaceName = workspaceDisplayName(meta.workspacePath)
		}
	}
	return metaMap, nil
}

func (q usageLookup) lookupUsageSessionMetaBatch(validIDs []string) (map[string]usageSessionMeta, error) {
	out := make(map[string]usageSessionMeta, len(validIDs))
	dbLookupsLeft := maxUsageSessionDBLookups
	for _, root := range q.service.roots() {
		if err := q.ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(root.RootDir) == "" {
			continue
		}
		if err := q.lookupUsageSessionMetaInRoot(root, validIDs, out, &dbLookupsLeft); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (q usageLookup) lookupUsageSessionMetaInRoot(
	root session.Root,
	validIDs []string,
	out map[string]usageSessionMeta,
	dbLookupsLeft *int,
) error {
	caches := &rootMetaCaches{
		sessions: q.service.State.Reader(),
		deleted:  session.LoadDeletedSessionIDs(root.RootDir),
	}
	caches.summary, _ = session.QuerySummaryTitlesBatchContext(q.ctx, filepath.Join(root.RootDir, session.SummaryDBName), validIDs)

	for i, id := range validIDs {
		if err := q.checkpoint(i); err != nil {
			return err
		}
		inspectUsageSessionInRoot(q.service, root, id, caches, out, dbLookupsLeft)
	}
	return q.ctx.Err()
}

func (q usageLookup) resolveMissingUsageParentMeta(ids []string, metaMap map[string]usageSessionMeta) error {
	parentByChild := make(map[string]string)
	parentQueries := make([]string, 0)
	parentSeen := make(map[string]bool)
	for i, id := range ids {
		if err := q.checkpoint(i); err != nil {
			return err
		}
		parentID := resolveTitleParentID(q.service.ParentSessionResolver, id, "")
		if parentID == "" || parentID == id || !session.IsValidSessionID(parentID) {
			continue
		}
		meta := metaMap[id]
		meta.parentID = parentID
		meta.isSubagent = true
		meta.inCatalog = false
		metaMap[id] = meta

		parentByChild[id] = parentID
		if _, known := metaMap[parentID]; known || parentSeen[parentID] {
			continue
		}
		parentSeen[parentID] = true
		parentQueries = append(parentQueries, parentID)
	}
	if len(parentQueries) > 0 {
		parents, err := q.lookupUsageSessionMetaBatch(parentQueries)
		if err != nil {
			return err
		}
		for pid, pmeta := range parents {
			metaMap[pid] = pmeta
		}
	}
	for childID, parentID := range parentByChild {
		parent, ok := metaMap[parentID]
		if !ok {
			continue
		}
		child := metaMap[childID]
		if child.title == "" && parent.title != "" {
			child.title = parent.title
		}
		if child.workspacePath == "" && parent.workspacePath != "" {
			child.workspacePath = parent.workspacePath
		}
		metaMap[childID] = child
	}
	return q.ctx.Err()
}
