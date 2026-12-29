package vault

import (
	"github.com/egoist/mygo/transfer"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (b *vaultView) copyBrowserPrompt() {
	b.eraseCopy()
	data := transfer.TextData(b.BrowserSetupPrompt().Prompt)
	if kit.WriteClipboardData(b.copier.clipboard, data) != nil {
		b.Toast(b.T("commonCopyFailed"))
		return
	}
	b.Toast(b.T("browserAiAssistCopied"))
}

func (b *vaultView) eraseCopy() {
	b.copier.erase()
}

func (b *vaultView) copySecret(text, token string) {
	b.copier.copySecret(text, token)
}

func (b *vaultView) copyFeedback(token string, idle ...func()) {
	b.copier.feedback(token, idle...)
}
