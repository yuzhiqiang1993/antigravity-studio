package nodecheck

import (
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

const maxProfileIndexBytes = 1 << 20

// The client indexes provide explicit labels. Subscription URLs are never used for naming.
func profileIndex(root sourceRoot) (map[string]string, map[string]bool) {
	labels, excluded := make(map[string]string), make(map[string]bool)
	if root.index == "" {
		return labels, excluded
	}
	path := insideFile(root.path, root.index)
	if path == "" {
		return labels, excluded
	}
	f, err := os.Open(path)
	if err != nil {
		return labels, excluded
	}
	defer f.Close()
	data, exceeded, err := limitio.Read(f, maxProfileIndexBytes)
	if err != nil || exceeded {
		return labels, excluded
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) != 1 {
		return labels, excluded
	}
	items := indexField(doc.Content[0], "items")
	if items == nil || items.Kind != yaml.SequenceNode {
		return labels, excluded
	}
	for i, item := range items.Content {
		if i >= 500 {
			break
		}
		file := indexScalar(item, "file")
		if root.client == "Clash Party" {
			file = indexScalar(item, "id") + ".yaml"
		}
		if filepath.Base(file) != file || strings.ContainsAny(file, `/\\`) || !isYAML(file) {
			continue
		}
		kind := indexScalar(item, "type")
		if kind != "" && kind != "local" && kind != "remote" && kind != "file" && kind != "url" {
			excluded[file] = true
			continue
		}
		labels[file] = SafeLabel(indexScalar(item, "name"))
	}
	return labels, excluded
}

func indexField(node *yaml.Node, key string) *yaml.Node {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Kind == yaml.ScalarNode && node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func indexScalar(node *yaml.Node, key string) string {
	value := indexField(node, key)
	if value == nil || value.Kind != yaml.ScalarNode {
		return ""
	}
	return value.Value
}
