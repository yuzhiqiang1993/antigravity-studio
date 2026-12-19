package accountmgr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 字段顺序与历史 map 的 JSON 排序一致。两种刷新令牌键都用于向旧客户端导出。
type studioCredential struct {
	Note               string `json:"custom_note,omitempty"`
	Email              string `json:"email"`
	Name               string `json:"name,omitempty"`
	RefreshToken       string `json:"refreshToken"`
	LegacyRefreshToken string `json:"refresh_token"`
}

// ExportAccounts 将当前全部账号安全导出为紧凑 JSON 格式
func (s *Service) ExportAccounts() (string, error) {
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	exportList := make([]studioCredential, 0, len(accounts))
	for _, acc := range accounts {
		token := acc.Tokens.RefreshToken
		if strings.TrimSpace(token) == "" {
			continue
		}
		item := studioCredential{Email: acc.Profile.Email, Name: strings.TrimSpace(acc.Profile.Name), RefreshToken: token, LegacyRefreshToken: token}
		if acc.CustomNote != nil {
			item.Note = strings.TrimSpace(*acc.CustomNote)
		}
		exportList = append(exportList, item)
	}
	bytes, err := json.MarshalIndent(exportList, "", "  ")
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ExportAccountsForFormat 按目标格式导出凭据；refresh_tokens 仅用于复制，CPA 多账号须使用文件导出。
func (s *Service) ExportAccountsForFormat(format string) (string, error) {
	format, err := normalizeAccountExportFormat(format)
	if err != nil {
		return "", err
	}
	if format == "studio" {
		return s.ExportAccounts()
	}
	return formatAccountExport(format, ExportableAccounts(s.Accounts.AccountsSnapshotReadOnly()))
}

// ExportAccountsToFile 安全导出凭据文件；CPA 多账号返回新建目录路径，取消时返回空路径。
func (s *Service) ExportAccountsToFile(format string, title string) (string, error) {
	return s.ExportWithDialog(format, title, mygo.Dialog.Save, mygo.Dialog.Open)
}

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

func ExportableAccounts(accounts []model.AccountInfo) []model.AccountInfo {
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

func cpaAccountExport(account model.AccountInfo) map[string]string {
	return map[string]string{
		"type":          "antigravity",
		"email":         account.Profile.Email,
		"refresh_token": account.Tokens.RefreshToken,
	}
}

func cpaAccountFilename(account model.AccountInfo) string {
	return "antigravity-" + auth.NewAccountID(account.Profile.Email) + ".json"
}

// 字段顺序沿用按键名排序的历史导出文件。空的 proxies 保持为数组。
type sub2APIExport struct {
	Accounts   []sub2APIAccount `json:"accounts"`
	ExportedAt string           `json:"exported_at"`
	Proxies    []struct{}       `json:"proxies"`
	Type       string           `json:"type"`
	Version    int              `json:"version"`
}

type sub2APIAccount struct {
	Concurrency int               `json:"concurrency"`
	Credentials map[string]string `json:"credentials"`
	Name        string            `json:"name"`
	Notes       string            `json:"notes,omitempty"`
	Platform    string            `json:"platform"`
	Priority    int               `json:"priority"`
	Type        string            `json:"type"`
}

func formatAccountExport(format string, accounts []model.AccountInfo) (string, error) {
	var data []byte
	var err error
	switch format {
	case "cpa":
		if len(accounts) == 0 {
			return "", fmt.Errorf("没有可导出的有效账号凭据")
		}
		if len(accounts) != 1 {
			return "", fmt.Errorf("CPA 仅支持单账号 JSON，请改用文件导出以为每个账号生成独立文件")
		}
		data, err = json.MarshalIndent(cpaAccountExport(accounts[0]), "", "  ")
	case "sub2api":
		export := sub2APIExport{Accounts: make([]sub2APIAccount, 0, len(accounts)), Type: "sub2api-data", Version: 1, Proxies: []struct{}{}, ExportedAt: time.Now().UTC().Format(time.RFC3339)}
		for _, account := range accounts {
			item := sub2APIAccount{
				Name: account.Profile.Email, Platform: "antigravity", Type: "oauth", Concurrency: 1,
				Credentials: map[string]string{"email": account.Profile.Email, "refresh_token": account.Tokens.RefreshToken, "token_type": "Bearer", "expires_at": "0"},
			}
			if account.CustomNote != nil {
				item.Notes = strings.TrimSpace(*account.CustomNote)
			}
			export.Accounts = append(export.Accounts, item)
		}
		data, err = json.MarshalIndent(export, "", "  ")
	case "refresh_tokens":
		tokens := make([]string, 0, len(accounts))
		for _, account := range accounts {
			tokens = append(tokens, account.Tokens.RefreshToken)
		}
		return strings.Join(tokens, "\n"), nil
	default:
		return "", fmt.Errorf("不支持的账号导出格式")
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *Service) ExportWithDialog(format, title string, save func(mygo.SaveDialogOptions) (string, error), open func(mygo.OpenDialogOptions) ([]string, error)) (string, error) {
	format, err := normalizeAccountExportFormat(format)
	if err != nil {
		return "", err
	}
	if format == "refresh_tokens" {
		return "", fmt.Errorf("Refresh Token 纯文本仅支持复制，不支持文件导出")
	}

	var accounts []model.AccountInfo
	if format != "studio" {
		accounts = ExportableAccounts(s.Accounts.AccountsSnapshotReadOnly())
	}
	win := s.Window()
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
		return WriteCPAAccountFiles(paths[0], accounts, store.WriteFileAtomically)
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
	defaultPath := "antigravity-studio-" + name + "-" + time.Now().Format(model.ExportTimestampLayout) + ".json"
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

func WriteCPAAccountFiles(parent string, accounts []model.AccountInfo, write func(string, []byte, bool) error) (path string, err error) {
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
