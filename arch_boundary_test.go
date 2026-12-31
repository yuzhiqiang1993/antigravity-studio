package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 生产代码允许直接导入的仓内包。子包独立登记，不继承父包的装配权限。
var allowedImports = map[string][]string{
	"scripts/native":                  {"pkg/model"},
	"scripts/docshots":                {"internal/nativeui", "internal/nativeui/locale", "internal/tray", "pkg/catalog", "pkg/host/ownership", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/session", "pkg/store"},
	"internal/nativeui":               {"internal/nativeui/accounts", "internal/nativeui/activity", "internal/nativeui/announcements", "internal/nativeui/backup", "internal/nativeui/browsers", "internal/nativeui/composer", "internal/nativeui/customize", "internal/nativeui/experiments", "internal/nativeui/guide", "internal/nativeui/kit", "internal/nativeui/locale", "internal/nativeui/models", "internal/nativeui/network", "internal/nativeui/overview", "internal/nativeui/relay", "internal/nativeui/sessions", "internal/nativeui/settings", "internal/nativeui/updates", "internal/nativeui/usage", "internal/nativeui/vault", "pkg/model", "pkg/service", "pkg/store"},
	"internal/nativeui/accounts":      {"internal/nativeui/kit", "internal/nativeui/vault", "pkg/auth", "pkg/model", "pkg/service", "pkg/store"},
	"internal/nativeui/activity":      {"internal/nativeui/kit", "pkg/model"},
	"internal/nativeui/announcements": {"internal/nativeui/kit", "pkg/model", "pkg/store"},
	"internal/nativeui/backup":        {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/browsers":      {"internal/nativeui/kit", "pkg/browser", "pkg/model"},
	"internal/nativeui/composer":      {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/customize":     {"internal/nativeui/kit", "internal/nativeui/svgraster", "internal/nativeui/wallpaper", "pkg/model", "pkg/service", "pkg/store"},
	"internal/nativeui/svgraster":     {"internal/nativeui/wallpaper"},
	"internal/nativeui/wallpaper":     {},
	"internal/nativeui/experiments":   {"internal/nativeui/kit", "pkg/model"},
	"internal/nativeui/guide":         {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/kit":           {"internal/nativeui/locale", "internal/nativeui/wallpaper", "pkg/model", "pkg/redact", "pkg/service", "pkg/store"},
	"internal/nativeui/locale":        {"pkg/model"},
	"internal/nativeui/models":        {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/network":       {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/overview":      {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/relay":         {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/sessions":      {"internal/nativeui/kit", "pkg/model", "pkg/service", "pkg/session", "pkg/store"},
	"internal/nativeui/settings":      {"internal/nativeui/kit", "pkg/model", "pkg/service"},
	"internal/nativeui/updates":       {"internal/nativeui/kit", "pkg/model"},
	"internal/nativeui/usage":         {"internal/nativeui/kit", "pkg/model"},
	"internal/nativeui/vault":         {"internal/nativeui/kit", "pkg/model", "pkg/service"},

	"pkg/jsonwire":          {},
	"pkg/privatefs":         {},
	"pkg/sqliteutil":        {},
	"pkg/limitio":           {},
	"pkg/redact":            {},
	"pkg/syslocale":         {},
	".":                     {"pkg/privatefs", "pkg/redact", "internal/control", "internal/nativeui", "internal/tray", "pkg/host", "pkg/host/ownership", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/store"},
	"scripts":               {"pkg/model"},
	"test/itemtable":        {"pkg/sqliteutil"},
	"test/e2e/rpcprobe":     {"pkg/model", "pkg/service"},
	"cmd/studioctl":         {"internal/control/cli"},
	"internal/cdpws":        {},
	"internal/tray":         {"internal/nativeui/kit", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/service", "pkg/store"},
	"internal/control":      {"internal/control/cli", "internal/control/wire", "pkg/model", "pkg/redact", "pkg/service", "pkg/store"},
	"internal/control/cli":  {"internal/control/wire", "pkg/model", "pkg/store/paths"},
	"internal/control/wire": {"pkg/model", "pkg/redact"},
	"pkg/model":             {"pkg/jsonwire"},
	"pkg/network":           {"pkg/jsonwire", "pkg/limitio", "pkg/model"},
	"pkg/network/nodecheck": {"pkg/jsonwire", "pkg/limitio", "pkg/sqliteutil", "pkg/model", "pkg/network"},
	"pkg/update":            {"pkg/privatefs", "pkg/limitio", "pkg/model"},
	"pkg/pool":              {"pkg/model", "pkg/store"},
	"pkg/catalog":           {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network"},
	"pkg/session":           {"pkg/jsonwire", "pkg/sqliteutil", "pkg/limitio", "pkg/model"},
	"pkg/auxiliary":         {"pkg/limitio", "pkg/model", "pkg/network"},
	"pkg/auth":              {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/browser":           {"internal/cdpws", "pkg/auth", "pkg/model", "pkg/network"},
	"pkg/quota":             {"pkg/jsonwire", "pkg/limitio", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/store":             {"pkg/jsonwire", "pkg/sqliteutil", "pkg/syslocale", "pkg/model", "pkg/store/paths"},
	"pkg/store/paths":       {"pkg/model"},
	"pkg/store/quotaledger": {"pkg/model", "pkg/store"},
	"pkg/usage":             {"pkg/jsonwire", "pkg/model", "pkg/session", "pkg/store"},
	"pkg/syncvault":         {"pkg/limitio", "pkg/model"},
	"pkg/themes":            {"pkg/limitio", "pkg/syslocale", "pkg/model"},

	"pkg/proxy":             {"pkg/jsonwire", "pkg/limitio", "pkg/redact", "pkg/catalog", "pkg/model", "pkg/network", "pkg/pool", "pkg/proxy/byok", "pkg/proxy/codec", "pkg/proxy/inflight", "pkg/proxy/promptcache", "pkg/proxy/requestctx", "pkg/proxy/sse", "pkg/store"},
	"pkg/proxy/byok":        {"pkg/jsonwire", "pkg/model", "pkg/network", "pkg/proxy/codec"},
	"pkg/proxy/codec":       {"pkg/jsonwire", "pkg/model"},
	"pkg/proxy/inflight":    {"pkg/model", "pkg/proxy/requestctx"},
	"pkg/proxy/promptcache": {"pkg/jsonwire", "pkg/proxy/codec"},
	"pkg/proxy/requestctx":  {"pkg/jsonwire", "pkg/catalog", "pkg/model", "pkg/store"},
	"pkg/proxy/sse":         {"pkg/jsonwire", "pkg/model", "pkg/proxy/codec"},

	"pkg/host":            {"pkg/jsonwire", "pkg/limitio", "pkg/host/ownership", "pkg/host/statedb", "pkg/model", "pkg/network", "pkg/session", "pkg/store"},
	"pkg/host/account":    {"pkg/jsonwire", "pkg/auth", "pkg/host", "pkg/host/ownership", "pkg/host/statedb", "pkg/model", "pkg/network", "pkg/store"},
	"pkg/host/cdp":        {"internal/cdpws", "pkg/host", "pkg/model"},
	"pkg/host/ownership":  {"pkg/jsonwire", "pkg/model", "pkg/store"},
	"pkg/host/sessionrpc": {"pkg/sqliteutil", "pkg/limitio", "pkg/host", "pkg/host/statedb", "pkg/model", "pkg/session", "pkg/store"},
	"pkg/host/statedb":    {"pkg/sqliteutil", "pkg/limitio", "pkg/model", "pkg/session"},

	"pkg/service": {
		"pkg/service/internal/desktop",
		"pkg/service/internal/settings",
		"pkg/service/internal/netops",
		"pkg/service/internal/hostops",
		"pkg/service/internal/accountmgr",
		"pkg/service/internal/assistance",
		"pkg/service/internal/browsermgr",
		"pkg/service/internal/passwordbook",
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
		"pkg/service/internal/thememgr",
		"pkg/service/internal/lifecycle",
		"pkg/auth", "pkg/catalog", "pkg/host", "pkg/host/account", "pkg/host/cdp",
		"pkg/host/ownership", "pkg/host/statedb", "pkg/model", "pkg/network",
		"pkg/network/nodecheck", "pkg/pool", "pkg/proxy", "pkg/proxy/inflight",
		"pkg/proxy/requestctx", "pkg/quota", "pkg/session", "pkg/store", "pkg/syncvault", "pkg/usage",
		"pkg/service/internal/hostroute", "pkg/service/internal/hud",
		"pkg/service/internal/sessionstate", "pkg/service/internal/updatemgr",
	},
	"pkg/service/internal/hostroute":    {"pkg/host", "pkg/host/ownership", "pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/hud":          {"pkg/limitio", "pkg/catalog", "pkg/host", "pkg/host/cdp", "pkg/host/sessionrpc", "pkg/model", "pkg/pool", "pkg/proxy", "pkg/proxy/inflight", "pkg/proxy/requestctx", "pkg/session", "pkg/store"},
	"pkg/service/internal/sessionstate": {"pkg/host/statedb", "pkg/model", "pkg/proxy/inflight", "pkg/session", "pkg/store"},
	"pkg/service/internal/updatemgr":    {"pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store", "pkg/update"},
	"pkg/service/internal/lifecycle":    {},
	"pkg/service/internal/syncmgr":      {"pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store", "pkg/syncvault"},
	"pkg/service/internal/thememgr":     {"pkg/model", "pkg/store", "pkg/themes"},
	"pkg/service/internal/nodechecks":   {"pkg/limitio", "pkg/model", "pkg/network", "pkg/network/nodecheck", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/quotas":       {"pkg/model", "pkg/network", "pkg/pool", "pkg/proxy", "pkg/proxy/inflight", "pkg/quota", "pkg/store"},
	"pkg/service/internal/pricebook":    {"pkg/limitio", "pkg/model", "pkg/network", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/sessions":     {"pkg/host", "pkg/host/sessionrpc", "pkg/host/statedb", "pkg/model", "pkg/proxy", "pkg/service/internal/hud", "pkg/service/internal/lifecycle", "pkg/service/internal/sessionstate", "pkg/session", "pkg/store"},
	"pkg/service/internal/controlplane": {"pkg/auth", "pkg/model", "pkg/network", "pkg/redact", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/relay":        {"pkg/host/account", "pkg/model", "pkg/pool", "pkg/quota", "pkg/store"},
	"pkg/service/internal/reports":      {"pkg/model", "pkg/proxy", "pkg/service/internal/lifecycle", "pkg/service/internal/pricebook", "pkg/service/internal/relay", "pkg/service/internal/sessions", "pkg/store", "pkg/store/quotaledger", "pkg/usage"},
	"pkg/service/internal/catalogmgr":   {"pkg/catalog", "pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/hostroute", "pkg/service/internal/lifecycle", "pkg/service/internal/pricebook", "pkg/store"},
	"pkg/service/internal/providers":    {"pkg/catalog", "pkg/model", "pkg/network", "pkg/proxy", "pkg/proxy/requestctx", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/assistance":   {"pkg/auth", "pkg/auxiliary", "pkg/model", "pkg/network", "pkg/pool", "pkg/proxy/byok", "pkg/proxy/requestctx", "pkg/proxy/sse", "pkg/service/internal/catalogmgr", "pkg/service/internal/pricebook", "pkg/service/internal/providers", "pkg/service/internal/quotas", "pkg/service/internal/relay", "pkg/service/internal/sessions", "pkg/store"},
	"pkg/service/internal/accountmgr":   {"pkg/auth", "pkg/host/account", "pkg/model", "pkg/network", "pkg/pool", "pkg/quota", "pkg/service/internal/lifecycle", "pkg/service/internal/quotas", "pkg/service/internal/syncmgr", "pkg/store"},
	"pkg/service/internal/hostops":      {"pkg/host", "pkg/host/cdp", "pkg/host/ownership", "pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/catalogmgr", "pkg/service/internal/hostroute", "pkg/service/internal/hud"},
	"pkg/service/internal/netops":       {"pkg/model", "pkg/network", "pkg/proxy", "pkg/service/internal/lifecycle", "pkg/store"},
	"pkg/service/internal/settings":     {"pkg/catalog", "pkg/host/cdp", "pkg/model", "pkg/network", "pkg/quota", "pkg/service/internal/assistance", "pkg/service/internal/desktop", "pkg/service/internal/hud", "pkg/service/internal/pricebook", "pkg/service/internal/relay", "pkg/store"},
	"pkg/service/internal/browsermgr":   {"pkg/browser", "pkg/model", "pkg/store"},
	"pkg/service/internal/passwordbook": {"pkg/model", "pkg/store"},
	"pkg/service/internal/desktop":      {"pkg/auth", "pkg/model", "pkg/proxy", "pkg/store"},
}

// 同包和外部测试都可以使用生产依赖。只在 _test.go 中导入的包单独登记。
var testOnlyImports = map[string][]string{
	"internal/nativeui":             {"internal/control"},
	"internal/nativeui/vault":       {"pkg/store"},
	"pkg/host/account":              {"test/itemtable"},
	"pkg/host/statedb":              {"test/itemtable"},
	"pkg/proxy/promptcache":         {"pkg/model"},
	"pkg/service":                   {"pkg/auxiliary", "pkg/jsonwire", "pkg/proxy/byok", "pkg/sqliteutil", "pkg/update"},
	"pkg/service/internal/sessions": {"pkg/host/ownership", "pkg/jsonwire"},
}

// 跨平台文件不会同时编译，在两张表上共同检查依赖环，禁止引入反向授权。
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
		for _, dep := range slices.Concat(deps, testOnlyImports[pkg]) {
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
	// 扫描所有平台及测试文件，撤销已不再使用的包间授权。
	production := make(map[[2]string]bool)
	tests := make(map[[2]string]bool)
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
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		// 测试夹具也需要显式类型，避免动态断言掩盖协议字段丢失或数值精度问题。
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.Ident:
				if node.Name == "any" {
					t.Errorf("%s: replace any with a concrete type or constraint", fset.Position(node.Pos()))
				}
			case *ast.InterfaceType:
				if len(node.Methods.List) == 0 {
					t.Errorf("%s: avoid empty interface", fset.Position(node.Pos()))
				}
			}
			return true
		})
		isTest := strings.HasSuffix(path, "_test.go")
		for _, imp := range file.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if target, local := strings.CutPrefix(name, module+"/"); local {
				edge := [2]string{from, target}
				if isTest {
					// 测试使用生产依赖，不能替已移除的生产导入保留权限。
					self := target == from && strings.HasSuffix(file.Name.Name, "_test")
					if self || slices.Contains(allowed, target) {
						continue
					}
					if !slices.Contains(testOnlyImports[from], target) {
						t.Errorf("forbidden test dependency: %s imports %s", path, target)
					}
					tests[edge] = true
					continue
				}
				production[edge] = true
				fixture := strings.HasPrefix(target, "test/") && !strings.HasPrefix(from, "test/")
				serviceSQL := strings.HasPrefix(from, "pkg/service") && target == "pkg/sqliteutil"
				if !slices.Contains(allowed, target) || fixture || serviceSQL {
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
	checkUnused := func(name string, permissions map[string][]string, used map[[2]string]bool) {
		for from, targets := range permissions {
			for _, target := range targets {
				if !used[[2]string{from, target}] {
					t.Errorf("unused %s permission: %s -> %s", name, from, target)
				}
			}
		}
	}
	checkUnused("allowedImports", allowedImports, production)
	checkUnused("testOnlyImports", testOnlyImports, tests)
}

// 对外方法保留绑定签名及必要的结果类型转换。状态和业务分支应归属各领域子包。
func TestStudioServiceFacade(t *testing.T) {
	const maxFiles = 28
	paths, err := filepath.Glob("pkg/service/*.go")
	if err != nil {
		t.Fatal(err)
	}
	files, methods := 0, 0
	fset := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		files++
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			typ := fn.Recv.List[0].Type
			if ptr, ok := typ.(*ast.StarExpr); ok {
				typ = ptr.X
			}
			name, ok := typ.(*ast.Ident)
			if !ok || name.Name != "StudioService" {
				continue
			}
			methods++
			if !forwardsServiceCall(fn.Body) {
				t.Errorf("%s: move business logic for %s to a domain package", fset.Position(fn.Pos()), fn.Name)
			}
		}
	}
	if files == 0 || methods == 0 || files > maxFiles {
		t.Fatalf("unexpected StudioService facade: %d files (max %d), %d methods", files, maxFiles, methods)
	}
	t.Logf("StudioService: %d production files, %d forwarding methods", files, methods)
}

func forwardsServiceCall(body *ast.BlockStmt) bool {
	if body == nil || len(body.List) == 0 || len(body.List) > 2 {
		return false
	}
	var call ast.Expr
	switch first := body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(first.Results) == 1 && len(body.List) == 1 {
			call = first.Results[0]
		}
	case *ast.ExprStmt:
		if len(body.List) == 1 {
			call = first.X
		}
	case *ast.AssignStmt:
		// 内部结果在返回前可转换为绑定使用的同构公开类型。
		if len(body.List) == 2 && len(first.Rhs) == 1 && first.Tok == token.DEFINE {
			if _, ok := body.List[1].(*ast.ReturnStmt); ok {
				call = first.Rhs[0]
			}
		}
	}
	invoke, ok := call.(*ast.CallExpr)
	if !ok {
		return false
	}
	if _, ok := invoke.Fun.(*ast.SelectorExpr); !ok {
		return false
	}
	simple := true
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			simple = false
		}
		return simple
	})
	return simple
}
