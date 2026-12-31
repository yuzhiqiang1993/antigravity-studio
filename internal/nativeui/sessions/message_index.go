package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

type lineSpan struct {
	start, size int64
}

// 只索引行位置，正文按需读取。超长行仍按原解析器的上限跳过。
func walkStepHeaders(ctx context.Context, src *io.SectionReader, visit func(stepHeader, lineSpan) error) error {
	r := bufio.NewReaderSize(src, 64<<10)
	var start int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, large, err := session.ReadJSONLLine(r, messageLineLimit)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		end, err := src.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		end -= int64(r.Buffered())
		span := lineSpan{start, end - start}
		start = end
		var header stepHeader
		if large || json.Unmarshal(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")), &header) != nil || header.Index == nil || *header.Index < 0 {
			continue
		}
		if err := visit(header, span); err != nil {
			return err
		}
	}
}

// 同一消息弹窗内共享只读索引，重载时重新核对文件身份与数据库步骤。
type messageIndex struct {
	info   os.FileInfo
	branch messageBranch
	full   fullIndex
}

func sameSnapshot(a, b os.FileInfo) bool {
	return a != nil && b != nil && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}

func (i *messageIndex) prepare(ctx context.Context, dir string, file *os.File, info os.FileInfo) error {
	steps := session.ReadTranscriptSteps(ctx, dir)
	if sameSnapshot(info, i.info) && (steps == nil) == (i.branch.steps == nil) && maps.Equal(steps, i.branch.steps) {
		return ctx.Err()
	}
	branch, err := currentBranch(ctx, steps, io.NewSectionReader(file, 0, info.Size()))
	if err != nil {
		return err
	}
	i.info, i.branch = info, branch
	return nil
}

type fullIndex struct {
	info  os.FileInfo
	spans map[int64][]lineSpan
}

type fullTranscript struct {
	fullIndex
	dir, rel string
	file     *os.File
	tried    bool
}

func (f *fullTranscript) close() {
	if f.file != nil {
		_ = f.file.Close()
	}
}

func (f *fullTranscript) open(ctx context.Context) bool {
	if f.tried {
		return f.spans != nil
	}
	f.tried = true
	cached := f.fullIndex
	f.fullIndex = fullIndex{}
	info, err := os.Lstat(filepath.Join(f.dir, f.rel))
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f.file, err = os.OpenInRoot(f.dir, f.rel)
	if err != nil {
		return false
	}
	info, err = f.file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if sameSnapshot(info, cached.info) {
		f.fullIndex = cached
		return true
	}
	spans := make(map[int64][]lineSpan)
	count := 0
	err = walkStepHeaders(ctx, io.NewSectionReader(f.file, 0, info.Size()), func(h stepHeader, span lineSpan) error {
		switch h.Type {
		case "USER_INPUT", "PLANNER_RESPONSE", "MODEL":
			if count >= 100000 {
				return os.ErrInvalid
			}
			spans[*h.Index] = append(spans[*h.Index], span)
			count++
		}
		return nil
	})
	if err != nil {
		return false
	}
	f.fullIndex = fullIndex{info, spans}
	return true
}

// 撤回后步骤号可能复用。角色、来源和创建时间均相同且唯一时才补全，歧义时保留摘要。
func (f *fullTranscript) restore(ctx context.Context, record *transcriptRecord) bool {
	if record.Index == nil || !f.open(ctx) {
		return false
	}
	var content json.RawMessage
	for _, span := range f.spans[*record.Index] {
		if ctx.Err() != nil {
			return false
		}
		line := make([]byte, span.size)
		if _, err := f.file.ReadAt(line, span.start); err != nil {
			return false
		}
		var row transcriptRecord
		if json.Unmarshal(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")), &row) != nil {
			return false
		}
		if row.Index == nil || *row.Index != *record.Index || row.Type != record.Type || row.Role != record.Role ||
			row.Source != record.Source || row.Created != record.Created {
			continue
		}
		if content != nil || len(row.Content) == 0 || slices.Contains(row.Truncated, "content") {
			return false
		}
		content = row.Content
	}
	if content == nil {
		return false
	}
	record.Content = content
	return true
}

// 没有数据库的旧版转录也可能追加撤回后的分支。只有显式复用用户步骤才截断，
// 不能用步骤号回退推断撤回，工具及并发回复本来就可能乱序或分段写入。
type branchCut struct {
	index, start int64
}

type messageBranch struct {
	steps session.TranscriptSteps
	cuts  []branchCut
}

func (b *messageBranch) boundary(index int64) int64 {
	i := sort.Search(len(b.cuts), func(i int) bool { return b.cuts[i].index > index })
	if i == 0 {
		return 0
	}
	return b.cuts[i-1].start
}

func (h stepHeader) user() bool {
	return h.Type == "USER_INPUT" || h.Type == "USER" || (h.Type == "" || h.Type == "MESSAGE") && strings.EqualFold(h.Role, "user")
}

func (b *messageBranch) visible(h stepHeader, start int64) bool {
	return h.Index == nil || *h.Index < 0 || start >= b.boundary(*h.Index) && b.steps.Contains(*h.Index, h.Created, h.user())
}

func currentBranch(ctx context.Context, steps session.TranscriptSteps, src *io.SectionReader) (messageBranch, error) {
	branch := messageBranch{steps: steps}
	type anchor struct {
		start int64
		stamp string
	}
	users := make(map[int64]anchor)
	var highest int64
	err := walkStepHeaders(ctx, src, func(h stepHeader, span lineSpan) error {
		idx := *h.Index
		if !h.user() || h.Source != "" && h.Source != "USER" && h.Source != "USER_EXPLICIT" {
			highest = max(highest, idx)
			return nil
		}
		old, seen := users[idx]
		if seen && old.start >= branch.boundary(idx) && (highest > idx || old.stamp != h.Created) &&
			(old.stamp == "" || old.stamp != h.Created) && branch.steps.Contains(idx, h.Created, true) {
			n := sort.Search(len(branch.cuts), func(i int) bool { return branch.cuts[i].index >= idx })
			branch.cuts = append(branch.cuts[:n], branchCut{idx, span.start})
			highest = idx
		}
		if !seen && len(users) >= 100000 {
			return os.ErrInvalid
		}
		if len(h.Created) > 128 {
			return os.ErrInvalid
		}
		users[idx] = anchor{span.start, h.Created}
		highest = max(highest, idx)
		return nil
	})
	return branch, err
}
