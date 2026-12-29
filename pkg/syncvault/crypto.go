package syncvault

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// VaultFormatVersion 定义当前 Vault 与加密对象格式版本。
	VaultFormatVersion = 1

	defaultArgon2Time      uint32 = 3
	defaultArgon2MemoryKiB uint32 = 64 * 1024
	defaultArgon2Threads   uint8  = 4
	defaultArgon2KeyLen    uint32 = 32
	minArgon2MemoryKiB     uint32 = 8 * 1024
	maxArgon2MemoryKiB     uint32 = 512 * 1024
	maxArgon2Time          uint32 = 16
	maxArgon2Threads       uint8  = 16
	maxArgon2SaltBytes            = 128
	vaultSaltSize                 = 32
	vaultDEKSize                  = 32

	objectMagic = "AGY1"
)

var (
	// ErrInvalidPassphrase 表示提供的口令无法解开 Vault 信封密钥。
	ErrInvalidPassphrase = errors.New("同步加密口令不正确或密钥信封已损坏")
	// ErrCiphertextCorrupted 表示密文被截断、篡改或与对象键不匹配。
	ErrCiphertextCorrupted = errors.New("加密数据校验失败，内容可能已损坏或被篡改")
)

// Argon2Params 保存信封 KDF 参数。
type Argon2Params struct {
	Algorithm string `json:"algorithm"`
	Salt      string `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	KeyLen    uint32 `json:"key_len"`
}

// VaultHeader 对应远端 vault.json（及离线归档信封头），不包含任何明文密钥。
type VaultHeader struct {
	FormatVersion int          `json:"format_version"`
	VaultID       string       `json:"vault_id"`
	Mode          string       `json:"mode,omitempty"` // encrypted | none（空值兼容旧版视为 encrypted）
	KDF           Argon2Params `json:"kdf,omitempty"`
	WrappedDEK    string       `json:"wrapped_dek,omitempty"`
	CreatedAt     int64        `json:"created_at"`
	UpdatedAt     int64        `json:"updated_at"`
}

// IsEncrypted 返回当前 Vault 是否启用端到端加密（空 Mode 向后兼容旧加密格式）。
func (h VaultHeader) IsEncrypted() bool {
	return !strings.EqualFold(strings.TrimSpace(h.Mode), model.SyncEncryptionNone)
}

// EffectiveMode 返回归一化后的加密模式枚举。
func (h VaultHeader) EffectiveMode() string {
	if !h.IsEncrypted() {
		return model.SyncEncryptionNone
	}
	return model.SyncEncryptionEncrypted
}

// Cipher 持有已解封的 32 字节主密钥（DEK）或明文直通标记，用于读写所有分片。
type Cipher struct {
	vaultID string
	dek     []byte
	plain   bool
}

// IsEncrypted 返回当前加解密器是否启用端到端加密。
func (c *Cipher) IsEncrypted() bool {
	return c != nil && !c.plain
}

// CreatePlainVault 创建一个不加密（明文 JSON）的同步仓头与直通处理器。
func CreatePlainVault() (*VaultHeader, *Cipher, error) {
	vaultIDBytes, err := randomBytes(16)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UnixMilli()
	header := &VaultHeader{
		FormatVersion: VaultFormatVersion,
		VaultID:       fmt.Sprintf("%x", vaultIDBytes),
		Mode:          model.SyncEncryptionNone,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return header, &Cipher{vaultID: header.VaultID, plain: true}, nil
}

// CreateVaultWithMode 按用户选择的加密模式创建远端同步仓头。
func CreateVaultWithMode(mode, passphrase string) (*VaultHeader, *Cipher, error) {
	if strings.EqualFold(strings.TrimSpace(mode), model.SyncEncryptionNone) {
		return CreatePlainVault()
	}
	return CreateVault(passphrase)
}

// CreateVault 使用随机 DEK 和用户主口令创建全新的加密信封头与加解密器。
func CreateVault(passphrase string) (*VaultHeader, *Cipher, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, nil, errors.New("同步加密口令不能为空")
	}
	vaultIDBytes, err := randomBytes(16)
	if err != nil {
		return nil, nil, err
	}
	salt, err := randomBytes(vaultSaltSize)
	if err != nil {
		return nil, nil, err
	}
	dek, err := randomBytes(vaultDEKSize)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UnixMilli()
	header := &VaultHeader{
		FormatVersion: VaultFormatVersion,
		VaultID:       fmt.Sprintf("%x", vaultIDBytes),
		Mode:          model.SyncEncryptionEncrypted,
		KDF: Argon2Params{
			Algorithm: "argon2id",
			Salt:      base64.StdEncoding.EncodeToString(salt),
			Time:      defaultArgon2Time,
			MemoryKiB: defaultArgon2MemoryKiB,
			Threads:   defaultArgon2Threads,
			KeyLen:    defaultArgon2KeyLen,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	wrapped, err := wrapDEK(header.VaultID, header.KDF, passphrase, dek)
	if err != nil {
		return nil, nil, err
	}
	header.WrappedDEK = wrapped
	return header, &Cipher{vaultID: header.VaultID, dek: dek}, nil
}

// OpenVault 使用用户主口令解封现有 VaultHeader；若远端为不加密模式则直接返回直通处理器。
func OpenVault(header VaultHeader, passphrase string) (*Cipher, error) {
	if header.FormatVersion != VaultFormatVersion {
		return nil, fmt.Errorf("不支持的 Vault 版本: %d", header.FormatVersion)
	}
	if !header.IsEncrypted() {
		return &Cipher{vaultID: header.VaultID, plain: true}, nil
	}
	if strings.TrimSpace(header.VaultID) == "" || strings.TrimSpace(header.WrappedDEK) == "" {
		return nil, ErrInvalidPassphrase
	}
	if strings.TrimSpace(passphrase) == "" {
		return nil, errors.New("请输入同步加密口令")
	}
	dek, err := unwrapDEK(header, passphrase)
	if err != nil {
		return nil, err
	}
	return &Cipher{vaultID: header.VaultID, dek: dek}, nil
}

// RewrapVault 用旧口令解封 DEK 并以新口令与新盐值重新包裹，无需重传已有密文分片。
func RewrapVault(header VaultHeader, oldPassphrase, newPassphrase string) (*VaultHeader, *Cipher, error) {
	if !header.IsEncrypted() {
		return nil, nil, errors.New("明文同步仓不支持重设加密口令")
	}
	if strings.TrimSpace(newPassphrase) == "" {
		return nil, nil, errors.New("新的同步加密口令不能为空")
	}
	cipher, err := OpenVault(header, oldPassphrase)
	if err != nil {
		return nil, nil, err
	}
	if !cipher.IsEncrypted() || len(cipher.dek) != vaultDEKSize {
		return nil, nil, ErrInvalidPassphrase
	}
	salt, err := randomBytes(vaultSaltSize)
	if err != nil {
		return nil, nil, err
	}
	next := header
	next.KDF = Argon2Params{
		Algorithm: "argon2id",
		Salt:      base64.StdEncoding.EncodeToString(salt),
		Time:      defaultArgon2Time,
		MemoryKiB: defaultArgon2MemoryKiB,
		Threads:   defaultArgon2Threads,
		KeyLen:    defaultArgon2KeyLen,
	}
	next.UpdatedAt = time.Now().UnixMilli()
	wrapped, err := wrapDEK(next.VaultID, next.KDF, newPassphrase, cipher.dek)
	if err != nil {
		return nil, nil, err
	}
	next.WrappedDEK = wrapped
	return &next, cipher, nil
}

// EncryptObject 使用 XChaCha20-Poly1305 加密对象（明文直通模式原样返回）。
func (c *Cipher) EncryptObject(objectKey string, plaintext []byte) ([]byte, error) {
	if c == nil {
		return nil, errors.New("加密上下文未就绪")
	}
	if c.plain {
		return append([]byte(nil), plaintext...), nil
	}
	if len(c.dek) != chacha20poly1305.KeySize {
		return nil, errors.New("加密上下文未就绪")
	}
	aead, err := chacha20poly1305.NewX(c.dek)
	if err != nil {
		return nil, fmt.Errorf("初始化加密器失败: %w", err)
	}
	nonce, err := randomBytes(chacha20poly1305.NonceSizeX)
	if err != nil {
		return nil, err
	}
	aad := objectAAD(c.vaultID, objectKey)
	sealed := aead.Seal(nil, nonce, plaintext, aad)
	out := make([]byte, 0, len(objectMagic)+len(nonce)+len(sealed))
	out = append(out, objectMagic...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// DecryptObject 解密并校验对象密文的完整性与归属键（明文直通模式原样返回）。
func (c *Cipher) DecryptObject(objectKey string, blob []byte) ([]byte, error) {
	if c == nil {
		return nil, errors.New("解密上下文未就绪")
	}
	if c.plain {
		return append([]byte(nil), blob...), nil
	}
	if len(c.dek) != chacha20poly1305.KeySize {
		return nil, errors.New("解密上下文未就绪")
	}
	minLen := len(objectMagic) + chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead
	if len(blob) < minLen || !bytes.Equal(blob[:len(objectMagic)], []byte(objectMagic)) {
		return nil, ErrCiphertextCorrupted
	}
	aead, err := chacha20poly1305.NewX(c.dek)
	if err != nil {
		return nil, fmt.Errorf("初始化解密器失败: %w", err)
	}
	nonceStart := len(objectMagic)
	nonceEnd := nonceStart + chacha20poly1305.NonceSizeX
	nonce := blob[nonceStart:nonceEnd]
	ciphertext := blob[nonceEnd:]
	plain, err := aead.Open(nil, nonce, ciphertext, objectAAD(c.vaultID, objectKey))
	if err != nil {
		return nil, ErrCiphertextCorrupted
	}
	return plain, nil
}

// SealLocalSecret 使用本机目录派生密钥对本机凭据文件做静态加密保护（配合 0600 权限）。
func SealLocalSecret(scopeSeed string, plaintext []byte) ([]byte, error) {
	key := deriveLocalScopeKey(scopeSeed)
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	nonce, err := randomBytes(chacha20poly1305.NonceSizeX)
	if err != nil {
		return nil, err
	}
	sealed := aead.Seal(nil, nonce, plaintext, []byte("agysync:local-secret:v1"))
	out := make([]byte, 0, len(objectMagic)+len(nonce)+len(sealed))
	out = append(out, objectMagic...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// OpenLocalSecret 解封本机静态加密的凭据字节。
func OpenLocalSecret(scopeSeed string, blob []byte) ([]byte, error) {
	minLen := len(objectMagic) + chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead
	if len(blob) < minLen || !bytes.Equal(blob[:len(objectMagic)], []byte(objectMagic)) {
		return nil, ErrCiphertextCorrupted
	}
	key := deriveLocalScopeKey(scopeSeed)
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	nonceStart := len(objectMagic)
	nonceEnd := nonceStart + chacha20poly1305.NonceSizeX
	plain, err := aead.Open(nil, blob[nonceStart:nonceEnd], blob[nonceEnd:], []byte("agysync:local-secret:v1"))
	if err != nil {
		return nil, ErrCiphertextCorrupted
	}
	return plain, nil
}

func deriveLocalScopeKey(scopeSeed string) [32]byte {
	return sha256.Sum256([]byte("antigravity-studio-sync-local-v1:" + scopeSeed))
}

func objectAAD(vaultID, objectKey string) []byte {
	return []byte(fmt.Sprintf("agysync:v%d:%s:%s", VaultFormatVersion, vaultID, objectKey))
}

func deriveKEK(params Argon2Params, passphrase string) ([]byte, error) {
	if !strings.EqualFold(strings.TrimSpace(params.Algorithm), "argon2id") {
		return nil, fmt.Errorf("不支持的 KDF 算法: %s", params.Algorithm)
	}
	salt, err := base64.StdEncoding.DecodeString(params.Salt)
	if err != nil || len(salt) < 16 || len(salt) > maxArgon2SaltBytes {
		return nil, ErrInvalidPassphrase
	}
	if params.Time < 1 || params.Time > maxArgon2Time ||
		params.MemoryKiB < minArgon2MemoryKiB || params.MemoryKiB > maxArgon2MemoryKiB ||
		params.Threads < 1 || params.Threads > maxArgon2Threads ||
		params.KeyLen != chacha20poly1305.KeySize {
		return nil, fmt.Errorf("无效的 Argon2id 参数")
	}
	return argon2.IDKey([]byte(passphrase), salt, params.Time, params.MemoryKiB, params.Threads, params.KeyLen), nil
}

func wrapDEK(vaultID string, params Argon2Params, passphrase string, dek []byte) (string, error) {
	kek, err := deriveKEK(params, passphrase)
	if err != nil {
		return "", err
	}
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return "", err
	}
	nonce, err := randomBytes(chacha20poly1305.NonceSizeX)
	if err != nil {
		return "", err
	}
	aad := []byte(fmt.Sprintf("agysync:dek:v%d:%s", VaultFormatVersion, vaultID))
	sealed := aead.Seal(nonce, nonce, dek, aad)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func unwrapDEK(header VaultHeader, passphrase string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(header.WrappedDEK)
	if err != nil || len(raw) < chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead {
		return nil, ErrInvalidPassphrase
	}
	kek, err := deriveKEK(header.KDF, passphrase)
	if err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, err
	}
	nonce := raw[:chacha20poly1305.NonceSizeX]
	ciphertext := raw[chacha20poly1305.NonceSizeX:]
	aad := []byte(fmt.Sprintf("agysync:dek:v%d:%s", header.FormatVersion, header.VaultID))
	dek, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil || len(dek) != vaultDEKSize {
		return nil, ErrInvalidPassphrase
	}
	return dek, nil
}

func randomBytes(n int) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, fmt.Errorf("生成安全随机数失败: %w", err)
	}
	return buf, nil
}
