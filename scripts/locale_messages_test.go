package main

import (
	"bytes"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 包内消息无需导出给测试。直接检查源码，避免运行时回退到英文后掩盖缺译。
func TestStudioMessageLocales(t *testing.T) {
	tags := model.StudioLanguages()
	verbs := regexp.MustCompile(`%(?:\[\d+\])?[-+#0-9.]*[a-zA-Z%]`)
	files := token.NewFileSet()
	checked := 0
	for _, root := range []string{"../pkg", "../internal"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil || !(bytes.Contains(src, []byte("LocalizedMessage{")) || bytes.Contains(src, []byte("PluralMessage{"))) {
				return err
			}
			file, err := parser.ParseFile(files, path, src, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			values := localeValues(files, file)
			ast.Inspect(file, func(node ast.Node) bool {
				lit, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				texts := localeTexts(lit, tags, values)
				// 模型上下文有独立的中英文模板，不随界面扩充。
				if len(texts) == 0 || (filepath.Base(filepath.Dir(path)) == "assistance" &&
					len(texts) == 2 && texts[model.LanguageChinese] != nil && texts[model.LanguageEnglish] != nil) {
					return true
				}
				checked++
				pos := files.Position(lit.Pos())
				var want []string
				if len(texts[model.LanguageEnglish]) > 0 {
					want = verbs.FindAllString(texts[model.LanguageEnglish][0], -1)
				}
				for _, tag := range tags {
					if len(texts[tag]) == 0 {
						t.Errorf("%s: missing %s", pos, tag)
					}
					for _, text := range texts[tag] {
						got := verbs.FindAllString(text, -1)
						if strings.TrimSpace(text) == "" || !slices.Equal(got, want) {
							t.Errorf("%s: %s empty or format mismatch: got %q, want %q", pos, tag, got, want)
						}
					}
				}
				return false
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked == 0 {
		t.Fatal("no localized messages found")
	}
	t.Logf("checked %d message groups across %d languages", checked, len(tags))
}

// 逐文件扫描，其他文件和外部包的类型可能不可用。只取 Go 能在本文件求值的常量。
func localeValues(files *token.FileSet, file *ast.File) map[ast.Expr]types.TypeAndValue {
	info := types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	cfg := types.Config{Error: func(error) {}}
	_, _ = cfg.Check(file.Name.Name, files, []*ast.File{file}, &info)
	return info.Types
}

func localeTexts(lit *ast.CompositeLit, tags []string, values map[ast.Expr]types.TypeAndValue) map[string][]string {
	out := make(map[string][]string)
	for _, item := range lit.Elts {
		pair, ok := item.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := pair.Key.(*ast.BasicLit)
		if !ok || key.Kind != token.STRING {
			continue
		}
		tag, _ := strconv.Unquote(key.Value)
		if !slices.Contains(tags, tag) {
			continue
		}
		// 每个词形单独检查。读到完整常量就停，不再把拼接中的换行符当作另一条翻译。
		ast.Inspect(pair.Value, func(node ast.Node) bool {
			if expr, ok := node.(ast.Expr); ok {
				if v := values[expr].Value; v != nil && v.Kind() == constant.String {
					out[tag] = append(out[tag], constant.StringVal(v))
					return false
				}
			}
			return true
		})
	}
	return out
}

func TestLocaleTextsPreservesCompleteMessages(t *testing.T) {
	const src = `package example
	const suffix = " (" + "%d" + ")"
	var prompt = LocalizedMessage{
		"en-US": "Prompt" + "\n" + suffix,
		"zh-CN": ("提" + "示") + "\n" + suffix,
		"ja": " " + "\n",
	}
	var count = PluralMessage{
		"en-US": {One: "%" + "d file", Other: "%d " + "files"},
		"zh-CN": {Other: "文件"},
	}`
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "example.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	tags := []string{"en-US", "zh-CN", "ja"}
	values := localeValues(files, file)
	var groups []map[string][]string
	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			groups = append(groups, localeTexts(lit, tags, values))
			return false
		}
		return true
	})
	if len(groups) != 2 {
		t.Fatalf("expected two messages, got %d", len(groups))
	}
	prompt, count := groups[0], groups[1]
	if !slices.Equal(prompt["en-US"], []string{"Prompt\n (%d)"}) || !slices.Equal(prompt["zh-CN"], []string{"提示\n (%d)"}) {
		t.Errorf("split strings or lost shared placeholders: %q", prompt)
	}
	if !slices.Equal(prompt["ja"], []string{" \n"}) {
		t.Error("a whitespace-only translation must still reach the empty string check")
	}
	if !slices.Equal(count["en-US"], []string{"%d file", "%d files"}) || !slices.Equal(count["zh-CN"], []string{"文件"}) {
		t.Errorf("plural forms and mismatched placeholders must be checked separately: %q", count)
	}
}
