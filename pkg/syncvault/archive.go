package syncvault

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const archiveObjectKey = "archive/bundle.json.gz"

// ArchivePayload 是离线加密备份文件 (.agysync) 内部明文结构。
type ArchivePayload struct {
	FormatVersion            int                             `json:"format_version"`
	CreatedAt                int64                           `json:"created_at"`
	SourceMachine            string                          `json:"source_machine,omitempty"`
	Scope                    model.SyncScopeConfig           `json:"scope"`
	Accounts                 []AccountShard                  `json:"accounts,omitempty"`
	Tombstones               []TombstoneRecord               `json:"tombstones,omitempty"`
	CustomTags               []string                        `json:"custom_tags,omitempty"`
	SuppressedHostSyncEmails []string                        `json:"suppressed_host_sync_emails,omitempty"`
	PasswordBook             []model.PasswordBookBackupEntry `json:"password_book,omitempty"`
	BrowserBundle            *BrowserBundlePayload           `json:"browser_bundle,omitempty"`
	BYOK                     *BYOKPayload                    `json:"byok,omitempty"`
}

// EncryptedArchive 是落盘的 .agysync 单文件 JSON 容器（支持端到端加密或明文 JSON 两种模式）。
type EncryptedArchive struct {
	FormatVersion int             `json:"format_version"`
	Header        VaultHeader     `json:"header"`
	Ciphertext    string          `json:"ciphertext,omitempty"`
	Payload       *ArchivePayload `json:"payload,omitempty"`
}

// EncodeArchive 按用户选择编码 .agysync 文件：encrypted=true 时 gzip + XChaCha20-Poly1305 加密，否则直接输出可读 JSON。
func EncodeArchive(payload ArchivePayload, encrypted bool, passphrase string) ([]byte, error) {
	if encrypted {
		return EncodeEncryptedArchive(payload, passphrase)
	}
	if payload.FormatVersion == 0 {
		payload.FormatVersion = VaultFormatVersion
	}
	if payload.CreatedAt == 0 {
		payload.CreatedAt = time.Now().UnixMilli()
	}
	header, _, err := CreatePlainVault()
	if err != nil {
		return nil, err
	}
	envelope := EncryptedArchive{
		FormatVersion: VaultFormatVersion,
		Header:        *header,
		Payload:       &payload,
	}
	return json.MarshalIndent(envelope, "", "  ")
}

// IsArchiveEncrypted 检查 .agysync 文件是否需要解密口令。
func IsArchiveEncrypted(raw []byte) (bool, error) {
	envelope, err := parseArchive(raw)
	if err != nil {
		return false, err
	}
	return envelope.Header.IsEncrypted(), nil
}

func parseArchive(raw []byte) (*EncryptedArchive, error) {
	var envelope EncryptedArchive
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, errors.New("无法识别的备份文件格式，请确认选择了有效的 .agysync 文件")
	}
	if envelope.FormatVersion != VaultFormatVersion {
		return nil, fmt.Errorf("不支持的备份文件版本: %d", envelope.FormatVersion)
	}
	return &envelope, nil
}

// EncodeEncryptedArchive 将 ArchivePayload 进行 gzip 压缩并以 XChaCha20-Poly1305 信封加密。
func EncodeEncryptedArchive(payload ArchivePayload, passphrase string) ([]byte, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, errors.New("请设置备份加密口令")
	}
	if payload.FormatVersion == 0 {
		payload.FormatVersion = VaultFormatVersion
	}
	if payload.CreatedAt == 0 {
		payload.CreatedAt = time.Now().UnixMilli()
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化备份数据失败: %w", err)
	}
	var gzBuf bytes.Buffer
	gzWriter := gzip.NewWriter(&gzBuf)
	if _, err := gzWriter.Write(rawJSON); err != nil {
		_ = gzWriter.Close()
		return nil, fmt.Errorf("压缩备份数据失败: %w", err)
	}
	if err := gzWriter.Close(); err != nil {
		return nil, fmt.Errorf("完成压缩备份数据失败: %w", err)
	}

	header, cipher, err := CreateVault(passphrase)
	if err != nil {
		return nil, err
	}
	sealed, err := cipher.EncryptObject(archiveObjectKey, gzBuf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("加密备份数据失败: %w", err)
	}
	envelope := EncryptedArchive{
		FormatVersion: VaultFormatVersion,
		Header:        *header,
		Ciphertext:    base64.StdEncoding.EncodeToString(sealed),
	}
	return json.MarshalIndent(envelope, "", "  ")
}

// DecodeArchive 读取 .agysync 文件并自动识别加密与明文模式，返回负载与是否加密标记。
func DecodeArchive(raw []byte, passphrase string) (*ArchivePayload, bool, error) {
	return DecodeArchiveWithPassphrase(raw, func() (string, error) { return passphrase, nil })
}

// DecodeArchiveWithPassphrase 仅在容器校验通过且确实加密时读取口令，避免预览和恢复重复解析整个文件。
func DecodeArchiveWithPassphrase(raw []byte, resolve func() (string, error)) (*ArchivePayload, bool, error) {
	envelope, err := parseArchive(raw)
	if err != nil {
		return nil, false, err
	}
	if !envelope.Header.IsEncrypted() {
		if envelope.Payload == nil {
			return nil, false, ErrCiphertextCorrupted
		}
		return envelope.Payload, false, nil
	}
	passphrase, err := resolve()
	if err != nil {
		return nil, true, err
	}
	cipher, err := OpenVault(envelope.Header, passphrase)
	if err != nil {
		return nil, true, err
	}
	sealed, err := base64.StdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return nil, true, ErrCiphertextCorrupted
	}
	gzData, err := cipher.DecryptObject(archiveObjectKey, sealed)
	if err != nil {
		return nil, true, err
	}
	gzReader, err := gzip.NewReader(bytes.NewReader(gzData))
	if err != nil {
		return nil, true, ErrCiphertextCorrupted
	}
	defer gzReader.Close()
	// 限制最大解压 64MB 防止异常压缩炸弹，超限明确报错而非静默截断
	plain, err := readBoundedBody(gzReader, 64<<20, "备份归档解压内容")
	if err != nil {
		return nil, true, fmt.Errorf("解压备份文件失败: %w", err)
	}
	var payload ArchivePayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, true, ErrCiphertextCorrupted
	}
	return &payload, true, nil
}

// DecodeEncryptedArchive 兼容旧签名，读取并解密/解析 .agysync 文件字节。
func DecodeEncryptedArchive(raw []byte, passphrase string) (*ArchivePayload, error) {
	payload, _, err := DecodeArchive(raw, passphrase)
	return payload, err
}

// PreviewEncryptedArchiveImport 将解封后的离线备份与本机现状对比，生成合并恢复预览。
func PreviewEncryptedArchiveImport(
	filePath string,
	sizeBytes int64,
	payload *ArchivePayload,
	localAccounts []model.AccountInfo,
	localCfg model.AppConfig,
	includeProxy bool,
) model.EncryptedBackupInspectResult {
	return PreviewEncryptedArchiveImportWithExtras(filePath, sizeBytes, payload, localAccounts, localCfg, includeProxy, nil, false)
}

// PreviewEncryptedArchiveImportWithExtras 在离线备份预览中一并计算密码本与完整浏览器配置包差异。
func PreviewEncryptedArchiveImportWithExtras(
	filePath string,
	sizeBytes int64,
	payload *ArchivePayload,
	localAccounts []model.AccountInfo,
	localCfg model.AppConfig,
	includeProxy bool,
	localPasswordBook []model.PasswordBookBackupEntry,
	localPasswordBookLocked bool,
) model.EncryptedBackupInspectResult {
	res := model.EncryptedBackupInspectResult{
		FilePath:                filePath,
		FormatVersion:           payload.FormatVersion,
		CreatedAt:               payload.CreatedAt,
		SourceMachine:           payload.SourceMachine,
		SizeBytes:               sizeBytes,
		HasAccounts:             payload.Scope.Accounts && (len(payload.Accounts) > 0 || len(payload.Tombstones) > 0),
		HasAccountCredentials:   archiveHasAccountCredentials(payload.Accounts),
		HasBYOK:                 payload.Scope.BYOK && payload.BYOK != nil,
		LocalPasswordBookLocked: localPasswordBookLocked,
		Accounts:                []model.SyncAccountDiffItem{},
		Warnings:                []string{},
	}

	localByKey := make(map[string]AccountShard, len(localAccounts))
	for _, acc := range localAccounts {
		if shard, ok := ExtractAccountShardWithOptions(acc, includeProxy, res.HasAccountCredentials, 0, ""); ok {
			if payload.Scope.IncludeAccountBrowser {
				shard.Browser = ExtractAccountBrowser(localCfg.ExternalBrowser, acc.ID)
			}
			localByKey[shard.AccountKey] = shard
		}
	}
	previewArchiveAccounts(&res, payload, localByKey, includeProxy, localCfg.Language)
	previewArchiveBrowsers(&res, payload, localByKey, localCfg.ExternalBrowser, localCfg.Language)
	previewArchiveExtras(&res, payload, localPasswordBook)
	sortAccountDiffs(res.Accounts)
	res.BYOK = buildArchiveBYOKPreview(payload, localCfg, localAccounts)
	return res
}

func archiveHasAccountCredentials(accounts []AccountShard) bool {
	for _, a := range accounts {
		if strings.TrimSpace(a.RefreshToken) != "" {
			return true
		}
	}
	return false
}

func previewArchiveAccounts(
	res *model.EncryptedBackupInspectResult,
	payload *ArchivePayload,
	localByKey map[string]AccountShard,
	includeProxy bool,
	language string,
) {
	for _, shard := range payload.Accounts {
		key := AccountKeyForEmail(shard.Email)
		shard.AccountKey = key
		localShard, exists := localByKey[key]
		if !exists {
			if strings.TrimSpace(shard.RefreshToken) == "" {
				res.Accounts = append(res.Accounts, makeDiffItem(shard, model.SyncActionSkipped, msgChangeMetadata.Text(language), 0, shard.UpdatedAt, false))
				continue
			}
			res.Accounts = append(res.Accounts, makeDiffItem(shard, model.SyncActionAddLocal, msgArchiveAdd.Text(language), 0, shard.UpdatedAt, false))
			res.AccountsAdded++
			continue
		}
		if AccountContentHash(localShard, includeProxy) == AccountContentHash(shard, includeProxy) {
			res.Accounts = append(res.Accounts, makeDiffItem(shard, model.SyncActionUpToDate, msgArchiveSame.Text(language), 0, shard.UpdatedAt, false))
			res.AccountsUnchanged++
			continue
		}
		credChanged := strings.TrimSpace(shard.RefreshToken) != "" && strings.TrimSpace(localShard.RefreshToken) != strings.TrimSpace(shard.RefreshToken)
		res.Accounts = append(res.Accounts, makeDiffItem(shard, model.SyncActionUpdateLocal, describeAccountChange(localShard, shard, includeProxy, language), 0, shard.UpdatedAt, credChanged))
		res.AccountsUpdated++
	}
	for _, tomb := range payload.Tombstones {
		key := AccountKeyForEmail(tomb.Email)
		if localShard, exists := localByKey[key]; exists {
			res.Accounts = append(res.Accounts, makeDiffItem(localShard, model.SyncActionDeleteLocal, msgArchiveRemoval.Text(language), 0, tomb.DeletedAt, false))
			res.AccountsTombstoned++
		}
	}
}

func previewArchiveExtras(res *model.EncryptedBackupInspectResult, payload *ArchivePayload, localPasswordBook []model.PasswordBookBackupEntry) {
	if len(payload.PasswordBook) > 0 {
		clean := SanitizePasswordBookEntries(payload.PasswordBook, true)
		res.HasPasswordBook = len(clean) > 0
		res.PasswordBookCount = len(clean)
		res.HasPasswordSecrets = HasPasswordBookSecrets(clean)
		if !res.LocalPasswordBookLocked {
			res.PasswordBookAdded, res.PasswordBookUpdated, res.PasswordBookUnchanged = PreviewPasswordBookMerge(localPasswordBook, clean, res.HasPasswordSecrets)
		} else {
			res.PasswordBookAdded = len(clean)
		}
	}
	if payload.BrowserBundle != nil && !IsEmptyBrowserBundle(*payload.BrowserBundle) {
		if err := ValidateBrowserBundle(*payload.BrowserBundle); err != nil {
			res.Warnings = append(res.Warnings, err.Error())
		} else {
			res.HasBrowserBundle = true
			res.BrowserProfileCount = len(payload.BrowserBundle.ManagedProfiles)
			res.BrowserLaunchURLCount = len(payload.BrowserBundle.LaunchURLs)
			if res.BrowserCount == 0 {
				res.BrowserCount = len(payload.BrowserBundle.AccountBindings)
			}
		}
	}
}

func buildArchiveBYOKPreview(payload *ArchivePayload, localCfg model.AppConfig, localAccounts []model.AccountInfo) model.SyncBYOKPreview {
	localBYOK, skippedCreds := ExtractBYOKPayload(localCfg, localAccounts)
	byokPreview := model.SyncBYOKPreview{
		ProvidersLocal:          len(localBYOK.Providers),
		BindingsLocal:           len(localBYOK.ProviderModelBindings),
		VariantsLocal:           len(localBYOK.ModelRouteVariants),
		RelayStrategyLocal:      string(localBYOK.AccountPoolRelayConfig.Strategy),
		SkippedCredentialsFiles: nonNilSlice(skippedCreds),
		RemoteMachine:           payload.SourceMachine,
		RemoteUpdatedAt:         payload.CreatedAt,
	}
	if payload.BYOK != nil {
		byokPreview.ProvidersRemote = len(payload.BYOK.Providers)
		byokPreview.BindingsRemote = len(payload.BYOK.ProviderModelBindings)
		byokPreview.VariantsRemote = len(payload.BYOK.ModelRouteVariants)
		byokPreview.RelayStrategyRemote = string(payload.BYOK.AccountPoolRelayConfig.Strategy)
		if BYOKContentHash(localBYOK) == BYOKContentHash(*payload.BYOK) {
			byokPreview.Action = model.SyncActionUpToDate
			byokPreview.Summary = msgArchiveBYOKSame.Text(localCfg.Language)
		} else {
			byokPreview.Action = model.SyncActionUpdateLocal
			byokPreview.Summary = msgArchiveBYOKApply.Text(localCfg.Language)
		}
	} else {
		byokPreview.Action = model.SyncActionSkipped
		byokPreview.Summary = msgArchiveBYOKMissing.Text(localCfg.Language)
	}
	return byokPreview
}
