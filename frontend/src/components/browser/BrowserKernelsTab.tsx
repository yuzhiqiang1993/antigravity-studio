import React, { useState } from 'react';
import { FolderOpen, Plus, Trash2 } from 'lucide-react';
import type { DetectedBrowser } from '../../types/ipc';
import type { BrowserEngine } from '../../domain/browser/targetDisplay';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import { BrowserBrandIcon } from './BrowserBrandIcon';

interface BrowserKernelsTabProps {
  browsers: DetectedBrowser[];
  submitting: boolean;
  onAddCustom: (payload: {
    name: string;
    engine: BrowserEngine;
    executable_path: string;
    extra_args: string;
  }) => Promise<boolean>;
  onRemoveCustom: (browserId: string) => void;
}

function KernelListRow({
  browser,
  onRemove,
}: {
  browser: DetectedBrowser;
  onRemove?: () => void;
}) {
  const { s, t } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, var(--md-sys-color-surface))' }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <BrowserBrandIcon browserId={browser.id} engine={browser.engine} size={15} withBadge />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">{browser.name}</span>
            {!browser.is_custom && (
              <span className="rounded bg-black/5 px-1.5 py-0.5 text-[10px] text-[var(--studio-text-muted)] dark:bg-white/8">
                {browser.supports_profiles
                  ? t('browserKernelProfileCount', { count: browser.profile_count })
                  : s.browserKernelNoProfileSupport}
              </span>
            )}
            {browser.is_custom && !browser.available && (
              <span
                className="rounded px-1.5 py-0.5 text-[10px] font-semibold"
                style={{ backgroundColor: 'color-mix(in srgb, var(--studio-status-warning) 16%, transparent)', color: 'var(--studio-status-warning)' }}
              >
                {s.browserUnavailableBadge}
              </span>
            )}
          </div>
          <div className="mt-0.5 truncate font-mono text-[10.5px] text-[var(--studio-text-muted)]" title={browser.executable_path}>
            {browser.executable_path}
            {browser.extra_args ? `  ${browser.extra_args}` : ''}
          </div>
        </div>
      </div>
      {onRemove && (
        <StudioButton type="button" size="xs" variant="destructive-outline" icon={<Trash2 size={12} />} onClick={onRemove}>
          {s.browserKernelRemoveBtn}
        </StudioButton>
      )}
    </div>
  );
}

function AddCustomBrowserForm({
  submitting,
  onAddCustom,
}: {
  submitting: boolean;
  onAddCustom: BrowserKernelsTabProps['onAddCustom'];
}) {
  const { s } = useTranslation();
  const [name, setName] = useState('');
  const [exePath, setExePath] = useState('');
  const [engine, setEngine] = useState<BrowserEngine>('chromium');
  const [extraArgs, setExtraArgs] = useState('');

  const handlePickExecutable = async () => {
    try {
      const picked = await StudioApi.pickBrowserExecutable(s.browserKernelPickFile);
      if (picked) {
        setExePath(picked);
        if (!name.trim()) {
          const cleaned = (picked.split(/[\\/]/).pop() ?? '').replace(/\.(app|exe)$/i, '');
          if (cleaned) setName(cleaned);
        }
      }
    } catch {
      // 用户取消选择
    }
  };

  const handleAdd = async () => {
    if (!name.trim() || !exePath.trim() || submitting) return;
    const ok = await onAddCustom({
      name: name.trim(),
      engine,
      executable_path: exePath.trim(),
      extra_args: extraArgs.trim(),
    });
    if (ok) {
      setName('');
      setExePath('');
      setExtraArgs('');
    }
  };

  return (
    <section
      className="flex flex-col gap-3 rounded-2xl border p-4"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <div className="text-[12.5px] font-semibold text-[var(--studio-text-primary)]">{s.browserKernelAddTitle}</div>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <StudioTextField value={name} onValueChange={setName} placeholder={s.browserKernelNamePlaceholder} height={34} fontSize={12} />
        <div className="flex items-center gap-1.5">
          <StudioTextField value={exePath} onValueChange={setExePath} placeholder={s.browserKernelPathPlaceholder} height={34} fontSize={12} className="flex-1" />
          <StudioButton type="button" size="sm" variant="outlined" icon={<FolderOpen size={13} />} onClick={() => void handlePickExecutable()}>
            {s.browserKernelPickFile}
          </StudioButton>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2.5">
        <StudioSegmented<BrowserEngine>
          value={engine}
          onChange={setEngine}
          size="sm"
          height={30}
          options={[
            { value: 'chromium', label: s.browserKernelEngineChromium },
            { value: 'gecko', label: s.browserKernelEngineGecko },
            { value: 'generic', label: s.browserKernelEngineGeneric },
          ]}
        />
        <StudioTextField value={extraArgs} onValueChange={setExtraArgs} placeholder={s.browserKernelExtraArgsPlaceholder} height={32} fontSize={11.5} className="min-w-[220px] flex-1" />
        <StudioButton type="button" size="sm" variant="primary" loading={submitting} disabled={!name.trim() || !exePath.trim()} icon={<Plus size={13} />} onClick={() => void handleAdd()}>
          {s.browserKernelAddBtn}
        </StudioButton>
      </div>
    </section>
  );
}

export const BrowserKernelsTab: React.FC<BrowserKernelsTabProps> = ({
  browsers,
  submitting,
  onAddCustom,
  onRemoveCustom,
}) => {
  const { s } = useTranslation();
  const detected = browsers.filter((b) => !b.is_custom);
  const custom = browsers.filter((b) => b.is_custom);

  return (
    <div className="flex flex-col gap-4">
      <section className="flex flex-col gap-1.5">
        <div className="px-1 text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">
          {s.browserKernelSectionDetected} ({detected.length})
        </div>
        <div className="flex flex-col gap-1.5">
          {detected.map((b) => <KernelListRow key={b.id} browser={b} />)}
        </div>
      </section>

      {custom.length > 0 && (
        <section className="flex flex-col gap-1.5">
          <div className="px-1 text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">
            {s.browserKernelSectionCustom} ({custom.length})
          </div>
          <div className="flex flex-col gap-1.5">
            {custom.map((b) => <KernelListRow key={b.id} browser={b} onRemove={() => onRemoveCustom(b.id)} />)}
          </div>
        </section>
      )}

      <AddCustomBrowserForm submitting={submitting} onAddCustom={onAddCustom} />
    </div>
  );
};
