//go:build linux

package host

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func trackerProcessIdentity(pid int) (processIdentity, error) {
	root := filepath.Join("/proc", strconv.Itoa(pid))
	readStat := func() (processIdentity, error) {
		data, err := os.ReadFile(filepath.Join(root, "stat"))
		if err != nil {
			return processIdentity{}, err
		}
		end := strings.LastIndexByte(string(data), ')')
		if end < 0 {
			return processIdentity{}, fmt.Errorf("invalid process stat")
		}
		fields := strings.Fields(string(data[end+1:]))
		if len(fields) <= 19 {
			return processIdentity{}, fmt.Errorf("incomplete process stat")
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			return processIdentity{}, err
		}
		start, err := strconv.ParseUint(fields[19], 10, 64)
		if err != nil || start == 0 {
			return processIdentity{}, fmt.Errorf("invalid process start")
		}
		return processIdentity{ppid: ppid, start: start}, nil
	}
	before, err := readStat()
	if err != nil {
		return processIdentity{}, err
	}
	path, err := os.Readlink(filepath.Join(root, "exe"))
	if err != nil {
		return processIdentity{}, err
	}
	after, err := readStat()
	if err != nil {
		return processIdentity{}, err
	}
	if before != after {
		return processIdentity{}, fmt.Errorf("process identity changed")
	}
	before.path = path
	return before, nil
}
