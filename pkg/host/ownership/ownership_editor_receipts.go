package ownership

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// --------------------------------------------------------------------------
// VS Code 扩展配置收据 (ExtensionReceipt)
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadExtensionReceipt() (*model.ExtensionReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readExtUnlocked()
}

func (s *HostOwnershipStore) readExtUnlocked() (*model.ExtensionReceipt, error) {
	data, err := os.ReadFile(s.extFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.ExtensionReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.SettingsPath == "" || receipt.ManagedEndpoint == "" || receipt.OriginalContent == "" {
		return nil, fmt.Errorf("invalid extension ownership receipt")
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableExtension(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	prev, _ := s.readExtUnlocked()
	if prev != nil && (prev.SettingsPath != settingsPath || prev.RemovedFields == nil) {
		prev = nil
	}
	content, err := readOwnershipSettings(settingsPath)
	if err != nil {
		return err
	}
	fields, err := ParseOwnershipSettings(content)
	if err != nil {
		return err
	}
	receipt := &model.ExtensionReceipt{
		SchemaVersion: ReceiptSchemaVersion, SettingsPath: settingsPath,
		ManagedEndpoint: fmt.Sprintf("http://127.0.0.1:%d", proxyPort),
		OriginalContent: content, RemovedFields: make(map[string]json.RawMessage),
	}
	if prev != nil {
		receipt.OriginalContent = prev.OriginalContent
		for key, value := range prev.RemovedFields {
			receipt.RemovedFields[key] = value
		}
	}
	updated := content
	for _, key := range []string{"http.proxy", ExtensionStudioKey} {
		field, exists := fields[key]
		if !exists {
			continue
		}
		// 再次接管不夺回用户后来设置的字段。
		if prev != nil {
			if _, owned := prev.RemovedFields[key]; owned {
				continue
			}
		}
		if key == "http.proxy" {
			var value string
			if json.Unmarshal(field.Value, &value) != nil ||
				(value != receipt.ManagedEndpoint && value != fmt.Sprintf("http://localhost:%d", proxyPort) && value != fmt.Sprintf("http://[::1]:%d", proxyPort)) {
				continue
			}
		}
		receipt.RemovedFields[key] = field.Value
		updated, err = editOwnershipSetting(updated, key, nil)
		if err != nil {
			return err
		}
	}
	if err := s.atomicWriteJSON(s.extFile, receipt); err != nil {
		return err
	}
	if updated != content {
		return store.WriteFileAtomically(settingsPath, []byte(updated), true)
	}
	return nil
}

func (s *HostOwnershipStore) DisableExtension(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableExtensionUnlocked(settingsPath)
}

func (s *HostOwnershipStore) disableExtensionUnlocked(settingsPath string) error {
	receipt, err := s.readExtUnlocked()
	if err != nil {
		return err
	}
	if receipt == nil {
		return nil
	}
	targetPath := receipt.SettingsPath
	if targetPath == "" {
		targetPath = settingsPath
	}
	if len(receipt.RemovedFields) > 0 && targetPath != "" {
		data, err := os.ReadFile(targetPath)
		if os.IsNotExist(err) {
			return removeOwnershipReceipt(s.extFile)
		}
		if err != nil {
			return err
		}
		content := string(data)
		fields, err := ParseOwnershipSettings(content)
		if err != nil {
			return err
		}
		updated := content
		for _, key := range []string{"http.proxy", ExtensionStudioKey} {
			original, owned := receipt.RemovedFields[key]
			if _, exists := fields[key]; !owned || exists {
				continue
			}
			updated, err = editOwnershipSetting(updated, key, original)
			if err != nil {
				return err
			}
		}
		if updated != content {
			if err := store.WriteFileAtomically(targetPath, []byte(updated), true); err != nil {
				return err
			}
		}
	}
	return removeOwnershipReceipt(s.extFile)
}

// --------------------------------------------------------------------------
// IDE 配置收据 (IdeReceipt)
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadIdeReceipt() (*model.IdeReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readIdeUnlocked()
}

func (s *HostOwnershipStore) readIdeUnlocked() (*model.IdeReceipt, error) {
	data, err := os.ReadFile(s.ideFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.IdeReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.SettingsPath == "" || receipt.ManagedEndpoint == "" || receipt.OriginalContent == "" {
		return nil, fmt.Errorf("invalid IDE ownership receipt")
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableIde(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	currentContent, err := readOwnershipSettings(settingsPath)
	if err != nil {
		return err
	}
	if _, err := ParseOwnershipSettings(currentContent); err != nil {
		return err
	}
	prev, _ := s.readIdeUnlocked()
	originalContent := currentContent
	if prev != nil && prev.SettingsPath == settingsPath {
		if current, ok := ExtractJetskiEndpoint(currentContent); ok && (current == prev.ManagedEndpoint || (prev.PreviousManagedEndpoint != "" && current == prev.PreviousManagedEndpoint)) {
			if _, parseErr := ParseOwnershipSettings(prev.OriginalContent); parseErr == nil {
				originalContent = prev.OriginalContent
			}
		}
	}

	receipt := &model.IdeReceipt{
		SchemaVersion:   ReceiptSchemaVersion,
		SettingsPath:    settingsPath,
		ManagedEndpoint: endpoint,
		OriginalContent: originalContent,
	}

	if prev != nil && prev.SettingsPath == settingsPath {
		if current, ok := ExtractJetskiEndpoint(currentContent); ok && current != endpoint &&
			(current == prev.ManagedEndpoint || (prev.PreviousManagedEndpoint != "" && current == prev.PreviousManagedEndpoint)) {
			receipt.PreviousManagedEndpoint = current
		} else if prev.ManagedEndpoint != endpoint {
			receipt.PreviousManagedEndpoint = prev.ManagedEndpoint
		}
	}
	if err := s.atomicWriteJSON(s.ideFile, receipt); err != nil {
		return err
	}

	injected := updateJetskiEndpoint(currentContent, endpoint)
	if _, err := ParseOwnershipSettings(injected); err != nil {
		return err
	}
	if err := store.WriteFileAtomically(settingsPath, []byte(injected), true); err != nil {
		return err
	}
	if receipt.PreviousManagedEndpoint != "" {
		receipt.PreviousManagedEndpoint = ""
		return s.atomicWriteJSON(s.ideFile, receipt)
	}
	return nil
}

func (s *HostOwnershipStore) DisableIde(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableIdeUnlocked(settingsPath, 0)
}

// DisconnectIde 在恢复收据后清理仍指向本网关的残留。
func (s *HostOwnershipStore) DisconnectIde(settingsPath string, proxyPort int) error {
	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableIdeUnlocked(settingsPath, proxyPort)
}

func (s *HostOwnershipStore) disableIdeUnlocked(settingsPath string, proxyPort int) error {
	receipt, err := s.readIdeUnlocked()
	if err != nil {
		return err
	}
	if receipt == nil && proxyPort == 0 && settingsPath == "" {
		return removeOwnershipReceipt(s.ideFile)
	}
	var targets []string
	if receipt != nil && receipt.SettingsPath != "" {
		targets = append(targets, receipt.SettingsPath)
	}
	if settingsPath != "" && (len(targets) == 0 || targets[0] != settingsPath) {
		targets = append(targets, settingsPath)
	}
	for _, targetPath := range targets {
		content, err := os.ReadFile(targetPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := ParseOwnershipSettings(string(content)); err != nil {
			return err
		}
		updated := string(content)
		if receipt != nil && targetPath == receipt.SettingsPath {
			if _, err := ParseOwnershipSettings(receipt.OriginalContent); err != nil {
				return err
			}
			updated = restoreManagedJetskiEndpoint(updated, receipt)
		}
		if proxyPort > 0 {
			endpoint, ok := ExtractJetskiEndpoint(updated)
			isGateway := endpoint == fmt.Sprintf("http://127.0.0.1:%d", proxyPort) ||
				(receipt != nil && (endpoint == receipt.ManagedEndpoint ||
					(receipt.PreviousManagedEndpoint != "" && endpoint == receipt.PreviousManagedEndpoint)))
			if ok && isGateway {
				updated, err = editOwnershipSetting(updated, IdeSettingKey, nil)
				if err != nil {
					return err
				}
			}
		}
		if updated != string(content) {
			if _, err := ParseOwnershipSettings(updated); err != nil {
				return err
			}
			if err := store.WriteFileAtomically(targetPath, []byte(updated), true); err != nil {
				return err
			}
		}
	}
	return removeOwnershipReceipt(s.ideFile)
}
