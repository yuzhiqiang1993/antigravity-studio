package passwordbook

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	deviceVersion = "AGPB\x02"
	keyService    = "Antigravity Studio Password Book"
)

var (
	ErrKeyring  = errors.New("system credential storage unavailable")
	ErrRecovery = errors.New("invalid recovery email")
)

// OpenLocal 首次保存时才生成设备密钥。旧主密码文件只能由原口令解锁，不自动改写。
func (b *Book) OpenLocal(ctx context.Context, create bool) error {
	b.mu.Lock()
	b.lock()
	generation := b.generation
	b.mu.Unlock()
	data, err := b.read()
	if err != nil {
		return err
	}
	if create != (data == nil) {
		return ErrStorage
	}
	if bytes.HasPrefix(data, []byte(version)) {
		return ErrMaster
	}
	if ctx.Err() != nil {
		return ErrLocked
	}
	if !create {
		id := hex.EncodeToString(data[len(deviceVersion):headerSize])
		encoded, err := keyring.Get(keyService, id)
		if err != nil {
			return ErrKeyring
		}
		key, err := base64.StdEncoding.DecodeString(encoded)
		defer clear(key)
		if err != nil || len(key) != chacha20poly1305.KeySize {
			return ErrKeyring
		}
		return b.open(ctx, generation, key, data, nil)
	}
	key, header, err := createDeviceKey()
	if err != nil {
		return err
	}
	defer clear(key)
	if err := b.open(ctx, generation, key, nil, header); err != nil {
		removeDeviceKey(header)
		return err
	}
	return nil
}

func createDeviceKey() ([]byte, []byte, error) {
	header := make([]byte, headerSize)
	copy(header, deviceVersion)
	rand.Read(header[len(deviceVersion):])
	id := hex.EncodeToString(header[len(deviceVersion):])
	key := make([]byte, chacha20poly1305.KeySize)
	rand.Read(key)
	if keyring.Set(keyService, id, base64.StdEncoding.EncodeToString(key)) != nil {
		clear(key)
		return nil, nil, ErrKeyring
	}
	return key, header, nil
}

func removeDeviceKey(header []byte) {
	if bytes.HasPrefix(header, []byte(deviceVersion)) {
		_ = keyring.Delete(keyService, hex.EncodeToString(header[len(deviceVersion):headerSize]))
	}
}

// ChangeProtection 只允许已解锁会话更换保护方式，写入失败沿用原密钥和文件。
func (b *Book) ChangeProtection(ctx context.Context, master string) error {
	b.mu.Lock()
	if len(b.key) == 0 {
		b.mu.Unlock()
		return ErrLocked
	}
	generation := b.generation
	b.mu.Unlock()
	var header, key []byte
	if master == "" {
		var err error
		key, header, err = createDeviceKey()
		if err != nil {
			return err
		}
	} else {
		header = make([]byte, headerSize)
		copy(header, version)
		salt := header[len(version):]
		rand.Read(salt)
		key = masterKey(master, salt)
	}
	err := b.replaceKey(ctx, generation, key, header)
	if err != nil {
		clear(key)
		removeDeviceKey(header)
	}
	return err
}

func (b *Book) replaceKey(ctx context.Context, generation uint64, key, header []byte) error {
	b.mu.Lock()
	if b.generation != generation || ctx.Err() != nil {
		b.mu.Unlock()
		return ErrLocked
	}
	rows, err := b.records()
	if err != nil {
		b.mu.Unlock()
		return err
	}
	defer wipe(rows)
	oldKey, oldHeader := b.key, b.data[:headerSize]
	b.key = key
	if err = b.write(rows, header); err != nil {
		b.key = oldKey
		b.mu.Unlock()
		return err
	}
	clear(oldKey)
	b.generation++
	b.mu.Unlock()
	removeDeviceKey(oldHeader)
	return nil
}
