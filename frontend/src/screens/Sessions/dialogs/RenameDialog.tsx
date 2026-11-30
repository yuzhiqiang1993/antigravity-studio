import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import {
  Pencil,
  Sparkles,
  RefreshCw,
  RotateCcw,
  AlertTriangle,
  Folder,
  X,
  Check,
} from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioTextField } from '../../../components/StudioTextField';
import { AuxiliaryModelSelector } from '../../../components/AuxiliaryModelSelector';
import { buildOptimizeModelChoices } from '../../../domain/host/cdpLogic';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { StudioApi } from '../../../ipc/bindings';
import type { TitleModelOption } from '../../../types/ipc';
import type { SessionSummary } from '../types';
import { cleanDisplayTitle, workspaceFileName } from '../filterAndSorter';

interface RenameDialogProps {
  session: SessionSummary;
  onDismiss: () => void;
  onConfirm: (newTitle: string) => Promise<void>;
}

/**
 * 1. 会话重命名与 AI 智能生成一体化对话框。
 */
export const RenameDialog: React.FC<RenameDialogProps> = ({
  session,
  onDismiss,
  onConfirm,
}) => {
  const { t } = useTranslation();
  const [title, setTitle] = useState(session.title);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const {
    aiSuggestions, isAiGenerating, aiError, activeModel, modelOptions,
    isSavingModel, handleSelectModel, triggerAiSuggest, activeModelMatched
  } = useTitleSuggestions(session);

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
        <RenameActions
          isChanged={isChanged}
          setTitle={setTitle}
          session={session}
          onDismiss={onDismiss}
          handleSubmit={handleSubmit}
          title={title}
          isSubmitting={isSubmitting}
        />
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
            {t('sessionsRenameOriginalLabel' as never, {
              original: cleanDisplayTitle(session.title, session.id, true, session.workspacePath),
            }) ||
              `原标题: ${cleanDisplayTitle(session.title, session.id, true, session.workspacePath)}`}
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
        <TitleSuggestionsPanel
          aiSuggestions={aiSuggestions}
          isAiGenerating={isAiGenerating}
          aiError={aiError}
          title={title}
          setTitle={setTitle}
          activeModel={activeModel}
          modelOptions={modelOptions}
          isSavingModel={isSavingModel}
          handleSelectModel={handleSelectModel}
          triggerAiSuggest={triggerAiSuggest}
          activeModelMatched={activeModelMatched}
        />
      </form>
    </StudioDialogScaffold>
  );
};

function useTitleSuggestions(session: SessionSummary) {
  const { t } = useTranslation();
  const tRef = useRef(t);
  tRef.current = t;

  const [isAiGenerating, setIsAiGenerating] = useState(true);
  const [aiSuggestions, setAiSuggestions] = useState<string[]>([]);
  const [aiError, setAiError] = useState<string | null>(null);
  const [modelOptions, setModelOptions] = useState<TitleModelOption[] | null>([]);
  const [activeModel, setActiveModel] = useState('');
  const [isSavingModel, setIsSavingModel] = useState(false);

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
          setAiError(tRef.current('sessionsAiNoSuggestions' as never) || '未生成有效标题建议');
        }
      } catch (err: unknown) {
        if (reqIdRef.current === currentReqId) {
          setAiError(readErrorMessage(err) || String(err));
        }
      } finally {
        if (reqIdRef.current === currentReqId) {
          inFlightRef.current = false;
          setIsAiGenerating(false);
        }
      }
    },
    [session.id]
  );

  // 载入与提示词优化一致的辅助模型目录与当前配置
  useEffect(() => {
    let active = true;
    StudioApi.getAiTitleModelOptions()
      .then((options) => {
        if (active) setModelOptions(Array.isArray(options) ? options : null);
      })
      .catch(() => {
        if (active) setModelOptions(null);
      });
    StudioApi.getConfig()
      .then((cfg) => {
        if (active) setActiveModel(String(cfg?.ai_title_model || '').trim());
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  // 弹窗打开或切换会话时立即开始 AI 标题提炼；配合 IPC 在途去重兼容 StrictMode 双挂载与弹窗重开
  useEffect(() => {
    setAiSuggestions([]);
    setAiError(null);
    void triggerAiSuggest([], true);
    return () => {
      reqIdRef.current++;
      inFlightRef.current = false;
    };
  }, [session.id, triggerAiSuggest]);

  const modelChoices = useMemo(() => buildOptimizeModelChoices(modelOptions ?? []), [modelOptions]);
  const activeModelMatched = modelChoices.some((choice) => choice.value === activeModel.trim());

  const handleSelectModel = (modelId: string) => {
    const previous = activeModel;
    setActiveModel(modelId);
    setIsSavingModel(true);
    StudioApi.updateAiTitleModel(modelId)
      .then(() => {
        setAiError(null);
      })
      .catch((err: unknown) => {
        setActiveModel(previous);
        setAiError(readErrorMessage(err) || String(err));
      })
      .finally(() => {
        setIsSavingModel(false);
      });
  };

  return {
    aiSuggestions, isAiGenerating, aiError, activeModel, modelOptions, isSavingModel,
    handleSelectModel, triggerAiSuggest, activeModelMatched
  };
}

interface TitleSuggestionsPanelProps {
  aiSuggestions: string[];
  isAiGenerating: boolean;
  aiError: string | null;
  title: string;
  setTitle: React.Dispatch<React.SetStateAction<string>>;
  activeModel: string;
  modelOptions: TitleModelOption[] | null;
  isSavingModel: boolean;
  handleSelectModel: (modelId: string) => void;
  triggerAiSuggest: (previous?: string[], force?: boolean) => Promise<void>;
  activeModelMatched: boolean;
}

function TitleSuggestionsPanel({
  aiSuggestions,
  isAiGenerating,
  aiError,
  title,
  setTitle,
  activeModel,
  modelOptions,
  isSavingModel,
  handleSelectModel,
  triggerAiSuggest,
  activeModelMatched,
}: TitleSuggestionsPanelProps) {
  const { t, s } = useTranslation();

  return (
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
          <div className="studio-skeleton-shimmer h-7 w-3/4 rounded-lg" />
          <div className="studio-skeleton-shimmer h-7 w-1/2 rounded-lg" />
        </div>
      )}

      {!isAiGenerating && aiError && (
        <div className="flex items-center gap-1.5 rounded-lg border p-2 text-xs studio-badge-warning">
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

      {/* 模型选择 + 重新提炼（与提示词优化完全复用同一模型选择器） */}
      <div className="flex flex-col gap-1.5 pt-0.5">
        <div className="flex items-center gap-2">
          <AuxiliaryModelSelector
            activeModel={activeModel}
            options={modelOptions}
            disabled={isAiGenerating || isSavingModel}
            widthClassName="w-[248px]"
            menuMinWidth={248}
            menuAlign="left"
            icon={<Sparkles size={12} className="shrink-0 text-[var(--md-sys-color-primary)]" />}
            ariaLabelPrefix={s.settingsAiTitleModel}
            showUnavailableNotice={false}
            onSelectModel={handleSelectModel}
          />

          <button
            type="button"
            onClick={() => triggerAiSuggest(aiSuggestions)}
            disabled={isAiGenerating || isSavingModel}
            className="flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_35%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-3 text-xs font-semibold text-[var(--studio-text-accent)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_18%,transparent)] disabled:opacity-50"
          >
            <RefreshCw size={12} className={isAiGenerating ? 'animate-spin' : undefined} />
            <span>{isAiGenerating ? '提炼中…' : aiSuggestions.length > 0 ? '换一批' : '生成标题'}</span>
          </button>
        </div>
        {modelOptions !== null && activeModel.trim() !== '' && !activeModelMatched && (
          <p className="break-all text-xs text-[var(--studio-badge-warning-fg)]" role="status">
            {t('composerHudOptimizeModelUnavailable', { model: activeModel.trim() })}
          </p>
        )}
      </div>
    </div>
  );
}

interface RenameActionsProps {
  isChanged: boolean;
  setTitle: React.Dispatch<React.SetStateAction<string>>;
  session: SessionSummary;
  onDismiss: () => void;
  handleSubmit: (e?: React.FormEvent) => Promise<void>;
  title: string;
  isSubmitting: boolean;
}

function RenameActions({
  isChanged,
  setTitle,
  session,
  onDismiss,
  handleSubmit,
  title,
  isSubmitting,
}: RenameActionsProps) {
  const { t } = useTranslation();

  return (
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
  );
}
