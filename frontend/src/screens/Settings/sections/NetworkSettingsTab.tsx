import { useCallback, useEffect, useRef, useState } from "react";
import { useGatewayPort, MIN_GATEWAY_PORT, MAX_GATEWAY_PORT } from '../hooks/useGatewayPort';
import type { useOutboundProxySettings } from '../hooks/useOutboundProxySettings';
import { Globe, Loader2, Network, RefreshCw, ShieldCheck } from "lucide-react";
import type { AppConfig } from "../../../types";
import type { HostLaunchVerificationResult } from "../../../types/ipc";
import { useTranslation } from "../../../i18n";
import { StudioApi } from "../../../ipc/bindings";
import { readErrorMessage } from "../../../utils/errorMessage";
import { OutboundProxySettingsCard } from "../components/OutboundProxySettingsCard";
import { NetworkDiagnosisCard } from "../components/NetworkDiagnosisCard";
import { SettingsCard, SettingRow, SettingsDivider } from "../../../components/ui/SettingRow";
import { StudioSwitch } from "../../../components/ui/StudioSwitch";
import { HostLaunchVerifyBanner } from "../../../components/host/HostLaunchVerifyBanner";

function GatewayPortSetting({
  proxyPortError, proxyPort, setProxyPort, setProxyPortError, handleRestartProxy,
  isRestartingProxy
}: ReturnType<typeof useGatewayPort>) {
  const { t, s } = useTranslation();

  return (
    <SettingsCard title={s.settingsLocalProxyTitle} icon={<Network size={18} />}>
      <SettingRow
        icon={<Network size={18} />}
        title={s.settingsPort}
        description={s.settingsPortDescription}
        error={proxyPortError}
      >
        <div className="flex items-center gap-2">
          <input
            type="number"
            min={MIN_GATEWAY_PORT}
            max={MAX_GATEWAY_PORT}
            value={proxyPort}
            onChange={(e) => {
              const next = Number(e.target.value);
              setProxyPort(next);
              setProxyPortError(
                Number.isInteger(next) && next >= MIN_GATEWAY_PORT && next <= MAX_GATEWAY_PORT
                  ? null
                  : t("settingsPortInvalidRange", { min: MIN_GATEWAY_PORT, max: MAX_GATEWAY_PORT }),
              );
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") void handleRestartProxy();
            }}
            className="w-24 px-3 py-1.5 rounded-xl border text-xs text-center font-mono font-bold"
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
            className="px-3.5 py-1.5 rounded-xl bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] text-xs font-bold cursor-pointer disabled:opacity-50 flex items-center gap-1"
          >
            {isRestartingProxy && <RefreshCw size={12} className="animate-spin" />}
            <span>{isRestartingProxy ? t("settingsPortApplying") : t("settingsPortApply")}</span>
          </button>
        </div>
      </SettingRow>
    </SettingsCard>
  );
}

interface NetworkSettingsTabProps {
  config: AppConfig | null;
  onUpdateConfig: (patch: Partial<AppConfig> & Record<string, unknown>) => void;
  gateway: ReturnType<typeof useGatewayPort>;
  outbound: ReturnType<typeof useOutboundProxySettings>;
}

export function NetworkSettingsTab({ config, onUpdateConfig, gateway, outbound }: NetworkSettingsTabProps) {
  const { s } = useTranslation();
  const { outboundInspection, outboundTestResult } = outbound;
  const hostLaunchProxyEnvEnabled = config?.host_launch_proxy_env_enabled !== false;

  return (
    <div className="flex w-full flex-col gap-4">
      {/* 网络体检：分层探测后给出唯一结论，放在代理配置之前 */}
      <NetworkDiagnosisCard />

      {/* 本地代理端口配置卡片 */}
      <GatewayPortSetting {...gateway} />

      {/* 出站代理设置卡片 (真实探测与网络配置) */}
      <OutboundProxySettingsCard
        title={s.settingsOutboundCardTitle || "出站网络代理"}
        icon={<Network size={18} />}
        savedConfig={outbound.savedOutboundConfig}
        inspection={outboundInspection}
        environmentProxyLabel={
          outboundInspection?.environment_proxy
            ? `${outboundInspection.environment_proxy.host}:${outboundInspection.environment_proxy.port}`
            : undefined
        }
        isTesting={outbound.isTestingOutbound}
        testResult={outboundTestResult}
        onSave={outbound.handleSaveOutboundProxy}
        onTest={outbound.handleTestOutboundProxy}
        onClearTestResult={() => outbound.setOutboundTestResult(null)}
        footer={
          <HostLaunchProxyFooter
            enabled={hostLaunchProxyEnvEnabled}
            outboundTestResult={outboundTestResult}
            onToggle={(checked) => onUpdateConfig({ host_launch_proxy_env_enabled: checked })}
          />
        }
      />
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
    if (!outboundTestResult) {
      setResult(null);
      setError(null);
      return;
    }
    if (enabled) {
      void runVerify();
    }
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
