package host

import (
	"context"
	"fmt"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// canonicalHostType 将宿主类型别名归一化为权威标识（如 vscode -> extension），
// 作为 pkg/host 内全包唯一的宿主类型规范化入口。
func canonicalHostType(hostType model.HostType) model.HostType {
	if hostType == model.HostTypeVSCode {
		return model.HostTypeExtension
	}
	return hostType
}

type hostDetectDetailParams struct {
	ctx            context.Context
	actualPort     int
	targetEndpoint string
	scan           *hostScan
	installation   hostInstallation
	pids           []int
	status         *model.HostDetailedStatus
}

type hostAdapter struct {
	hostType     model.HostType
	displayName  string
	aliases      []model.HostType
	detectAll    bool
	detect       func(*HostManager, int, *hostScan) model.HostDetailedStatus
	detectDetail func(*HostManager, hostDetectDetailParams) string
	inject       func(*HostManager, context.Context, int) (bool, error)
	restore      func(*HostManager, context.Context, int) (bool, error)
}

// 仅适配 App、VS Code、CLI、IDE；顺序同时定义 DetectAll 的稳定输出顺序。
// 策略表直接承载每宿主的显示名、探测细节与代理注入能力，消除跨文件重复的四宿主 switch。
var hostAdapters []hostAdapter

func init() {
	hostAdapters = []hostAdapter{
		{
			hostType:     model.HostTypeApp,
			displayName:  "Antigravity App",
			detectAll:    true,
			detect:       func(m *HostManager, port int, scan *hostScan) model.HostDetailedStatus { return m.detectHostWithPIDs(model.HostTypeApp, port, scan) },
			detectDetail: (*HostManager).detectAppDetail,
			inject:       (*HostManager).injectAppProxyContext,
			restore:      func(m *HostManager, ctx context.Context, proxyPort int) (bool, error) { return m.restoreProxyByTypeWithDeliveryContext(ctx, model.HostTypeApp, proxyPort) },
		},
		{
			hostType:     model.HostTypeExtension,
			displayName:  "Antigravity for VS Code",
			aliases:      []model.HostType{model.HostTypeVSCode},
			detectAll:    true,
			detect:       func(m *HostManager, port int, scan *hostScan) model.HostDetailedStatus { return m.detectHostWithPIDs(model.HostTypeExtension, port, scan) },
			detectDetail: (*HostManager).detectExtensionDetail,
			inject:       (*HostManager).injectExtensionProxyContext,
			restore:      func(m *HostManager, ctx context.Context, proxyPort int) (bool, error) { return m.restoreProxyByTypeWithDeliveryContext(ctx, model.HostTypeExtension, proxyPort) },
		},
		{
			hostType:     model.HostTypeCLI,
			displayName:  "Antigravity CLI",
			detectAll:    true,
			detect:       func(m *HostManager, port int, scan *hostScan) model.HostDetailedStatus { return m.detectHostWithPIDs(model.HostTypeCLI, port, scan) },
			detectDetail: (*HostManager).detectCLIDetail,
			inject:       (*HostManager).injectCLIProxyContext,
			restore:      func(m *HostManager, ctx context.Context, proxyPort int) (bool, error) { return m.restoreProxyByTypeWithDeliveryContext(ctx, model.HostTypeCLI, proxyPort) },
		},
		{
			hostType:     model.HostTypeIDE,
			displayName:  "Antigravity IDE",
			detectAll:    true,
			detect:       func(m *HostManager, port int, scan *hostScan) model.HostDetailedStatus { return m.detectHostWithPIDs(model.HostTypeIDE, port, scan) },
			detectDetail: (*HostManager).detectIDEDetail,
			inject:       (*HostManager).injectIDEProxyContext,
			restore:      func(m *HostManager, ctx context.Context, proxyPort int) (bool, error) { return m.restoreProxyByTypeWithDeliveryContext(ctx, model.HostTypeIDE, proxyPort) },
		},
	}
}

func registeredHostAdapter(hostType model.HostType) (*hostAdapter, bool) {
	canonical := canonicalHostType(hostType)
	for i := range hostAdapters {
		adapter := &hostAdapters[i]
		if adapter.hostType == canonical {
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
