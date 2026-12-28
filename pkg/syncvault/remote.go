package syncvault

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const remoteMaxConcurrency = 3

// 兼容模式逐个完成分片，避免多个临时 PUT 交叉排在各自的 MOVE 之前。
func remoteConcurrency(backend StorageBackend) int {
	if dav, ok := backend.(*WebDAVBackend); ok && dav.serial {
		return 1
	}
	return remoteMaxConcurrency
}

// LoadVaultHeader 读取远端 vault.json；尚未初始化时返回 (nil, nil)。
func LoadVaultHeader(ctx context.Context, backend StorageBackend) (*VaultHeader, error) {
	raw, err := backend.Get(ctx, VaultHeaderKey)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取远端 Vault 头失败: %w", err)
	}
	var header VaultHeader
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, fmt.Errorf("解析远端 vault.json 失败: %w", err)
	}
	return &header, nil
}

// SaveVaultHeader 将信封头写入远端 vault.json。
func SaveVaultHeader(ctx context.Context, backend StorageBackend, header *VaultHeader) error {
	raw, err := json.MarshalIndent(header, "", "  ")
	if err != nil {
		return err
	}
	return backend.Put(ctx, VaultHeaderKey, raw)
}

// FetchRemoteSnapshot 下载并解密远端账号分片、BYOK 分片与设备水印。
// 若远端尚未初始化（无 vault.json），返回 Initialized=false 的空快照，不报错。
func FetchRemoteSnapshot(ctx context.Context, backend StorageBackend, passphrase string) (*RemoteSnapshot, *Cipher, error) {
	header, err := LoadVaultHeader(ctx, backend)
	if err != nil {
		return nil, nil, err
	}
	snap := &RemoteSnapshot{
		Initialized: header != nil,
		Header:      header,
		Accounts:    map[string]AccountShard{},
	}
	if header == nil {
		return snap, nil, nil
	}
	cipher, err := OpenVault(*header, passphrase)
	if err != nil {
		return nil, nil, err
	}
	if err := loadRemoteAccounts(ctx, backend, cipher, snap); err != nil {
		return nil, nil, err
	}
	if err := loadRemoteBYOK(ctx, backend, cipher, snap); err != nil {
		return nil, nil, err
	}
	if err := loadRemotePasswordBook(ctx, backend, cipher, snap); err != nil {
		return nil, nil, err
	}
	if err := loadRemoteBrowserBundle(ctx, backend, cipher, snap); err != nil {
		return nil, nil, err
	}
	if err := loadRemoteMachines(ctx, backend, cipher, snap); err != nil {
		return nil, nil, err
	}
	return snap, cipher, nil
}

func loadRemoteAccounts(ctx context.Context, backend StorageBackend, cipher *Cipher, snap *RemoteSnapshot) error {
	objs, err := backend.List(ctx, AccountsPrefix)
	if err != nil {
		return fmt.Errorf("列举远端账号分片失败: %w", err)
	}
	encrypted := cipher.IsEncrypted()
	metaKey, ext := AccountMetaPlainKey, ".json"
	if encrypted {
		metaKey, ext = AccountMetaKey, ".enc"
	}
	var accountKeys []string
	hasMeta := false
	for _, obj := range objs {
		snap.PayloadBytes += obj.Size
		if obj.Key == metaKey {
			hasMeta = true
			continue
		}
		if strings.HasPrefix(obj.Key, AccountsPrefix+"/") && strings.HasSuffix(obj.Key, ext) {
			accountKeys = append(accountKeys, obj.Key)
		}
	}
	if hasMeta {
		var meta AccountMetaShard
		if err := getEncryptedJSON(ctx, backend, cipher, metaKey, &meta); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		} else if err == nil {
			snap.Meta = &meta
		}
	}

	var mu sync.Mutex
	err = runBounded(ctx, remoteConcurrency(backend), accountKeys, func(ctx context.Context, key string) error {
		var shard AccountShard
		if err := getEncryptedJSON(ctx, backend, cipher, key, &shard); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			return fmt.Errorf("读取远端账号分片 %s 失败: %w", syncPathLabel(key), err)
		}
		if shard.AccountKey == "" && shard.Email != "" {
			shard.AccountKey = AccountKeyForEmail(shard.Email)
		}
		if shard.AccountKey == "" {
			return nil
		}
		mu.Lock()
		snap.Accounts[shard.AccountKey] = shard
		mu.Unlock()
		return nil
	})
	return err
}

func loadRemoteBYOK(ctx context.Context, backend StorageBackend, cipher *Cipher, snap *RemoteSnapshot) error {
	byokKey := BYOKConfigPlainKey
	if cipher.IsEncrypted() {
		byokKey = BYOKConfigKey
	}
	raw, err := backend.Get(ctx, byokKey)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取远端 BYOK 配置失败: %w", err)
	}
	snap.PayloadBytes += int64(len(raw))
	plain, err := cipher.DecryptObject(byokKey, raw)
	if err != nil {
		return fmt.Errorf("解密远端 BYOK 配置失败: %w", err)
	}
	var shard BYOKShard
	if err := json.Unmarshal(plain, &shard); err != nil {
		return fmt.Errorf("解析远端 BYOK 配置失败: %w", err)
	}
	snap.BYOK = &shard
	return nil
}

func loadRemotePasswordBook(ctx context.Context, backend StorageBackend, cipher *Cipher, snap *RemoteSnapshot) error {
	key := PasswordBookPlainKey
	if cipher.IsEncrypted() {
		key = PasswordBookKey
	}
	raw, err := backend.Get(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取远端密码本失败: %w", err)
	}
	snap.PayloadBytes += int64(len(raw))
	plain, err := cipher.DecryptObject(key, raw)
	if err != nil {
		return fmt.Errorf("解密远端密码本失败: %w", err)
	}
	var shard PasswordBookShard
	if err := json.Unmarshal(plain, &shard); err != nil {
		return fmt.Errorf("解析远端密码本失败: %w", err)
	}
	snap.PasswordBook = &shard
	return nil
}

func loadRemoteBrowserBundle(ctx context.Context, backend StorageBackend, cipher *Cipher, snap *RemoteSnapshot) error {
	key := BrowserBundlePlainKey
	if cipher.IsEncrypted() {
		key = BrowserBundleKey
	}
	raw, err := backend.Get(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取远端浏览器配置失败: %w", err)
	}
	snap.PayloadBytes += int64(len(raw))
	plain, err := cipher.DecryptObject(key, raw)
	if err != nil {
		return fmt.Errorf("解密远端浏览器配置失败: %w", err)
	}
	var shard BrowserBundleShard
	if err := json.Unmarshal(plain, &shard); err != nil {
		return fmt.Errorf("解析远端浏览器配置失败: %w", err)
	}
	snap.BrowserBundle = &shard
	return nil
}

func loadRemoteMachines(ctx context.Context, backend StorageBackend, cipher *Cipher, snap *RemoteSnapshot) error {
	objs, err := backend.List(ctx, MachinesPrefix)
	if err != nil {
		// 设备水印仅用于展示最近同步来源，失败不阻断同步
		return nil
	}
	ext := ".json"
	if cipher.IsEncrypted() {
		ext = ".enc"
	}
	var keys []string
	for _, obj := range objs {
		if strings.HasPrefix(obj.Key, MachinesPrefix+"/") && strings.HasSuffix(obj.Key, ext) {
			keys = append(keys, obj.Key)
		}
	}
	var mu sync.Mutex
	_ = runBounded(ctx, remoteConcurrency(backend), keys, func(ctx context.Context, key string) error {
		var wm MachineWatermarkShard
		if err := getEncryptedJSON(ctx, backend, cipher, key, &wm); err == nil && wm.MachineID != "" {
			mu.Lock()
			snap.Machines = append(snap.Machines, wm)
			mu.Unlock()
		}
		return nil
	})
	return nil
}

// PushSyncChanges 按计划加密上传账号分片、元数据、BYOK 分片和本机设备水印。
// 当存储后端支持 BatchPutter（如 GitHub）时自动合并为单次原子提交。
func PushSyncChanges(
	ctx context.Context,
	backend StorageBackend,
	cipher *Cipher,
	plan *SyncPlan,
	watermark MachineWatermarkShard,
) error {
	batch, err := encryptSyncBatch(cipher, plan, watermark)
	if err != nil || len(batch) == 0 {
		return err
	}
	if bp, ok := backend.(BatchPutter); ok {
		msg := "sync: Antigravity Studio"
		if strings.TrimSpace(watermark.MachineName) != "" {
			msg += " (" + strings.TrimSpace(watermark.MachineName) + ")"
		}
		if strings.TrimSpace(watermark.Summary) != "" {
			msg += " - " + strings.TrimSpace(watermark.Summary)
		}
		return bp.PutBatch(ctx, batch, msg)
	}

	// 逐文件上传时最后写设备水印，部分分片失败不能留下本轮已完成的记录。
	watermarkKey := MachineObjectKeyForMode(watermark.MachineID, cipher.IsEncrypted())
	keys := make([]string, 0, len(batch))
	for k := range batch {
		if k != watermarkKey {
			keys = append(keys, k)
		}
	}
	put := func(ctx context.Context, key string) error {
		if err := backend.Put(ctx, key, batch[key]); err != nil {
			return fmt.Errorf("上传同步分片 (%s) 失败: %w", syncPathLabel(key), err)
		}
		return nil
	}
	if err := runBounded(ctx, remoteConcurrency(backend), keys, put); err != nil {
		return err
	}
	if _, ok := batch[watermarkKey]; ok {
		return put(ctx, watermarkKey)
	}
	return nil
}

func encryptSyncBatch(cipher *Cipher, plan *SyncPlan, watermark MachineWatermarkShard) (map[string][]byte, error) {
	encrypted := cipher.IsEncrypted()
	metaKey, byokKey := AccountMetaPlainKey, BYOKConfigPlainKey
	if encrypted {
		metaKey, byokKey = AccountMetaKey, BYOKConfigKey
	}
	batch := make(map[string][]byte, len(plan.RemoteAccountsPut)+3)
	for _, shard := range plan.RemoteAccountsPut {
		key := AccountObjectKeyForMode(shard.AccountKey, encrypted)
		sealed, err := marshalAndEncrypt(cipher, key, shard)
		if err != nil {
			return nil, fmt.Errorf("编码账号分片 (%s) 失败: %w", shard.Email, err)
		}
		batch[key] = sealed
	}
	if plan.ShouldPutRemoteMeta {
		meta := AccountMetaShard{
			CustomTags:               nonNilSlice(plan.MergedCustomTags),
			SuppressedHostSyncEmails: nonNilSlice(plan.MergedSuppressed),
			UpdatedAt:                watermark.LastSyncAt,
			UpdatedByMachine:         watermark.MachineName,
		}
		sealed, err := marshalAndEncrypt(cipher, metaKey, meta)
		if err != nil {
			return nil, fmt.Errorf("编码账号元数据失败: %w", err)
		}
		batch[metaKey] = sealed
	}
	if plan.BYOKPushToRemote != nil {
		sealed, err := marshalAndEncrypt(cipher, byokKey, *plan.BYOKPushToRemote)
		if err != nil {
			return nil, fmt.Errorf("编码 BYOK 配置失败: %w", err)
		}
		batch[byokKey] = sealed
	}
	if plan.PasswordBookPushToRemote != nil {
		pbKey := PasswordBookPlainKey
		if encrypted {
			pbKey = PasswordBookKey
		}
		sealed, err := marshalAndEncrypt(cipher, pbKey, *plan.PasswordBookPushToRemote)
		if err != nil {
			return nil, fmt.Errorf("编码密码本分片失败: %w", err)
		}
		batch[pbKey] = sealed
	}
	if plan.BrowserBundlePushToRemote != nil {
		bbKey := BrowserBundlePlainKey
		if encrypted {
			bbKey = BrowserBundleKey
		}
		sealed, err := marshalAndEncrypt(cipher, bbKey, *plan.BrowserBundlePushToRemote)
		if err != nil {
			return nil, fmt.Errorf("编码浏览器配置分片失败: %w", err)
		}
		batch[bbKey] = sealed
	}
	if watermark.MachineID != "" {
		key := MachineObjectKeyForMode(watermark.MachineID, encrypted)
		sealed, err := marshalAndEncrypt(cipher, key, watermark)
		if err != nil {
			return nil, fmt.Errorf("编码设备同步水印失败: %w", err)
		}
		batch[key] = sealed
	}
	return batch, nil
}

// 只允许持久化格式中定义的分片进入远端编码路径。
type remoteShard interface {
	AccountMetaShard | AccountShard | BYOKShard | PasswordBookShard | BrowserBundleShard | MachineWatermarkShard
}

func marshalAndEncrypt[T remoteShard](cipher *Cipher, key string, value T) ([]byte, error) {
	if !cipher.IsEncrypted() {
		return json.MarshalIndent(value, "", "  ")
	}
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return cipher.EncryptObject(key, plain)
}

// CountLocalPendingChanges 纯本地估算相对上次同步基线的待同步改动数，零网络请求。
func CountLocalPendingChanges(state LocalSyncState, scope model.SyncScopeConfig, accounts []model.AccountInfo, cfg model.AppConfig) int {
	if state.LastSyncAt == 0 {
		return 0
	}
	pending := 0
	if scope.Accounts {
		seen := make(map[string]bool, len(accounts))
		for _, acc := range accounts {
			shard, ok := ExtractAccountShard(acc, scope.IncludeAccountProxy, 0, "")
			if !ok {
				continue
			}
			seen[shard.AccountKey] = true
			hash := AccountContentHash(shard, scope.IncludeAccountProxy)
			if base, exists := state.Accounts[shard.AccountKey]; !exists || base.SyncedHash != hash ||
				(scope.IncludeAccountBrowser && browserPending(base, ExtractAccountBrowser(cfg.ExternalBrowser, acc.ID))) {
				pending++
			}
		}
		for key := range state.Accounts {
			if !seen[key] {
				pending++
			}
		}
	}
	if scope.BrowserProfiles {
		bundle := ExtractBrowserBundle(cfg.ExternalBrowser, accounts)
		if !(state.BaseBrowserBundleHash == "" && IsEmptyBrowserBundle(bundle)) &&
			BrowserBundleContentHash(bundle) != state.BaseBrowserBundleHash {
			pending++
		}
	}
	if scope.BYOK {
		payload, _ := ExtractBYOKPayload(cfg, accounts)
		// 没有远端分片且本机配置为空时，差异预览也不会安排 BYOK 推送。
		if state.BaseBYOKHash == "" && IsEmptyBYOK(payload) {
			return pending
		}
		if BYOKContentHash(payload) != state.BaseBYOKHash {
			pending++
		}
	}
	return pending
}

func getEncryptedJSON[T remoteShard](ctx context.Context, backend StorageBackend, cipher *Cipher, key string, out *T) error {
	raw, err := backend.Get(ctx, key)
	if err != nil {
		return err
	}
	plain, err := cipher.DecryptObject(key, raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, out)
}

func runBounded(ctx context.Context, limit int, items []string, fn func(context.Context, string) error) error {
	if len(items) == 0 {
		return nil
	}
	if limit < 1 {
		limit = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error

	for _, item := range items {
		select {
		case <-ctx.Done():
			wg.Wait()
			if firstErr != nil {
				return firstErr
			}
			return ctx.Err()
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(v string) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, v); err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
			}
		}(item)
	}
	wg.Wait()
	return firstErr
}
