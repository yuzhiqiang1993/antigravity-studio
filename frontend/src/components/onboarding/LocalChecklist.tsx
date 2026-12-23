import { Check, CircleAlert, RefreshCw } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { normalizeHostKey } from '../../domain/host/hostIdentity';
import { useTranslation, type I18nDictionary } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import { useOverviewStore } from '../../stores/useOverviewStore';
import type { HostDetailedStatus, HostKey } from '../../types';
import { StudioButton } from '../ui/StudioButton';
import type { GuideDestination, WelcomeState } from './useWelcomeGuide';

function clientIssues(host: HostDetailedStatus | undefined, s: I18nDictionary) {
  if (!host) return [s.welcomeSnapshotMissing];
  if (!host.is_installed) return [s.welcomeHostMissing];
  const issues: string[] = [];
  if (host.local_gemini_api_key_active) issues.push(s.welcomeLocalKey);
  if (host.external_endpoint) issues.push(s.welcomeExternalEndpoint);
  if (host.restart_required || host.runtime_route_state === 'restart_required') issues.push(s.welcomeRestart);
  else if (host.runtime_route_state === 'direct' || host.runtime_route_state === 'direct_passthrough' || host.passthrough_active || host.integration_state !== 'MANAGED' || host.configuration_state === 'NEEDS_UPDATE') {
    issues.push(s.welcomeConnect);
  } else if (!host.is_running) issues.push(s.welcomeLaunch);
  return issues;
}

export function LocalChecklist({ client, state, onNavigate }: { client: HostKey | null; state: WelcomeState; onNavigate: (tab: GuideDestination) => void }) {
  const { s } = useTranslation();
  const hosts = useOverviewStore((st) => st.hosts);
  const hostsError = useOverviewStore((st) => st.hostsError);
  const byok = useConfigStore(({ config }) => config && !!config.provider_model_bindings?.some((binding) =>
    binding.enabled && config.providers?.some((provider) => provider.enabled && provider.id === binding.provider_config_id),
  ));
  const host = client && !hostsError ? hosts.find((h) => normalizeHostKey(h.type) === client) : undefined;
  const { busy, check, gateway, credential } = state;
  const unknown = busy ? s.hostStatusChecking : s.welcomeCheckFailed;
  const issues = client ? clientIssues(host, s) : [s.welcomePickClient];
  const items = [
    { label: s.welcomeClient, ok: !issues.length, text: issues.join(' ') || s.welcomeClientManaged },
    { label: s.welcomeGateway, ok: gateway, text: gateway == null ? unknown : gateway ? s.welcomeRunning : s.welcomeGatewayOff },
    { label: s.welcomeModels, ok: credential || byok,
      text: credential ? s.welcomeCredential : byok ? s.welcomeByok : credential == null || byok == null ? unknown : s.welcomeSignIn },
  ];
  return (
    <>
      <ul aria-live="polite" className="space-y-3 text-[13px]">
        {items.map(({ label, ok, text }) => (
          <li className="flex items-start gap-2" key={label}>
            {ok ? <Check aria-hidden size={15} className="mt-0.5 shrink-0 text-[var(--studio-text-accent)]" />
              : <CircleAlert aria-hidden size={15} className="mt-0.5 shrink-0 text-[var(--md-sys-color-on-surface-variant)]" />}
            <div>
              <div className="font-medium">{label}</div>
              <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{text}</p>
            </div>
          </li>
        ))}
      </ul>
      <div className="mt-auto flex flex-wrap gap-1">
        {issues.length > 0 && <StudioButton variant="text" size="xs" onClick={() => onNavigate('overview')}>{s.navOverview}</StudioButton>}
        {gateway === false && <StudioButton variant="text" size="xs" onClick={() => onNavigate('network')}>{s.settingsNetwork}</StudioButton>}
        {!credential && !byok && <>
          <StudioButton variant="text" size="xs" onClick={() => onNavigate('accounts')}>{s.navAccounts}</StudioButton>
          <StudioButton variant="text" size="xs" onClick={() => onNavigate('models')}>{s.navModels}</StudioButton>
        </>}
        {items.every((item) => item.ok) && <StudioButton variant="text" size="xs" onClick={() => onNavigate('activity')}>{s.navActivity}</StudioButton>}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <p className="flex-1 basis-40 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {items.every((item) => item.ok) ? s.welcomeVerifyRequest : s.welcomeSnapshotHint}
        </p>
        <StudioButton size="sm" variant="tonal" icon={<RefreshCw size={13} />} disabled={!isMyGo() || !!busy}
          loading={busy === 'check'} onClick={() => void check()}>{s.welcomeRecheck}</StudioButton>
      </div>
    </>
  );
}
