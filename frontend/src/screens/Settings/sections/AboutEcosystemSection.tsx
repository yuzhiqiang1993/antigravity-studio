import React from 'react';
import {
  ArrowUpRight,
  BookOpen,
  Code2,
  FolderCog,
  GitBranch,
  History,
  MessageSquareWarning,
  Palette,
  Scale,
  Sparkles,
  Star,
} from 'lucide-react';
import {
  CREATOR_GITHUB_HANDLE,
  CREATOR_GITHUB_URL,
  DEFAULT_LICENSE_URL,
  THEMES_REPO_URL,
  THEMES_SUBMIT_URL,
  projectGuideURL,
} from '../../../domain/update/projectLinks';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../stores/useThemeWorkbenchStore';
import { SettingsPanel } from '../../../components/ui/SettingRow';
import { StudioBrandMark } from '../../../components/ui/StudioBrandMark';

interface AboutEcosystemSectionProps {
  repoURL: string;
  releasesURL: string;
  issuesURL: string;
  dataDir: string;
}

interface RepoShowcaseCardProps {
  icon: React.ReactNode;
  title: string;
  repoSlug: string;
  description: string;
  repoURL: string;
  secondaryActions: { label: string; icon: React.ReactNode; onClick: () => void }[];
}

const RepoShowcaseCard: React.FC<RepoShowcaseCardProps> = ({
  icon,
  title,
  repoSlug,
  description,
  repoURL,
  secondaryActions,
}) => {
  const { s } = useTranslation();

  return (
    <div
      className="flex h-full min-w-0 flex-col justify-between gap-4 rounded-xl border p-4 transition-[border-color,background-color] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_42%,transparent)]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, var(--md-sys-color-surface))',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 items-center gap-3">
            <span
              className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border"
              style={{
                backgroundColor: 'var(--md-sys-color-surface)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
                color: 'var(--md-sys-color-primary)',
              }}
            >
              {icon}
            </span>
            <div className="min-w-0">
              <div className="truncate text-[14px] font-semibold leading-tight text-[var(--studio-text-primary)]">
                {title}
              </div>
              <button
                type="button"
                onClick={() => void StudioApi.openExternalURL(repoURL)}
                className="mt-0.5 inline-flex max-w-full cursor-pointer items-center gap-1 font-mono text-[12px] text-[var(--studio-text-accent)] hover:underline"
              >
                <span className="truncate">{repoSlug}</span>
                <ArrowUpRight size={12} className="shrink-0 opacity-75" />
              </button>
            </div>
          </div>

          <button
            type="button"
            onClick={() => void StudioApi.openExternalURL(repoURL)}
            className="studio-badge-active inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border px-3 text-[12px] font-semibold transition-[background-color,border-color,transform] duration-150 hover:bg-[var(--studio-badge-active-hover-bg)] active:scale-[0.98]"
          >
            <Star size={13} className="fill-current" />
            <span>{s.aboutStarAction}</span>
          </button>
        </div>

        <p className="text-[12px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {description}
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-2 pt-1">
        {secondaryActions.map((action) => (
          <button
            key={action.label}
            type="button"
            onClick={action.onClick}
            className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 text-[12px] font-medium transition-[border-color,color,background-color] duration-150 hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              color: 'var(--studio-text-primary)',
            }}
          >
            {action.icon}
            <span>{action.label}</span>
          </button>
        ))}
      </div>
    </div>
  );
};

interface QuickLinkCardProps {
  icon: React.ReactNode;
  title: string;
  subtitle: string;
  onClick: () => void;
  disabled?: boolean;
}

const QuickLinkCard: React.FC<QuickLinkCardProps> = ({
  icon,
  title,
  subtitle,
  onClick,
  disabled = false,
}) => (
  <button
    type="button"
    onClick={onClick}
    disabled={disabled}
    className={[
      'group flex h-full w-full cursor-pointer items-center gap-3 rounded-xl border px-3.5 py-3 text-left',
      'transition-[background-color,border-color,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
      'hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_42%,transparent)]',
      'active:scale-[0.995] disabled:cursor-not-allowed disabled:opacity-50',
    ].join(' ')}
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 38%, var(--md-sys-color-surface))',
      borderColor: 'transparent',
    }}
  >
    <span
      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg transition-[background-color] duration-200 group-hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]"
      style={{
        backgroundColor: 'var(--md-sys-color-surface)',
        color: 'var(--md-sys-color-primary)',
      }}
    >
      {icon}
    </span>
    <span className="min-w-0 flex-1">
      <span className="block truncate text-[13px] font-semibold leading-snug text-[var(--studio-text-primary)]">
        {title}
      </span>
      <span className="mt-0.5 block truncate text-[12px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
        {subtitle}
      </span>
    </span>
    <ArrowUpRight
      size={14}
      className="shrink-0 text-[var(--md-sys-color-on-surface-variant)] opacity-55 transition-[opacity,transform] duration-150 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100"
    />
  </button>
);

function formatRepoSlug(url: string): string {
  return url.replace(/^https?:\/\/github\.com\//i, '').replace(/\/+$/, '');
}

function AboutReposPanel({
  repoURL,
  releasesURL,
  issuesURL,
  themesRepoURL,
  themesSubmitURL,
}: {
  repoURL: string;
  releasesURL: string;
  issuesURL: string;
  themesRepoURL: string;
  themesSubmitURL: string;
}) {
  const { s } = useTranslation();
  return (
    <SettingsPanel
      title={s.aboutEcosystemTitle}
      subtitle={s.aboutEcosystemSubtitle}
      icon={<GitBranch size={15} />}
      bodyClassName="p-4"
    >
      <div className="grid grid-cols-1 items-stretch gap-3.5 @[780px]:grid-cols-2">
        <RepoShowcaseCard
          icon={<StudioBrandMark className="h-6 w-6" />}
          title={s.settingsRepo}
          repoSlug={formatRepoSlug(repoURL)}
          description={s.aboutStudioRepoDesc}
          repoURL={repoURL}
          secondaryActions={[
            {
              label: s.aboutReleasesTitle,
              icon: <History size={12} />,
              onClick: () => void StudioApi.openExternalURL(releasesURL),
            },
            {
              label: s.settingsFeedback,
              icon: <MessageSquareWarning size={12} />,
              onClick: () => void StudioApi.openExternalURL(issuesURL),
            },
            {
              label: s.aboutViewRepoBtn,
              icon: <Code2 size={12} />,
              onClick: () => void StudioApi.openExternalURL(repoURL),
            },
          ]}
        />

        <RepoShowcaseCard
          icon={<Palette size={20} />}
          title={s.aboutThemesRepoTitle}
          repoSlug={formatRepoSlug(themesRepoURL)}
          description={s.aboutThemesRepoDesc}
          repoURL={themesRepoURL}
          secondaryActions={[
            {
              label: s.aboutSubmitThemeBtn,
              icon: <Sparkles size={12} />,
              onClick: () => void StudioApi.openExternalURL(themesSubmitURL),
            },
            {
              label: s.aboutViewRepoBtn,
              icon: <Code2 size={12} />,
              onClick: () => void StudioApi.openExternalURL(themesRepoURL),
            },
          ]}
        />
      </div>
    </SettingsPanel>
  );
}

function AboutQuickLinksPanel({
  repoURL,
  releasesURL,
  issuesURL,
  dataDir,
}: AboutEcosystemSectionProps) {
  const { t, s } = useTranslation();
  const guideURL = projectGuideURL(repoURL);

  const quickLinks: QuickLinkCardProps[] = [
    {
      icon: <BookOpen size={16} />,
      title: s.settingsUserGuide,
      subtitle: s.settingsUserGuideDesc,
      onClick: () => void StudioApi.openExternalURL(guideURL),
      disabled: !guideURL,
    },
    {
      icon: <History size={16} />,
      title: s.aboutReleasesTitle,
      subtitle: s.aboutReleasesDesc,
      onClick: () => void StudioApi.openExternalURL(releasesURL),
      disabled: !releasesURL,
    },
    {
      icon: <MessageSquareWarning size={16} />,
      title: s.settingsFeedback,
      subtitle: s.settingsFeedbackDesc,
      onClick: () => void StudioApi.openExternalURL(issuesURL),
      disabled: !issuesURL,
    },
    {
      icon: <FolderCog size={16} />,
      title: s.settingsConfigDir,
      subtitle: s.settingsOpenConfigDir,
      onClick: () => {
        void StudioApi.revealInFileManager(dataDir).catch((err: unknown) => {
          const message = err instanceof Error ? err.message : s.commonUnknownError;
          notify.error(t('settingsDataOpenDirFailed', { error: message || s.commonUnknownError }));
        });
      },
      disabled: !dataDir,
    },
  ];

  return (
    <SettingsPanel
      title={s.aboutQuickLinksTitle}
      icon={<BookOpen size={15} />}
      bodyClassName="p-4"
    >
      <div className="grid grid-cols-1 gap-3 @[560px]:grid-cols-2 @[1080px]:grid-cols-4">
        {quickLinks.map((item) => (
          <QuickLinkCard key={item.title} {...item} />
        ))}
      </div>
    </SettingsPanel>
  );
}

function AboutFooter({ licenseURL }: { licenseURL: string }) {
  const { s } = useTranslation();
  return (
    <footer className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-1 pt-1 text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
        <button
          type="button"
          onClick={() => void StudioApi.openExternalURL(CREATOR_GITHUB_URL)}
          className="cursor-pointer font-medium text-[var(--studio-text-primary)] hover:text-[var(--studio-text-accent)] hover:underline"
        >
          © 2026 @{CREATOR_GITHUB_HANDLE}
        </button>
        <span aria-hidden="true" className="opacity-45">·</span>
        <span>{s.aboutBuiltWith}</span>
      </div>

      <button
        type="button"
        onClick={() => void StudioApi.openExternalURL(licenseURL)}
        className="inline-flex cursor-pointer items-center gap-1.5 hover:text-[var(--studio-text-accent)] hover:underline"
      >
        <Scale size={13} />
        <span>{s.aboutLicenseLabel}</span>
      </button>
    </footer>
  );
}

/**
 * 关于页下半区：开源双仓库（主程序 + 社区主题库）、常用文档/目录入口与协议注脚。
 */
export const AboutEcosystemSection: React.FC<AboutEcosystemSectionProps> = ({
  repoURL,
  releasesURL,
  issuesURL,
  dataDir,
}) => {
  const communityCatalog = useThemeWorkbenchStore((st) => st.communityCatalog);
  const themesRepoURL = communityCatalog?.repository || THEMES_REPO_URL;
  const themesSubmitURL = communityCatalog?.submit_url || THEMES_SUBMIT_URL;
  const licenseURL = repoURL ? `${repoURL.replace(/\/+$/, '')}/blob/main/LICENSE` : DEFAULT_LICENSE_URL;

  return (
    <>
      <AboutReposPanel
        repoURL={repoURL}
        releasesURL={releasesURL}
        issuesURL={issuesURL}
        themesRepoURL={themesRepoURL}
        themesSubmitURL={themesSubmitURL}
      />
      <AboutQuickLinksPanel
        repoURL={repoURL}
        releasesURL={releasesURL}
        issuesURL={issuesURL}
        dataDir={dataDir}
      />
      <AboutFooter licenseURL={licenseURL} />
    </>
  );
};
