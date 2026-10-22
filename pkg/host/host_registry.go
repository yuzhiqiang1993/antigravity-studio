package host

import (
	"fmt"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type hostAdapter struct {
	hostType  model.HostType
	aliases   []model.HostType
	detectAll bool
	detect    func(*HostManager, int, *hostScan) model.HostDetailedStatus
	inject    func(*HostManager, int) error
	restore   func(*HostManager) error
}

func managedHostAdapter(hostType model.HostType, detectAll bool, aliases ...model.HostType) hostAdapter {
	return hostAdapter{
		hostType:  hostType,
		aliases:   aliases,
		detectAll: detectAll,
		detect: func(manager *HostManager, port int, scan *hostScan) model.HostDetailedStatus {
			return manager.detectHostWithPIDs(hostType, port, scan)
		},
		inject: func(manager *HostManager, port int) error {
			return manager.injectProxyByType(hostType, port)
		},
		restore: func(manager *HostManager) error {
			return manager.restoreProxyByType(hostType)
		},
	}
}

func settingsHostAdapter(hostType model.HostType) hostAdapter {
	return hostAdapter{
		hostType: hostType,
		inject: func(manager *HostManager, port int) error {
			return manager.injectProxyByType(hostType, port)
		},
		restore: func(manager *HostManager) error {
			return manager.restoreProxyByType(hostType)
		},
	}
}

// hostAdapters 的顺序同时定义 DetectAll 的稳定输出顺序。
var hostAdapters = []hostAdapter{
	managedHostAdapter(model.HostTypeApp, true),
	managedHostAdapter(model.HostTypeExtension, true, model.HostTypeVSCode),
	managedHostAdapter(model.HostTypeCLI, true),
	managedHostAdapter(model.HostTypeIDE, true),
	settingsHostAdapter(model.HostTypeCursor),
	settingsHostAdapter(model.HostTypeWindsurf),
	settingsHostAdapter(model.HostTypeTrae),
}

func registeredHostAdapter(hostType model.HostType) (*hostAdapter, bool) {
	for i := range hostAdapters {
		adapter := &hostAdapters[i]
		if adapter.hostType == hostType {
			return adapter, true
		}
		for _, alias := range adapter.aliases {
			if alias == hostType {
				return adapter, true
			}
		}
	}
	return nil, false
}

func unsupportedHostAction(action string, hostType model.HostType, registered bool) error {
	if registered {
		return fmt.Errorf("host %q does not support %s", hostType, action)
	}
	return fmt.Errorf("unknown host type %q", hostType)
}

func unavailableHostStatus(hostType model.HostType, actualPort int, err error) model.HostDetailedStatus {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	return model.HostDetailedStatus{
		Type:               hostType,
		Name:               err.Error(),
		IntegrationState:   model.IntegrationUnavailable,
		ConfigurationState: model.ConfigStateUnavailable,
		TargetEndpoint:     endpoint,
		ProxyEndpoint:      endpoint,
		LastCheckedAt:      time.Now().UnixMilli(),
	}
}
