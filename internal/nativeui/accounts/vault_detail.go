package accounts

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

const vaultMarker transfer.Format = "application/x-antigravity-studio-copy"

func (b *vaultView) copyBrowserPrompt() {
	b.eraseCopy()
	data := transfer.TextData(b.BrowserSetupPrompt().Prompt)
	if kit.WriteClipboardData(b.clipboard, data) != nil {
		b.Toast(b.T("commonCopyFailed"))
		return
	}
	b.Toast(b.T("browserAiAssistCopied"))
}

func (b *vaultView) eraseCopy() {
	if b.clearCopy != nil {
		b.clearCopy()
		b.clearCopy = nil
	}
}

// 只核对本次写入的随机标记，不读取用户之后复制的文本，也不在定时器里保存明文。
func (b *vaultView) copySecret(text, token string) {
	b.eraseCopy()
	id := uuid.NewString()
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(text)), transfer.Bytes(vaultMarker, []byte(id))))
	if kit.WriteClipboardData(b.clipboard, data, mygo.ClipboardOptions{Concealed: true}) != nil {
		clearVaultCopy(b.clipboard, id)
		b.Toast(b.T("commonCopyFailed"))
		return
	}
	b.copied.Set(token)
	clearFeedback := b.window.After(1500*time.Millisecond, func() { b.copied.Set("") })
	cancel := b.window.After(30*time.Second, b.eraseCopy)
	b.clearCopy = func() {
		cancel()
		clearFeedback()
		b.copied.Set("")
		clearVaultCopy(b.clipboard, id)
	}
}

func (b *vaultView) copyFeedback(token string, idle ...func()) {
	ui.Show(func() bool { return b.copied.Get() == token }, func() {
		kit.Icon("check", 14).Style(s.TextColor(good))
	}, idle...)
}

type vaultClipboard interface {
	kit.ClipboardWriter
	ReadFormat(transfer.Format) ([]byte, error)
	Clear()
}

func clearVaultCopy(clipboard vaultClipboard, id string) {
	if marker, err := clipboard.ReadFormat(vaultMarker); err == nil && string(marker) == id {
		clipboard.Clear()
	}
}
