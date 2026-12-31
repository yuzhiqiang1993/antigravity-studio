package wire

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// StateFile 对应 <RootDir>/control.json（0600 权限，仅当前用户可读）。
type StateFile struct {
	NegotiatedProtocol int    `json:"-"` // 仅来自当前进程的 ping，不落盘
	Version            int    `json:"version"`
	PID                int    `json:"pid"`
	Port               int    `json:"port"`
	Token              string `json:"token"`
	StartedAt          int64  `json:"started_at"`
	DataDir            string `json:"data_dir"`
	Executable         string `json:"executable,omitempty"`
}

// ReadStateFile 读取并校验 control.json。
func ReadStateFile(path string) (*StateFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state StateFile
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("parse control state file: %w", err)
	}
	if state.Port <= 0 || strings.TrimSpace(state.Token) == "" {
		return nil, errors.New("control state file is incomplete")
	}
	return &state, nil
}
