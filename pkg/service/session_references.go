package service

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	maxSessionStateBytes = statedb.MaxSessionStateBytes
	layoutKeyPrefix      = statedb.LayoutKeyPrefix
)

type sessionReferences struct {
	byID       map[string]map[string]bool
	incomplete bool
}

func (r *sessionReferences) add(id, source string) {
	id = strings.TrimSpace(id)
	if !session.IsValidSessionID(id) {
		return
	}
	if r.byID[id] == nil {
		r.byID[id] = make(map[string]bool)
	}
	r.byID[id][source] = true
}

func collectSessionReferences(s *StudioService, parentCtx ...context.Context) sessionReferences {
	return collectSessionReferencesWithSummaries(s, nil, parentCtx...)
}

func collectSessionReferencesWithSummaries(s *StudioService, summaries map[string]map[string]appSessionRow, parentCtx ...context.Context) sessionReferences {
	r := sessionReferences{byID: make(map[string]map[string]bool)}
	baseCtx := s.operationContext()
	if len(parentCtx) > 0 && parentCtx[0] != nil {
		baseCtx = parentCtx[0]
	}
	ctx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()

	hostRefs := statedb.CollectHostStateReferences(ctx, &s.sessionMgr.stateRefCache)
	r.incomplete = hostRefs.Incomplete
	for id, sources := range hostRefs.ByID {
		for src := range sources {
			r.add(id, src)
		}
	}

	for _, root := range sessionRoots(s) {
		if ctx.Err() != nil {
			r.incomplete = true
			break
		}
		if root.sourceType != model.SessionSourceCLI {
			continue
		}
		cliIDs, cliErr := session.ReadCLIHistoryRefs(ctx, filepath.Join(root.rootDir, "history.jsonl"), &s.sessionMgr.cliHistoryRefCache)
		for _, id := range cliIDs {
			r.add(id, model.SessionSourceCLI)
		}
		if cliErr != nil {
			r.incomplete = true
		}

		dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
		rows, loaded := summaries[dbPath]
		var err error
		if !loaded {
			rows, err = session.LoadSummaryRows(dbPath)
			if err == nil && summaries != nil {
				summaries[dbPath] = rows
			}
		}
		if err == nil {
			for id := range rows {
				r.add(id, model.SessionSourceCLI)
			}
		}
	}
	return r
}
