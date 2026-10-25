//go:build !windows

package host

import "context"

func windowsHostAppPaths(context.Context, []string) ([]string, error) { return nil, nil }
