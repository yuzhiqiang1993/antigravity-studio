import React, { useState, useEffect, useRef, useCallback } from 'react';
import { Pencil, Sparkles, RefreshCw, RotateCcw, AlertTriangle, Folder, X, Check, ChevronDown } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioTextField } from '../../Accounts/StudioForm';
import { StudioDropdownMenu } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { SessionSummary } from '../types';
import { cleanDisplayTitle, workspaceFileName } from '../filterAndSorter';

interface RenameDialogProps {
  session: SessionSummary;
  onDismiss: () => void;
  onConfirm: (newTitle: string) => Promise<void>;
}

/**
 * 1. 会话重命名与 AI 智能生成一体化对话框
 * （1:1 对齐 CMP `session/components/SessionRenameDialog.kt`，固定最大宽度 580px）。
 */
export const RenameDialog: React.FC<RenameDialogProps> = ({
  session,
  onDismiss,
  onConfirm,
}) => {
  const { t } = useTranslation();
  const [title, setTitle] = useState(session.title);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isAiGenerating, setIsAiGenerating] = useState(false);
  const [aiSuggestions, setAiSuggestions] = useState<string[]>([]);
  const [aiError, setAiError] = useState<string | null>(null);
  const [modelOptions, setModelOptions] = useState<Array<{ id: string; display_name: string; group_name?: string }>>([]);
  const [activeModel, setActiveModel] = useState('');
  const [showModelMenu, setShowModelMenu] = useState(false);

  const inFlightRef = useRef(false);
  const reqIdRef = useRef(0);

  // 触发 AI 标题提炼；重新提炼时把当前候选作为已拒绝项，避免返回同一批
  const triggerAiSuggest = useCallback(
    async (previous: string[] = [], force = false) => {
      if (inFlightRef.current && !force) {
        return;
      }
      inFlightRef.current = true;
      const currentReqId = ++reqIdRef.current;
      setIsAiGenerating(true);
      setAiError(null);
      try {
        const suggestions = await StudioApi.generateSessionTitles(session.id, previous);
        if (reqIdRef.current !== currentReqId) {
          return; // 已被后续请求取代或组件已卸载，抛弃旧结果
        }
        if (suggestions && suggestions.length > 0) {
          setAiSuggestions(suggestions);
        } else {
          setAiError(t('sessionsAiNoSuggestions' as never) || '未生成有效标题建议');
        }
      } catch (err: any) {
        if (reqIdRef.current === currentReqId) {
          setAiError(err?.message || String(err));
        }
      } finally {
        if (reqIdRef.current === currentReqId) {
          inFlightRef.current = false;
          setIsAiGenerating(false);
        }
      }
    },
    [session.id, t]
  );

  // 载入可选的标题模型与当前配置（对齐 CMP 的模型选择器）
  useEffect(() => {
    StudioApi.getAiTitleModelOptions().then((options) => {
      setModelOptions(options);
    });
    StudioApi.getConfig()
      .then((cfg: any) => {
        const current = String(cfg?.ai_title_model || '').trim();
        if (current) setActiveModel(current);
      })
      .catch(() => {});
  }, []);

  // 弹窗打开时自动触发一次 AI 标题建议（带清理取消守卫，防止 StrictMode 双挂载或快速切会话导致的重复生成）
  useEffect(() => {
    triggerAiSuggest([], true);
    return () => {
      reqIdRef.current++;
      inFlightRef.current = false;
    };
  }, [triggerAiSuggest]);

  const activeModelLabel =
    modelOptions.find((option) => option.id === activeModel)?.display_name || activeModel || 'Gemini 3.8 Flash (High)';

  // 与设置页同一份数据：按 group_name 分组，组内保持接口返回顺序
  const modelGroups = (() => {
    const groups = new Map<string, Array<{ id: string; display_name: string }>>();
    for (const option of modelOptions) {
      const groupName = option.group_name || 'Gemini';
      const bucket = groups.get(groupName);
      if (bucket) bucket.push(option);
      else groups.set(groupName, [option]);
    }
    return Array.from(groups.entries());
  })();

  const handleSelectModel = (modelId: string) => {
    setActiveModel(modelId);
    setShowModelMenu(false);
    StudioApi.updateAiTitleModel(modelId).catch(() => {
      /* 失败时保留当前展示，下一次打开会重新读配置 */
    });
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    const trimmed = title.trim();
    if (!trimmed || isSubmitting) return;

    setIsSubmitting(true);
    try {
      await onConfirm(trimmed);
      onDismiss();
    } finally {
      setIsSubmitting(false);
    }
  };

  const isChanged = title.trim() !== session.title.trim();

  return (
    <StudioDialogScaffold
      title={t('sessionsRenameDialogTitle' as never) || '重命名会话'}
      subtitle={t('sessionsRenameDialogSubtitle' as never) || '手动修改标题或选用 Gemini AI 智能提炼生成的标题建议'}
      icon={<Pencil size={20} />}
      maxWidth={580}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <div>
            {isChanged && (
              <button
                type="button"
                onClick={() => setTitle(session.title)}
                className="flex items-center gap-1 rounded px-2 py-1 text-xs text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--md-sys-color-on-surface)]"
              >
                <RotateCcw size={12} />
                <span>{t('sessionsRenameRestoreOriginal' as never) || '恢复原标题'}</span>
              </button>
            )}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onDismiss}
              className="rounded-lg border border-[var(--md-sys-color-outline-variant)] px-4 py-2 text-xs font-semibold text-[var(--md-sys-color-on-surface)] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              {t('commonCancel' as never) || '取消'}
            </button>
            <StudioButton
              onClick={handleSubmit}
              disabled={!title.trim() || isSubmitting}
            >
              {isSubmitting ? (
                <div className="flex items-center gap-1.5">
                  <RefreshCw size={14} className="animate-spin" />
                  <span>{t('commonSaving' as never) || '保存中...'}</span>
                </div>
              ) : (
                <span>{t('sessionsRenameConfirm' as never) || '确认修改'}</span>
              )}
            </StudioButton>
          </div>
        </div>
      }
    >
      <form onSubmit={handleSubmit} className="flex flex-col gap-4 py-2">
        {/* 会话上下文与工程徽章提示（1:1 对齐 CMP 精致紧凑微卡片） */}
        <div className="flex items-center gap-2.5 rounded-xl border px-3 py-2 border-[var(--md-sys-color-outline-variant,#CBD5E1)]/40 bg-[var(--md-sys-color-surface-container-high,#F8FAFC)] dark:bg-[var(--md-sys-color-surface-container-high,#1E293B)]">
          <div className="flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold bg-[var(--md-sys-color-primary,#0284C7)]/10 text-[var(--studio-text-accent)] border border-[var(--md-sys-color-primary,#0284C7)]/20">
            <Folder size={12} />
            <span className="max-w-[140px] truncate">
              {session.workspaceName || workspaceFileName(session.workspacePath) || t('sessionsGeneralWorkspace' as never) || '通用工程'}
            </span>
          </div>
          <span className="truncate text-xs text-[var(--studio-text-muted,#64748B)]">
            {t('sessionsRenameOriginalLabel' as never, { original: cleanDisplayTitle(session.title, session.id) }) ||
              `原标题: ${cleanDisplayTitle(session.title, session.id)}`}
          </span>
        </div>

        {/* 输入框 */}
        <div className="flex flex-col gap-1.5">
          <label className="text-xs font-semibold text-[var(--md-sys-color-on-surface,#0F172A)]">
            {t('sessionsRenameInputLabel' as never) || '会话标题'}
          </label>
          <StudioTextField
            value={title}
            onValueChange={setTitle}
            placeholder={t('sessionsRenameInputPlaceholder' as never) || '输入会话标题…'}
            height={40}
            fontSize={14}
            autoFocus
            trailingIcon={
              title ? (
                <button
                  type="button"
                  onClick={() => setTitle('')}
                  className="rounded p-0.5 text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--studio-text-primary,#0F172A)]"
                  aria-label={t('commonClear' as never) || '清空'}
                >
                  <X size={14} />
                </button>
              ) : undefined
            }
          />
        </div>

        {/* AI 智能提炼区域 */}
        <div
          className={`flex flex-col gap-2.5 rounded-2xl border p-4 transition-colors ${
            aiSuggestions.length > 0
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,transparent)]'
              : 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)]'
          } bg-[color-mix(in_srgb,var(--md-sys-color-primary)_4%,transparent)]`}
        >
          {/* 顶部提示行（对齐 CMP：只提示，不放操作按钮） */}
          <div className="flex items-center gap-1.5 text-xs text-[var(--md-sys-color-on-surface,#0F172A)]">
            <Sparkles size={14} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
            <span>
              {isAiGenerating
                ? '正在让 AI 提炼候选标题…'
                : `让 AI 提炼 4 个候选标题，点击即可填入微调`}
            </span>
          </div>

          {/* 候选标题药丸列表 */}
          {isAiGenerating && (
            <div className="flex flex-col gap-2 py-1">
              <div className="h-7 w-3/4 animate-pulse rounded-lg bg-[var(--md-sys-color-surface-container-highest)]" />
              <div className="h-7 w-1/2 animate-pulse rounded-lg bg-[var(--md-sys-color-surface-container-highest)]" />
            </div>
          )}

          {!isAiGenerating && aiError && (
            <div className="flex items-center gap-1.5 rounded-lg border border-[var(--studio-status-warning)] bg-[color-mix(in_srgb,var(--studio-status-warning)_10%,transparent)] p-2 text-xs text-[var(--studio-status-warning)]">
              <AlertTriangle size={14} className="shrink-0" />
              <span>{aiError}</span>
            </div>
          )}

          {!isAiGenerating && aiSuggestions.length > 0 && (
            <div className="flex flex-col gap-2">
              <span className="text-[11px] text-[var(--studio-text-muted,#64748B)]">
                共 {aiSuggestions.length} 个候选，点选后可直接确认
              </span>
              {aiSuggestions.map((suggestion, idx) => {
                const isPicked = title.trim() === suggestion.trim();
                return (
                  <button
                    key={idx}
                    type="button"
                    onClick={() => setTitle(suggestion)}
                    className={`flex w-full items-center gap-2 rounded-lg border px-3 py-2 text-left text-xs transition-colors ${
                      isPicked
                        ? 'border-[var(--md-sys-color-primary,#0284C7)] bg-[var(--md-sys-color-primary-container,#E0F2FE)] font-semibold text-[var(--md-sys-color-on-primary-container,#0369A1)]'
                        : 'border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-[var(--md-sys-color-surface,#FFFFFF)] text-[var(--md-sys-color-on-surface,#0F172A)] hover:border-[var(--md-sys-color-primary,#0284C7)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_8%,transparent)]'
                    }`}
                  >
                    <span className="min-w-0 flex-1">{suggestion}</span>
                    {isPicked && <Check size={15} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />}
                  </button>
                );
              })}
            </div>
          )}

          {/* 模型选择 + 重新提炼（对齐 CMP：选模型只存配置，重新提炼由按钮触发） */}
          <div className="flex items-center gap-2 pt-0.5">
            <div className="relative">
              <button
                type="button"
                onClick={() => setShowModelMenu((open) => !open)}
                disabled={isAiGenerating || modelOptions.length === 0}
                title={modelOptions.length === 0 ? '模型目录尚未加载' : activeModelLabel}
                className="flex h-8 items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-[var(--md-sys-color-surface,#FFFFFF)] px-2.5 text-xs font-medium text-[var(--md-sys-color-on-surface,#0F172A)] transition-colors hover:border-[var(--md-sys-color-primary,#0284C7)] disabled:opacity-50"
              >
                <span className="max-w-[190px] truncate">{activeModelLabel}</span>
                <ChevronDown size={12} className="opacity-70" />
              </button>

              <StudioDropdownMenu
                open={showModelMenu}
                onClose={() => setShowModelMenu(false)}
                align="left"
                minWidth={220}
                maxHeight={280}
              >
                {modelOptions.length === 0 && (
                  <div className="px-3 py-2 text-xs text-[var(--studio-text-muted,#64748B)]">
                    模型目录尚未加载
                  </div>
                )}
                {modelGroups.map(([groupName, options], groupIndex) => (
                  <div key={groupName}>
                    {groupIndex > 0 && <div className="my-1 h-px w-full bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60" />}
                    <div className="px-3 py-1 text-[10px] font-bold uppercase tracking-wider text-[var(--studio-text-muted,#64748B)]">
                      {groupName}
                    </div>
                    {options.map((option) => {
                      const isSelected = option.id === activeModel;
                      return (
                        <button
                          key={option.id}
                          type="button"
                          onClick={() => handleSelectModel(option.id)}
                          className={`flex w-full items-center justify-between px-3 py-2 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10 ${
                            isSelected ? 'font-semibold text-[var(--studio-text-accent)]' : 'text-[var(--studio-text-primary,#0F172A)]'
                          }`}
                        >
                          <span className="truncate">{option.display_name}</span>
                          {isSelected && <Check size={14} className="shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />}
                        </button>
                      );
                    })}
                  </div>
                ))}
              </StudioDropdownMenu>
            </div>

            <button
              type="button"
              onClick={() => triggerAiSuggest(aiSuggestions)}
              disabled={isAiGenerating}
              className="flex h-8 items-center gap-1.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_35%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-3 text-xs font-semibold text-[var(--studio-text-accent)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_18%,transparent)] disabled:opacity-50"
            >
              <RefreshCw size={12} className={isAiGenerating ? 'animate-spin' : undefined} />
              <span>{isAiGenerating ? '提炼中…' : aiSuggestions.length > 0 ? '换一批' : '生成标题'}</span>
            </button>
          </div>
        </div>
      </form>
    </StudioDialogScaffold>
  );
};
