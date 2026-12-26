package syncvault

import (
	"context"
	"io"
	"net/http"
)

// 同一轮同步中，同一目录只有一个 MKCOL。其他分片等待其结果，失败后允许下次重试。
type webDAVDir struct {
	done chan struct{}
	err  error
}

func (b *WebDAVBackend) rememberDir(dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.createdDirs[""] = nil
	if dir != "." {
		b.createdDirs[dir] = nil
	}
}

func (b *WebDAVBackend) ensureCollection(ctx context.Context, dir string) error {
	b.mu.Lock()
	if current, ok := b.createdDirs[dir]; ok {
		b.mu.Unlock()
		if current == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-current.done:
			return current.err
		}
	}
	pending := &webDAVDir{done: make(chan struct{})}
	b.createdDirs[dir] = pending
	b.mu.Unlock()

	resp, err := b.doWithRetry(ctx, "MKCOL", b.dirURL(dir), nil, nil)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, remoteErrorPrefixBytes))
		_ = resp.Body.Close()
		// RFC 4918 的 405 表示路径已存在，409 表示父目录缺失。
		if resp.StatusCode != http.StatusMethodNotAllowed && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
			err = webDAVStatusError("MKCOL", dir+"/", resp.StatusCode)
		}
	}
	b.mu.Lock()
	if err == nil {
		b.createdDirs[dir] = nil
	} else if b.createdDirs[dir] == pending {
		delete(b.createdDirs, dir)
	}
	pending.err = err
	close(pending.done)
	b.mu.Unlock()
	return err
}
