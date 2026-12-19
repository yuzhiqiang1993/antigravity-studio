package accountmgr

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ImportBatchInput 批量解析并并发导入输入内容（支持多行 Token、email:token、JSON 及备份数据）
func (s *Service) ImportBatchInput(rawText string) (*auth.BatchImportResult, error) {
	res, err := s.OAuth.ImportBatchRawTextContext(s.Tasks.OperationContext(), rawText)
	if err != nil {
		return nil, err
	}
	if res != nil {
		if len(res.ImportedAccounts) > 0 {
			imported, storeErrors, err := s.Accounts.ImportAuthenticatedAccountsPartial(res.ImportedAccounts)
			if err != nil {
				return nil, err
			}
			res.ImportedAccounts = imported
			if len(storeErrors) > 0 {
				res.Errors = append(res.Errors, storeErrors...)
			}
			res.SuccessCount = len(imported)
			res.FailedCount = len(res.Errors)
			if len(imported) > 0 {
				s.clearTombstones(imported)
				s.emitMutation()
			}
		}
		projected := *res
		projected.ImportedAccounts = ListForIPC(res.ImportedAccounts)
		return &projected, nil
	}
	return nil, nil
}

// ImportAccounts 批量导入外部账号 JSON
func (s *Service) ImportAccounts(jsonContent string) (int, error) {
	trimmed := strings.TrimSpace(jsonContent)
	if trimmed == "" {
		return 0, nil
	}

	// 在完整备份分支前校验平台，避免第三方记录借助 profile 字段绕过凭据边界。
	entries, parseErr := auth.ParseWithError(trimmed)

	// 1. 尝试作为完整的 model.AccountInfo 备份数组反序列化
	var fullAccounts []model.AccountInfo
	if err := json.Unmarshal([]byte(trimmed), &fullAccounts); err == nil && len(fullAccounts) > 0 && fullAccounts[0].Profile.Email != "" {
		if parseErr != nil {
			// 原生完整备份允许仅含 AT；只有完全不带第三方格式标记时才保留此兼容路径。
			var records []map[string]json.RawMessage
			if err := json.Unmarshal([]byte(trimmed), &records); err != nil {
				return 0, parseErr
			}
			for _, record := range records {
				for _, key := range []string{"type", "platform", "credentials"} {
					if _, exists := record[key]; exists {
						return 0, parseErr
					}
				}
			}
		}
		for i := range fullAccounts {
			if fullAccounts[i].ID == "" && strings.TrimSpace(fullAccounts[i].Profile.Email) != "" {
				fullAccounts[i].ID = auth.NewAccountID(fullAccounts[i].Profile.Email)
			}
		}
		return s.importBatch(fullAccounts)
	}

	// 2. 使用已经过结构与平台校验的紧凑凭据/文本解析结果
	if parseErr != nil {
		return 0, parseErr
	}
	if len(entries) == 0 {
		return 0, fmt.Errorf("未能从输入中识别出有效的账号凭据")
	}

	batch := make([]model.AccountInfo, 0, len(entries))
	for _, entry := range entries {
		email := strings.TrimSpace(entry.Email)
		token := strings.TrimSpace(entry.Token)
		if token == "" {
			continue
		}
		if email == "" {
			continue
		}

		acc := model.AccountInfo{
			ID: auth.NewAccountID(email),
			Profile: model.AccountProfile{
				Email: email,
				Name:  entry.Name,
				Tier:  model.TierPro,
			},
			Tokens: model.OAuthTokens{
				RefreshToken: token,
			},
			Status:   model.AccountStatusActive,
			IsActive: false,
		}
		if entry.CustomNote != "" {
			note := entry.CustomNote
			acc.CustomNote = &note
		}
		batch = append(batch, acc)
	}
	return s.importBatch(batch)
}

func (s *Service) importBatch(batch []model.AccountInfo) (int, error) {
	count, err := s.Accounts.SaveAccountsBatch(batch)
	if err != nil {
		return 0, err
	}
	if count > 0 {
		s.clearTombstones(batch)
		s.AccountsChanged()
	}
	return count, nil
}

func (s *Service) clearTombstones(batch []model.AccountInfo) {
	emails := make([]string, len(batch))
	for i := range batch {
		emails[i] = batch[i].Profile.Email
	}
	s.Sync.ClearAccountTombstones(emails...)
}
