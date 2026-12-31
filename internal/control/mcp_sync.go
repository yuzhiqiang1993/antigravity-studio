package control

import (
	"encoding/json"
	"fmt"
	"strings"
)

func resolveMCPSyncSecrets(args map[string]json.RawMessage) error {
	for key := range args {
		if strings.EqualFold(key, "secret") || strings.EqualFold(key, "passphrase") || strings.EqualFold(key, "password_book_master") {
			return fmt.Errorf("请勿在聊天中传递同步密钥、加密口令或密码本主密码明文，请在 Studio 备份页输入或使用 STUDIO_SYNC_ 环境变量")
		}
	}
	for envField, targetField := range map[string]string{
		"secret_env":        "secret",
		"passphrase_env":    "passphrase",
		"book_password_env": "password_book_master",
	} {
		raw, ok := args[envField]
		if !ok {
			continue
		}
		var name string
		if json.Unmarshal(raw, &name) != nil || !strings.HasPrefix(name, "STUDIO_SYNC_") {
			return fmt.Errorf("请使用 STUDIO_SYNC_ 开头的专用环境变量名")
		}
		val, err := proxyPassword(name, false, nil)
		if err != nil {
			return err
		}
		delete(args, envField)
		args[targetField], _ = json.Marshal(val)
	}
	return nil
}
