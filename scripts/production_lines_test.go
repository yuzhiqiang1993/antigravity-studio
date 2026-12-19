package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const maxFileLines, maxFunctionLines = 540, 100

type functionSpan struct {
	Name       string
	Start, End int // inclusive, physical source lines (not source-mapped)
}

type fileMeasure struct {
	Path, Excluded string
	Lines          int
	Functions      []functionSpan
}

// Paths from git ls-files use '/' even on Windows. Default to inclusion for new
// packages, platform-specific sources, public assets and HUD source modules.
func productionSource(p string) bool {
	for _, prefix := range []string{"docs/", "scripts/", "frontend/scripts/", "test/"} {
		if strings.HasPrefix(p, prefix) {
			return false
		}
	}
	for _, dir := range []string{"testdata", "__tests__", "node_modules", "vendor"} {
		if strings.Contains("/"+p, "/"+dir+"/") {
			return false
		}
	}
	if p == "mygo.config.ts" || p == "frontend/vite.config.ts" {
		return false
	}
	ext := path.Ext(p)
	switch ext {
	case ".go":
		return !strings.HasSuffix(p, "_test.go")
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".css":
		stem := strings.TrimSuffix(p, ext)
		return !strings.HasSuffix(stem, ".test") && !strings.HasSuffix(stem, ".spec")
	}
	return false
}

func measureGo(p string, src []byte) (fileMeasure, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
	if err != nil {
		return fileMeasure{}, err
	}
	m := fileMeasure{Path: p, Lines: bytes.Count(src, []byte{'\n'})}
	if len(src) != 0 && src[len(src)-1] != '\n' {
		m.Lines++
	}
	ast.Inspect(f, func(n ast.Node) bool {
		var name string
		switch fn := n.(type) {
		case *ast.FuncDecl:
			if fn.Body == nil {
				return true
			}
			name = fn.Name.Name
		case *ast.FuncLit:
			name = "<func literal>"
		default:
			return true
		}
		m.Functions = append(m.Functions, functionSpan{name,
			fset.PositionFor(n.Pos(), false).Line, fset.PositionFor(n.End()-1, false).Line})
		return true // also visit closures inside this function
	})
	return m, nil
}

func TestLineMeasurementUsesPhysicalGoPositions(t *testing.T) {
	// CRLF, no trailing newline, misleading //line directive, nested closure.
	src := "package p\r\n//line other.go:999\r\nfunc f() {\r\n\t_ = func() {\r\n" + strings.Repeat("\r\n", 119) + "\t}\r\n}"
	m, err := measureGo("fixture.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if m.Lines != 125 || len(m.Functions) != 2 || m.Functions[0] != (functionSpan{"f", 3, 125}) || m.Functions[1] != (functionSpan{"<func literal>", 4, 124}) {
		t.Fatalf("unexpected physical spans: %+v", m)
	}
}

func measureFrontend(root string, files []string) ([]fileMeasure, error) {
	input, err := json.Marshal(files)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("node", "scripts/measure-frontend-lines.mjs")
	cmd.Dir, cmd.Stdin, cmd.Stderr = root, bytes.NewReader(input), os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("frontend AST check (requires frontend lockfile dependencies): %w", err)
	}
	var measures []fileMeasure
	if err := json.Unmarshal(out, &measures); err != nil {
		return nil, err
	}
	if len(measures) != len(files) {
		return nil, fmt.Errorf("expected %d frontend measurements, received %d", len(files), len(measures))
	}
	return measures, nil
}

// Both CI and release run this gate via go test ./... after installing the frozen frontend dependencies.
func TestProductionSourceLines(t *testing.T) {
	const root = ".."
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal("cannot enumerate repository: ", err)
	}
	var measures []fileMeasure
	frontend := []string{}
	for _, p := range strings.Split(string(out), "\x00") {
		if !productionSource(p) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(p))
		info, err := os.Lstat(full)
		if os.IsNotExist(err) { // unstaged deletion: not part of the working tree
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Fatalf("not a regular source file: %s", p)
		}
		if !strings.HasSuffix(p, ".go") {
			frontend = append(frontend, p)
			continue
		}
		src, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		m, err := measureGo(p, src)
		if err != nil {
			t.Fatal(err)
		}
		measures = append(measures, m)
	}
	if len(measures) == 0 || len(frontend) == 0 {
		t.Fatal("incomplete source inventory (missing Go or frontend)")
	}
	web, err := measureFrontend(root, frontend)
	if err != nil {
		t.Fatal(err)
	}
	reportProductionLines(t, append(measures, web...))
}

func reportProductionLines(t *testing.T, measures []fileMeasure) {
	t.Helper()
	type finding struct {
		lines int
		where string
	}
	type totals struct{ files, funcs, longFiles, longFuncs int }
	counts := map[string]*totals{"Go": {}, "TS/JS": {}, "CSS": {}}
	var files, funcs []finding
	var exclusions []string
	for _, m := range measures {
		if m.Excluded != "" {
			exclusions = append(exclusions, m.Path+" ("+m.Excluded+")")
			continue
		}
		group := "TS/JS"
		switch path.Ext(m.Path) {
		case ".go":
			group = "Go"
		case ".css":
			group = "CSS"
		}
		c := counts[group]
		c.files++
		if m.Lines > maxFileLines {
			c.longFiles++
			files = append(files, finding{m.Lines, m.Path})
		}
		for _, f := range m.Functions {
			c.funcs++
			if n := f.End - f.Start + 1; n > maxFunctionLines {
				c.longFuncs++
				funcs = append(funcs, finding{n, fmt.Sprintf("%s:%d-%d %s", m.Path, f.Start, f.End, f.Name)})
			}
		}
	}
	sort.Strings(exclusions)
	for _, e := range exclusions {
		t.Log("excluded:", e)
	}
	for _, group := range []string{"Go", "TS/JS", "CSS"} {
		c := counts[group]
		t.Logf("%s: files=%d (> %d: %d); functions=%d (> %d: %d)", group, c.files, maxFileLines, c.longFiles, c.funcs, maxFunctionLines, c.longFuncs)
	}
	for _, set := range [][]finding{files, funcs} {
		sort.Slice(set, func(i, j int) bool {
			if set[i].lines != set[j].lines {
				return set[i].lines > set[j].lines
			}
			return set[i].where < set[j].where
		})
		for _, f := range set {
			t.Logf("%4d lines  %s", f.lines, f.where)
		}
	}
	if len(files)+len(funcs) > 0 {
		t.Errorf("production line gate failed: %d files > %d, %d functions > %d", len(files), maxFileLines, len(funcs), maxFunctionLines)
	}
}
