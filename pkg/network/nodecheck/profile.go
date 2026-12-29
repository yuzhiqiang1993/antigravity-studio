package nodecheck

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

const (
	maxProfileBytes     = 4 << 20
	maxProfileNodes     = 4096
	maxProfileProviders = 128
	maxProfileDepth     = 24
)

var unsafeLabel = regexp.MustCompile(`(?i)(://|www\.|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,63}\b|\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:[0-9a-f]{0,4}:){2,}[0-9a-f:.]*|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{32}|@|(?:token|password|passwd|uuid|secret|api[_-]?key)\s*[:=])`)

// SafeLabel returns a display name only when it contains no recognizable endpoint or credential.
func SafeLabel(raw string) string {
	label := strings.TrimSpace(raw)
	if label == "" || len([]rune(label)) > 160 || unsafeLabel.MatchString(label) {
		return ""
	}
	for _, r := range label {
		if unicode.IsControl(r) || r == '\u202e' || r == '\u202d' || r == '\u2066' || r == '\u2067' || r == '\u2068' || r == '\u2069' {
			return ""
		}
	}
	if net.ParseIP(strings.Trim(label, "[]")) != nil {
		return ""
	}
	return label
}

// LoadProfile reads local nodes and already cached providers without starting provider updates.
func LoadProfile(source Source) ([]Node, int, int, error) {
	root, err := readProfile(source.Path)
	if err != nil {
		return nil, 0, 0, err
	}
	provider := SafeLabel(source.Label)
	if provider == "" {
		provider = SafeLabel(strings.TrimSuffix(filepath.Base(source.Path), filepath.Ext(source.Path)))
	}
	if provider == "" {
		provider = "Local configuration"
	}
	nodes, skipped, notices := extractProfileNodes(root["proxies"], provider, "", "")
	caches := fieldsOf(root["proxy-providers"])
	if len(caches) > maxProfileProviders {
		return nil, 0, 0, errors.New("too many local providers")
	}
	keys := make([]string, 0, len(caches))
	for key := range caches {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		cfg := fieldsOf(caches[key])
		if cfg == nil {
			skipped++
			continue
		}
		path, ok := providerCachePath(source, key, cfg, caches)
		if !ok {
			skipped++
			continue
		}
		cached, err := readCachedProfile(source.Path, path)
		if err != nil {
			skipped++
			continue
		}
		// 客户端按 provider 前后缀显示节点，复制名称时保持一致。不能安全还原的改名规则跳过。
		override := fieldsOf(cfg["override"])
		if present(override["proxy-name"]) || present(override["dialer-proxy"]) {
			skipped++
			continue
		}
		prefix, suffix := fieldText(override["additional-prefix"]), fieldText(override["additional-suffix"])
		extra, rejected, messages := extractProfileNodes(cached["proxies"], cachedProviderLabel(provider, key), prefix, suffix)
		nodes = append(nodes, extra...)
		skipped += rejected
		notices += messages
		if len(nodes) > maxProfileNodes {
			return nil, 0, 0, errors.New("too many local nodes")
		}
	}
	return nodes, skipped, notices, nil
}

func cachedProviderLabel(provider, key string) string {
	label := SafeLabel(key)
	if label == "" {
		return provider
	}
	generic := strings.ToLower(strings.TrimSpace(provider))
	_, numberErr := strconv.ParseUint(generic, 10, 64)
	if numberErr == nil || generic == "config" || generic == "configuration" || generic == "profile" || generic == "mihomo" || generic == "clash" || generic == "local configuration" {
		return label
	}
	if label == provider {
		return provider
	}
	return provider + " · " + label
}

func localProviderPath(profile, candidate string) (string, bool) {
	if candidate == "" || filepath.IsAbs(candidate) || strings.Contains(candidate, ":") || strings.Contains(candidate, "\\") {
		return "", false
	}
	for part := range strings.SplitSeq(filepath.ToSlash(candidate), "/") {
		if part == ".." {
			return "", false
		}
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(profile))
	if err != nil {
		return "", false
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", false
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root, candidate))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	return path, err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func readProfile(path string) (profileFields, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("node configuration must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot read local node configuration")
	}
	return decodeProfile(file)
}

func readCachedProfile(profile, path string) (profileFields, error) {
	root, err := filepath.EvalSymlinks(filepath.Dir(profile))
	if err != nil {
		return nil, errors.New("cannot read local provider directory")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, errors.New("cannot resolve local provider directory")
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return nil, errors.New("invalid local provider path")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("provider cache must be a regular file")
	}
	file, err := os.OpenInRoot(root, rel)
	if err != nil {
		return nil, errors.New("cannot read local provider cache")
	}
	return decodeProfile(file)
}

func decodeProfile(file *os.File) (profileFields, error) {
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxProfileBytes {
		return nil, errors.New("node configuration must be a regular file under 4 MiB")
	}
	data, exceeded, err := limitio.Read(file, maxProfileBytes)
	if err != nil || exceeded {
		return nil, errors.New("cannot read bounded node configuration")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var document yaml.Node
	if decoder.Decode(&document) != nil || !selectProfileFields(&document) {
		return nil, errUnsafeProfile
	}
	if err := validateProfileYAML(&document, 0); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("multiple YAML documents are unsupported")
	}
	root := fieldsOf(document.Content[0])
	if root == nil {
		return nil, errInvalidMapping
	}
	return root, nil
}

func selectProfileFields(document *yaml.Node) bool {
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return false
	}
	root := document.Content[0]
	var selected []*yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Value == "proxies" || key.Value == "proxy-providers" {
			selected = append(selected, key, root.Content[i+1])
		}
	}
	root.Content = selected
	return true
}

var (
	errUnsafeProfile  = errors.New("invalid or unsupported node configuration")
	errInvalidMapping = errors.New("node configuration must contain a mapping")
)

func validateProfileYAML(node *yaml.Node, depth int) error {
	if depth > maxProfileDepth || node.Anchor != "" || len(node.Content) > maxProfileNodes*2 {
		return errUnsafeProfile
	}
	switch node.Kind {
	case yaml.DocumentNode:
	case yaml.MappingNode:
		if node.Tag != yamlMappingTag {
			return errUnsafeProfile
		}
		// 保持原解码器对重复键的拒绝和错误分类，不能由后写入的值掩盖前一个。
		seen := make(map[string]bool, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || seen[key.Value] {
				return errInvalidMapping
			}
			seen[key.Value] = true
		}
	case yaml.SequenceNode:
		if node.Tag != yamlSequenceTag {
			return errUnsafeProfile
		}
	case yaml.ScalarNode:
		switch node.Tag {
		case yamlStringTag, yamlNullTag, yamlIntTag, yamlFloatTag, yamlBoolTag:
			if node.Style&yaml.TaggedStyle != 0 && node.Decode(new(string)) != nil {
				return errInvalidMapping
			}
		default:
			return errUnsafeProfile
		}
	default:
		return errUnsafeProfile
	}
	for _, child := range node.Content {
		if err := validateProfileYAML(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// 订阅中常用外观像节点的行展示流量、到期和更新提示。不能测速或推荐给用户。
var profileNotice = regexp.MustCompile(`(?i)剩余流量|流量剩余|套餐到期|订阅到期|距离下次.{0,10}重置|流量重置|重置时间|更新软件|如果.{0,8}节点可用|官网[：: ]|(?:刷新|更新).{0,10}订阅|订阅.{0,8}(?:刷新|更新)|(?:traffic|data) remaining|remaining (?:traffic|data)|(?:plan|subscription) expires`)

func extractProfileNodes(raw *yaml.Node, provider, prefix, suffix string) ([]Node, int, int) {
	entries := sequenceOf(raw)
	var nodes []Node
	skipped, notices := 0, 0
	for i, entry := range entries {
		if i >= maxProfileNodes {
			skipped += len(entries) - i
			break
		}
		proxy := fieldsOf(entry)
		if proxy == nil {
			skipped++
			continue
		}
		name := fieldText(proxy["name"])
		if (prefix != "" || suffix != "") && proxy["name"] != nil && proxy["name"].Tag == yamlStringTag {
			name = prefix + name + suffix
			proxy["name"] = newTextField(name)
		}
		if profileNotice.MatchString(name) || (strings.Contains(name, "官网") && SafeLabel(name) == "") {
			notices++
			continue
		}
		node, ok := parseProfileNode(proxy, provider)
		if !ok {
			skipped++
			continue
		}
		nodes = append(nodes, node)
	}
	return nodes, skipped, notices
}
