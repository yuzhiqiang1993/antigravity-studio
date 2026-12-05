package statedb

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

// SQLiteStateDbInjector 宿主 state.vscdb SQLite 状态注入器。
type SQLiteStateDbInjector struct {
	codec *ProtobufCodec
}

func NewSQLiteStateDbInjector() *SQLiteStateDbInjector {
	return &SQLiteStateDbInjector{
		codec: &ProtobufCodec{},
	}
}

// ResolveHostUserDataDirForOS 根据 OS 与宿主类型解析标准用户数据目录（Antigravity / Antigravity IDE / Code）。
func ResolveHostUserDataDirForOS(goos, home, appData, configHome string, hostType model.HostType) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(string(hostType)))
	var dirName string
	switch model.HostType(trimmed) {
	case model.HostTypeApp:
		dirName = "Antigravity"
	case model.HostTypeIDE:
		dirName = "Antigravity IDE"
	case model.HostTypeExtension, model.HostTypeVSCode:
		dirName = "Code"
	default:
		return "", fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}

	switch goos {
	case "darwin":
		if home == "" {
			return "", fmt.Errorf("无法获取用户主目录")
		}
		return filepath.Join(home, "Library", "Application Support", dirName), nil
	case "windows":
		base := strings.TrimSpace(appData)
		if base == "" {
			if home == "" {
				return "", fmt.Errorf("无法获取 APPDATA 或用户主目录")
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(base, dirName), nil
	default:
		base := strings.TrimSpace(configHome)
		if base == "" {
			if home == "" {
				return "", fmt.Errorf("无法获取 XDG_CONFIG_HOME 或用户主目录")
			}
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, dirName), nil
	}
}

// CheckSwitchWritableFile 校验目标凭据文件为可写的普通文件，防止原子 rename 绕过只读权限或软链接。
func CheckSwitchWritableFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("拒绝覆盖非普通或只读认证文件: %s", path)
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return file.Close()
}

// ResolveCurrentHostUserDataDir 用当前系统的主目录和环境变量解析宿主用户数据目录。
func ResolveCurrentHostUserDataDir(hostType model.HostType) (string, error) {
	home, _ := os.UserHomeDir()
	return ResolveHostUserDataDirForOS(
		runtime.GOOS,
		home,
		os.Getenv("APPDATA"),
		os.Getenv("XDG_CONFIG_HOME"),
		hostType,
	)
}

// ResolveStateDbPath 根据宿主类型解析其 canonical state.vscdb 路径
func ResolveStateDbPath(hostType model.HostType) (string, error) {
	userDataDir, err := ResolveCurrentHostUserDataDir(hostType)
	if err != nil {
		return "", fmt.Errorf("unsupported host type for state.vscdb: %s", hostType)
	}
	return filepath.Join(userDataDir, "User", "globalStorage", "state.vscdb"), nil
}

// InjectOAuthCredentials 将凭据与状态写入 state.vscdb
func (s *SQLiteStateDbInjector) InjectOAuthCredentials(ctx context.Context, dbPath string, tokens model.OAuthTokens, email string) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return fmt.Errorf("failed to create directory for state.vscdb: %w", err)
	}

	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return fmt.Errorf("failed to resolve state.vscdb path: %w", err)
	}
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(absPath), "/"),
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return fmt.Errorf("failed to open state.vscdb: %w", err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL;"); err != nil {
		return err
	}
	return s.injectOAuthCredentials(ctx, db, tokens, email)
}

// InjectExistingOAuthCredentials 不创建缺失数据库，不改变文件权限或接受软链接。
func (s *SQLiteStateDbInjector) InjectExistingOAuthCredentials(ctx context.Context, dbPath string, tokens model.OAuthTokens, email string) error {
	if err := CheckSwitchWritableFile(dbPath); err != nil {
		return err
	}
	db, err := openExistingStateDb(dbPath, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	return s.injectOAuthCredentials(ctx, db, tokens, email)
}

// 两种打开方式共用编码、合并、写入及回读校验；所有认证键在同一事务提交。
func (s *SQLiteStateDbInjector) injectOAuthCredentials(ctx context.Context, db *sql.DB, tokens model.OAuthTokens, email string) error {
	idToken := ""
	if tokens.IDToken != nil {
		idToken = *tokens.IDToken
	}

	// 1. 生成 OAuth 二进制并封装 Topic
	// Antigravity IDE 的 OAuthTokenInfo.expiry 是 google.protobuf.Timestamp（秒级），
	// 而 Studio 账号库统一使用毫秒；此处必须归一化，否则 IDE 会把毫秒当成秒，
	// 误判 Token 数千年后才过期而永不刷新，最终在 AccessToken 到期后掉登录。
	oauthPayload := s.codec.CreateOAuthInfo(
		tokens.AccessToken,
		tokens.RefreshToken,
		ExpiryToSeconds(tokens.ExpiryTimestamp),
		idToken,
		false,
	)
	oauthTopic := s.codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", oauthPayload)

	// 2. 生成 UserStatus 二进制并封装 Topic
	// name 留空时由 CreateMinimalUserStatus 回退为邮箱。
	userStatusPayload := s.codec.CreateMinimalUserStatus(email, "")
	userStatusTopic := s.codec.CreateUnifiedStateEntry("userStatusSentinelKey", userStatusPayload)

	// 3. 只更新当前版本的原生 USS 键，不增写历史别名。
	entries := stateDbCredentialEntries(oauthTopic, userStatusTopic)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS ItemTable (key TEXT PRIMARY KEY, value TEXT)"); err != nil {
		return fmt.Errorf("failed to ensure ItemTable: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?);")
	if err != nil {
		return err
	}
	defer stmt.Close()

	var previousStatus string
	statusErr := tx.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", "antigravityUnifiedStateSync.userStatus").Scan(&previousStatus)
	if statusErr != nil && !errors.Is(statusErr, sql.ErrNoRows) {
		return fmt.Errorf("读取原生账号状态失败: %w", statusErr)
	}
	keepStatus := false
	if previousStatus != "" {
		profile, err := s.parseProfileFromUserStatusRaw(previousStatus)
		if err != nil {
			return fmt.Errorf("无法安全更新原生账号状态: %w", err)
		}
		keepStatus = profile != nil && strings.EqualFold(profile.Email, email)
	}
	for k, v := range entries {
		if k == "antigravityUnifiedStateSync.userStatus" && keepStatus {
			entries[k] = previousStatus
			continue
		}
		var previous string
		readErr := tx.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", k).Scan(&previous)
		if readErr != nil && !errors.Is(readErr, sql.ErrNoRows) {
			return fmt.Errorf("读取原生状态失败: %w", readErr)
		}
		if previous != "" {
			sentinel, payload := "oauthTokenInfoSentinelKey", oauthPayload
			if k == "antigravityUnifiedStateSync.userStatus" {
				sentinel, payload = "userStatusSentinelKey", userStatusPayload
			}
			v, err = s.replaceUnifiedEntry(previous, sentinel, payload)
			if err != nil {
				return fmt.Errorf("无法安全更新原生状态: %w", err)
			}
		}
		entries[k] = v
		if _, err := stmt.ExecContext(ctx, k, v); err != nil {
			return fmt.Errorf("failed to insert key %s: %w", k, err)
		}
	}

	for key, expected := range entries {
		var actual string
		if err := tx.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", key).Scan(&actual); err != nil {
			return fmt.Errorf("原生认证回读失败: %w", err)
		}
		if actual != expected {
			return fmt.Errorf("原生认证回读校验失败: %s", key)
		}
	}

	return tx.Commit()
}

func (s *SQLiteStateDbInjector) replaceUnifiedEntry(raw, sentinel string, payload []byte) (string, error) {
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", err
	}
	found := false
	updated, err := rewriteProtoBytes(data, 1, func(entry []byte) ([]byte, error) {
		fields, err := s.codec.ReadFields(entry)
		if err != nil {
			return nil, err
		}
		matches := false
		for _, field := range fields {
			if field.FieldNumber == 1 && field.WireType == 2 && string(field.BytesValue) == sentinel {
				matches = true
			}
		}
		if !matches {
			return entry, nil
		}
		found = true
		// Entry/row metadata and all other topic entries remain unchanged.
		rowFound := false
		updatedEntry, err := rewriteProtoBytes(entry, 2, func(row []byte) ([]byte, error) {
			rowFound = true
			valueFound := false
			updatedRow, err := rewriteProtoBytes(row, 1, func([]byte) ([]byte, error) {
				valueFound = true
				return []byte(base64.StdEncoding.EncodeToString(payload)), nil
			})
			if err == nil && !valueFound {
				updatedRow = append(updatedRow, s.codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(payload))...)
			}
			return updatedRow, err
		})
		if err == nil && !rowFound {
			row := s.codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(payload))
			updatedEntry = append(updatedEntry, s.codec.EncodeLengthDelimited(2, row)...)
		}
		return updatedEntry, err
	})
	if err != nil {
		return "", err
	}
	if !found {
		entry, _ := base64.StdEncoding.DecodeString(s.codec.CreateUnifiedStateEntry(sentinel, payload))
		updated = append(updated, entry...)
	}
	return base64.StdEncoding.EncodeToString(updated), nil
}

// 注入与快照共用当前版本的键集合。
func stateDbCredentialEntries(oauthTopic, userStatusTopic string) map[string]string {
	return map[string]string{
		"antigravityUnifiedStateSync.oauthToken": oauthTopic,
		"antigravityUnifiedStateSync.userStatus": userStatusTopic,
	}
}

type stateDbCredentialSnapshot struct {
	path   string
	values map[string]any // 缺失键不在 map 内；nil 是 SQL NULL，不是缺失。
}

func openExistingStateDb(path, mode string) (*sql.DB, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("凭据数据库拒绝非普通文件: %s", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/")}
	rawQuery := "mode=" + mode + "&_pragma=busy_timeout(5000)"
	if mode == "ro" {
		rawQuery += "&_pragma=query_only(true)"
	}
	uri.RawQuery = rawQuery
	return sql.Open("sqlite", uri.String())
}

func captureStateDbCredentials(ctx context.Context, path string) (*stateDbCredentialSnapshot, error) {
	db, err := openExistingStateDb(path, "ro")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	snapshot := &stateDbCredentialSnapshot{path: path, values: make(map[string]any)}
	var tables int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'ItemTable'").Scan(&tables); err != nil {
		return nil, err
	}
	if tables != 0 {
		for key := range stateDbCredentialEntries("", "") {
			var value any
			err := tx.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", key).Scan(&value)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			snapshot.values[key] = value
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (s *stateDbCredentialSnapshot) restore(ctx context.Context) error {
	// 用 SQL 读取 WAL 并定向恢复；禁止替换主文件或删除 WAL/SHM。
	db, err := openExistingStateDb(s.path, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(s.values) == 0 {
		var tables int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'ItemTable'").Scan(&tables); err != nil {
			return err
		}
		// 注入在建表前失败时，没有字段需要撤销，也不能凭空创建表。
		if tables == 0 {
			return tx.Commit()
		}
	}
	for key := range stateDbCredentialEntries("", "") {
		if value, existed := s.values[key]; existed {
			_, err = tx.ExecContext(ctx, "INSERT INTO ItemTable (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", key)
		}
		if err != nil {
			return fmt.Errorf("restore state.vscdb key %s: %w", key, err)
		}
	}
	return tx.Commit()
}

// ReadProfile 实现读取并反序列化 state.vscdb 中的用户信息；账号记录不存在时返回 nil, nil。
func (s *SQLiteStateDbInjector) ReadProfile(ctx context.Context, dbPath string) (*model.AccountProfile, error) {
	db, err := openExistingStateDb(dbPath, "ro")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rawValue string
	row := db.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ? LIMIT 1;", "antigravityUnifiedStateSync.userStatus")
	err = row.Scan(&rawValue)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return s.parseProfileFromUserStatusRaw(rawValue)
}

// ReadVsCodeExtensionEmail 从 VS Code 扩展状态键（google.google-antigravity）中读取最近登录邮箱。
func (s *SQLiteStateDbInjector) ReadVsCodeExtensionEmail(ctx context.Context, dbPath string) (string, error) {
	db, err := openExistingStateDb(dbPath, "ro")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer db.Close()

	var rawValue string
	err = db.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ? LIMIT 1;", "google.google-antigravity").Scan(&rawValue)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	var root struct {
		AntigravityStorage struct {
			LastLoginUsername string `json:"agy.onboarding.lastLoginUsername"`
		} `json:"antigravity-storage"`
	}
	if err := json.Unmarshal([]byte(rawValue), &root); err != nil {
		return "", nil
	}
	email := strings.TrimSpace(root.AntigravityStorage.LastLoginUsername)
	if !model.IsValidAccountEmail(email) {
		return "", nil
	}
	return email, nil
}

func (s *SQLiteStateDbInjector) parseProfileFromUserStatusRaw(raw string) (*model.AccountProfile, error) {
	var matched *model.AccountProfile
	if err := s.codec.forEachUnifiedEntryPayload(raw, "userStatusSentinelKey", func(l4Fields []ProtoField) bool {
		profile := &model.AccountProfile{Tier: model.TierPro}
		for _, f4 := range l4Fields {
			switch f4.FieldNumber {
			case 7: // Email
				profile.Email = strings.TrimSpace(string(f4.BytesValue))
			case 3: // Name
				profile.Name = strings.TrimSpace(string(f4.BytesValue))
			case 38: // Avatar URL
				profile.AvatarURL = strings.TrimSpace(string(f4.BytesValue))
			case 36: // Tier
				profile.Tier = NormalizeAccountTier(string(f4.BytesValue), model.TierFree)
			}
		}
		if profile.Email != "" {
			matched = profile
			return true
		}
		return false
	}); err != nil {
		return nil, err
	}
	if matched != nil {
		return matched, nil
	}
	return nil, errors.New("no valid profile found in userStatus payload")
}

// ReadOAuthTokens 读取并反序列化 state.vscdb 中的 OAuth Tokens。
// 返回值统一为毫秒级 ExpiryTimestamp，与 Studio 账号库保持一致。
func (s *SQLiteStateDbInjector) ReadOAuthTokens(ctx context.Context, dbPath string) (*model.OAuthTokens, error) {
	tokens, _, err := s.readOAuthTokensRaw(ctx, dbPath)
	if err != nil {
		return nil, err
	}
	tokens.ExpiryTimestamp = expiryToMillis(tokens.ExpiryTimestamp)
	return tokens, nil
}

// readOAuthTokensRaw 读取原始凭据，并额外返回 protobuf Timestamp 中未经归一化的秒字段值。
// 历史版本曾把毫秒写入该字段，可通过 rawExpiry > 1e11 识别并修复。
func (s *SQLiteStateDbInjector) readOAuthTokensRaw(ctx context.Context, dbPath string) (*model.OAuthTokens, int64, error) {
	db, err := openExistingStateDb(dbPath, "ro")
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()

	var rawValue string
	row := db.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ? LIMIT 1;", "antigravityUnifiedStateSync.oauthToken")
	if err := row.Scan(&rawValue); err != nil {
		return nil, 0, err
	}

	var matched *model.OAuthTokens
	if err := s.codec.forEachUnifiedEntryPayload(rawValue, "oauthTokenInfoSentinelKey", func(l4Fields []ProtoField) bool {
		tokens := &model.OAuthTokens{TokenType: "Bearer"}
		for _, f4 := range l4Fields {
			switch f4.FieldNumber {
			case 1:
				tokens.AccessToken = string(f4.BytesValue)
			case 2:
				tokens.TokenType = string(f4.BytesValue)
			case 3:
				tokens.RefreshToken = string(f4.BytesValue)
			case 4:
				// Timestamp message（秒级）。
				tFields, _ := s.codec.ReadFields(f4.BytesValue)
				for _, tf := range tFields {
					if tf.FieldNumber == 1 {
						tokens.ExpiryTimestamp = int64(tf.VarintValue)
					}
				}
			case 5:
				idToken := string(f4.BytesValue)
				tokens.IDToken = &idToken
			}
		}
		if tokens.AccessToken != "" || tokens.RefreshToken != "" {
			matched = tokens
			return true
		}
		return false
	}); err != nil {
		return nil, 0, err
	}
	if matched != nil {
		return matched, matched.ExpiryTimestamp, nil
	}
	return nil, 0, errors.New("no valid oauth tokens found in payload")
}
