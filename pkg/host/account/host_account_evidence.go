package account

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// fileStamp 文件戳（mtime + size）。
// SQLite WAL 模式下写入可能只落到 -wal，因此 state.vscdb 的戳必须同时覆盖 db 与 -wal。
type fileStamp struct {
	modNano int64
	size    int64
}

func stampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{modNano: fi.ModTime().UnixNano(), size: fi.Size()}
}

// stateDbProfileEntry 缓存 state.vscdb 的账号解析结果。
// 5s 账号同步会反复读同一份凭据库，文件未变时没必要重复打开 SQLite。
type stateDbProfileEntry struct {
	db      fileStamp
	wal     fileStamp
	profile *model.AccountProfile
}

var stateDbProfileCache sync.Map // dbPath -> stateDbProfileEntry

// appCliCredentialEntry 缓存 App/CLI 共享凭据的解析结果。
type appCliCredentialEntry struct {
	stamp   fileStamp
	profile *model.AccountProfile
}

var appCliCredentialCache sync.Map // path -> appCliCredentialEntry

// cloneAccountProfile 返回只读副本，避免调用方意外改写缓存中的实例。
func cloneAccountProfile(profile *model.AccountProfile) *model.AccountProfile {
	if profile == nil {
		return nil
	}
	copied := *profile
	return &copied
}

// HostAccountEvidence 保存单个宿主生态的账号证据。
// RuntimeProfile 只来自运行态接口；Profile 为运行态优先、静态配置兜底的导入来源。
type HostAccountEvidence struct {
	RuntimeProfile    *model.AccountProfile
	ConfiguredProfile *model.AccountProfile
}

// Profile 返回用于导入账号池的证据，运行态优先。
func (e HostAccountEvidence) Profile() *model.AccountProfile {
	if e.RuntimeProfile != nil {
		return e.RuntimeProfile
	}
	return e.ConfiguredProfile
}

func detectIdeEvidence(ctx context.Context, hosts []model.HostDetailedStatus) HostAccountEvidence {
	evidence := HostAccountEvidence{}
	for _, h := range hosts {
		if h.Type != model.HostTypeIDE || !h.IsRunning || h.ActiveEmail == nil {
			continue
		}
		email := strings.TrimSpace(*h.ActiveEmail)
		if model.IsValidAccountEmail(email) {
			evidence.RuntimeProfile = &model.AccountProfile{
				Email: email,
				Name:  hostDisplayName(email),
				Tier:  model.TierPro,
			}
		}
		break
	}
	if profile := readStateDbProfile(ctx, model.HostTypeIDE); profile != nil {
		evidence.ConfiguredProfile = profile
		if evidence.RuntimeProfile == nil {
			for _, h := range hosts {
				if h.Type == model.HostTypeIDE && h.IsRunning {
					evidence.RuntimeProfile = profile
					break
				}
			}
		}
	}
	return evidence
}

func detectAppCliEvidence(hosts []model.HostDetailedStatus) HostAccountEvidence {
	evidence := HostAccountEvidence{}
	var cliProfile *model.AccountProfile
	for _, h := range hosts {
		if (h.Type != model.HostTypeApp && h.Type != model.HostTypeCLI) ||
			!h.IsRunning || h.ActiveEmail == nil {
			continue
		}
		email := strings.TrimSpace(*h.ActiveEmail)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		profile := &model.AccountProfile{
			Email: email,
			Name:  hostDisplayName(email),
			Tier:  model.TierPro,
		}
		if h.Type == model.HostTypeApp {
			evidence.RuntimeProfile = profile
			break
		}
		if cliProfile == nil {
			cliProfile = profile
		}
	}
	if evidence.RuntimeProfile == nil {
		evidence.RuntimeProfile = cliProfile
	}
	evidence.ConfiguredProfile = readAppCliCredentialProfile()
	return evidence
}

// readStateDbProfile 读取 IDE state.vscdb 中的静态账号配置。
func readStateDbProfile(ctx context.Context, hostType model.HostType) *model.AccountProfile {
	dbPath, err := statedb.ResolveStateDbPath(hostType)
	if err != nil || !fileExists(dbPath) {
		return nil
	}

	dbStamp := stampOf(dbPath)
	walStamp := stampOf(dbPath + "-wal")
	if cached, ok := stateDbProfileCache.Load(dbPath); ok {
		entry := cached.(stateDbProfileEntry)
		if entry.db == dbStamp && entry.wal == walStamp {
			return cloneAccountProfile(entry.profile)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	profile, err := statedb.NewSQLiteStateDbInjector().ReadProfile(ctx, dbPath)
	if err != nil || profile == nil || !model.IsValidAccountEmail(profile.Email) {
		// 读失败不写缓存，避免一次瞬时失败被固化。
		return nil
	}
	profile.Email = strings.TrimSpace(profile.Email)
	stateDbProfileCache.Store(dbPath, stateDbProfileEntry{
		db:      dbStamp,
		wal:     walStamp,
		profile: cloneAccountProfile(profile),
	})
	return profile
}

// readAppCliCredentialProfile 读取 App/CLI 共享凭据中的静态账号配置。
func readAppCliCredentialProfile() *model.AccountProfile {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return readAppCliCredentialProfileFromPath(resolveJetskiStandaloneTokenFile(home))
}

// readAppCliCredentialProfileFromPath 读取指定共享凭据文件（测试与自定义数据目录使用）。
// 文件未变化时直接返回缓存结果，避免 5s 同步反复读取与解析 JSON。
func readAppCliCredentialProfileFromPath(path string) *model.AccountProfile {
	stamp := stampOf(path)
	if cached, ok := appCliCredentialCache.Load(path); ok {
		entry := cached.(appCliCredentialEntry)
		if entry.stamp == stamp {
			return cloneAccountProfile(entry.profile)
		}
	}

	profile := parseAppCliCredentialProfile(path)
	if profile != nil {
		appCliCredentialCache.Store(path, appCliCredentialEntry{
			stamp:   stamp,
			profile: cloneAccountProfile(profile),
		})
	}
	return profile
}

func readAppCliCredential(path string) (root, tokenObj map[string]any, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, nil, err
	}
	tokenObj, _ = root["token"].(map[string]any)
	return root, tokenObj, nil
}

func appCliCredentialEmail(root, tokenObj map[string]any) string {
	if email := stringField(root, "email", "id_token_email", "user_email", "antigravity_cockpit_active_email"); email != "" {
		return email
	}
	return stringField(tokenObj, "email", "id_token_email", "user_email")
}

func parseAppCliCredentialProfile(path string) *model.AccountProfile {
	root, tokenObj, err := readAppCliCredential(path)
	if err != nil {
		return nil
	}
	email := appCliCredentialEmail(root, tokenObj)
	accessToken := nestedStringField(root, tokenObj, "access_token")
	idToken := nestedStringField(root, tokenObj, "id_token")
	if !model.IsValidAccountEmail(email) {
		if profile := profileFromCredentialToken(accessToken); profile != nil {
			email = profile.Email
		} else if profile := profileFromCredentialToken(idToken); profile != nil {
			email = profile.Email
		} else {
			return nil
		}
	}
	name := nestedStringField(root, tokenObj, "name")
	if name == "" {
		if profile := profileFromCredentialToken(idToken); profile != nil {
			name = profile.Name
		}
	}
	if name == "" {
		name = hostDisplayName(email)
	}
	tier := model.TierPro
	if rawTier, ok := root["tier"].(string); ok {
		tier = statedb.NormalizeAccountTier(rawTier, model.TierPro)
	}
	return &model.AccountProfile{Email: email, Name: name, Tier: tier}
}

// importHostProfile 将宿主账号资料导入 Studio 账号池。
func (s *HostAccountSyncService) importHostProfile(profile model.AccountProfile, isActive bool) {
	email := strings.TrimSpace(profile.Email)
	if !model.IsValidAccountEmail(email) {
		return
	}
	if strings.TrimSpace(profile.Name) == "" {
		profile.Name = hostDisplayName(email)
	}
	if profile.Tier == "" {
		profile.Tier = model.TierPro
	}
	s.importHostAccount(email, profile.Name, profile.AvatarURL, profile.Tier, isActive)
}

// importHostAccount 将宿主登录账号导入 Studio 账号池。
// 已存在时补齐缺失凭据；资料字段由 SaveAccount 的认证导入合并规则统一处理。
func (s *HostAccountSyncService) importHostAccount(
	email string,
	name string,
	avatarURL string,
	tier model.AccountTier,
	isActive bool,
) {
	email = strings.TrimSpace(email)
	if !model.IsValidAccountEmail(email) {
		return
	}

	existing := s.accountStore.GetAccountByEmail(email)
	if existing == nil && s.accountStore.IsHostSyncSuppressed(email) {
		return
	}

	refreshToken := ""
	if existing != nil {
		refreshToken = strings.TrimSpace(existing.Tokens.RefreshToken)
	}
	if refreshToken == "" {
		refreshToken = findAvailableRefreshToken(email)
	}

	accessToken := ""
	expiryTimestamp := time.Now().Unix() + 3600
	if existing != nil {
		existingAccess := strings.TrimSpace(existing.Tokens.AccessToken)
		if existingAccess != "" && !strings.HasPrefix(existingAccess, "host:") {
			accessToken = existing.Tokens.AccessToken
			expiryTimestamp = existing.Tokens.ExpiryTimestamp
		}
	}
	if refreshToken == "" {
		if ideTokens := findStateDbOAuthTokens(email); ideTokens != nil {
			if strings.TrimSpace(ideTokens.RefreshToken) != "" {
				refreshToken = strings.TrimSpace(ideTokens.RefreshToken)
			}
			if accessToken == "" && strings.TrimSpace(ideTokens.AccessToken) != "" {
				accessToken = strings.TrimSpace(ideTokens.AccessToken)
				expiryTimestamp = ideTokens.ExpiryTimestamp
			}
		}
	}
	if refreshToken == "" {
		accessToken = "host:" + auth.NewAccountID(email)
	} else if accessToken == "" {
		expiryTimestamp = 0
	}

	needsQuotaRefresh := existing == nil || (strings.TrimSpace(existing.Tokens.RefreshToken) == "" && refreshToken != "")

	incoming := model.AccountInfo{
		ID:      auth.NewAccountID(email),
		Profile: model.AccountProfile{Email: email, Name: name, AvatarURL: avatarURL, Tier: tier},
		Tokens: model.OAuthTokens{
			AccessToken:     accessToken,
			RefreshToken:    refreshToken,
			ExpiryTimestamp: expiryTimestamp,
			TokenType:       "Bearer",
		},
		// 宿主观察不能覆盖用户主动选择的 Studio 主账号。
		IsActive: existing != nil && existing.IsActive,
		Status:   model.AccountStatusActive,
	}
	if imported, err := s.accountStore.ImportHostSyncedAccount(incoming); err == nil && imported && needsQuotaRefresh && refreshToken != "" && s.onQuotaRefresh != nil {
		stored, lookupErr := s.accountStore.GetAccount(context.Background(), email)
		id := incoming.ID
		if lookupErr == nil {
			id = stored.ID
		}
		go s.onQuotaRefresh(id)
	}
}

// hostDisplayName 宿主未提供姓名时用邮箱前缀兜底。
func hostDisplayName(email string) string {
	if idx := strings.Index(email, "@"); idx > 0 {
		return email[:idx]
	}
	return email
}

// findAvailableRefreshToken 在 App/CLI 共享凭据文件中查找指定邮箱的 refresh_token。
func findAvailableRefreshToken(email string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	root, tokenObj, err := readAppCliCredential(resolveJetskiStandaloneTokenFile(home))
	if err != nil {
		return ""
	}
	target := strings.TrimSpace(email)
	refresh := nestedStringField(root, tokenObj, "refresh_token")
	if target == "" || refresh == "" {
		return ""
	}
	fileEmail := appCliCredentialEmail(root, tokenObj)
	if strings.EqualFold(fileEmail, target) {
		return refresh
	}
	if fileEmail == "" {
		for _, fields := range []map[string]any{root, tokenObj} {
			profile := profileFromCredentialToken(stringField(fields, "access_token"))
			if profile != nil && strings.EqualFold(profile.Email, target) {
				return refresh
			}
		}
	}
	// 凭据文件可能内嵌多账号文本，交给解析器识别。
	for _, entry := range auth.Parse(refresh) {
		if strings.EqualFold(entry.Email, target) {
			return refresh
		}
	}
	// 旧版独立凭据只认邮箱字段，忽略 cockpit 的活动账号标记。沿用同一份文件快照。
	if strings.EqualFold(nestedStringField(root, tokenObj, "email", "id_token_email", "user_email"), target) {
		return refresh
	}
	return ""
}

// profileFromCredentialToken 从 JWT access/id token 中解析邮箱，用于缺少显式 email 的凭据文件。
func profileFromCredentialToken(token string) *model.AccountProfile {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(decoded, &claims) != nil {
		return nil
	}
	email, _ := claims["email"].(string)
	if !model.IsValidAccountEmail(email) {
		return nil
	}
	name, _ := claims["name"].(string)
	return &model.AccountProfile{Email: strings.TrimSpace(email), Name: strings.TrimSpace(name)}
}

// stringField 按顺序取第一个非空字符串字段。
func stringField(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func nestedStringField(root, tokenObj map[string]any, keys ...string) string {
	if v := stringField(root, keys...); v != "" {
		return v
	}
	if tokenObj != nil {
		return stringField(tokenObj, keys...)
	}
	return ""
}

// findStateDbOAuthTokens 尝试从 IDE state.vscdb 中提取指定邮箱的有效 OAuth Tokens。
func findStateDbOAuthTokens(email string) *model.OAuthTokens {
	dbPath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil || !fileExists(dbPath) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	injector := statedb.NewSQLiteStateDbInjector()
	profile, err := injector.ReadProfile(ctx, dbPath)
	if err != nil || profile == nil || !strings.EqualFold(strings.TrimSpace(profile.Email), strings.TrimSpace(email)) {
		return nil
	}
	tokens, err := injector.ReadOAuthTokens(ctx, dbPath)
	if err != nil || tokens == nil {
		return nil
	}
	return tokens
}
