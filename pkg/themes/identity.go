package themes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// LegacyStudioPackID 是旧版 Studio 配置与宿主插件共用的无指纹 ID。
const LegacyStudioPackID = "antigravity-studio"
const studioThemeUID = officialCommunityAuthorKey + "/" + LegacyStudioPackID

// StudioThemeInstallID 与社区仓构建器使用同一个作者和主题名。
func StudioThemeInstallID() string {
	_, _, id := BuildCanonicalThemeIdentity(officialCommunityAuthorKey, LegacyStudioPackID)
	return id
}

// StudioOctopusMode 只匹配已安装的章鱼版及其真实变体，排除同名主题和旧电路徽标。
func StudioOctopusMode(dir string, state HostActiveThemeState) string {
	if state.ActiveLightPreset == "" && state.ActiveDarkPreset == "" {
		return ""
	}
	pack, err := loadPackDirectory(dir, model.ThemeSourceAntigravityPlugin, filepath.Base(dir))
	if err != nil || pack.summary.UID != studioThemeUID {
		return ""
	}
	version, valid := parseThemeSemver(pack.summary.Version)
	if !valid || version[0] < 1 || (version[0] == 1 && version[1] < 1) {
		return ""
	}
	return PackActiveHostMode(pack.summary, state)
}

// FindStudioPluginID 只读查找社区安装包或早期导出的同源插件，优先使用升级后的目录。
func FindStudioPluginID(pluginsRoot string) (string, bool) {
	for _, id := range []string{StudioThemeInstallID(), LegacyStudioPackID} {
		dir := filepath.Join(pluginsRoot, id)
		pack, err := loadPackDirectory(dir, model.ThemeSourceAntigravityPlugin, id)
		if err == nil && len(pack.variants) > 0 && isStudioTheme(pack.summary) {
			return id, true
		}
	}
	return "", false
}

func isStudioTheme(pack model.ThemePackSummary) bool {
	if uid := NormalizeThemeUID(pack.UID); uid != "" && uid != "local/"+LegacyStudioPackID {
		return uid == studioThemeUID
	}
	// 早期导出的插件没有 UID，仅凭目录名不能认领其他作者的同名主题。
	return pack.PackID == LegacyStudioPackID && pack.Name == LegacyStudioPackID &&
		pack.DisplayName == "Antigravity Studio" && pack.AuthorName == "Antigravity Studio" &&
		(pack.AuthorURL == "" || strings.EqualFold(extractGitHubHandle(pack.AuthorURL, ""), officialCommunityAuthorKey))
}

// NormalizeThemeUID 规范化联合主题唯一标识（<author_key>/<slug>）。
func NormalizeThemeUID(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 {
		return ""
	}
	scope := sanitizeSlugSegment(parts[0], 48)
	slug := SanitizePackID(parts[1])
	if scope == "" || slug == "" {
		return ""
	}
	return scope + "/" + slug
}

// ResolveAuthorKey 计算确定性作者唯一键（与 antigravity-themes 构建脚本一致），
// 优先级：GitHub handle > 归一化作者 URL > 归一化作者名 + 短哈希。
func ResolveAuthorKey(name, rawURL, github string) string {
	if gh := extractGitHubHandle(rawURL, github); gh != "" {
		return strings.ToLower(gh)
	}
	if cleanedURL := sanitizeExternalURL(rawURL); cleanedURL != "" {
		if u, err := url.Parse(cleanedURL); err == nil && u.Host != "" {
			norm := strings.ToLower(u.Host) + strings.ToLower(strings.TrimRight(u.Path, "/"))
			slug := sanitizeSlugSegment(norm, 24)
			hash := shortSHA256Hex(norm, 6)
			if slug != "" {
				return slug + "-" + hash
			}
			return "url-" + hash
		}
	}
	cleanName := strings.ToLower(strings.TrimSpace(name))
	if cleanName == "" {
		return "community"
	}
	slug := sanitizeSlugSegment(cleanName, 24)
	hash := shortSHA256Hex(cleanName, 6)
	if slug != "" {
		return slug + "-" + hash
	}
	return "author-" + hash
}

// BuildCanonicalThemeIdentity 联合 (authorKey, slug) 生成全局唯一逻辑 UID、8 位指纹与安全安装 ID。
func BuildCanonicalThemeIdentity(authorKey, slug string) (uid, fingerprint, installID string) {
	scope := sanitizeSlugSegment(authorKey, 48)
	if scope == "" {
		scope = "community"
	}
	cleanSlug := SanitizePackID(slug)
	if cleanSlug == "" {
		cleanSlug = "theme"
	}
	uid = scope + "/" + cleanSlug
	fingerprint = shortSHA256Hex(scope+"\x00"+cleanSlug, 8)
	maxSlugLen := 63 - 1 - len(fingerprint)
	trimmed := cleanSlug
	if len(trimmed) > maxSlugLen {
		trimmed = strings.TrimRight(trimmed[:maxSlugLen], "-._")
	}
	if trimmed == "" {
		trimmed = "theme"
	}
	installID = trimmed + "-" + fingerprint
	return uid, fingerprint, installID
}

// CompareThemeVersions 比较两个主题语义化版本号（如 "1.2.0" 与 "1.1.5"）：
// a > b 返回 1，a < b 返回 -1，相等或无法解析返回 0。
func CompareThemeVersions(a, b string) int {
	va, okA := parseThemeSemver(a)
	vb, okB := parseThemeSemver(b)
	if !okA || !okB {
		return 0
	}
	for i := 0; i < 3; i++ {
		if va[i] > vb[i] {
			return 1
		}
		if va[i] < vb[i] {
			return -1
		}
	}
	return 0
}

func parseThemeSemver(raw string) ([3]int, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "v"), "V"))
	if s == "" {
		return [3]int{}, false
	}
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// FindInstalledCommunityPack 查找本机 Antigravity 插件目录中与该社区主题对应的已装包，
// 避免不同作者的同名主题互相误标，同时返回已装包摘要以便对比版本更新。
func FindInstalledCommunityPack(
	item model.CommunityThemeItem,
	installedByUID map[string]model.ThemePackSummary,
	installedByPackID map[string]model.ThemePackSummary,
) (model.ThemePackSummary, bool) {
	if uid := NormalizeThemeUID(item.UID); uid != "" {
		if pack, ok := installedByUID[uid]; ok {
			return pack, true
		}
	}
	if id := strings.ToLower(strings.TrimSpace(item.ID)); id != "" {
		if pack, ok := installedByPackID[id]; ok {
			packUID := NormalizeThemeUID(pack.UID)
			itemUID := NormalizeThemeUID(item.UID)
			// 新版 Studio 安装目录必须带有匹配的 UID，不能只认目录名。
			if packUID == itemUID || itemUID == "" || (packUID == "" && itemUID != studioThemeUID) {
				return pack, true
			}
		}
	}
	legacy := strings.ToLower(strings.TrimSpace(item.LegacyID))
	if legacy == "" || legacy == strings.ToLower(strings.TrimSpace(item.ID)) {
		return model.ThemePackSummary{}, false
	}
	pack, ok := installedByPackID[legacy]
	if !ok || !isLegacyPackSameSource(pack, item) {
		return model.ThemePackSummary{}, false
	}
	return pack, true
}

// MatchesInstalledCommunityTheme 精确判断某个社区主题条目是否已安装到本机 Antigravity 插件目录。
func MatchesInstalledCommunityTheme(
	item model.CommunityThemeItem,
	installedByUID map[string]bool,
	installedByPackID map[string]model.ThemePackSummary,
) bool {
	uidMap := make(map[string]model.ThemePackSummary, len(installedByUID))
	for uid, ok := range installedByUID {
		if ok {
			uidMap[uid] = model.ThemePackSummary{UID: uid}
		}
	}
	_, matched := FindInstalledCommunityPack(item, uidMap, installedByPackID)
	return matched
}

func isLegacyPackSameSource(pack model.ThemePackSummary, item model.CommunityThemeItem) bool {
	itemUID := NormalizeThemeUID(item.UID)
	if itemUID == studioThemeUID {
		return pack.PackID == LegacyStudioPackID && isStudioTheme(pack)
	}
	if pack.PackID == LegacyStudioPackID && isStudioTheme(pack) {
		return false
	}
	if packUID := NormalizeThemeUID(pack.UID); packUID != "" {
		if itemUID != "" && packUID == itemUID {
			return true
		}
		// 兼容早期本机安装/保存时被写成了 local/<slug> 但作者仍为 Antigravity Studio 的旧版官方包
		if strings.HasPrefix(packUID, "local/") &&
			strings.EqualFold(strings.TrimSpace(pack.AuthorName), "Antigravity Studio") &&
			isOfficialCommunityAuthor(item.AuthorKey, item.AuthorGitHub) {
			return true
		}
		return false
	}
	packGH := extractGitHubHandle(pack.AuthorURL, "")
	itemGH := strings.ToLower(strings.TrimSpace(item.AuthorGitHub))
	if packGH != "" && itemGH != "" {
		return strings.EqualFold(packGH, itemGH)
	}
	packAuthor := strings.TrimSpace(pack.AuthorName)
	itemAuthor := strings.TrimSpace(item.AuthorName)
	if packAuthor != "" && itemAuthor != "" {
		if strings.EqualFold(packAuthor, itemAuthor) {
			return true
		}
		// 早期内置精选包写入的作者名为 "Antigravity Studio"，社区仓库统一为官方 GitHub 用户名后仍视为同源旧包
		if strings.EqualFold(packAuthor, "Antigravity Studio") &&
			isOfficialCommunityAuthor(item.AuthorKey, item.AuthorGitHub) {
			return true
		}
		return false
	}
	return true
}

// ensureInstalledPluginIdentity 确保安装落盘后的 plugin.json 包含规范化的 name、studioUid 与 studioSlug。
func ensureInstalledPluginIdentity(packDir, packID, uid, slug string) error {
	manifestPath := filepath.Join(packDir, "plugin.json")
	rawBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(StripJSONC(rawBytes), &doc); err != nil {
		return err
	}
	if doc == nil {
		doc = make(map[string]json.RawMessage)
	}
	setJSONString := func(key, value string) bool {
		if value == "" {
			return false
		}
		var cur string
		if raw, ok := doc[key]; ok && json.Unmarshal(raw, &cur) == nil && cur == value {
			return false
		}
		enc, encErr := json.Marshal(value)
		if encErr != nil {
			return false
		}
		doc[key] = enc
		return true
	}
	changed := setJSONString("name", packID)
	if setJSONString("studioUid", NormalizeThemeUID(uid)) {
		changed = true
	}
	if setJSONString("studioSlug", SanitizePackID(slug)) {
		changed = true
	}
	if !changed {
		return nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, append(encoded, '\n'), 0o600)
}

// cleanupMigratedLegacyPlugin 在社区主题升级为联合唯一 ID 目录后，安全清理同源旧版无指纹目录，
// 避免「已安装」列表中同时出现新旧两张重复卡片；若旧目录属于其他作者或非纯主题插件则绝不触碰。
func cleanupMigratedLegacyPlugin(pluginsRoot, newPackID string, item model.CommunityThemeItem) {
	legacyID := SanitizePackID(item.LegacyID)
	if legacyID == "" || strings.EqualFold(legacyID, newPackID) {
		return
	}
	legacyDir := filepath.Join(filepath.Clean(pluginsRoot), legacyID)
	if filepath.Dir(legacyDir) != filepath.Clean(pluginsRoot) {
		return
	}
	if !IsPureThemePluginDir(legacyDir) {
		return
	}
	loaded, err := loadPackDirectory(legacyDir, model.ThemeSourceAntigravityPlugin, legacyID)
	if err != nil {
		return
	}
	if !isLegacyPackSameSource(loaded.summary, item) {
		return
	}
	_ = os.RemoveAll(legacyDir)
}

// ensureDraftVariantIDs 保证保存草稿时每个变体 ID 都与当前 packID 唯一绑定，
// 防止从原主题 Remix 另存后变体 ID 与原主题在 Antigravity 宿主内冲突。
func ensureDraftVariantIDs(packID string, variants []model.EditableThemeVariant) []model.EditableThemeVariant {
	out := make([]model.EditableThemeVariant, len(variants))
	used := make(map[string]bool, len(variants))
	prefix := strings.ToLower(packID) + "-"
	for i, v := range variants {
		mode := normalizeMode(v.Mode)
		id := SanitizePackID(v.ID)
		if id == "" || (!strings.HasPrefix(id, prefix) && id != strings.ToLower(packID)) {
			id = fmt.Sprintf("%s-%s", packID, mode)
		}
		if used[id] {
			for n := 2; ; n++ {
				cand := fmt.Sprintf("%s-%s-%d", packID, mode, n)
				if !used[cand] {
					id = cand
					break
				}
			}
		}
		used[id] = true
		v.ID = id
		out[i] = v
	}
	return out
}

// resolveInstallTargetIdentity 为手动导入或社区安装解析最终防冲突插件目录名与联合唯一 ID。
// 若目标目录已被不同作者/不同 UID 的主题占用，自动基于 (authorKey, slug) 派生隔离 ID 并重写变体 ID。
func resolveInstallTargetIdentity(
	pluginsRoot, stagingDir, preferredPackID, explicitUID, explicitSlug string,
	report model.ThemeValidationReport,
	sourcePath string,
) (packID, uid, slug, warning string, err error) {
	packID = SanitizePackID(preferredPackID)
	if packID == "" {
		packID = report.PackID
	}
	if packID == "" {
		packID = SanitizePackID(filepath.Base(sourcePath))
	}
	if packID == "" {
		return "", "", "", "", fmt.Errorf("无法推导有效的主题插件 ID")
	}
	slug = SanitizePackID(explicitSlug)
	if slug == "" {
		slug = SanitizePackID(report.Manifest.Slug)
	}
	if slug == "" {
		slug = packID
	}
	uid = NormalizeThemeUID(explicitUID)
	if uid == "" {
		uid = NormalizeThemeUID(report.Manifest.UID)
	}

	targetDir := filepath.Join(pluginsRoot, packID)
	if _, statErr := os.Stat(targetDir); statErr != nil {
		return packID, uid, slug, "", nil
	}
	if !IsPureThemePluginDir(targetDir) {
		return "", "", "", "", fmt.Errorf("插件目录 %q 已存在非主题插件，已拒绝覆盖", packID)
	}
	if preferredPackID != "" {
		if uid == studioThemeUID {
			existing, _, err := readManifest(targetDir, packID)
			if err != nil || existing.UID != uid {
				return "", "", "", "", fmt.Errorf("无法确认插件 %q 与社区主题同源，已拒绝覆盖", packID)
			}
		}
		return packID, uid, slug, "", nil
	}
	existing, _, _ := readManifest(targetDir, packID)
	if isSameThemeOrigin(existing, report.Manifest, uid) {
		return packID, uid, slug, "", nil
	}

	authorKey := ResolveAuthorKey(report.Manifest.AuthorName, report.Manifest.AuthorURL, "")
	altUID, altFP, altID := BuildCanonicalThemeIdentity(authorKey, slug)
	if uid != "" {
		altUID = uid
	}
	finalID := pickAvailablePluginDirID(pluginsRoot, altID, altUID)
	if rewriteErr := appendFingerprintToStagingVariants(stagingDir, altFP); rewriteErr != nil {
		return "", "", "", "", rewriteErr
	}
	warn := fmt.Sprintf("检测到已有不同作者的同名主题 %q，已自动隔离安装为 %q", packID, finalID)
	return finalID, altUID, slug, warn, nil
}

func isSameThemeOrigin(existing, incoming model.ThemePackManifest, incomingUID string) bool {
	existUID := NormalizeThemeUID(existing.UID)
	inUID := NormalizeThemeUID(incomingUID)
	if inUID == "" {
		inUID = NormalizeThemeUID(incoming.UID)
	}
	if existUID != "" && inUID != "" {
		return existUID == inUID
	}
	hasExistAuthor := strings.TrimSpace(existing.AuthorName) != "" || strings.TrimSpace(existing.AuthorURL) != ""
	hasInAuthor := strings.TrimSpace(incoming.AuthorName) != "" || strings.TrimSpace(incoming.AuthorURL) != ""
	if hasExistAuthor && hasInAuthor {
		return ResolveAuthorKey(existing.AuthorName, existing.AuthorURL, "") ==
			ResolveAuthorKey(incoming.AuthorName, incoming.AuthorURL, "")
	}
	return existUID == "" && inUID == ""
}

func pickAvailablePluginDirID(pluginsRoot, candidateID, targetUID string) string {
	for i := 0; i < 100; i++ {
		cand := candidateID
		if i > 0 {
			cand = fmt.Sprintf("%s-%d", candidateID, i+1)
		}
		dir := filepath.Join(pluginsRoot, cand)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return cand
		}
		if IsPureThemePluginDir(dir) {
			if m, _, _ := readManifest(dir, cand); targetUID != "" && NormalizeThemeUID(m.UID) == targetUID {
				return cand
			}
		}
	}
	return candidateID
}

func appendFingerprintToStagingVariants(stagingDir, fingerprint string) error {
	themesDir := filepath.Join(stagingDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return err
	}
	suffix := "-" + strings.ToLower(fingerprint)
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".jsonc") {
			continue
		}
		p := filepath.Join(themesDir, entry.Name())
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(StripJSONC(raw), &doc) != nil || doc == nil {
			continue
		}
		var curID string
		if rawID, ok := doc["id"]; ok {
			_ = json.Unmarshal(rawID, &curID)
		}
		if strings.TrimSpace(curID) == "" {
			curID = strings.TrimSuffix(strings.TrimSuffix(entry.Name(), ".jsonc"), ".json")
		}
		if strings.HasSuffix(strings.ToLower(curID), suffix) {
			continue
		}
		enc, _ := json.Marshal(curID + suffix)
		doc["id"] = enc
		encoded, marshalErr := json.MarshalIndent(doc, "", "  ")
		if marshalErr != nil {
			return marshalErr
		}
		if err := os.WriteFile(p, append(encoded, '\n'), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func shortSHA256Hex(raw string, hexLen int) string {
	sum := sha256.Sum256([]byte(raw))
	full := hex.EncodeToString(sum[:])
	if hexLen <= 0 || hexLen >= len(full) {
		return full
	}
	return full[:hexLen]
}

func sanitizeSlugSegment(raw string, maxLen int) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		default:
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}
