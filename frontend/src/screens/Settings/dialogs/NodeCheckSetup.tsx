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
  selected: string[];
  setExcluded: React.Dispatch<React.SetStateAction<string[]>>;
  kernel: string;
  setKernel: (value: string) => void;
  ports: string;
  setPorts: (value: string) => void;
  perform: (action: () => Promise<void>) => Promise<void>;
}

export function NodeCheckSetup(props: NodeCheckSetupProps) {
  const { s } = useTranslation();
  const state = useNodeCheckStore();
  const { mode, setMode, selected, setExcluded, perform } = props;
  const hasProfiles = state.sources.profiles.length > 0;
  return (
    <div className="space-y-4">
      {hasProfiles && state.sources.direct_allowed && mode !== 'ports' &&
        <StudioSegmented<NodeCheckMode> value={mode} onChange={setMode} options={[{ value: 'profiles', label: s.nodeCheckProfiles }, { value: 'direct', label: s.nodeCheckDirect }]} />}
      {mode === 'direct' ? (
        <div className="rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] p-4">
          <h3 className="flex items-center gap-2 text-sm font-semibold"><Globe size={16} />{s.nodeCheckDirect}</h3>
          <p className="mt-2 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckDirectHelp}</p>
          {!state.sources.direct_allowed && <StudioInlineAlert variant="warning" className="mt-3">{s.nodeCheckDirectBlocked}</StudioInlineAlert>}
        </div>
      ) : mode === 'profiles' ? (
        <div>
          <div className="mb-2 flex items-center justify-between gap-2">
            <h3 className="text-xs font-semibold">{s.nodeCheckSource}</h3>
            <StudioButton size="xs" variant="text" disabled={state.loading} icon={<RefreshCw size={12} />} onClick={() => void perform(() => state.discover())}>{s.nodeCheckDiscover}</StudioButton>
          </div>
          <div className="max-h-44 space-y-1 overflow-y-auto rounded-xl border border-[var(--md-sys-color-outline-variant)] p-2">
            {state.sources.profiles.map((profile) => (
              <div key={profile.id} className="flex items-center justify-between gap-3 rounded-lg px-2 py-2 hover:bg-[var(--md-sys-color-surface-container)]">
                <StudioCheckbox checked={selected.includes(profile.id)} onChange={(checked) => setExcluded((current) => checked ? current.filter((id) => id !== profile.id) : [...current, profile.id])} label={<span className="break-words text-xs">{profile.label}</span>} />
                <span className="shrink-0 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">{profile.client}</span>
              </div>
            ))}
            {!hasProfiles && <p className="p-2 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{state.loading ? s.commonLoading : s.nodeCheckNoProfiles}</p>}
          </div>
          {hasProfiles && <p className="mt-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckAutomaticHelp}</p>}
          {!hasProfiles && !state.loading && !state.sources.direct_allowed && <StudioInlineAlert className="mt-3" variant="info">{s.nodeCheckDirectBlocked}</StudioInlineAlert>}
        </div>
      ) : <p className="text-xs font-semibold">{s.nodeCheckPorts}</p>}
      <details>
        <summary className="cursor-pointer text-xs font-semibold text-[var(--md-sys-color-primary)]">{s.nodeCheckAdvanced}</summary>
        <div className="mt-3 space-y-3">
          <div className="flex flex-wrap gap-2">
            <StudioButton size="xs" variant="tonal" disabled={state.loading} icon={<Plus size={12} />} onClick={() => void perform(async () => {
              const id = await state.pickProfile();
              if (id) { setExcluded((current) => current.filter((item) => item !== id)); setMode('profiles'); }
            })}>{s.nodeCheckAdd}</StudioButton>
            {mode !== 'ports' && <StudioButton size="xs" variant="outlined" onClick={() => setMode('ports')}>{s.nodeCheckPorts}</StudioButton>}
            {mode !== 'direct' && state.sources.direct_allowed && <StudioButton size="xs" variant="outlined" onClick={() => setMode('direct')}>{s.nodeCheckDirect}</StudioButton>}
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
              <StudioButton size="xs" variant="outlined" disabled={state.loading} onClick={() => void perform(async () => { const id = await state.pickKernel(); if (id) props.setKernel(id); })}>{s.nodeCheckPickKernel}</StudioButton>
            </div>
            <select id="node-check-kernel" value={props.kernel} onChange={(event) => props.setKernel(event.target.value)} className={inputClass}>
              <option value="">{s.nodeCheckAutomatic}</option>
              {state.sources.kernels.map((item) => <option key={item.id} value={item.id}>{item.path}</option>)}
            </select>
            <p className="mt-2 text-[11px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{s.nodeCheckKernelHelp}</p>
          </div>}
        </div>
      </details>
    </div>
  );
}
