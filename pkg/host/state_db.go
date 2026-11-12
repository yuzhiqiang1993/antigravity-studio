package host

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

// ──────────────────────────────────────────────
// 1. 轻量级纯 Go Protobuf 编解码器 (ProtobufCodec)
// ──────────────────────────────────────────────

type ProtoField struct {
	FieldNumber int
	WireType    int
	VarintValue uint64
	BytesValue  []byte
}

type ProtobufCodec struct{}

// expiryToSeconds 将毫秒级时间戳归一化为秒；已是秒级的值原样返回。
func expiryToSeconds(ts int64) int64 {
	if ts > 100_000_000_000 {
		return ts / 1000
	}
	return ts
}

// expiryToMillis 将秒级时间戳归一化为毫秒；已是毫秒级的值原样返回。
func expiryToMillis(ts int64) int64 {
	if ts > 0 && ts < 100_000_000_000 {
		return ts * 1000
	}
	return ts
}

// EncodeVarint 将无符号整数编码为 Varint 字节
func (p *ProtobufCodec) EncodeVarint(value uint64) []byte {
	var buf []byte
	if value == 0 {
		return []byte{0}
	}
	v := value
	for v > 0x7F {
		buf = append(buf, byte((v&0x7F)|0x80))
		v >>= 7
	}
	buf = append(buf, byte(v&0x7F))
	return buf
}

// DecodeVarint 解码 Varint
func (p *ProtobufCodec) DecodeVarint(buffer []byte, offset int) (uint64, int, error) {
	var result uint64
	var shift uint
	pos := offset
	for pos < len(buffer) {
		b := buffer[pos]
		pos++
		result |= uint64(b&0x7F) << shift
		if (b & 0x80) == 0 {
			return result, pos, nil
		}
		shift += 7
		if shift >= 64 {
			return 0, pos, errors.New("varint overflow")
		}
	}
	return 0, pos, errors.New("unexpected EOF decoding varint")
}

// EncodeTag 编码字段 Tag (fieldNumber << 3 | wireType)
func (p *ProtobufCodec) EncodeTag(fieldNumber int, wireType int) []byte {
	tag := (uint64(fieldNumber) << 3) | (uint64(wireType) & 0x7)
	return p.EncodeVarint(tag)
}

// EncodeLengthDelimited 编码长度定界字段 (Wire Type 2)
func (p *ProtobufCodec) EncodeLengthDelimited(fieldNumber int, data []byte) []byte {
	tag := p.EncodeTag(fieldNumber, 2)
	lenBytes := p.EncodeVarint(uint64(len(data)))
	res := make([]byte, 0, len(tag)+len(lenBytes)+len(data))
	res = append(res, tag...)
	res = append(res, lenBytes...)
	res = append(res, data...)
	return res
}

// EncodeStringField 编码 UTF-8 字符串字段
func (p *ProtobufCodec) EncodeStringField(fieldNumber int, s string) []byte {
	return p.EncodeLengthDelimited(fieldNumber, []byte(s))
}

// EncodeVarintField 编码 Varint 字段 (Wire Type 0)
func (p *ProtobufCodec) EncodeVarintField(fieldNumber int, value uint64) []byte {
	tag := p.EncodeTag(fieldNumber, 0)
	val := p.EncodeVarint(value)
	res := make([]byte, 0, len(tag)+len(val))
	res = append(res, tag...)
	res = append(res, val...)
	return res
}

// ReadFields 解析 Protobuf 二进制字段
func (p *ProtobufCodec) ReadFields(buffer []byte) ([]ProtoField, error) {
	var fields []ProtoField
	offset := 0
	for offset < len(buffer) {
		tag, nextOffset, err := p.DecodeVarint(buffer, offset)
		if err != nil {
			break
		}
		offset = nextOffset
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x7)

		switch wireType {
		case 0: // Varint
			v, next, err := p.DecodeVarint(buffer, offset)
			if err != nil {
				return fields, err
			}
			offset = next
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				WireType:    wireType,
				VarintValue: v,
			})
		case 2: // Length-delimited
			lenVal, next, err := p.DecodeVarint(buffer, offset)
			if err != nil {
				return fields, err
			}
			if lenVal > uint64(len(buffer)-next) {
				return fields, fmt.Errorf("unexpected EOF in length-delimited field: length %d exceeds remaining %d", lenVal, len(buffer)-next)
			}
			end := next + int(lenVal)
			bytesVal := buffer[next:end]
			offset = end
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				WireType:    wireType,
				BytesValue:  bytesVal,
			})
		case 5: // 32-bit
			if offset+4 > len(buffer) {
				return fields, fmt.Errorf("unexpected EOF in 32-bit field")
			}
			offset += 4
		case 1: // 64-bit
			if offset+8 > len(buffer) {
				return fields, fmt.Errorf("unexpected EOF in 64-bit field")
			}
			offset += 8
		default:
			return fields, fmt.Errorf("unsupported wire type: %d", wireType)
		}
	}
	return fields, nil
}

// CreateMinimalUserStatus 构造最小 UserStatus 载荷 (Field 3 = name, Field 7 = email)
func (p *ProtobufCodec) CreateMinimalUserStatus(email, name string) []byte {
	effectiveName := name
	if effectiveName == "" {
		effectiveName = email
	}
	var buf []byte
	buf = append(buf, p.EncodeStringField(3, effectiveName)...)
	buf = append(buf, p.EncodeStringField(7, email)...)
	return buf
}

// CreateOAuthInfo 构造 OAuthTokenInfo 载荷
func (p *ProtobufCodec) CreateOAuthInfo(accessToken, refreshToken string, expirySeconds int64, idToken string, isGcpTos bool) []byte {
	var bufs []byte
	bufs = append(bufs, p.EncodeStringField(1, accessToken)...)
	bufs = append(bufs, p.EncodeStringField(2, "Bearer")...)
	bufs = append(bufs, p.EncodeStringField(3, refreshToken)...)

	// Field 4: Length-delimited Timestamp (Field 1 = expirySeconds, Field 2 = 0)
	var timestampInner []byte
	timestampInner = append(timestampInner, p.EncodeVarintField(1, uint64(expirySeconds))...)
	timestampInner = append(timestampInner, p.EncodeVarintField(2, 0)...)
	bufs = append(bufs, p.EncodeLengthDelimited(4, timestampInner)...)

	if idToken != "" {
		bufs = append(bufs, p.EncodeStringField(5, idToken)...)
	}
	if isGcpTos {
		bufs = append(bufs, p.EncodeVarintField(6, 1)...)
	}
	return bufs
}

// CreateUnifiedStateEntry 构造统一状态封装体 (返回 Base64 编码的最终 Topic 字符串)
func (p *ProtobufCodec) CreateUnifiedStateEntry(sentinelKey string, payload []byte) string {
	base64Payload := base64.StdEncoding.EncodeToString(payload)
	row := p.EncodeStringField(1, base64Payload)
	var dataEntry []byte
	dataEntry = append(dataEntry, p.EncodeStringField(1, sentinelKey)...)
	dataEntry = append(dataEntry, p.EncodeLengthDelimited(2, row)...)

	topic := p.EncodeLengthDelimited(1, dataEntry)
	return base64.StdEncoding.EncodeToString(topic)
}

// ──────────────────────────────────────────────
// 2. 宿主状态数据库注入器 (StateDbInjector)
// ──────────────────────────────────────────────

// StateDbInjector SQLite 状态注入器契约（对齐 Backend Spec 6.1.4 契约）
type StateDbInjector interface {
	InjectOAuthCredentials(ctx context.Context, dbPath string, tokens model.OAuthTokens, email string) error
	ReadProfile(ctx context.Context, dbPath string) (*model.AccountProfile, error)
	ReadOAuthTokens(ctx context.Context, dbPath string) (*model.OAuthTokens, error)
}

type SQLiteStateDbInjector struct {
	codec *ProtobufCodec
}

func NewSQLiteStateDbInjector() *SQLiteStateDbInjector {
	return &SQLiteStateDbInjector{
		codec: &ProtobufCodec{},
	}
}

// ResolveStateDbPath 根据宿主类型解析其 canonical state.vscdb 路径
func ResolveStateDbPath(hostType model.HostType) (string, error) {
	home, _ := os.UserHomeDir()
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData = filepath.Join(home, "AppData/Roaming")
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}

	var relPath string
	switch hostType {
	case model.HostTypeIDE:
		relPath = "Antigravity IDE/User/globalStorage/state.vscdb"
	case model.HostTypeApp:
		relPath = "Antigravity/User/globalStorage/state.vscdb"
	case model.HostTypeExtension, model.HostTypeVSCode:
		relPath = "Code/User/globalStorage/state.vscdb"
	default:
		return "", fmt.Errorf("unsupported host type for state.vscdb: %s", hostType)
	}

	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library/Application Support", relPath), nil
	} else if runtime.GOOS == "windows" {
		return filepath.Join(appData, relPath), nil
	} else {
		return filepath.Join(configHome, relPath), nil
	}
}

// InjectOAuthCredentials 实现 StateDbInjector 契约：将凭据与状态写入 state.vscdb
func (s *SQLiteStateDbInjector) InjectOAuthCredentials(ctx context.Context, dbPath string, tokens model.OAuthTokens, email string) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return fmt.Errorf("failed to create directory for state.vscdb: %w", err)
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("failed to open state.vscdb: %w", err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL;"); err != nil {
		return err
	}
	return s.injectOAuthCredentials(ctx, db, tokens, email)
}

// injectExistingOAuthCredentials 不创建缺失数据库，不改变文件权限或接受软链接。
func (s *SQLiteStateDbInjector) injectExistingOAuthCredentials(ctx context.Context, dbPath string, tokens model.OAuthTokens, email string) error {
	if err := checkSwitchWritableFile(dbPath); err != nil {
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
		expiryToSeconds(tokens.ExpiryTimestamp),
		idToken,
		false,
	)
	oauthTopic := s.codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", oauthPayload)

	// 2. 生成 UserStatus 二进制并封装 Topic
	// name 留空时由 CreateMinimalUserStatus 回退为邮箱（对齐 Kotlin createMinimalUssStatus）。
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

// rewriteProtoBytes 只替换指定的 bytes 字段，其他字段按原始字节保留。
func rewriteProtoBytes(data []byte, number int, replace func([]byte) ([]byte, error)) ([]byte, error) {
	codec := &ProtobufCodec{}
	var out []byte
	for offset := 0; offset < len(data); {
		start := offset
		tag, next, err := codec.DecodeVarint(data, offset)
		if err != nil || tag>>3 == 0 {
			return nil, fmt.Errorf("invalid protobuf field")
		}
		offset = next
		switch tag & 7 {
		case 0:
			_, offset, err = codec.DecodeVarint(data, offset)
		case 1:
			offset += 8
		case 2:
			var size uint64
			size, offset, err = codec.DecodeVarint(data, offset)
			if err != nil || size > uint64(len(data)-offset) {
				return nil, fmt.Errorf("invalid protobuf length")
			}
			end := offset + int(size)
			if int(tag>>3) == number {
				value, replaceErr := replace(data[offset:end])
				if replaceErr != nil {
					return nil, replaceErr
				}
				out = append(out, codec.EncodeLengthDelimited(number, value)...)
				offset = end
				continue
			}
			offset = end
		case 5:
			offset += 4
		default:
			return nil, fmt.Errorf("unsupported protobuf wire type")
		}
		if err != nil || offset > len(data) {
			return nil, fmt.Errorf("truncated protobuf field")
		}
		out = append(out, data[start:offset]...)
	}
	return out, nil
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
	uri.RawQuery = "mode=" + mode + "&_pragma=busy_timeout(5000)"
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
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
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
	if _, err := os.Stat(dbPath); err != nil {
		return "", err
	}

	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/")}
	uri.RawQuery = "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)"
	db, err := sql.Open("sqlite", uri.String())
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
	topBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("failed to base64 decode top level: %w", err)
	}

	l1Fields, err := s.codec.ReadFields(topBytes)
	if err != nil {
		return nil, err
	}

	for _, f1 := range l1Fields {
		if f1.FieldNumber != 1 || f1.BytesValue == nil {
			continue
		}
		l2Fields, _ := s.codec.ReadFields(f1.BytesValue)
		if !hasUnifiedEntryKey(l2Fields, "userStatusSentinelKey") {
			continue
		}
		for _, f2 := range l2Fields {
			if f2.FieldNumber != 2 {
				continue
			}
			if f2.BytesValue == nil {
				continue
			}
			l3Fields, _ := s.codec.ReadFields(f2.BytesValue)
			for _, f3 := range l3Fields {
				if f3.BytesValue == nil {
					continue
				}
				innerBytes, err := base64.StdEncoding.DecodeString(string(f3.BytesValue))
				if err != nil || len(innerBytes) == 0 {
					continue
				}
				l4Fields, err := s.codec.ReadFields(innerBytes)
				if err != nil {
					continue
				}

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
						profile.Tier = normalizeAccountTier(string(f4.BytesValue), model.TierFree)
					}
				}
				if profile.Email != "" {
					return profile, nil
				}
			}
		}
	}
	return nil, errors.New("no valid profile found in userStatus payload")
}

func hasUnifiedEntryKey(fields []ProtoField, key string) bool {
	for _, field := range fields {
		if field.FieldNumber == 1 && field.WireType == 2 && string(field.BytesValue) == key {
			return true
		}
	}
	return false
}

// normalizeAccountTier 将宿主原始档位文本归一化为 Studio 账号档位。
// IDE 的 state.vscdb 可能保存 G1-PRO-TIER 这类展示值，不能直接透传。
func normalizeAccountTier(raw string, fallback model.AccountTier) model.AccountTier {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "ultra"):
		return model.TierUltra
	case strings.Contains(lower, "enterprise"):
		return model.TierEnterprise
	case strings.Contains(lower, "pro"):
		return model.TierPro
	case strings.Contains(lower, "free"):
		return model.TierFree
	default:
		return fallback
	}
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
	if _, err := os.Stat(dbPath); err != nil {
		return nil, 0, err
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()

	var rawValue string
	row := db.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ? LIMIT 1;", "antigravityUnifiedStateSync.oauthToken")
	if err := row.Scan(&rawValue); err != nil {
		return nil, 0, err
	}

	topBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rawValue))
	if err != nil {
		return nil, 0, err
	}

	l1Fields, err := s.codec.ReadFields(topBytes)
	if err != nil {
		return nil, 0, err
	}

	for _, f1 := range l1Fields {
		if f1.FieldNumber != 1 || f1.BytesValue == nil {
			continue
		}
		l2Fields, _ := s.codec.ReadFields(f1.BytesValue)
		if !hasUnifiedEntryKey(l2Fields, "oauthTokenInfoSentinelKey") {
			continue
		}
		for _, f2 := range l2Fields {
			if f2.FieldNumber != 2 {
				continue
			}
			if f2.BytesValue == nil {
				continue
			}
			l3Fields, _ := s.codec.ReadFields(f2.BytesValue)
			for _, f3 := range l3Fields {
				if f3.BytesValue == nil {
					continue
				}
				innerBytes, err := base64.StdEncoding.DecodeString(string(f3.BytesValue))
				if err != nil || len(innerBytes) == 0 {
					continue
				}
				l4Fields, err := s.codec.ReadFields(innerBytes)
				if err != nil {
					continue
				}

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
					return tokens, tokens.ExpiryTimestamp, nil
				}
			}
		}
	}
	return nil, 0, errors.New("no valid oauth tokens found in payload")
}
