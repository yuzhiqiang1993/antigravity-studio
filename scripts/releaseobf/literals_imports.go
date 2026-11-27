package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
)

// buildNamedTypeExpr 为命名字符串常量表达式构造当前作用域合法的类型转换表达式。
func buildNamedTypeExpr(node ast.Expr, named *types.Named, currentPkg *types.Package, info *types.Info) ast.Expr {
	typeObj := named.Obj()
	if typeObj == nil || typeObj.Pkg() == nil {
		return nil
	}
	// 同包命名类型：直接使用类型标识符（确认未被局部变量遮蔽）
	if typeObj.Pkg() == currentPkg {
		if ident, ok := node.(*ast.Ident); ok {
			if inner := currentPkg.Scope().Innermost(ident.Pos()); inner != nil {
				if _, obj := inner.LookupParent(typeObj.Name(), ident.Pos()); obj != typeObj {
					return nil
				}
			}
		}
		return ast.NewIdent(typeObj.Name())
	}
	// 跨包常量选择器 pkgAlias.ConstName：若类型与常量同包且导出，直接复用 pkgAlias.TypeName
	if sel, ok := node.(*ast.SelectorExpr); ok && typeObj.Exported() {
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			if pkgName, ok := info.Uses[pkgIdent].(*types.PkgName); ok && pkgName.Imported() == typeObj.Pkg() {
				return &ast.SelectorExpr{
					X:   ast.NewIdent(pkgIdent.Name),
					Sel: ast.NewIdent(typeObj.Name()),
				}
			}
		}
	}
	return nil
}

func pruneBlankEmbedImport(file *ast.File) {
	var nextDecls []ast.Decl
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			nextDecls = append(nextDecls, decl)
			continue
		}
		var nextSpecs []ast.Spec
		for _, spec := range gen.Specs {
			imp, ok := spec.(*ast.ImportSpec)
			if !ok {
				nextSpecs = append(nextSpecs, spec)
				continue
			}
			impPath, _ := strconv.Unquote(imp.Path.Value)
			if impPath == "embed" && imp.Name != nil && imp.Name.Name == "_" {
				continue
			}
			nextSpecs = append(nextSpecs, spec)
		}
		if len(nextSpecs) > 0 {
			gen.Specs = nextSpecs
			nextDecls = append(nextDecls, gen)
		}
	}
	file.Decls = nextDecls
	var nextImports []*ast.ImportSpec
	for _, imp := range file.Imports {
		impPath, _ := strconv.Unquote(imp.Path.Value)
		if impPath == "embed" && imp.Name != nil && imp.Name.Name == "_" {
			continue
		}
		nextImports = append(nextImports, imp)
	}
	file.Imports = nextImports
}

// pruneUnusedNamedImports 清理将跨包常量引用替换为本包解密调用后不再被引用的普通导入，避免编译器报 imported and not used。
func pruneUnusedNamedImports(file *ast.File) {
	usedIdents := make(map[string]bool)
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if xIdent, isIdent := sel.X.(*ast.Ident); isIdent {
					usedIdents[xIdent.Name] = true
				}
			}
			return true
		})
	}

	var nextDecls []ast.Decl
	var nextImports []*ast.ImportSpec
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			nextDecls = append(nextDecls, decl)
			continue
		}
		var nextSpecs []ast.Spec
		for _, spec := range gen.Specs {
			imp, ok := spec.(*ast.ImportSpec)
			if !ok {
				nextSpecs = append(nextSpecs, spec)
				continue
			}
			localName := ""
			if imp.Name != nil {
				if imp.Name.Name == "_" || imp.Name.Name == "." {
					nextSpecs = append(nextSpecs, spec)
					nextImports = append(nextImports, imp)
					continue
				}
				localName = imp.Name.Name
			} else {
				impPath, _ := strconv.Unquote(imp.Path.Value)
				base := filepath.Base(filepath.FromSlash(impPath))
				if len(base) >= 2 && base[0] == 'v' && base[1] >= '0' && base[1] <= '9' {
					nextSpecs = append(nextSpecs, spec)
					nextImports = append(nextImports, imp)
					continue
				}
				localName = base
			}
			if usedIdents[localName] {
				nextSpecs = append(nextSpecs, spec)
				nextImports = append(nextImports, imp)
			}
		}
		if len(nextSpecs) > 0 {
			gen.Specs = nextSpecs
			nextDecls = append(nextDecls, gen)
		}
	}
	file.Decls = nextDecls
	file.Imports = nextImports
}
