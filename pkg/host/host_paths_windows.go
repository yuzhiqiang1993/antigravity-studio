//go:build windows

package host

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func windowsHostAppPaths(ctx context.Context, names []string) ([]string, error) {
	var paths []string
	var failures []error
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			for _, name := range names {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				key, err := registry.OpenKey(hive, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE|view)
				if errors.Is(err, registry.ErrNotExist) {
					continue
				}
				if err != nil {
					failures = append(failures, err)
					continue
				}
				value, kind, err := key.GetStringValue("")
				key.Close()
				if errors.Is(err, registry.ErrNotExist) {
					continue
				}
				if err == nil {
					value, err = normalizeWindowsAppPath(value, kind)
				}
				if err != nil {
					failures = append(failures, err)
					continue
				}

				if value != "" {
					paths = append(paths, value)
				}
			}
		}
	}
	return paths, errors.Join(failures...)
}

func normalizeWindowsAppPath(value string, kind uint32) (string, error) {
	if kind == registry.EXPAND_SZ {
		expanded, err := registry.ExpandString(value)
		if err != nil {
			return "", err
		}
		value = expanded
	}
	return strings.Trim(strings.TrimSpace(value), `"`), nil
}
