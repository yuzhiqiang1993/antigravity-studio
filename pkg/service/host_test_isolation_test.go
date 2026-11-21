package service

import "github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"

func init() {
	host.EnableTestIsolationPolicy()
	disableAutoBackgroundTasksForTest()
}

func ptr[T any](v T) *T {
	return &v
}
