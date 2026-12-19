package catalog

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// 官方信封与根级报文共享同一修改路径。只索引需要编辑的层，保留未知的服务端字段。
type catalogDocument struct {
	root, response jsonwire.Object
	wrapped        bool
	models         jsonwire.Object
	list           []json.RawMessage
	negativeZero   bool
}

func openCatalog(raw []byte) (catalogDocument, error) {
	root := jsonwire.ParseObject(raw)
	if root == nil {
		if err := json.Unmarshal(raw, &root); err != nil {
			return catalogDocument{}, err
		}
	}
	negativeZero, err := jsonwire.CheckNumbers(raw)
	if err != nil {
		return catalogDocument{}, err
	}
	response, wrapped := root.LookupObject("response")
	if !wrapped {
		response = root
	}
	return catalogDocument{negativeZero: negativeZero, root: root, response: response, wrapped: wrapped, models: response.Object("models"), list: response.Array("models")}, nil
}

// 只接受已校验的片段和可以直接序列化的目录字段，浮点数由额度投影单独检查。
func catalogJSON[T jsonwire.Object | []json.RawMessage | []string | []map[string]string | map[string]bool | map[string]string | *model.ModelCompressionPolicy](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func objectOrEmpty(raw json.RawMessage) jsonwire.Object {
	if object := jsonwire.ViewObject(raw); object != nil {
		return object
	}
	return make(jsonwire.Object)
}

func (doc catalogDocument) render(target string) (string, error) {
	if doc.models != nil {
		doc.response["models"] = catalogJSON(doc.models)
	}
	if doc.list != nil {
		doc.response["models"] = catalogJSON(doc.list)
	}
	if doc.wrapped {
		doc.root["response"] = catalogJSON(doc.response)
	}
	if target != "" {
		rewriteCatalogFields(doc.root, target)
	}
	raw, err := json.MarshalIndent(doc.root, "", "  ")
	return string(raw), err
}

// visit 的索引由同一遍扫描复用，不跨条目持有。
func (doc catalogDocument) visitModels(visit func(key string, item jsonwire.Object)) {
	item := make(jsonwire.Object)
	for id, raw := range doc.models {
		if item.ReadView(raw) {
			visit(id, item)
		}
	}
	for _, raw := range doc.list {
		if item.ReadView(raw) {
			visit(item.Text("id"), item)
		}
	}
}

func (doc catalogDocument) runtimeIDs(excludedCatalogIDs ...string) map[string]bool {
	if len(doc.root) == 0 {
		return nil
	}
	excluded := make(map[string]bool, len(excludedCatalogIDs))
	for _, id := range excludedCatalogIDs {
		if norm := model.NormalizeModelID(id); norm != "" {
			excluded[norm] = true
		}
	}
	out := make(map[string]bool)
	doc.visitModels(func(id string, item jsonwire.Object) {
		if id != "" && excluded[model.NormalizeModelID(id)] {
			return
		}
		if runtime := model.NormalizeModelID(item.FirstString("model", "runtimeModelId")); runtime != "" {
			out[runtime] = true
		}
	})
	return out
}

func rewriteCatalogString(value, target string) string {
	for _, host := range network.DefaultCloudCodeHosts() {
		value = strings.ReplaceAll(value, host, target)
	}
	return value
}

func rewriteCatalogFields(obj jsonwire.Object, target string) {
	var renamed []string
	for key, raw := range obj {
		obj[key] = rewriteCatalogValue(raw, target)
		if rewriteCatalogString(key, target) != key {
			renamed = append(renamed, key)
		}
	}
	for _, key := range renamed {
		obj[rewriteCatalogString(key, target)] = obj[key]
		delete(obj, key)
	}
}

// 未命中官方域名的分支无需展开，包括大段图片和模型元数据。
func rewriteCatalogValue(raw json.RawMessage, target string) json.RawMessage {
	for _, host := range network.DefaultCloudCodeHosts() {
		if !bytes.Contains(raw, []byte(host)) {
			continue
		}
		switch raw[0] {
		case '"':
			text, _ := jsonwire.String(raw)
			return jsonwire.Scalar(rewriteCatalogString(text, target))
		case '{':
			obj := jsonwire.ViewObject(raw)
			rewriteCatalogFields(obj, target)
			return catalogJSON(obj)
		case '[':
			items := jsonwire.Array(raw)
			for i, v := range items {
				items[i] = rewriteCatalogValue(v, target)
			}
			return catalogJSON(items)
		}
	}
	return raw
}

// 额度更新时每次只格式化一个模型，避免把整个 models 对象按信封深度反复编码。
func (doc catalogDocument) renderQuotas(size int) (string, error) {
	if !doc.negativeZero {
		var out strings.Builder
		const maxIndentReserve = 64 << 10
		out.Grow(size + min(size, maxIndentReserve))
		e := jsontext.NewEncoder(&out, jsontext.WithIndent("  "), jsontext.SpaceAfterColon(true),
			jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true), jsontext.ReorderRawObjects(true),
			jsontext.CanonicalizeRawInts(true), jsontext.CanonicalizeRawFloats(true))
		nestedKey := "models"
		if doc.wrapped {
			nestedKey = "response"
		}
		if err := doc.writeFields(e, doc.root, nestedKey); err == nil {
			return strings.TrimSuffix(out.String(), "\n"), nil
		}
	}
	// 重复键、非法代理码位和负零走兼容分支，不能改变未知字段的解释。
	body, err := doc.render("")
	if err != nil {
		return "", err
	}
	normalized, err := jsonwire.NormalizeDocument(body)
	if err != nil {
		return "", err
	}
	var indented bytes.Buffer
	err = json.Indent(&indented, normalized, "", "  ")
	return indented.String(), err
}

func (doc catalogDocument) writeFields(e *jsontext.Encoder, fields jsonwire.Object, nestedKey string) error {
	if err := e.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if err := e.WriteToken(jsontext.String(name)); err != nil {
			return err
		}
		var err error
		switch {
		case nestedKey == "response" && name == nestedKey:
			err = doc.writeFields(e, doc.response, "models")
		case nestedKey == "models" && name == nestedKey:
			err = doc.writeFields(e, doc.models, "")
		default:
			err = e.WriteValue(jsontext.Value(fields[name]))
		}
		if err != nil {
			return err
		}
	}
	return e.WriteToken(jsontext.EndObject)
}
