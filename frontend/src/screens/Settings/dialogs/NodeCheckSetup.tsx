import { Plus, RefreshCw, Globe } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';

const inputClass = 'w-full rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-3 text-xs outline-none focus:border-[var(--md-sys-color-primary)]';
export type NodeCheckMode = 'profiles' | 'direct' | 'ports';
interface NodeCheckSetupProps {
  mode: NodeCheckMode;
  setMode: (mode: NodeCheckMode) => void;
  excluded: ReadonlySet<string>;
  selectProfile: (id: string, checked: boolean) => void;
  kernel: string;
  setKernel: (value: string) => void;
  ports: string;
  setPorts: (value: string) => void;
  perform: (action: () => Promise<void>) => Promise<void>;
}

export function NodeCheckSetup(props: NodeCheckSetupProps) {
  const { s } = useTranslation();
  const sources = useNodeCheckStore((state) => state.sources);
  const loading = useNodeCheckStore((state) => state.loading);
  const { mode, setMode, excluded, selectProfile, perform } = props;
  const hasProfiles = sources.profiles.length > 0;
  return (
    <div className="space-y-4">
      {hasProfiles && sources.direct_allowed && mode !== 'ports' &&
        <StudioSegmented<NodeCheckMode> value={mode} onChange={setMode} options={[{ value: 'profiles', label: s.nodeCheckProfiles }, { value: 'direct', label: s.nodeCheckDirect }]} />}
      {mode === 'direct' ? (
        <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] p-4">
          <h3 className="flex items-center gap-2 text-sm font-semibold"><Globe size={16} />{s.nodeCheckDirect}</h3>
          <p className="mt-2 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckDirectHelp}</p>
          {!sources.direct_allowed && <StudioInlineAlert variant="warning" className="mt-3">{s.nodeCheckDirectBlocked}</StudioInlineAlert>}
        </div>
      ) : mode === 'profiles' ? (
        <div>
          <div className="mb-2 flex items-center justify-between gap-2">
            <h3 className="text-xs font-semibold">{s.nodeCheckSource}</h3>
            <StudioButton size="xs" variant="text" disabled={loading} icon={<RefreshCw size={12} />} onClick={() => void perform(() => useNodeCheckStore.getState().discover())}>{s.nodeCheckDiscover}</StudioButton>
          </div>
          <div className="max-h-44 space-y-1 overflow-y-auto rounded-xl border border-[var(--md-sys-color-outline-variant)] p-2">
            {sources.profiles.map((profile) => (
              <div key={profile.id} className="flex items-center justify-between gap-3 rounded-lg px-2 py-2 hover:bg-[var(--md-sys-color-surface-container)]">
                <StudioCheckbox checked={!excluded.has(profile.id)} onChange={(checked) => selectProfile(profile.id, checked)} label={<span className="break-words text-xs">{profile.label}</span>} />
                <span className="shrink-0 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">{profile.client}</span>
              </div>
            ))}
            {!hasProfiles && <p className="p-2 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{loading ? s.commonLoading : s.nodeCheckNoProfiles}</p>}
          </div>
          {hasProfiles && <p className="mt-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckAutomaticHelp}</p>}
          {!hasProfiles && !loading && !sources.direct_allowed && <StudioInlineAlert className="mt-3" variant="info">{s.nodeCheckDirectBlocked}</StudioInlineAlert>}
        </div>
      ) : <p className="text-xs font-semibold">{s.nodeCheckPorts}</p>}
      <details>
        <summary className="cursor-pointer text-xs font-semibold text-[var(--md-sys-color-primary)]">{s.nodeCheckAdvanced}</summary>
        <div className="mt-3 space-y-3">
          <div className="flex flex-wrap gap-2">
            <StudioButton size="xs" variant="tonal" disabled={loading} icon={<Plus size={12} />} onClick={() => void perform(async () => {
              const id = await useNodeCheckStore.getState().pickProfile();
              if (id) { selectProfile(id, true); setMode('profiles'); }
            })}>{s.nodeCheckAdd}</StudioButton>
            {mode !== 'ports' && <StudioButton size="xs" variant="outlined" onClick={() => setMode('ports')}>{s.nodeCheckPorts}</StudioButton>}
            {mode !== 'direct' && sources.direct_allowed && <StudioButton size="xs" variant="outlined" onClick={() => setMode('direct')}>{s.nodeCheckDirect}</StudioButton>}
            {mode !== 'profiles' && hasProfiles && <StudioButton size="xs" variant="outlined" onClick={() => setMode('profiles')}>{s.nodeCheckProfiles}</StudioButton>}
          </div>
          {mode === 'ports' && <label className="block space-y-2 text-xs font-semibold">
            <span>{s.nodeCheckPorts}</span>
            <textarea className={`${inputClass} min-h-32 resize-y font-mono font-normal`} value={props.ports} onChange={(event) => props.setPorts(event.target.value)} placeholder={'http://127.0.0.1:7891\nsocks5://127.0.0.1:7892\n7893'} spellCheck={false} />
            <span className="block text-[11px] font-normal text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckPortsHelp}</span>
          </label>}
          {mode === 'profiles' && <div>
            <div className="mb-2 flex items-center justify-between gap-3">
              <label htmlFor="node-check-kernel" className="text-xs font-semibold">{s.nodeCheckKernel}</label>
              <StudioButton size="xs" variant="outlined" disabled={loading} onClick={() => void perform(async () => { const id = await useNodeCheckStore.getState().pickKernel(); if (id) props.setKernel(id); })}>{s.nodeCheckPickKernel}</StudioButton>
            </div>
            <select id="node-check-kernel" value={props.kernel} onChange={(event) => props.setKernel(event.target.value)} className={inputClass}>
              <option value="">{s.nodeCheckAutomatic}</option>
              {sources.kernels.map((item) => <option key={item.id} value={item.id}>{item.path}</option>)}
            </select>
            <p className="mt-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckKernelHelp}</p>
          </div>}
        </div>
      </details>
    </div>
  );
}
