import React, { useState } from 'react';
import { Bot, ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import type { SubagentModelCandidate } from '../lib/subagentModelUtils';

interface SubagentModelDropdownProps {
  selectedModelId: string | null | undefined;
  candidates: SubagentModelCandidate[];
  groupedCandidates: [string, SubagentModelCandidate[]][];
  onSelect: (modelId: string) => void;
  placeholder?: string;
  compact?: boolean;
  disabled?: boolean;
  isInvalid?: boolean;
  className?: string;
}

/** 分组子代理模型选择器（全局固定与分角色覆盖规则共用）。 */
export const SubagentModelDropdown: React.FC<SubagentModelDropdownProps> = ({
  selectedModelId,
  candidates,
  groupedCandidates,
  onSelect,
  placeholder,
  compact = false,
  disabled = false,
  isInvalid = false,
  className,
}) => {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);
  const trimmedId = selectedModelId?.trim() ?? '';
  const activeCandidate = candidates.find((c) => c.id === trimmedId);

  const label = activeCandidate
    ? `[${activeCandidate.sourceName}] ${activeCandidate.displayName}`
    : trimmedId
      ? trimmedId
      : (placeholder ?? s.commonNotSet);

  return (
    <div className={`relative ${compact ? 'w-[216px] max-w-full' : 'w-[260px] max-w-full'} ${className ?? ''}`}>
      <button
        type="button"
        disabled={disabled}
        onClick={() => !disabled && setOpen((prev) => !prev)}
        className={`flex w-full items-center justify-between gap-2 rounded-lg border px-2.5 transition-colors ${
          compact ? 'h-7' : 'h-8'
        } ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer'}`}
        style={{
          borderColor: isInvalid
            ? 'var(--md-sys-color-error)'
            : open
              ? 'var(--md-sys-color-primary)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
          backgroundColor: open
            ? 'var(--md-sys-color-surface-container-high)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
        }}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <Bot
            size={12}
            className="shrink-0"
            style={{ color: isInvalid ? 'var(--md-sys-color-error)' : 'var(--md-sys-color-primary)' }}
          />
          <span className="truncate font-mono text-[11px] text-[var(--md-sys-color-on-surface)]">
            {label}
          </span>
        </span>
        <ChevronDown
          size={13}
          className={`shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform ${
            open ? 'rotate-180' : ''
          }`}
        />
      </button>

      <StudioDropdownMenu
        open={open}
        onClose={() => setOpen(false)}
        align="right"
        minWidth={compact ? 240 : 280}
        maxHeight={300}
      >
        {candidates.length === 0 ? (
          <div className="px-3 py-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsSubagentCandidateEmpty}
          </div>
        ) : (
          groupedCandidates.map(([sourceName, items], groupIndex) => (
            <div key={sourceName}>
              {groupIndex > 0 && <StudioMenuDivider />}
              <StudioMenuSectionLabel text={sourceName} />
              {items.map((candidate) => (
                <StudioDropdownMenuItem
                  key={candidate.id}
                  text={candidate.displayName}
                  isSelected={candidate.id === trimmedId}
                  showCheckSlot
                  onClick={() => {
                    onSelect(candidate.id);
                    setOpen(false);
                  }}
                />
              ))}
            </div>
          ))
        )}
      </StudioDropdownMenu>
    </div>
  );
};
