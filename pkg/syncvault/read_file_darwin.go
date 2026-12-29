//go:build darwin

package syncvault

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

// macOS <sys/resource.h> 中的 VFS dataless 文件物化策略常量。
const (
	iopolScopeThread                     = 1
	iopolTypeVFSMaterializeDatalessFiles = 3
	iopolMaterializeDatalessFilesDefault = 0
	iopolMaterializeDatalessFilesOn      = 2
)

var darwinIOPolicy struct {
	sync.Once
	get func(int32, int32) int32
	set func(int32, int32, int32) int32
}

func loadDarwinIOPolicy() bool {
	darwinIOPolicy.Do(func() {
		getSym, err1 := purego.Dlsym(purego.RTLD_DEFAULT, "getiopolicy_np")
		setSym, err2 := purego.Dlsym(purego.RTLD_DEFAULT, "setiopolicy_np")
		if err1 == nil && err2 == nil {
			purego.RegisterFunc(&darwinIOPolicy.get, getSym)
			purego.RegisterFunc(&darwinIOPolicy.set, setSym)
		}
	})
	return darwinIOPolicy.get != nil && darwinIOPolicy.set != nil
}

func readBoundedLocalFile(path string) ([]byte, error) {
	data, exceeded, err := limitio.ReadFile(path, maxRemoteBody)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("本地同步文件超出大小上限 (%d MiB): %s", maxRemoteBody>>20, path)
	}
	return data, nil
}

// ReadLocalFile 读取本地文件；在 macOS 桌面进程默认禁用 dataless 物化时，
// 若遇到 iCloud Drive / OneDrive 等云盘占位文件触发 EDEADLK，
// 仅在当前 OS 线程临时开启按需物化读取，并在返回前恢复原线程策略。
func ReadLocalFile(path string) ([]byte, error) {
	data, err := readBoundedLocalFile(path)
	if err == nil || !errors.Is(err, syscall.EDEADLK) {
		return data, err
	}
	if !loadDarwinIOPolicy() {
		return nil, wrapDatalessError(path, err)
	}
	data, retryErr := readMaterializedOnThread(path)
	if retryErr != nil {
		if errors.Is(retryErr, syscall.EDEADLK) {
			return nil, wrapDatalessError(path, retryErr)
		}
		return nil, retryErr
	}
	return data, nil
}

func readMaterializedOnThread(path string) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	prev := darwinIOPolicy.get(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread)
	if prev < 0 {
		prev = iopolMaterializeDatalessFilesDefault
	}
	if darwinIOPolicy.set(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread, iopolMaterializeDatalessFilesOn) != 0 {
		return readBoundedLocalFile(path)
	}
	defer darwinIOPolicy.set(iopolTypeVFSMaterializeDatalessFiles, iopolScopeThread, prev)
	return readBoundedLocalFile(path)
}

func wrapDatalessError(path string, err error) error {
	return fmt.Errorf("云盘文件尚未下载到本地，请确认 iCloud/网盘同步正常或在访达中先下载该目录 (%s): %w", path, err)
}
