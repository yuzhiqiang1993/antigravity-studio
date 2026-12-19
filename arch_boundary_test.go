package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 列出允许直接导入的仓内包。子包独立登记，不继承父包的装配权限。
// 同包测试和外部测试遵守相同方向，跨层集成用例放在调用方。
var allowedImports = map[string][]string{
	"pkg/jsonwire":          {},
	"pkg/sqliteutil":        {},
	"pkg/limitio":           {},
	".":                     {"internal/control", "internal/tray", "internal/webview", "pkg/host", "pkg/host/ownership", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/store"},
	"scripts":               {"pkg/model"},
	"test/e2e/rpcprobe":     {"pkg/model", "pkg/service"},
	"cmd/studioctl":         {"internal/control"},
	"internal/webview":      {},
	"internal/tray":         {"internal/webview", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/store"},
	"internal/control":      {"pkg/model", "pkg/service", "pkg/store"},
	"pkg/model":             {},
	"pkg/network":           {"pkg/jsonwire", "pkg/limitio", "pkg/model"},
	"pkg/network/nodecheck": {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network"},
	"pkg/update":            {"pkg/limitio", "pkg/model"},
	"pkg/pool":              {"pkg/model", "pkg/store"},
	"pkg/catalog":           {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network"},
	"pkg/session":           {"pkg/jsonwire", "pkg/sqliteutil", "pkg/limitio", "pkg/model"},
	"pkg/auxiliary":         {"pkg/limitio", "pkg/model", "pkg/network"},
	"pkg/auth":              {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/quota":             {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/store":             {"pkg/jsonwire", "pkg/sqliteutil", "pkg/model"},
	"pkg/usage":             {"pkg/jsonwire", "pkg/model", "pkg/session", "pkg/store"},
	"pkg/syncvault":         {"pkg/model"},

	"pkg/proxy":            {"pkg/jsonwire", "pkg/limitio", "pkg/catalog", "pkg/model", "pkg/network", "pkg/pool", "pkg/proxy/byok", "pkg/proxy/codec", "pkg/proxy/inflight", "pkg/proxy/requestctx", "pkg/proxy/sse", "pkg/store"},
	"pkg/proxy/byok":       {"pkg/jsonwire", "pkg/model", "pkg/network", "pkg/proxy/codec", "pkg/proxy/requestctx"},
	"pkg/proxy/codec":      {"pkg/jsonwire", "pkg/model"},
	"pkg/proxy/inflight":   {"pkg/model", "pkg/proxy/requestctx"},
	"pkg/proxy/requestctx": {"pkg/jsonwire", "pkg/catalog", "pkg/model", "pkg/proxy/codec", "pkg/store"},
	"pkg/proxy/sse":        {"pkg/jsonwire", "pkg/model", "pkg/proxy/codec"},

	"pkg/host":            {"pkg/jsonwire", "pkg/limitio", "pkg/host/ownership", "pkg/host/statedb", "pkg/model", "pkg/network", "pkg/session", "pkg/store"},
	"pkg/host/account":    {"pkg/jsonwire", "pkg/auth", "pkg/host", "pkg/host/ownership", "pkg/host/statedb", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/host/cdp":        {"pkg/host", "pkg/model"},
	"pkg/host/ownership":  {"pkg/model", "pkg/store"},
	"pkg/host/sessionrpc": {"pkg/sqliteutil", "pkg/limitio", "pkg/host", "pkg/host/statedb", "pkg/model", "pkg/session", "pkg/store"},
	"pkg/host/statedb":    {"pkg/sqliteutil", "pkg/limitio", "pkg/model", "pkg/session"},

	"pkg/service": {
		"pkg/service/internal/desktop",
		"pkg/service/internal/settings",
		"pkg/service/internal/netops",
		"pkg/sqliteutil", // 仅用于测试夹具，生产代码在下方额外检查。
		"pkg/service/internal/hostops",
		"pkg/service/internal/accountmgr",
		"pkg/service/internal/assistance",
		"pkg/service/internal/providers",
		"pkg/service/internal/catalogmgr",
		"pkg/service/internal/reports",
		"pkg/service/internal/relay",
		"pkg/service/internal/controlplane",
		"pkg/service/internal/sessions",
		"pkg/service/internal/pricebook",
		"pkg/service/internal/quotas",
		"pkg/service/internal/nodechecks",
		"pkg/service/internal/syncmgr",
		"pkg/service/internal/lifecycle",
		"pkg/jsonwire",
		"pkg/limitio",
		"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/host/account", "pkg/host/cdp",
		"pkg/host/ownership", "pkg/host/sessionrpc", "pkg/host/statedb", "pkg/model", "pkg/network",
		"pkg/network/nodecheck", "pkg/pool", "pkg/proxy", "pkg/proxy/byok", "pkg/proxy/inflight",
		"pkg/proxy/requestctx", "pkg/proxy/sse", "pkg/quota", "pkg/session", "pkg/store", "pkg/syncvault", "pkg/update", "pkg/usage",
		"pkg/service/internal/desktopnotify", "pkg/service/internal/hostroute", "pkg/service/internal/hud",
		"pkg/service/internal/sessionstate", "pkg/service/internal/sysmetrics", "pkg/service/internal/updatemgr",
	},
	"pkg/service/internal/desktopnotify": {},
	"pkg/service/internal/hostroute":     {"pkg/host", "pkg/host/ownership", "pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/hud":           {"pkg/catalog", "pkg/host", "pkg/host/account", "pkg/host/cdp", "pkg/host/sessionrpc", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/proxy/inflight", "pkg/proxy/requestctx", "pkg/service/internal/hostroute", "pkg/session", "pkg/store"},
	"pkg/service/internal/sessionstate":  {"pkg/host/statedb", "pkg/model", "pkg/proxy/inflight", "pkg/session", "pkg/store"},
	"pkg/service/internal/sysmetrics":    {"pkg/model"},
	"pkg/service/internal/updatemgr":     {"pkg/model", "pkg/update"},
	"pkg/service/internal/lifecycle":     {},
	"pkg/service/internal/syncmgr":       {"pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store", "pkg/syncvault"},
	"pkg/service/internal/nodechecks":    {"pkg/limitio", "pkg/model", "pkg/network", "pkg/network/nodecheck", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/quotas":        {"pkg/model", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/quota", "pkg/store"},
	"pkg/service/internal/pricebook":     {"pkg/limitio", "pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/sessions":      {"pkg/host", "pkg/host/ownership", "pkg/host/sessionrpc", "pkg/host/statedb", "pkg/jsonwire", "pkg/model", "pkg/proxy", "pkg/service/internal/hud", "pkg/service/internal/lifecycle", "pkg/service/internal/sessionstate", "pkg/session", "pkg/store"},
	"pkg/service/internal/controlplane":  {"pkg/auth", "pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/relay":         {"pkg/host/account", "pkg/model", "pkg/pool", "pkg/quota", "pkg/store"},
	"pkg/service/internal/reports":       {"pkg/jsonwire", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service/internal/lifecycle", "pkg/service/internal/pricebook", "pkg/service/internal/relay", "pkg/service/internal/sessions", "pkg/store", "pkg/usage"},
	"pkg/service/internal/catalogmgr":    {"pkg/catalog", "pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/hostroute", "pkg/service/internal/lifecycle", "pkg/service/internal/pricebook", "pkg/service/internal/quotas", "pkg/store"},
	"pkg/service/internal/providers":     {"pkg/catalog", "pkg/model", "pkg/network", "pkg/proxy", "pkg/proxy/requestctx", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/assistance":    {"pkg/auth", "pkg/auxiliary", "pkg/catalog", "pkg/host", "pkg/model", "pkg/network", "pkg/pool", "pkg/proxy/byok", "pkg/proxy/requestctx", "pkg/proxy/sse", "pkg/quota", "pkg/service/internal/catalogmgr", "pkg/service/internal/hud", "pkg/service/internal/pricebook", "pkg/service/internal/providers", "pkg/service/internal/quotas", "pkg/service/internal/relay", "pkg/service/internal/sessions", "pkg/store"},
	"pkg/service/internal/accountmgr":    {"pkg/auth", "pkg/catalog", "pkg/host", "pkg/host/account", "pkg/host/ownership", "pkg/model", "pkg/network", "pkg/pool", "pkg/quota", "pkg/service/internal/hostroute", "pkg/service/internal/lifecycle", "pkg/service/internal/quotas", "pkg/service/internal/syncmgr", "pkg/store"},
	"pkg/service/internal/hostops":       {"pkg/host", "pkg/host/cdp", "pkg/host/ownership", "pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/catalogmgr", "pkg/service/internal/hostroute", "pkg/service/internal/hud"},
	"pkg/service/internal/netops":        {"pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/settings":      {"pkg/catalog", "pkg/host/cdp", "pkg/model", "pkg/network", "pkg/quota", "pkg/service/internal/assistance", "pkg/service/internal/desktop", "pkg/service/internal/hud", "pkg/service/internal/pricebook", "pkg/service/internal/relay", "pkg/store"},
	"pkg/service/internal/desktop":       {},
}

// 跨平台文件不会同时编译，在白名单上检查依赖环，禁止引入反向授权。
func TestPackageDependenciesAcyclic(t *testing.T) {
	done := make(map[string]bool)
	var visit func(string, []string)
	visit = func(pkg string, path []string) {
		if done[pkg] {
			return
		}
		if i := slices.Index(path, pkg); i >= 0 {
			t.Fatalf("dependency cycle: %s", strings.Join(append(path[i:], pkg), " -> "))
		}
		deps, ok := allowedImports[pkg]
		if !ok {
			t.Fatalf("unknown package %s, imported by %v", pkg, path)
		}
		for _, dep := range deps {
			visit(dep, append(path, pkg))
		}
		done[pkg] = true
	}
	for pkg := range allowedImports {
		visit(pkg, nil)
	}
}

func TestPackageDependencyBoundaries(t *testing.T) {
	const module = "github.com/yuzhiqiang1993/antigravity-studio"
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" || filepath.Dir(path) == "." && !slices.Contains([]string{".", "pkg", "internal", "cmd", "scripts", "test"}, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		from := filepath.ToSlash(filepath.Dir(path))
		allowed, ok := allowedImports[from]
		if !ok {
			t.Errorf("unregistered package %s (%s)", from, path)
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		isTest := strings.HasSuffix(path, "_test.go")
		for _, imp := range file.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if target, local := strings.CutPrefix(name, module+"/"); local {
				if isTest && target == from && strings.HasSuffix(file.Name.Name, "_test") {
					continue
				}
				if !slices.Contains(allowed, target) || (!isTest && strings.HasPrefix(from, "pkg/service") && target == "pkg/sqliteutil") {
					t.Errorf("forbidden dependency: %s imports %s", path, target)
				}
			} else if !isTest {
				// SQLite 测试夹具可直接构造宿主库，业务代码必须经仓储访问。
				if from == "pkg/model" && (name == "os" || strings.HasPrefix(name, "os/") || name == "path/filepath" || name == "runtime" || strings.HasPrefix(name, "runtime/")) ||
					strings.HasPrefix(from, "pkg/service") && (name == "database/sql" || strings.HasPrefix(name, "database/sql/") || name == "modernc.org/sqlite" || strings.HasPrefix(name, "modernc.org/sqlite/")) {
					t.Errorf("forbidden external dependency: %s imports %s", path, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
