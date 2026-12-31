package store

import "fmt"

// AvailabilityChange 记录成功转换状态的账号。只保存确认信息和进程内标识，不复制凭据。
type AvailabilityChange struct {
	targets []AccountTarget
	ticket  *byte
}

func (c AvailabilityChange) IDs() []string {
	ids := make([]string, len(c.targets))
	for i, t := range c.targets {
		ids[i] = t.ID
	}
	return ids
}

// SetConfirmedAccountsDisabled 在同一写锁内核对身份并一次发布，跳过已变化和本就符合目标状态的账号。
func (s *AccountStore) SetConfirmedAccountsDisabled(targets []AccountTarget, disabled bool) (AvailabilityChange, error) {
	return s.changeAvailability(targets, disabled, false, nil)
}

// UndoAccountDisable 仅恢复本次批量停用后没有再次操作过的账号。
func (s *AccountStore) UndoAccountDisable(change AvailabilityChange) (AvailabilityChange, error) {
	if change.ticket == nil {
		return AvailabilityChange{}, nil
	}
	return s.changeAvailability(change.targets, false, false, change.ticket)
}

func (s *AccountStore) changeAvailability(targets []AccountTarget, disabled, single bool, undo *byte) (AvailabilityChange, error) {
	var result AvailabilityChange
	if len(targets) == 0 {
		return result, nil
	}
	wanted := make(map[string]AccountTarget, len(targets))
	for _, t := range targets {
		wanted[t.ID] = t
	}
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()
	s.mu.RLock()
	accounts := snapshotAccountList(s.accounts)
	active, tags, suppressed := s.activeAccountID, s.customTags, s.suppressedHostSyncEmails
	s.mu.RUnlock()
	for i, a := range accounts {
		t, ok := wanted[a.ID]
		if !ok || !single && !t.matches(a) || undo != nil && s.pendingDisable[a.ID] != undo {
			continue
		}
		delete(wanted, a.ID)
		if a.Disabled == disabled {
			continue
		}
		accounts[i].Disabled = disabled
		result.targets = append(result.targets, TargetForAccount(a))
	}
	if single && len(wanted) > 0 {
		return AvailabilityChange{}, fmt.Errorf("account not found: %s", targets[0].ID)
	}
	if len(result.targets) == 0 {
		return result, nil
	}
	if err := s.persistAccountsLocked(accounts, active, tags, suppressed); err != nil {
		return AvailabilityChange{}, err
	}
	if disabled && !single {
		result.ticket = new(byte)
		s.pendingDisable = make(map[string]*byte, len(result.targets))
		for _, t := range result.targets {
			s.pendingDisable[t.ID] = result.ticket
		}
	} else {
		for _, t := range result.targets {
			delete(s.pendingDisable, t.ID)
		}
	}
	return result, nil
}
