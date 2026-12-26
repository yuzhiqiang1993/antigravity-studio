package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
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

// 包内消息无需导出给测试。读取字面量，避免运行时回退到英文后掩盖缺译。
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
			ast.Inspect(file, func(node ast.Node) bool {
				lit, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				texts := localeTexts(lit, tags)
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

func localeTexts(lit *ast.CompositeLit, tags []string) map[string][]string {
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
		// 普通消息是单个字符串，PluralMessage 的每种词形也应保留同一组参数。
		ast.Inspect(pair.Value, func(node ast.Node) bool {
			if v, ok := node.(*ast.BasicLit); ok && v.Kind == token.STRING {
				text, _ := strconv.Unquote(v.Value)
				out[tag] = append(out[tag], text)
			}
			return true
		})
	}
	return out
}
