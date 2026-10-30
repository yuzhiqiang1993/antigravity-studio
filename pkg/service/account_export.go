package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func normalizeAccountExportFormat(format string) (string, error) {
	format = strings.TrimSpace(format)
	switch format {
	case "", "studio":
		return "studio", nil
	case "cpa", "sub2api", "refresh_tokens":
		return format, nil
	default:
		return "", fmt.Errorf("不支持的账号导出格式")
	}
}

func exportableAccounts(accounts []model.AccountInfo) []model.AccountInfo {
	var result []model.AccountInfo
	for _, account := range accounts {
		account.Profile.Email = strings.TrimSpace(account.Profile.Email)
		account.Tokens.RefreshToken = strings.TrimSpace(account.Tokens.RefreshToken)
		if model.IsValidAccountEmail(account.Profile.Email) && account.Tokens.RefreshToken != "" {
			result = append(result, account)
		}
	}
	return result
}

func cpaAccountExport(account model.AccountInfo) map[string]any {
	return map[string]any{
		"type":          "antigravity",
		"email":         account.Profile.Email,
		"refresh_token": account.Tokens.RefreshToken,
	}
}

func cpaAccountFilename(account model.AccountInfo) string {
	return "antigravity-" + auth.NewAccountID(account.Profile.Email) + ".json"
}

func formatAccountExport(format string, accounts []model.AccountInfo) (string, error) {
	var payload any
	switch format {
	case "cpa":
		if len(accounts) == 0 {
			return "", fmt.Errorf("没有可导出的有效账号凭据")
		}
		if len(accounts) != 1 {
			return "", fmt.Errorf("CPA 仅支持单账号 JSON，请改用文件导出以为每个账号生成独立文件")
		}
		payload = cpaAccountExport(accounts[0])
	case "sub2api":
		items := make([]map[string]any, 0, len(accounts))
		for _, account := range accounts {
			item := map[string]any{
				"name":     account.Profile.Email,
				"platform": "antigravity",
				"type":     "oauth",
				"credentials": map[string]any{
					"email":         account.Profile.Email,
					"refresh_token": account.Tokens.RefreshToken,
					"token_type":    "Bearer",
					"expires_at":    "0",
				},
				"concurrency": 1,
				"priority":    0,
			}
			if account.CustomNote != nil {
				if note := strings.TrimSpace(*account.CustomNote); note != "" {
					item["notes"] = note
				}
			}
			items = append(items, item)
		}
		payload = map[string]any{
			"type":        "sub2api-data",
			"version":     1,
			"exported_at": time.Now().UTC().Format(time.RFC3339),
			"proxies":     []any{},
			"accounts":    items,
		}
	case "refresh_tokens":
		tokens := make([]string, 0, len(accounts))
		for _, account := range accounts {
			tokens = append(tokens, account.Tokens.RefreshToken)
		}
		return strings.Join(tokens, "\n"), nil
	default:
		return "", fmt.Errorf("不支持的账号导出格式")
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *StudioService) exportAccountsToFile(format, title string, save func(mygo.SaveDialogOptions) (string, error), open func(mygo.OpenDialogOptions) ([]string, error)) (string, error) {
	format, err := normalizeAccountExportFormat(format)
	if err != nil {
		return "", err
	}
	if format == "refresh_tokens" {
		return "", fmt.Errorf("Refresh Token 纯文本仅支持复制，不支持文件导出")
	}

	accounts := exportableAccounts(s.accountStore.GetAccounts())
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if format == "cpa" && len(accounts) > 1 {
		paths, err := open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: true})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", nil
		}
		if len(paths) != 1 || paths[0] == "" {
			return "", fmt.Errorf("请选择一个导出目录")
		}
		return writeCPAAccountFiles(paths[0], accounts, store.WriteFileAtomically)
	}

	var content string
	if format == "studio" {
		content, err = s.ExportAccounts()
	} else {
		content, err = formatAccountExport(format, accounts)
	}
	if err != nil {
		return "", err
	}
	name := "accounts"
	if format != "studio" {
		name = format
	}
	defaultPath := "antigravity-studio-" + name + "-" + time.Now().Format("20060102-150405") + ".json"
	if format == "cpa" {
		defaultPath = cpaAccountFilename(accounts[0])
	}
	path, err := save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       title,
		DefaultPath: defaultPath,
		Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := store.WriteFileAtomically(path, []byte(content), true); err != nil {
		return "", err
	}
	return path, nil
}

func writeCPAAccountFiles(parent string, accounts []model.AccountInfo, write func(string, []byte, bool) error) (path string, err error) {
	dir, err := os.MkdirTemp(parent, "antigravity-studio-cpa-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("清理本次导出目录失败: %w", cleanupErr))
			}
		}
	}()
	for _, account := range accounts {
		data, err := json.MarshalIndent(cpaAccountExport(account), "", "  ")
		if err != nil {
			return "", err
		}
		// CPA 按文件名识别账号；使用稳定哈希，避免重排后覆盖其他账号，也不拼接原始邮箱路径。
		file := filepath.Join(dir, cpaAccountFilename(account))
		if err := write(file, data, true); err != nil {
			return "", err
		}
	}
	return dir, nil
}
