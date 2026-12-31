package syncvault

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestEnvelopeCrypto_RoundTripTamperAndRewrap(t *testing.T) {
	header, cipher, err := CreateVault("strong-pass-123")
	if err != nil {
		t.Fatalf("CreateVault failed: %v", err)
	}
	plain := []byte(`{"email":"alice@example.com","refresh_token":"1//secret"}`)
	sealed, err := cipher.EncryptObject("accounts/acc_1.enc", plain)
	if err != nil {
		t.Fatalf("EncryptObject failed: %v", err)
	}

	// 同口令解封
	opened, err := OpenVault(*header, "strong-pass-123")
	if err != nil {
		t.Fatalf("OpenVault failed: %v", err)
	}
	got, err := opened.DecryptObject("accounts/acc_1.enc", sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("DecryptObject mismatch: err=%v got=%q", err, string(got))
	}

	// 错口令拒绝
	if _, err := OpenVault(*header, "wrong-pass"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}

	// 对象键置换（AAD 防篡改）拒绝
	if _, err := opened.DecryptObject("accounts/acc_2.enc", sealed); !errors.Is(err, ErrCiphertextCorrupted) {
		t.Fatalf("expected ErrCiphertextCorrupted on key swap, got %v", err)
	}

	// 密文比特篡改拒绝
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := opened.DecryptObject("accounts/acc_1.enc", tampered); !errors.Is(err, ErrCiphertextCorrupted) {
		t.Fatalf("expected ErrCiphertextCorrupted on tamper, got %v", err)
	}

	// 更换口令无需重传分片即可解密旧对象
	nextHeader, nextCipher, err := RewrapVault(*header, "strong-pass-123", "new-pass-456")
	if err != nil {
		t.Fatalf("RewrapVault failed: %v", err)
	}
	gotAfterRewrap, err := nextCipher.DecryptObject("accounts/acc_1.enc", sealed)
	if err != nil || !bytes.Equal(gotAfterRewrap, plain) {
		t.Fatalf("DecryptObject after rewrap failed: %v", err)
	}
	if _, err := OpenVault(*nextHeader, "strong-pass-123"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("old passphrase should fail after rewrap, got %v", err)
	}
	reopened, err := OpenVault(*nextHeader, "new-pass-456")
	if err != nil {
		t.Fatalf("OpenVault with new passphrase failed: %v", err)
	}
	if _, err := reopened.DecryptObject("accounts/acc_1.enc", sealed); err != nil {
		t.Fatalf("reopened cipher should decrypt existing shard: %v", err)
	}

	// 明文同步仓禁止 RewrapVault
	plainHeader, _, err := CreatePlainVault()
	if err != nil {
		t.Fatalf("CreatePlainVault: %v", err)
	}
	if _, _, err := RewrapVault(*plainHeader, "", "new-pass"); err == nil {
		t.Fatal("expected RewrapVault to reject plain vault")
	}

	// Argon2id 参数超出安全上限必须被拒绝，防止恶意信封触发 OOM / CPU DoS
	dosHeader := *header
	dosHeader.KDF.MemoryKiB = maxArgon2MemoryKiB + 1024
	if _, err := OpenVault(dosHeader, "strong-pass-123"); err == nil {
		t.Fatal("expected OpenVault to reject excessive Argon2 MemoryKiB")
	}
	dosTimeHeader := *header
	dosTimeHeader.KDF.Time = maxArgon2Time + 1
	if _, err := OpenVault(dosTimeHeader, "strong-pass-123"); err == nil {
		t.Fatal("expected OpenVault to reject excessive Argon2 Time")
	}
}

func TestLocalBackend_RoundTripAndSecurity(t *testing.T) {
	dir := t.TempDir()
	b, err := NewLocalBackend(dir)
	if err != nil {
		t.Fatalf("NewLocalBackend: %v", err)
	}
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if err := b.Put(ctx, "accounts/a.enc", []byte("cipher-a")); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	if err := b.Put(ctx, "../escape.enc", []byte("bad")); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
	got, err := b.Get(ctx, "accounts/a.enc")
	if err != nil || string(got) != "cipher-a" {
		t.Fatalf("Get mismatch: err=%v got=%q", err, string(got))
	}
	objs, err := b.List(ctx, "accounts")
	if err != nil || len(objs) != 1 || objs[0].Key != "accounts/a.enc" {
		t.Fatalf("List mismatch: err=%v objs=%+v", err, objs)
	}
	if err := b.Delete(ctx, "accounts/a.enc"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := b.Get(ctx, "accounts/a.enc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestWebDAVBackend_MKCOLFallbackAndPropfind(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	dirs := map[string]bool{"/dav/": true}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "alice" || pass != "app-pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "MKCOL":
			p := r.URL.Path
			if !strings.HasSuffix(p, "/") {
				p += "/"
			}
			if dirs[p] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			dirs[p] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			files[r.URL.Path] = body
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			// 模拟不支持 MOVE 的服务端，验证自动降级为直接 PUT
			w.WriteHeader(http.StatusMethodNotAllowed)
		case http.MethodGet:
			data, exists := files[r.URL.Path]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		case "PROPFIND":
			dirPath := r.URL.Path
			if !strings.HasSuffix(dirPath, "/") {
				dirPath += "/"
			}
			if !dirs[dirPath] {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var buf bytes.Buffer
			buf.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
			fmt.Fprintf(&buf, `<D:response><D:href>%s</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>`, dirPath)
			for fp, data := range files {
				if path.Dir(fp)+"/" == dirPath {
					fmt.Fprintf(&buf, `<D:response><D:href>%s</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength></D:prop></D:propstat></D:response>`, fp, len(data))
				}
			}
			buf.WriteString(`</D:multistatus>`)
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write(buf.Bytes())
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	b, err := NewWebDAVBackend(srv.URL+"/dav/Antigravity", "alice", "app-pw", srv.Client())
	if err != nil {
		t.Fatalf("NewWebDAVBackend: %v", err)
	}
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatalf("WebDAV Check failed: %v", err)
	}
	if err := b.Put(ctx, "accounts/a.enc", []byte("dav-payload")); err != nil {
		t.Fatalf("WebDAV Put failed: %v", err)
	}
	got, err := b.Get(ctx, "accounts/a.enc")
	if err != nil || string(got) != "dav-payload" {
		t.Fatalf("WebDAV Get mismatch: err=%v got=%q", err, string(got))
	}
	list, err := b.List(ctx, "accounts")
	if err != nil || len(list) != 1 || list[0].Key != "accounts/a.enc" {
		t.Fatalf("WebDAV List mismatch: err=%v list=%+v", err, list)
	}
}

func TestS3Backend_SigV4AndCRUD(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	var seenAuthHeader string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthHeader = r.Header.Get("Authorization")
		if !strings.HasPrefix(seenAuthHeader, "AWS4-HMAC-SHA256 Credential=ak_test/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		rel := strings.TrimPrefix(r.URL.Path, "/my-bucket/")
		if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
			pref := r.URL.Query().Get("prefix")
			var buf bytes.Buffer
			buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
			for k, data := range objects {
				if strings.HasPrefix(k, pref) {
					fmt.Fprintf(&buf, `<Contents><Key>%s</Key><Size>%d</Size><LastModified>%s</LastModified></Contents>`,
						k, len(data), time.Now().UTC().Format(time.RFC3339))
				}
			}
			buf.WriteString(`</ListBucketResult>`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(buf.Bytes())
			return
		}
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[rel] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[rel]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, rel)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	b, err := NewS3Backend(S3Config{
		Endpoint:  srv.URL,
		Bucket:    "my-bucket",
		Region:    "auto",
		Prefix:    "agy",
		AccessKey: "ak_test",
		SecretKey: "sk_test",
		PathStyle: true,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewS3Backend: %v", err)
	}
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatalf("S3 Check failed: %v", err)
	}
	if err := b.Put(ctx, "byok/config.enc", []byte("s3-data")); err != nil {
		t.Fatalf("S3 Put failed: %v", err)
	}
	got, err := b.Get(ctx, "byok/config.enc")
	if err != nil || string(got) != "s3-data" {
		t.Fatalf("S3 Get mismatch: err=%v got=%q", err, string(got))
	}
	list, err := b.List(ctx, "byok")
	if err != nil || len(list) != 1 || list[0].Key != "byok/config.enc" {
		t.Fatalf("S3 List mismatch: err=%v list=%+v", err, list)
	}
}

func TestBuildSyncPlan_TombstoneAntiResurrectionAndBYOKConflict(t *testing.T) {
	const baseTs = int64(1_700_000_000_000)
	now := baseTs + 2_000_000
	delKey := AccountKeyForEmail("old@example.com")
	keepKey := AccountKeyForEmail("keep@example.com")
	newKey := AccountKeyForEmail("new@example.com")

	localAccounts := []model.AccountInfo{
		{
			ID:      "acc_local_uuid_1",
			Profile: model.AccountProfile{Email: "old@example.com", Name: "Old", Tier: model.TierFree},
			Tokens:  model.OAuthTokens{RefreshToken: "1//old-rt"},
			AddedAt: baseTs + 1_000_000,
		},
		{
			ID:      "acc_local_uuid_2",
			Profile: model.AccountProfile{Email: "keep@example.com", Name: "Keep", Tier: model.TierPro},
			Tokens:  model.OAuthTokens{RefreshToken: "1//keep-rt"},
			AddedAt: baseTs + 1_000_000,
		},
	}

	credFile := "/Users/alice/vertex-sa.json"
	localCfg := model.AppConfig{
		Providers: []model.Provider{
			{ID: "p1", Name: "Vertex Local", Protocol: model.ProtocolGeminiGenerateContent, CredentialsFile: &credFile, Enabled: true},
		},
		AccountPoolRelayConfig: model.AccountPoolRelayConfig{
			Enabled:            true,
			Strategy:           model.StrategyFailoverRelay,
			ExcludedAccountIDs: []string{"acc_local_uuid_2"},
		},
	}
	remoteBYOK := BYOKPayload{
		Providers: []model.Provider{
			{ID: "p2", Name: "DeepSeek", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: "https://api.deepseek.com", Enabled: true},
		},
		AccountPoolRelayConfig: model.DefaultAccountPoolRelayConfig(),
		ExcludedAccountEmails:  []string{"keep@example.com"},
	}

	plan := BuildSyncPlan(SyncPlanInput{
		TargetLabel: "Test Vault",
		Backend:     model.SyncBackendLocal,
		Scope:       model.DefaultSyncScopeConfig(),
		NowMillis:   now,
		LocalState: LocalSyncState{
			MachineID:    "m-local",
			MachineName:  "MacBook",
			BaseBYOKHash: "base-old-hash",
		},
		LocalAccounts: localAccounts,
		LocalConfig:   localCfg,
		Remote: RemoteSnapshot{
			Initialized: true,
			Accounts: map[string]AccountShard{
				delKey: {
					AccountKey:       delKey,
					Email:            "old@example.com",
					UpdatedAt:        baseTs + 1_500_000,
					DeletedAt:        baseTs + 1_500_000,
					UpdatedByMachine: "Windows-PC",
				},
				newKey: {
					AccountKey:       newKey,
					Email:            "new@example.com",
					Name:             "New",
					Tier:             model.TierUltra,
					RefreshToken:     "1//new-rt",
					UpdatedAt:        baseTs + 1_600_000,
					UpdatedByMachine: "Windows-PC",
				},
			},
			BYOK: &BYOKShard{
				Payload:          remoteBYOK,
				ContentHash:      BYOKContentHash(remoteBYOK),
				UpdatedAt:        baseTs + 1_700_000,
				UpdatedByMachine: "Windows-PC",
			},
		},
	})

	if plan.Preview.AccountsDeletedLocal != 1 || len(plan.LocalAccountsDelete) != 1 || plan.LocalAccountsDelete[0] != "old@example.com" {
		t.Fatalf("expected old@example.com to be deleted locally via tombstone, got %+v", plan.LocalAccountsDelete)
	}
	if plan.Preview.AccountsAddedLocal != 1 || len(plan.LocalAccountsUpsert) != 1 || plan.LocalAccountsUpsert[0].Email != "new@example.com" {
		t.Fatalf("expected new@example.com to be added locally, got %+v", plan.LocalAccountsUpsert)
	}
	if plan.Preview.AccountsPushedRemote != 1 || len(plan.RemoteAccountsPut) != 1 || plan.RemoteAccountsPut[0].AccountKey != keepKey {
		t.Fatalf("expected keep@example.com to be pushed remotely, got %+v", plan.RemoteAccountsPut)
	}
	if !plan.Preview.BYOK.Conflict {
		t.Fatalf("expected BYOK conflict when both sides diverged from base")
	}
	if len(plan.Preview.BYOK.SkippedCredentialsFiles) != 1 || plan.Preview.BYOK.SkippedCredentialsFiles[0] != "Vertex Local" {
		t.Fatalf("expected Vertex Local credentials_file warning, got %+v", plan.Preview.BYOK.SkippedCredentialsFiles)
	}

	// 验证 BYOK Apply 保留本地 credentials_file 并把邮箱映射回本机账号 ID
	ApplyBYOKPayload(&localCfg, remoteBYOK, localAccounts)
	if len(localCfg.AccountPoolRelayConfig.ExcludedAccountIDs) != 1 || localCfg.AccountPoolRelayConfig.ExcludedAccountIDs[0] != "acc_local_uuid_2" {
		t.Fatalf("expected excluded email mapped back to local account ID, got %+v", localCfg.AccountPoolRelayConfig.ExcludedAccountIDs)
	}
}

func TestEncryptedArchive_RoundTripAndInspect(t *testing.T) {
	payload := ArchivePayload{
		SourceMachine: "Mac-Studio",
		Scope:         model.DefaultSyncScopeConfig(),
		Accounts: []AccountShard{
			{
				AccountKey:   AccountKeyForEmail("backup@example.com"),
				Email:        "backup@example.com",
				Name:         "Backup User",
				Tier:         model.TierPro,
				RefreshToken: "1//archive-rt",
				UpdatedAt:    1_000_000,
			},
		},
	}
	raw, err := EncodeEncryptedArchive(payload, "archive-secret")
	if err != nil {
		t.Fatalf("EncodeEncryptedArchive failed: %v", err)
	}
	if bytes.Contains(raw, []byte("1//archive-rt")) {
		t.Fatalf("encrypted archive must not leak plaintext refresh token")
	}
	if encrypted, err := IsArchiveEncrypted(raw); err != nil || !encrypted {
		t.Fatalf("未识别加密备份: %v", err)
	}
	decoded, err := DecodeEncryptedArchive(raw, "archive-secret")
	if err != nil {
		t.Fatalf("DecodeEncryptedArchive failed: %v", err)
	}
	inspect := PreviewEncryptedArchiveImport("test.agysync", int64(len(raw)), decoded, nil, model.AppConfig{}, false)
	if inspect.AccountsAdded != 1 || !inspect.HasAccounts {
		t.Fatalf("unexpected archive inspect result: %+v", inspect)
	}
}

func TestArchivePassphraseResolution(t *testing.T) {
	plain, err := EncodeArchive(ArchivePayload{SourceMachine: "test"}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	resolve := func() (string, error) {
		t.Fatal("明文、无效或不支持的容器不应访问本机口令")
		return "", nil
	}
	got, encrypted, err := DecodeArchiveWithPassphrase(plain, resolve)
	if err != nil || encrypted || got.SourceMachine != "test" {
		t.Fatalf("明文解包失败: %v", err)
	}
	for _, raw := range []string{"{", `{"format_version": -1}`} {
		if _, _, err := DecodeArchiveWithPassphrase([]byte(raw), resolve); err == nil {
			t.Fatal("无效容器应在访问本机口令前被拒绝")
		}
	}

	raw := []byte(fmt.Sprintf(`{"format_version":%d,"header":{"mode":"encrypted"}}`, VaultFormatVersion))
	missing := errors.New("口令不可用")
	_, encrypted, err = DecodeArchiveWithPassphrase(raw, func() (string, error) { return "", missing })
	if !encrypted || !errors.Is(err, missing) {
		t.Fatalf("应原样返回口令读取错误: %v", err)
	}
}

func TestLocalSecretsStableAcrossHostnameAndMigratesLegacy(t *testing.T) {
	dir := t.TempDir()
	paths := LocalStorePaths{
		RootDir:     dir,
		ConfigPath:  dir + "/sync.json",
		SecretsPath: dir + "/sync.sec",
		StatePath:   dir + "/sync.state.json",
		BackupsDir:  dir + "/backups",
	}
	writeAtomic := func(p string, d []byte, _ bool) error { return os.WriteFile(p, d, 0o600) }
	ls := NewLocalStore(paths, writeAtomic)
	// 用旧版 RootDir|Hostname 种子写入密文，验证升级后能兼容解封并静默迁移到稳定种子。
	legacySeed := dir + "|legacy-host.local"
	ls.legacyScopeSeeds = []string{legacySeed}
	plain, _ := json.Marshal(LocalSecrets{Secret: "tok-123", Passphrase: "pass-456"})
	sealedLegacy, err := SealLocalSecret(legacySeed, plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.SecretsPath, sealedLegacy, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ls.LoadSecrets()
	if err != nil || got.Secret != "tok-123" || got.Passphrase != "pass-456" {
		t.Fatalf("legacy load failed: got=%+v err=%v", got, err)
	}
	// 清空 legacy seeds 模拟主机名变化，迁移后的密文必须仍能用稳定 RootDir 种子解封。
	ls.legacyScopeSeeds = nil
	gotAfterRename, err := ls.LoadSecrets()
	if err != nil || gotAfterRename.Secret != "tok-123" || gotAfterRename.Passphrase != "pass-456" {
		t.Fatalf("post-migration load failed after hostname change: got=%+v err=%v", gotAfterRename, err)
	}
}

func TestCanonicalS3HostNormalizesCaseAndDefaultPort(t *testing.T) {
	if got := canonicalS3Host("https", "My-Bucket.S3.US-EAST-1.AmazonAWS.com:443"); got != "my-bucket.s3.us-east-1.amazonaws.com" {
		t.Fatalf("https:443 host = %q", got)
	}
	if got := canonicalS3Host("http", "MinIO.Local:80"); got != "minio.local" {
		t.Fatalf("http:80 host = %q", got)
	}
	if got := canonicalS3Host("https", "MinIO.Local:9000"); got != "minio.local:9000" {
		t.Fatalf("https:9000 host = %q", got)
	}
}
