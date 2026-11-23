package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type goListPackage struct {
	ImportPath string
	Name       string
	Dir        string
	Export     string
	Standard   bool
	GoFiles    []string
	Imports    []string
}

type parsedMainModulePkg struct {
	meta     goListPackage
	files    []*ast.File
	filePaths []string // 原始虚拟路径（用于 overlay key）
	typesPkg *types.Package
	info     *types.Info
}

type compositeImporter struct {
	built   map[string]*types.Package
	gcImp   types.Importer
}

func (ci *compositeImporter) Import(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	if p, ok := ci.built[path]; ok {
		return p, nil
	}
	p, err := ci.gcImp.Import(path)
	if err == nil && p != nil {
		ci.built[path] = p
	}
	return p, err
}

// ObfuscateGoPackages 执行主模块全程序 AST 预混淆：
// 1. 扫描本次目标平台构建依赖的所有外部包（标准库与第三方模块），收集全部外部方法名与匿名接口契约方法名作为安全白名单；
// 2. 保护 StudioService（及所有 mygo.Bind 绑定对象）的公开 RPC 导出方法名；
// 3. 将主模块内部其余 1400+ 个业务导出方法与内部接口方法同态重命名为单次构建随机标识符，填补 garble 不混淆导出方法的盲区；
// 4. 将文本型 //go:embed（composer_hud.js、JSON 规则）、超 2KB 大模板及命名字符串常量统一转换为压缩 AES-GCM 密文运行时还原。
func ObfuscateGoPackages(
	goBin string,
	repoRoot string,
	modulePath string,
	buildTags string,
	hudOverlayPath string,
	workDir string,
	replace map[string]string,
) (mangledMethods int, rewrittenFiles int, err error) {
	tempOverlayPath := filepath.Join(workDir, "prelist-overlay.json")
	if err := writeOverlayJSON(tempOverlayPath, replace); err != nil {
		return 0, 0, err
	}

	listArgs := []string{"list", "-export", "-json", "-deps"}
	if buildTags != "" {
		listArgs = append(listArgs, "-tags", buildTags)
	}
	if len(replace) > 0 {
		listArgs = append(listArgs, "-overlay", tempOverlayPath)
	}
	listArgs = append(listArgs, ".")

	cmd := exec.Command(goBin, listArgs...)
	cmd.Dir = repoRoot
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	if runErr != nil {
		return 0, 0, fmt.Errorf("go list -export failed: %w\n%s", runErr, stderr.String())
	}

	var pkgs []goListPackage
	exports := make(map[string]string)
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p goListPackage
		if dErr := dec.Decode(&p); dErr == io.EOF {
			break
		} else if dErr != nil {
			return 0, 0, fmt.Errorf("decode go list json: %w", dErr)
		}
		pkgs = append(pkgs, p)
		if p.Export != "" {
			exports[p.ImportPath] = p.Export
		}
	}

	isOwnPkg := func(importPath string) bool {
		return importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")
	}

	// 1. 收集所有外部包（含函数体内部匿名接口断言）出现过的全部导出方法名
	keepMethods := map[string]bool{
		"Error":  true,
		"String": true,
	}
	extFset := token.NewFileSet()
	for _, p := range pkgs {
		if isOwnPkg(p.ImportPath) || p.Dir == "" {
			continue
		}
		for _, gf := range p.GoFiles {
			full := resolveOverlaySource(filepath.Join(p.Dir, gf), replace)
			af, pErr := parser.ParseFile(extFset, full, nil, parser.SkipObjectResolution)
			if pErr != nil {
				continue
			}
			collectASTExportedMethodNames(af, keepMethods)
		}
	}

	// 2. 按 go list 给出的依赖拓扑序解析并对主模块所有包做精确类型检查
	fset := token.NewFileSet()
	imp := &compositeImporter{
		built: make(map[string]*types.Package),
		gcImp: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			exp, ok := exports[path]
			if !ok || exp == "" {
				return nil, fmt.Errorf("no export data for %s", path)
			}
			return os.Open(exp)
		}),
	}

	var ownPkgs []*parsedMainModulePkg
	for _, p := range pkgs {
		if !isOwnPkg(p.ImportPath) || len(p.GoFiles) == 0 {
			continue
		}
		var astFiles []*ast.File
		var origPaths []string
		for _, gf := range p.GoFiles {
			origPath := filepath.Clean(filepath.Join(p.Dir, gf))
			srcPath := resolveOverlaySource(origPath, replace)
			af, pErr := parser.ParseFile(fset, srcPath, nil, parser.ParseComments)
			if pErr != nil {
				return 0, 0, fmt.Errorf("parse %s: %w", srcPath, pErr)
			}
			astFiles = append(astFiles, af)
			origPaths = append(origPaths, origPath)
		}

		info := &types.Info{
			Types:      make(map[ast.Expr]types.TypeAndValue),
			Defs:       make(map[*ast.Ident]types.Object),
			Uses:       make(map[*ast.Ident]types.Object),
			Selections: make(map[*ast.SelectorExpr]*types.Selection),
		}
		conf := types.Config{
			Importer:                 imp,
			DisableUnusedImportCheck: true,
		}
		tpkg, cErr := conf.Check(p.ImportPath, fset, astFiles, info)
		if cErr != nil {
			return 0, 0, fmt.Errorf("typecheck %s: %w", p.ImportPath, cErr)
		}
		imp.built[p.ImportPath] = tpkg

		// 保护 StudioService 的全部公开 RPC 方法
		if p.ImportPath == modulePath+"/pkg/service" {
			if obj := tpkg.Scope().Lookup("StudioService"); obj != nil {
				recordTypeExportedMethods(obj.Type(), keepMethods)
			}
		}
		// 扫描 mygo.Bind(...) 实参类型，自动保护所有绑定到前端 RPC 的服务方法
		collectMyGoBoundServiceMethods(astFiles, info, keepMethods)

		ownPkgs = append(ownPkgs, &parsedMainModulePkg{
			meta:      p,
			files:     astFiles,
			filePaths: origPaths,
			typesPkg:  tpkg,
			info:      info,
		})
	}

	// 3. 生成单次构建随机同态方法名映射器
	var methodSeed [32]byte
	if _, err := rand.Read(methodSeed[:]); err != nil {
		return 0, 0, err
	}
	methodMap := make(map[string]string)
	usedMangled := make(map[string]bool)
	mangleMethod := func(orig string) string {
		if existing, ok := methodMap[orig]; ok {
			return existing
		}
		for nonce := 0; ; nonce++ {
			mac := hmac.New(sha256.New, methodSeed[:])
			_, _ = fmt.Fprintf(mac, "%s#%d", orig, nonce)
			cand := "M_" + hex.EncodeToString(mac.Sum(nil))[:10]
			if !usedMangled[cand] && !keepMethods[cand] {
				usedMangled[cand] = true
				methodMap[orig] = cand
				return cand
			}
		}
	}

	shouldMangleFunc := func(obj types.Object) (string, bool) {
		fn, ok := obj.(*types.Func)
		if !ok || fn == nil {
			return "", false
		}
		if orig := fn.Origin(); orig != nil {
			fn = orig
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Recv() == nil || !fn.Exported() {
			return "", false
		}
		if fn.Pkg() == nil || !isOwnPkg(fn.Pkg().Path()) {
			return "", false
		}
		if keepMethods[fn.Name()] {
			return "", false
		}
		return mangleMethod(fn.Name()), true
	}

	// 4. 对每个主模块包的 AST 文件执行方法重命名 + 嵌入/盲区字符串加密重写，并输出到临时目录
	genOutDir := filepath.Join(workDir, "rewritten")
	for pkgIdx, item := range ownPkgs {
		pkgSalt := fmt.Sprintf("p%d_%s", pkgIdx, shortHex(methodSeed[:], item.meta.ImportPath, 6))
		pool, pErr := newEncryptedBlobPool(pkgSalt)
		if pErr != nil {
			return 0, 0, pErr
		}

		pkgSubDir := filepath.Join(genOutDir, fmt.Sprintf("pkg_%02d", pkgIdx))
		for fileIdx, af := range item.files {
			origPath := item.filePaths[fileIdx]
			// 跳过生成的加密前端 VFS 加载器自身
			if filepath.Base(origPath) == "mygo_frontend_gen.go" {
				continue
			}

			fileChanged := false
			ast.Inspect(af, func(n ast.Node) bool {
				ident, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				var obj types.Object
				if def, hasDef := item.info.Defs[ident]; hasDef && def != nil {
					obj = def
				} else if use, hasUse := item.info.Uses[ident]; hasUse && use != nil {
					obj = use
				}
				if newName, ok := shouldMangleFunc(obj); ok {
					ident.Name = newName
					fileChanged = true
				}
				return true
			})

			litChanged, lErr := rewriteEmbedsAndBlindspotLiterals(
				af,
				filepath.Dir(origPath),
				item.typesPkg,
				item.info,
				pool,
				hudOverlayPath,
			)
			if lErr != nil {
				return 0, 0, fmt.Errorf("rewrite literals in %s: %w", origPath, lErr)
			}
			if !fileChanged && !litChanged {
				continue
			}

			if err := os.MkdirAll(pkgSubDir, 0o755); err != nil {
				return 0, 0, err
			}
			var rendered bytes.Buffer
			if err := format.Node(&rendered, fset, af); err != nil {
				return 0, 0, fmt.Errorf("format rewritten %s: %w", origPath, err)
			}
			outFile := filepath.Join(pkgSubDir, filepath.Base(origPath))
			if err := os.WriteFile(outFile, rendered.Bytes(), 0o600); err != nil {
				return 0, 0, err
			}
			replace[origPath] = outFile
			rewrittenFiles++
		}

		if pool.calls > 0 {
			if err := os.MkdirAll(pkgSubDir, 0o755); err != nil {
				return 0, 0, err
			}
			helperName := fmt.Sprintf("zz_studio_blob_%s_gen.go", pkgSalt)
			helperDisk := filepath.Join(pkgSubDir, helperName)
			helperSrc := pool.renderHelperFile(item.meta.Name)
			if err := os.WriteFile(helperDisk, []byte(helperSrc), 0o600); err != nil {
				return 0, 0, err
			}
			replace[filepath.Join(item.meta.Dir, helperName)] = helperDisk
		}
	}

	return len(methodMap), rewrittenFiles, nil
}

func collectASTExportedMethodNames(file *ast.File, out map[string]bool) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Recv != nil && x.Name != nil && token.IsExported(x.Name.Name) {
				out[x.Name.Name] = true
			}
		case *ast.InterfaceType:
			if x.Methods == nil {
				return true
			}
			for _, field := range x.Methods.List {
				for _, name := range field.Names {
					if token.IsExported(name.Name) {
						out[name.Name] = true
					}
				}
			}
		}
		return true
	})
}

func recordTypeExportedMethods(t types.Type, keep map[string]bool) {
	for _, target := range []types.Type{t, types.NewPointer(t)} {
		mset := types.NewMethodSet(target)
		for i := 0; i < mset.Len(); i++ {
			fn := mset.At(i).Obj()
			if fn != nil && fn.Exported() {
				keep[fn.Name()] = true
			}
		}
	}
}

func collectMyGoBoundServiceMethods(files []*ast.File, info *types.Info, keep map[string]bool) {
	for _, af := range files {
		ast.Inspect(af, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Bind" {
				return true
			}
			if fn, ok := info.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "github.com/egoist/mygo" {
				for _, arg := range call.Args {
					if tv, hasTV := info.Types[arg]; hasTV && tv.Type != nil {
						base := tv.Type
						if ptr, isPtr := base.(*types.Pointer); isPtr {
							base = ptr.Elem()
						}
						recordTypeExportedMethods(base, keep)
					}
				}
			}
			return true
		})
	}
}

func resolveOverlaySource(cleanOrigPath string, replace map[string]string) string {
	if mapped, ok := replace[cleanOrigPath]; ok && mapped != "" {
		return mapped
	}
	for k, v := range replace {
		if filepath.Clean(k) == cleanOrigPath && v != "" {
			return v
		}
	}
	return cleanOrigPath
}

func shortHex(seed []byte, label string, n int) string {
	mac := hmac.New(sha256.New, seed)
	_, _ = mac.Write([]byte(label))
	return hex.EncodeToString(mac.Sum(nil))[:n]
}

func writeOverlayJSON(outPath string, replace map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	keys := make([]string, 0, len(replace))
	for k := range replace {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]string, len(replace))
	for _, k := range keys {
		ordered[k] = replace[k]
	}
	raw, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{Replace: ordered})
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, raw, 0o600)
}
