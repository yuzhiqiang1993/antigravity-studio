//go:build darwin

package syncvault

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDarwinReadLocalFileRestoresThreadIOPolicy(t *testing.T) {
	if !loadDarwinIOPolicy() {
		t.Fatal("expected darwin getiopolicy_np/setiopolicy_np symbols to load")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.json")
	if err := os.WriteFile(path, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const iopolOff = 1
	orig := darwinIOPolicy.get(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread)
	if orig < 0 {
		orig = iopolMaterializeDatalessFilesDefault
	}
	if rc := darwinIOPolicy.set(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread, iopolOff); rc != 0 {
		t.Fatalf("setiopolicy_np(OFF) failed: %d", rc)
	}
	defer darwinIOPolicy.set(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread, orig)

	data, err := readMaterializedOnThread(path)
	if err != nil {
		t.Fatalf("readMaterializedOnThread failed: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("unexpected content: %q", string(data))
	}
	if after := darwinIOPolicy.get(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread); after != iopolOff {
		t.Fatalf("thread materialize policy leaked: got=%d want=%d", after, iopolOff)
	}
}
