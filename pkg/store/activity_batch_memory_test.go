package store

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// The batch is local to the worker. Check its actual source invariant rather than
// adding a production hook or relying on GC/finalizer timing to observe retention.
func TestActivityStore_BatchFlushClearsReferences(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "activity_store.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var flush *ast.FuncLit
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "batchWriter" {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			assign, ok := node.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			if name, ok := assign.Lhs[0].(*ast.Ident); ok && name.Name == "flush" {
				flush, _ = assign.Rhs[0].(*ast.FuncLit)
			}
			return true
		})
	}
	if flush == nil || len(flush.Body.List) < 3 {
		t.Fatal("batchWriter flush closure not found")
	}
	last := flush.Body.List[len(flush.Body.List)-3:]
	insert, ok := last[0].(*ast.IfStmt)
	if !ok || insert.Init == nil {
		t.Fatal("expected insertBatch error handling before clearing the batch")
	}
	for _, check := range []struct {
		node ast.Node
		want string
	}{
		{insert.Init, "err := s.insertBatch(batch)"},
		{last[1], "clear(batch)"},
		{last[2], "batch = batch[:0]"},
	} {
		var text bytes.Buffer
		if err := format.Node(&text, fset, check.node); err != nil {
			t.Fatal(err)
		}
		if text.String() != check.want {
			t.Fatalf("flush must insert, unconditionally clear, then reslice; got %q, want %q", text.String(), check.want)
		}
	}
}

func TestActivityStore_BatchFlushAndDrain(t *testing.T) {
	for _, failBatch := range []bool{false, true} {
		t.Run(fmt.Sprintf("failedBatch=%v", failBatch), func(t *testing.T) {
			paths := NewAppDataPaths(t.TempDir())
			s, err := NewActivityStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			if cap(s.queue) != 2000 {
				t.Fatalf("queue capacity = %d, want 2000", cap(s.queue))
			}
			if failBatch {
				// Fail the final insert so earlier statements must also roll back.
				_, err := s.db.Exec(`CREATE TRIGGER reject_batch BEFORE INSERT ON activity_logs
					WHEN NEW.id = 'batch-49' BEGIN SELECT RAISE(ABORT, 'synthetic batch failure'); END`)
				if err != nil {
					t.Fatal(err)
				}
			}
			// Only the worker writes seen; Close joins it before any reads below.
			var seen []*model.ActivityLog
			s.SetRecordListener(func(log *model.ActivityLog) { seen = append(seen, log) })
			const total = 103 // Two full batches, then a partial batch drained by Close.
			request, response := "synthetic request", "synthetic response"
			for i := 0; i < total; i++ {
				s.Enqueue(&model.ActivityLog{
					ID:         fmt.Sprintf("batch-%d", i),
					Timestamp:  int64(i + 1),
					Method:     "POST",
					Path:       "/synthetic",
					StatusCode: 200,
				}, &model.ActivityPayload{RequestBody: &request, ResponseBody: &response})
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			first := 0
			if failBatch {
				first = 50
			}
			if len(seen) != total-first {
				t.Fatalf("listener count = %d, want %d", len(seen), total-first)
			}
			for i, log := range seen {
				if log.ID != fmt.Sprintf("batch-%d", first+i) {
					t.Fatalf("listener record %d changed or reordered: %+v", i, log)
				}
			}
			reopened, err := NewActivityStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			count, _, err := reopened.GetSummary()
			if err != nil || count != int64(total-first) {
				t.Fatalf("persisted count = %d, %v; want %d", count, err, total-first)
			}
			payload, err := reopened.GetPayload("batch-102")
			if err != nil || payload == nil || payload.RequestBody == nil || *payload.RequestBody != request || payload.ResponseBody == nil || *payload.ResponseBody != response {
				t.Fatalf("drained payload = %+v, %v", payload, err)
			}
		})
	}
}
