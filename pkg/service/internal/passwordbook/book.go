// Package passwordbook 为原生密码本、备选代理和同步提供本机加密存储。没有后台任务或账号事件。
package passwordbook

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

var (
	ErrLocked  = errors.New("password book locked")
	ErrUnlock  = errors.New("invalid master password or damaged password book")
	ErrStorage = errors.New("password book unavailable or changed")
	ErrMaster  = errors.New("missing master password")
	fileMu     sync.Mutex
)

// v1 固定 Argon2id 参数。文件为版本、随机盐、随机 nonce 和认证密文，头部也参与认证。
const (
	version     = "AGPB\x01"
	headerSize  = len(version) + 16
	bodyOffset  = headerSize + chacha20poly1305.NonceSizeX
	maxFileSize = 8 << 20
)

// Book 在两次操作之间只持有密文与会话密钥，锁定时销毁密钥。
type Book struct {
	path       string
	mu         sync.Mutex
	key, data  []byte
	generation uint64
}

func New(paths *store.AppDataPaths) *Book {
	return &Book{path: paths.PasswordBookFile()}
}

func (b *Book) Exists() (bool, error) {
	info, err := os.Lstat(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileSize {
		return false, ErrStorage
	}
	return true, nil
}

func (b *Book) read() ([]byte, error) {
	ok, err := b.Exists()
	if !ok {
		return nil, err
	}
	f, err := os.Open(b.path)
	if err != nil {
		return nil, ErrStorage
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil || len(data) > maxFileSize {
		return nil, ErrStorage
	}
	if len(data) < bodyOffset+chacha20poly1305.Overhead || (!bytes.HasPrefix(data, []byte(version)) && !bytes.HasPrefix(data, []byte(deviceVersion))) {
		return nil, ErrUnlock
	}
	return data, nil
}

// Unlock 必须显式区分创建和解锁。解锁期间若离开页面，不允许迟到的结果重新解锁。
func (b *Book) Unlock(ctx context.Context, master string, create bool) error {
	b.mu.Lock()
	b.lock()
	generation := b.generation
	b.mu.Unlock()
	if master == "" {
		return ErrMaster
	}
	data, err := b.read()
	if err != nil {
		return err
	}
	if create != (data == nil) || !create && !bytes.HasPrefix(data, []byte(version)) {
		return ErrStorage
	}
	salt := make([]byte, 16)
	if create {
		rand.Read(salt)
	} else {
		copy(salt, data[len(version):headerSize])
	}
	key := masterKey(master, salt)
	defer clear(key)
	return b.open(ctx, generation, key, data, append([]byte(version), salt...))
}

func masterKey(master string, salt []byte) []byte {
	return argon2.IDKey([]byte(master), salt, 3, 64*1024, 4, chacha20poly1305.KeySize)
}

func (b *Book) open(ctx context.Context, generation uint64, key, data, header []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if generation != b.generation || ctx.Err() != nil {
		return ErrLocked
	}
	b.key = bytes.Clone(key)
	b.data = data
	var err error
	if data == nil {
		err = b.write([]record{}, header)
	} else {
		var records []record
		records, err = b.records()
		wipe(records)
	}
	if err != nil {
		b.lock()
	}
	return err
}

func (b *Book) Lock() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lock()
}

func (b *Book) lock() {
	b.generation++
	clear(b.key)
	b.key, b.data = nil, nil
}

func (b *Book) records() ([]record, error) {
	aead, err := chacha20poly1305.NewX(b.key)
	if err != nil {
		return nil, ErrLocked
	}
	plain, err := aead.Open(nil, b.data[headerSize:bodyOffset], b.data[bodyOffset:], b.data[:headerSize])
	if err != nil {
		return nil, ErrUnlock
	}
	defer clear(plain)
	var rows []record
	if json.Unmarshal(plain, &rows) != nil || rows == nil {
		wipe(rows)
		return nil, ErrUnlock
	}
	return rows, nil
}

func (b *Book) write(rows []record, header []byte) error {
	aead, err := chacha20poly1305.NewX(b.key)
	if err != nil {
		return ErrLocked
	}
	plain, err := json.Marshal(rows)
	if err != nil {
		return ErrStorage
	}
	defer clear(plain)
	if len(plain)+bodyOffset+aead.Overhead() > maxFileSize {
		return ErrStorage
	}
	buf := make([]byte, bodyOffset, bodyOffset+len(plain)+aead.Overhead())
	copy(buf, header)
	rand.Read(buf[headerSize:])
	sealed := aead.Seal(buf, buf[headerSize:], plain, buf[:headerSize])

	// 快速关闭再打开时，旧页面的写入不能覆盖另一个会话已保存的内容。
	fileMu.Lock()
	defer fileMu.Unlock()
	current, err := b.read()
	if err != nil || !bytes.Equal(b.data, current) {
		return ErrStorage
	}
	if store.WriteFileAtomically(b.path, sealed, true) != nil {
		return ErrStorage
	}
	b.data = sealed
	return nil
}

func (b *Book) IsOpen() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.key) > 0
}
