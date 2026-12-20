import { useCallback, useEffect, useRef, useState } from "react";
import type { useGatewayPort } from '../hooks/useGatewayPort';
import { MIN_GATEWAY_PORT, MAX_TCP_PORT } from '../../../utils/gatewayPort';
import { useOutboundProxySettings } from '../hooks/useOutboundProxySettings';
import { Globe, Loader2, Network, RefreshCw, ShieldCheck } from "lucide-react";
import type { AppConfig } from "../../../types";
import type { HostLaunchVerificationResult } from "../../../types/ipc";
import { useTranslation } from "../../../i18n";
import { StudioApi } from "../../../ipc/bindings";
import { readErrorMessage } from "../../../utils/errorMessage";
import { OutboundProxySettingsCard } from "../components/OutboundProxySettingsCard";
import { NodeCheckCard } from "../components/NodeCheckCard";
import { NetworkDiagnosisCard } from "../components/NetworkDiagnosisCard";
import { SettingsDivider, SettingsPanel, SettingRow } from "../../../components/ui/SettingRow";
import { StudioSwitch } from "../../../components/ui/StudioSwitch";
import { HostLaunchVerifyBanner } from "../../../components/host/HostLaunchVerifyBanner";

function GatewayPortSetting({
  proxyPortError, proxyPort, setProxyPort, handleRestartProxy,
  isRestartingProxy
}: ReturnType<typeof useGatewayPort>) {
  const { t, s } = useTranslation();

  return (
    <SettingsPanel
      title={s.settingsLocalProxyTitle}
      icon={<Network size={15} />}
    >
      <SettingRow
        icon={<Network size={16} />}
        title={s.settingsPort}
        description={s.settingsPortDescription}
        error={proxyPortError}
      >
        <div className="flex items-center gap-2">
          <input
            type="number"
            min={MIN_GATEWAY_PORT}
            max={MAX_TCP_PORT}
            value={proxyPort || ''}
            disabled={isRestartingProxy}
            onChange={(e) => setProxyPort(Number(e.target.value))}
            onKeyDown={(e) => {
              if (e.key === "Enter") void handleRestartProxy();
            }}
            className="h-9 w-28 px-3 rounded-xl border text-[13px] text-center font-mono font-semibold tabular-nums"
            style={{
              borderColor: proxyPortError
                ? "var(--md-sys-color-error)"
                : "var(--md-sys-color-outline-variant)",
              backgroundColor: "var(--md-sys-color-surface-variant)",
              color: "var(--md-sys-color-on-surface)",
            }}
          />
          <button
            type="button"
            onClick={handleRestartProxy}
            disabled={isRestartingProxy || Boolean(proxyPortError)}
            className="h-9 px-4 rounded-xl bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] text-[13px] font-semibold cursor-pointer disabled:opacity-50 flex items-center gap-1.5 transition-[opacity] duration-150 hover:opacity-90"
          >
            {isRestartingProxy && <RefreshCw size={13} className="animate-spin" />}
            <span>{isRestartingProxy ? t("settingsPortApplying") : t("settingsPortApply")}</span>
          </button>
        </div>
      </SettingRow>
    </SettingsPanel>
  );
}

interface NetworkSettingsTabProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  gateway: ReturnType<typeof useGatewayPort>;
  onRefresh: () => void;
}

export function NetworkSettingsTab({ config, onUpdateConfig, gateway, onRefresh }: NetworkSettingsTabProps) {
  const { s } = useTranslation();
  const outbound = useOutboundProxySettings({ activeConfig: config, onRefresh });
  const { outboundInspection, outboundTestResult } = outbound;
  const hostLaunchProxyEnvEnabled = config?.host_launch_proxy_env_enabled !== false;

  return (
    <div className="flex w-full flex-col gap-4">
      {/* 1. 网络体检与节点筛选：全宽等高双卡并排 */}
      <div className="grid grid-cols-1 items-stretch gap-4 @[860px]:grid-cols-2">
        <NetworkDiagnosisCard />
        <NodeCheckCard />
      </div>

      {/* 2. 出站代理设置：全宽展开 */}
      <SettingsPanel
        title={s.settingsOutboundCardTitle}
        icon={<Globe size={15} />}
      >
        <OutboundProxySettingsCard
          embedded
          title={s.settingsOutboundCardTitle}
          icon={<Network size={16} />}
          savedConfig={outbound.savedOutboundConfig}
          inspection={outboundInspection}
          isTesting={outbound.isTestingOutbound}
          testResult={outboundTestResult}
          onSave={outbound.handleSaveOutboundProxy}
          onTest={outbound.handleTestOutboundProxy}
          onClearTestResult={outbound.clearOutboundTest}
          footer={
            <HostLaunchProxyFooter
              enabled={hostLaunchProxyEnvEnabled}
              outboundTestResult={outboundTestResult}
              onToggle={(checked) => onUpdateConfig({ host_launch_proxy_env_enabled: checked })}
            />
          }
        />
      </SettingsPanel>

      {/* 3. 本地代理服务端口 */}
      <GatewayPortSetting {...gateway} />
    </div>
  );
}

interface HostLaunchProxyFooterProps {
  enabled: boolean;
  outboundTestResult: ReturnType<typeof useOutboundProxySettings>["outboundTestResult"];
  onToggle: (checked: boolean) => void;
}

function HostLaunchProxyFooter({ enabled, outboundTestResult, onToggle }: HostLaunchProxyFooterProps) {
  const { s } = useTranslation();
  const [verifying, setVerifying] = useState(false);
  const [result, setResult] = useState<HostLaunchVerificationResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const seqRef = useRef(0);

  const runVerify = useCallback(async () => {
    const seq = ++seqRef.current;
    setVerifying(true);
    setError(null);
    try {
      const next = await StudioApi.verifyHostLaunchConfig("");
      if (seq === seqRef.current) setResult(next);
    } catch (err: unknown) {
      if (seq === seqRef.current) {
        setResult(null);
        setError(readErrorMessage(err) || s.commonUnknownError);
      }
    } finally {
      if (seq === seqRef.current) setVerifying(false);
    }
  }, [s.commonUnknownError]);

  // 与上方「测试连接」打通：出站代理测试完成后，若开启了宿主透传，自动顺带验证宿主透传代理与 OAuth 认证通道。
  useEffect(() => {
    if (outboundTestResult && enabled) {
      void runVerify();
    } else {
      setVerifying(false);
      setResult(null);
      setError(null);
    }
    return () => { seqRef.current++; };
  }, [outboundTestResult, enabled, runVerify]);

  return (
    <div className="mt-1 space-y-2">
      <SettingsDivider />
      <div className="pt-1">
        <SettingRow
          icon={<Globe size={18} />}
          title={s.settingsHostLaunchProxyEnvTitle}
          description={s.settingsHostLaunchProxyEnvDesc}
        >
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => void runVerify()}
              disabled={verifying}
              className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-[11px] font-semibold transition-colors hover:brightness-95 disabled:opacity-50"
              style={{
                backgroundColor: "var(--md-sys-color-surface)",
                borderColor: "color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)",
                color: "var(--studio-text-accent)",
              }}
            >
              {verifying ? <Loader2 size={12} className="animate-spin" /> : <ShieldCheck size={12} />}
              <span>{verifying ? s.settingsHostLaunchVerifying : s.settingsHostLaunchVerifyBtn}</span>
            </button>
            <StudioSwitch
              checked={enabled}
              onChange={(checked) => {
                seqRef.current++;
                setVerifying(false);
                setResult(null);
                setError(null);
                onToggle(checked);
              }}
            />
          </div>
        </SettingRow>
      </div>
      <HostLaunchVerifyBanner verifying={verifying} result={result} error={error} />
    </div>
  );
}
