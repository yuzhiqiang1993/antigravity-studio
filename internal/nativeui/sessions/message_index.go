package sessions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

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

type fullTranscript struct {
	dir, rel string
	file     *os.File
	spans    map[int64][]lineSpan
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
	f.spans = spans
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
