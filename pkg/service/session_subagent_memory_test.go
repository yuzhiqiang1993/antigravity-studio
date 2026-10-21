package service

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestSessionSubagentMarkerLines(t *testing.T) {
	longLine := strings.Repeat("x", 128*1024)
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"empty", "", false},
		{"blank lines", "\n\n\n\n\n", false},
		{"ordinary", "ordinary transcript\n", false},
		{"parent reply", "reply to your parent", true},
		{"specialized", "You are a specialized worker\n", true},
		{"agent", "You are an agent\n", true},
		{"coordinator", "pipeline coordinator\n", true},
		{"task context", "**Task**: work **Additional Context**: info\n", true},
		{"context task reverse order", "**Additional Context**: info **Task**: work", true},
		{"task only", "**Task**: work\n", false},
		{"context only", "**Additional Context**: info\n", false},
		{"different lines", "**Task**: work\n**Additional Context**: info\n", false},
		{"case sensitive", "you are an agent\nReply to your parent\nPipeline coordinator", false},
		{"CRLF", "one\r\ntwo\r\nthree\r\nfour\r\nYou are an agent\r\n", true},
		{"CR is not a line boundary", "**Task**: work\r**Additional Context**: info", true},
		{"fifth line", "one\ntwo\nthree\nfour\nYou are an agent\nordinary\n", true},
		{"fifth line EOF", "one\ntwo\nthree\nfour\nYou are an agent", true},
		{"sixth line ignored", "one\ntwo\nthree\nfour\nfive\nYou are an agent", false},
		{"blank lines count", "\n\n\n\n\nreply to your parent", false},
		{"long line marker at end", longLine + "You are an agent\n", true},
		{"long fifth line EOF", "one\ntwo\nthree\nfour\n" + longLine + "pipeline coordinator", true},
		{"long line before marker", longLine + "\nYou are a specialized worker", true},
		{"long line without marker", longLine, false},
		{"long sixth line ignored", "one\ntwo\nthree\nfour\nfive\n" + longLine + "You are an agent", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := transcriptHasSubagentMarker(strings.NewReader(tt.text))
			if got != tt.want {
				t.Fatalf("transcriptHasSubagentMarker = %v, want %v", got, tt.want)
			}
			if old := subagentReadAllBaseline(strings.NewReader(tt.text)); got != old {
				t.Fatalf("streaming = %v, original ReadAll/SplitN = %v", got, old)
			}
		})
	}
}

// This reader fills whole buffers across the prefix/tail boundary, representing
// a large tail without allocating it and exercising real buffered read-ahead.
type subagentCountingReader struct {
	prefix    string
	remaining int
	bytesRead int
	calls     int
}

func (r *subagentCountingReader) Read(p []byte) (int, error) {
	r.calls++
	if r.prefix == "" && r.remaining == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.prefix)
	r.prefix = r.prefix[n:]
	tailBytes := min(len(p)-n, r.remaining)
	for i := n; i < n+tailBytes; i++ {
		p[i] = 'x'
	}
	r.remaining -= tailBytes
	n += tailBytes
	r.bytesRead += n
	return n, nil
}

func TestSessionSubagentMarkerDoesNotReadLargeTail(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   bool
	}{
		{"no marker", "one\ntwo\nthree\nfour\nfive\n", false},
		{"first line match", "You are an agent\n", true},
		{"fifth line match", "one\ntwo\nthree\nfour\npipeline coordinator\n", true},
		{"long fifth line", "one\ntwo\nthree\nfour\n" + strings.Repeat("x", 128*1024) + "\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &subagentCountingReader{prefix: tt.prefix, remaining: 64 * 1024 * 1024}
			if got := transcriptHasSubagentMarker(reader); got != tt.want {
				t.Fatalf("transcriptHasSubagentMarker = %v, want %v", got, tt.want)
			}
			// Allow one default bufio.Reader buffer of read-ahead, not a tail scan.
			// Compaction at line boundaries can cause extra short reads.
			if reader.bytesRead < len(tt.prefix) || reader.bytesRead > len(tt.prefix)+4096 ||
				reader.calls > (len(tt.prefix)+4095)/4096+5 {
				t.Fatalf("prefix %d bytes: read %d bytes in %d calls", len(tt.prefix), reader.bytesRead, reader.calls)
			}
			t.Logf("prefix %d bytes: read %d bytes in %d calls", len(tt.prefix), reader.bytesRead, reader.calls)
		})
	}
}

type subagentErrorReader struct {
	data string
	err  error
}

func (r *subagentErrorReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if r.data == "" {
		return n, r.err
	}
	return n, nil
}

func TestSessionSubagentMarkerReadErrors(t *testing.T) {
	readErr := errors.New("synthetic read failure")
	tests := []struct {
		name string
		data string
		err  error
		want bool
	}{
		{"empty error", "", readErr, false},
		{"incomplete line error", "You are an agent", readErr, false},
		{"data and EOF", "You are an agent", io.EOF, true},
		{"complete line before error", "You are an agent\n", readErr, true},
		{"nonmatching line before error", "ordinary\n", readErr, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &subagentErrorReader{data: tt.data, err: tt.err}
			if got := transcriptHasSubagentMarker(r); got != tt.want {
				t.Fatalf("transcriptHasSubagentMarker = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSessionSubagentSandbox(t *testing.T) {
	home := t.TempDir()
	runtimeDir := filepath.Join(home, ".gemini", "antigravity")
	ideDir := filepath.Join(home, ".gemini", "antigravity-ide")
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	s := &StudioService{
		paths: store.NewAppDataPaths(home),
		sessionRootsOverride: []sessionRoot{
			{sourceType: "standalone_app", rootDir: runtimeDir},
			{sourceType: "ide", rootDir: ideDir},
			{sourceType: "cli", rootDir: cliDir},
		},
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 子代理元数据散布在多个根目录下，索引必须跨根汇总。
	write(filepath.Join(runtimeDir, "brain", "parent-a", ".system_generated", "subagents", "child-a.json"), "{}")
	write(filepath.Join(ideDir, "brain", "parent-b", ".system_generated", "subagents", "child-b.json"), "{}")
	write(filepath.Join(cliDir, "brain", "parent-c", ".system_generated", "subagents", "child-c.json"), "{}")
	// 非子代理元数据文件不参与索引。
	write(filepath.Join(runtimeDir, "brain", "parent-d", ".system_generated", "subagents", "notes.txt"), "")

	index := s.subagentChildIndex()
	for _, child := range []string{"child-a", "child-b", "child-c"} {
		if !index[child] {
			t.Fatalf("subagent index missing %s", child)
		}
	}
	if index["notes"] || index["parent-a"] {
		t.Fatalf("subagent index should only contain child session ids: %v", index)
	}
}

// Same whole-input read, string conversion, and SplitN as the original path;
// no extra copies or preallocations to amplify the baseline's memory cost.
func subagentReadAllBaseline(r io.Reader) bool {
	data, err := io.ReadAll(r)
	if err != nil {
		return false
	}
	lines := strings.SplitN(string(data), "\n", 6)
	for i := 0; i < len(lines) && i < 5; i++ {
		line := lines[i]
		if strings.Contains(line, "reply to your parent") ||
			strings.Contains(line, "You are a specialized") ||
			strings.Contains(line, "You are an agent") ||
			strings.Contains(line, "pipeline coordinator") ||
			(strings.Contains(line, "**Task**:") && strings.Contains(line, "**Additional Context**:")) {
			return true
		}
	}
	return false
}

func BenchmarkSessionSubagentPrefix(b *testing.B) {
	const prefix = "one\ntwo\nthree\nfour\nfive\n"
	for _, tailSize := range []int{0, 64 * 1024, 1024 * 1024, 16 * 1024 * 1024} {
		text := prefix + strings.Repeat("x", tailSize)
		for _, impl := range []struct {
			name string
			read func(io.Reader) bool
		}{
			{"stream", transcriptHasSubagentMarker},
			{"readall_splitn", subagentReadAllBaseline},
		} {
			b.Run(fmt.Sprintf("tail_%d/%s", tailSize, impl.name), func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if impl.read(strings.NewReader(text)) {
						b.Fatal("unexpected marker in fixed prefix")
					}
				}
			})
		}
	}
}
