import { useGatewayPort, MIN_GATEWAY_PORT, MAX_GATEWAY_PORT } from './useGatewayPort';
import type { useOutboundProxySettings } from './useOutboundProxySettings';
import { Network, RefreshCw } from "lucide-react";
import type { AppConfig } from "../../types";
import { useTranslation } from "../../i18n";
import {
  OutboundProxySettingsCard,
  readOutboundProxy,
} from "./components/OutboundProxySettingsCard";
import { NetworkDiagnosisCard } from "./components/NetworkDiagnosisCard";
import { SettingsCard, SettingRow } from "../../components/SettingRow";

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
  gateway: ReturnType<typeof useGatewayPort>;
  outbound: ReturnType<typeof useOutboundProxySettings>;
  localConfig: AppConfig | null;
}

export function NetworkSettingsTab({ gateway, outbound, localConfig }: NetworkSettingsTabProps) {
  const { s } = useTranslation();
  const { outboundInspection } = outbound;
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
        savedConfig={readOutboundProxy(localConfig)}
        inspection={outboundInspection}
        environmentProxyLabel={
          outboundInspection?.environment_proxy
            ? `${outboundInspection.environment_proxy.host}:${outboundInspection.environment_proxy.port}`
            : undefined
        }
        isTesting={outbound.isTestingOutbound}
        testResult={outbound.outboundTestResult}
        onSave={outbound.handleSaveOutboundProxy}
        onTest={outbound.handleTestOutboundProxy}
        onClearTestResult={() => outbound.setOutboundTestResult(null)}
      />
    </div>
  );
}
