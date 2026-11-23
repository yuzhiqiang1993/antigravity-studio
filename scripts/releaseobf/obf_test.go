package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseObfEncryptedVFSHttpServing(t *testing.T) {
	dir := t.TempDir()
	distDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(filepath.Join(distDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	indexHTML := "<!DOCTYPE html><html><body>Studio Encrypted Root</body></html>"
	appJS := "export const boot = () => 'encrypted_chunk_payload_ok';"
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte(indexHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "assets", "a1b2.js"), []byte(appJS), 0o600); err != nil {
		t.Fatal(err)
	}

	repoRoot := filepath.Join(dir, "app")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{
		filepath.Join(repoRoot, "mygo_frontend", "index.html"):        filepath.Join(distDir, "index.html"),
		filepath.Join(repoRoot, "mygo_frontend", "assets", "a1b2.js"): filepath.Join(distDir, "assets", "a1b2.js"),
		filepath.Join(repoRoot, "mygo_frontend_gen.go"):               filepath.Join(dir, "orig_gen.go"),
	}

	workDir := filepath.Join(dir, "work")
	n, err := PackFrontendOverlay(replace, repoRoot, workDir)
	if err != nil {
		t.Fatalf("PackFrontendOverlay failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 packed assets, got %d", n)
	}
	for k := range replace {
		if strings.Contains(k, "mygo_frontend"+string(filepath.Separator)) {
			t.Fatalf("plaintext mygo_frontend entry remained in overlay: %s", k)
		}
	}

	var packKey, packPath string
	for k, v := range replace {
		if strings.HasSuffix(k, ".bin") {
			packKey, packPath = k, v
			break
		}
	}
	if packPath == "" {
		t.Fatal("encrypted .bin archive not found in overlay")
	}
	rawPack, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawPack), "Studio Encrypted Root") || strings.Contains(string(rawPack), "a1b2.js") {
		t.Fatal("encrypted archive still contains plaintext HTML or asset filename")
	}

	// 将生成的内存 VFS 挂载到标准库 http.FileServerFS 端到端验证目录枚举、静态读取与 Range 请求
	genBytes, err := os.ReadFile(replace[filepath.Join(repoRoot, "mygo_frontend_gen.go")])
	if err != nil {
		t.Fatal(err)
	}
	harnessGen := strings.Replace(string(genBytes), "\t\"github.com/egoist/mygo\"\n", "", 1)
	harnessGen = strings.Replace(harnessGen, "\tmygo.SetFrontend(fsys)\n", "\ttestCapturedFS = fsys\n", 1)

	harnessDir := filepath.Join(dir, "harness")
	if err := os.MkdirAll(harnessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(harnessDir, "go.mod"), []byte("module vfstest\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(harnessDir, filepath.Base(packKey)), rawPack, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(harnessDir, "vfs_gen.go"), []byte(harnessGen), 0o600); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
)

var testCapturedFS fs.FS

func main() {
	if testCapturedFS == nil {
		panic("fsys not initialized")
	}
	if st, err := fs.Stat(testCapturedFS, "."); err != nil || !st.IsDir() {
		panic(fmt.Sprintf("root stat failed: %v", err))
	}
	srv := httptest.NewServer(http.FileServerFS(testCapturedFS))
	defer srv.Close()

	for path, want := range map[string]string{
		"/":               "<!DOCTYPE html><html><body>Studio Encrypted Root</body></html>",
		"/assets/a1b2.js": "export const boot = () => 'encrypted_chunk_payload_ok';",
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			panic(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(body) != want {
			panic(fmt.Sprintf("GET %s => %d %q", path, resp.StatusCode, string(body)))
		}
	}

	// 验证 Range 读取（io.ReadSeeker）
	req, _ := http.NewRequest("GET", srv.URL+"/assets/a1b2.js", nil)
	req.Header.Set("Range", "bytes=0-5")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	part, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(part) != "export" {
		panic(fmt.Sprintf("Range GET => %d %q", resp.StatusCode, string(part)))
	}
	fmt.Print("VFS_HTTP_OK")
}
`
	if err := os.WriteFile(filepath.Join(harnessDir, "main.go"), []byte(mainSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = harnessDir
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "VFS_HTTP_OK" {
		t.Fatalf("encrypted VFS HTTP test failed: %v\n%s", err, out)
	}
}

func TestReleaseObfMethodManglingAndBlindspotLiterals(t *testing.T) {
	dir := t.TempDir()
	modRoot := filepath.Join(dir, "sample")
	for _, sub := range []string{"pkg/core", "pkg/service"} {
		if err := os.MkdirAll(filepath.Join(modRoot, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(modRoot, "go.mod"), []byte("module example.com/sample\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modRoot, "pkg/core/markers.json"), []byte(`["secret_marker_alpha"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	bigPlain := "BEGIN_TEMPLATE_" + strings.Repeat("A", 2000) + "_END_TEMPLATE"
	coreSrc := `package core

import _ "embed"

//go:embed markers.json
var MarkersJSON []byte

type StrategyMode string
type AliasProtocol = string

	const ModeFailoverRelay StrategyMode = "FAILOVER_RELAY_SECRET"
	const ModePointerStruct StrategyMode = "POINTER_STRUCT_SECRET"
	const ModeTaglessSwitch StrategyMode = "TAGLESS_SWITCH_SECRET"
	const ModeTypeAssert StrategyMode = "TYPE_ASSERT_SECRET"
	const ProtoGemini AliasProtocol = "gemini_alias_secret"

	const HugeTemplate = "` + bigPlain + `"

	type Engine struct {
		mode StrategyMode
	}

	func lookupAny(m StrategyMode) any { return string(m) }

	func (e *Engine) SecretInternalAlgorithm() string {
		holder := &Engine{mode: ModePointerStruct}
		var sw StrategyMode
		switch {
		default:
			sw = ModeTaglessSwitch
		}
		ta, _ := lookupAny(ModeTypeAssert).(string)
		return string(ModeFailoverRelay) + ":" + string(holder.mode) + ":" + string(sw) + ":" + ta + ":" + ProtoGemini + ":" + string(MarkersJSON) + ":" + HugeTemplate[:14]
	}

func (e *Engine) Close() error { return nil }
`
	if err := os.WriteFile(filepath.Join(modRoot, "pkg/core/core.go"), []byte(coreSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	svcSrc := `package service

import "example.com/sample/pkg/core"

type StudioService struct {
	eng *core.Engine
}

func NewStudioService() *StudioService {
	return &StudioService{eng: &core.Engine{}}
}

func (s *StudioService) GetSummary() string {
	var hook any = s.eng
	if fn, ok := hook.(interface{ SecretInternalAlgorithm() string }); ok {
		_ = s.eng.Close()
		return fn.SecretInternalAlgorithm()
	}
	return "BROKEN"
}
`
	if err := os.WriteFile(filepath.Join(modRoot, "pkg/service/service.go"), []byte(svcSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"fmt"
	"io"
	"reflect"
	"strings"

	"example.com/sample/pkg/core"
	"example.com/sample/pkg/service"
)

func main() {
	var c io.Closer = &core.Engine{}
	_ = c.Close()
	svc := service.NewStudioService()
	if _, ok := reflect.TypeOf(svc).MethodByName("GetSummary"); !ok {
		panic("RPC method GetSummary lost")
	}
	probeName := strings.Join([]string{"Secret", "Internal", "Algorithm"}, "")
	if _, ok := reflect.TypeOf(&core.Engine{}).MethodByName(probeName); ok {
		panic("internal method was NOT mangled")
	}
	fmt.Print(svc.GetSummary())
}
`
	if err := os.WriteFile(filepath.Join(modRoot, "main.go"), []byte(mainSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	replace := map[string]string{}
	workDir := filepath.Join(dir, "obfwork")
	mangled, rewritten, err := ObfuscateGoPackages("go", modRoot, "example.com/sample", "", "", workDir, replace)
	if err != nil {
		t.Fatalf("ObfuscateGoPackages failed: %v", err)
	}
	if mangled == 0 || rewritten == 0 {
		t.Fatalf("expected methods mangled and files rewritten, got mangled=%d rewritten=%d", mangled, rewritten)
	}

	rewrittenCore, err := os.ReadFile(replace[filepath.Join(modRoot, "pkg/core/core.go")])
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"SecretInternalAlgorithm", "//go:embed"} {
		if strings.Contains(string(rewrittenCore), leaked) {
			t.Fatalf("rewritten core.go still leaks %q", leaked)
		}
	}

	ovPath := filepath.Join(dir, "out-overlay.json")
	if err := writeOverlayJSON(ovPath, replace); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(dir, "sample_bin")
	buildCmd := exec.Command("go", "build", "-ldflags=-s -w", "-overlay", ovPath, "-o", binPath, ".")
	buildCmd.Dir = modRoot
	if bOut, bErr := buildCmd.CombinedOutput(); bErr != nil {
		t.Fatalf("building obfuscated sample failed: %v\n%s", bErr, bOut)
	}
	binBytes, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{
		"SecretInternalAlgorithm",
		"BEGIN_TEMPLATE_",
		"FAILOVER_RELAY_SECRET",
		"POINTER_STRUCT_SECRET",
		"TAGLESS_SWITCH_SECRET",
		"TYPE_ASSERT_SECRET",
		"gemini_alias_secret",
		"secret_marker_alpha",
	} {
		if strings.Contains(string(binBytes), secret) {
			t.Fatalf("compiled binary still leaks plaintext %q", secret)
		}
	}

	out, err := exec.Command(binPath).CombinedOutput()
	if err != nil {
		t.Fatalf("running obfuscated sample failed: %v\n%s", err, out)
	}
	if string(out) != `FAILOVER_RELAY_SECRET:POINTER_STRUCT_SECRET:TAGLESS_SWITCH_SECRET:TYPE_ASSERT_SECRET:gemini_alias_secret:["secret_marker_alpha"]:BEGIN_TEMPLATE` {
		t.Fatalf("unexpected runtime output: %q", out)
	}
}
