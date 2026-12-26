package syncvault

import (
	"fmt"
	"path"
	"strings"
)

func webDAVStatusError(method, key string, status int) error {
	return fmt.Errorf("WebDAV %s %s 失败（HTTP %d）", method, syncPathLabel(key), status)
}

// 只显示同步格式中的固定名称。远端返回的对象名、账号哈希、设备 ID 和临时文件时间戳不进错误提示。
func syncPathLabel(key string) string {
	switch key {
	case "", "/":
		return "/"
	case VaultHeaderKey, AccountMetaKey, AccountMetaPlainKey, BYOKConfigKey, BYOKConfigPlainKey:
		return key
	case "accounts/", "machines/", "byok/":
		return key
	}
	var label string
	switch {
	case strings.HasPrefix(key, "accounts/.meta."):
		label = "accounts/meta…"
	case strings.HasPrefix(key, "accounts/"):
		label = "accounts/acc_…"
	case strings.HasPrefix(key, "machines/"):
		label = "machines/m_…"
	case strings.HasPrefix(key, "byok/"):
		label = "byok/…"
	case strings.HasPrefix(key, ".vault.json."):
		label = "vault.json…"
	default:
		label = "…"
	}
	switch ext := path.Ext(key); ext {
	case ".tmp", ".enc", ".json":
		return label + ext
	}
	return label
}
