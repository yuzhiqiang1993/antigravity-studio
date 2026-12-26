import React, { useEffect, useMemo, useState } from 'react';
import {
  Calendar,
  Check,
  Copy,
  CreditCard,
  ExternalLink,
  Gift,
  Globe,
  KeyRound,
  Languages,
  Link2,
  Lock,
  Mail,
  MapPin,
  Receipt,
  Search,
  Shield,
  ShieldCheck,
  ShoppingBag,
  Smartphone,
  Sparkles,
  Trash2,
  Users,
  Wallet,
  type LucideIcon,
} from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import {
  DEFAULT_COUNTRY_ASSOCIATION_URL, DEFAULT_COUNTRY_TERMS_URL,
  DEFAULT_PAYMENT_PROFILE_URL,
  DEFAULT_AGE_VERIFICATION_URL,
} from '../../../domain/quota/accountAnomaly';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation, type I18nDictionary, type I18nKey, type TranslationParams } from '../../../i18n';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { BrowserTargetPicker } from '../../../components/browser/BrowserTargetPicker';
import { BrowserLoginWarningBanner } from '../../../components/browser/BrowserCustomProxyFields';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { displayMaskedEmail } from '../../../utils/privacy';
import {
  resolveEffectiveTarget,
  resolveTargetDisplay,
} from '../../../domain/browser/targetDisplay';
import type { AccountInfo, BrowserLaunchTarget } from '../../../types';

interface AccountQuickLinkItem {
  id: string;
  url: string;
  labelKey: keyof I18nDictionary;
  descKey: keyof I18nDictionary;
  Icon: LucideIcon;
  isCaution?: boolean;
}

interface AccountQuickLinkGroup {
  id: string;
  titleKey: keyof I18nDictionary;
  items: readonly AccountQuickLinkItem[];
}

const ACCOUNT_QUICK_LINK_GROUPS: readonly AccountQuickLinkGroup[] = [
  {
    id: 'eligibility',
    titleKey: 'accountsQuickLinksGroupEligibility',
    items: [
      {
        id: 'pro-benefits',
        url: 'https://me.developers.google.com/benefits',
        labelKey: 'accountsQuickLinkProBenefits',
        descKey: 'accountsQuickLinkProBenefitsDesc',
        Icon: Gift,
      },
      {
        id: 'country-terms',
        url: DEFAULT_COUNTRY_TERMS_URL,
        labelKey: 'accountsQuickLinkCountryTerms',
        descKey: 'accountsQuickLinkCountryTermsDesc',
        Icon: MapPin,
      },
      {
        id: 'country-association',
        url: DEFAULT_COUNTRY_ASSOCIATION_URL,
        labelKey: 'accountsQuickLinkCountryAssociation',
        descKey: 'accountsQuickLinkCountryAssociationDesc',
        Icon: Globe,
      },
      {
        id: 'language',
        url: 'https://myaccount.google.com/language',
        labelKey: 'accountsQuickLinkLanguage',
        descKey: 'accountsQuickLinkLanguageDesc',
        Icon: Languages,
      },
      {
        id: 'age-verification',
        url: DEFAULT_AGE_VERIFICATION_URL,
        labelKey: 'accountsQuickLinkAgeVerification',
        descKey: 'accountsQuickLinkAgeVerificationDesc',
        Icon: ShieldCheck,
      },
      {
        id: 'birthday',
        url: 'https://myaccount.google.com/birthday',
        labelKey: 'accountsQuickLinkBirthday',
        descKey: 'accountsQuickLinkBirthdayDesc',
        Icon: Calendar,
      },
    ],
  },
  {
    id: 'billing',
    titleKey: 'accountsQuickLinksGroupBilling',
    items: [
      {
        id: 'google-one',
        url: 'https://one.google.com/settings',
        labelKey: 'accountsQuickLinkGoogleOne',
        descKey: 'accountsQuickLinkGoogleOneDesc',
        Icon: Sparkles,
      },
      {
        id: 'all-subscriptions',
        url: 'https://myaccount.google.com/subscriptions',
        labelKey: 'accountsQuickLinkAllSubscriptions',
        descKey: 'accountsQuickLinkAllSubscriptionsDesc',
        Icon: Receipt,
      },
      {
        id: 'play-subscriptions',
        url: 'https://play.google.com/store/account/subscriptions',
        labelKey: 'accountsQuickLinkPlaySubscriptions',
        descKey: 'accountsQuickLinkPlaySubscriptionsDesc',
        Icon: ShoppingBag,
      },
      {
        id: 'payment-methods',
        url: 'https://payments.google.com/gp/w/home/paymentmethods',
        labelKey: 'accountsQuickLinkPaymentMethods',
        descKey: 'accountsQuickLinkPaymentMethodsDesc',
        Icon: CreditCard,
      },
      {
        id: 'payment-profile',
        url: DEFAULT_PAYMENT_PROFILE_URL,
        labelKey: 'accountsQuickLinkPaymentProfile',
        descKey: 'accountsQuickLinkPaymentProfileDesc',
        Icon: Wallet,
      },
      {
        id: 'family-group',
        url: 'https://myaccount.google.com/family',
        labelKey: 'accountsQuickLinkFamilyGroup',
        descKey: 'accountsQuickLinkFamilyGroupDesc',
        Icon: Users,
      },
    ],
  },
  {
    id: 'security',
    titleKey: 'accountsQuickLinksGroupSecurity',
    items: [
      {
        id: 'third-party-connections',
        url: 'https://myaccount.google.com/connections',
        labelKey: 'accountsQuickLinkThirdPartyAccess',
        descKey: 'accountsQuickLinkThirdPartyAccessDesc',
        Icon: KeyRound,
      },
      {
        id: 'two-step-verification',
        url: 'https://myaccount.google.com/two-step-verification',
        labelKey: 'accountsQuickLinkTwoStepVerification',
        descKey: 'accountsQuickLinkTwoStepVerificationDesc',
        Icon: Shield,
      },
      {
        id: 'recovery-email',
        url: 'https://myaccount.google.com/recovery/email',
        labelKey: 'accountsQuickLinkRecoveryEmail',
        descKey: 'accountsQuickLinkRecoveryEmailDesc',
        Icon: Mail,
      },
      {
        id: 'device-activity',
        url: 'https://myaccount.google.com/device-activity',
        labelKey: 'accountsQuickLinkDeviceActivity',
        descKey: 'accountsQuickLinkDeviceActivityDesc',
        Icon: Smartphone,
      },
      {
        id: 'security-overview',
        url: 'https://myaccount.google.com/security',
        labelKey: 'accountsQuickLinkSecurityOverview',
        descKey: 'accountsQuickLinkSecurityOverviewDesc',
        Icon: Lock,
      },
      {
        id: 'delete-services',
        url: 'https://myaccount.google.com/deleteservices',
        labelKey: 'accountsQuickLinkDeleteServices',
        descKey: 'accountsQuickLinkDeleteServicesDesc',
        Icon: Trash2,
        isCaution: true,
      },
    ],
  },
] as const;

interface AccountQuickLinksDialogProps {
  account?: AccountInfo | null;
  onClose: () => void;
}

function filterQuickLinkGroups(
  query: string,
  t: (key: I18nKey, params?: TranslationParams) => string,
) {
  const normalized = query.trim().toLowerCase();
  if (!normalized) return ACCOUNT_QUICK_LINK_GROUPS;

  return ACCOUNT_QUICK_LINK_GROUPS.map((group) => ({
    ...group,
    items: group.items.filter((item) => {
      const label = t(item.labelKey).toLowerCase();
      const desc = t(item.descKey).toLowerCase();
      return label.includes(normalized) || desc.includes(normalized) || item.url.toLowerCase().includes(normalized);
    }),
  })).filter((group) => group.items.length > 0);
}

function formatDisplayUrl(url: string): string {
  return url.replace(/^https?:\/\//, '');
}

interface QuickLinkCardProps {
  item: AccountQuickLinkItem;
  label: string;
  desc: string;
  copied: boolean;
  copyTooltip: string;
  openTooltip: string;
  onCopy: () => void;
  onOpen: () => void;
}

function QuickLinkCard({
  item,
  label,
  desc,
  copied,
  copyTooltip,
  openTooltip,
  onCopy,
  onOpen,
}: QuickLinkCardProps) {
  const { Icon, isCaution, url } = item;
  const iconTone = isCaution
    ? {
        backgroundColor: 'color-mix(in srgb, var(--studio-status-error) 10%, transparent)',
        color: 'var(--studio-status-error)',
      }
    : {
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
        color: 'var(--studio-text-accent)',
      };

  return (
    <div
      className="group flex items-stretch rounded-xl border transition-colors"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 65%, transparent)',
        borderColor: copied
          ? 'var(--studio-status-success)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <button
        type="button"
        onClick={onCopy}
        className="flex min-w-0 flex-1 items-start gap-2.5 rounded-l-xl px-3 py-2.5 text-left transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_4%,transparent)] cursor-pointer"
      >
        <div
          className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg"
          style={iconTone}
        >
          <Icon size={14} />
        </div>
        <div className="min-w-0 flex-1">
          <div className="truncate text-xs font-semibold text-[var(--studio-text-primary)]">
            {label}
          </div>
          <div className="mt-0.5 line-clamp-1 text-[11px] leading-snug text-[var(--studio-text-secondary)]">
            {desc}
          </div>
          <div className="mt-1 truncate font-mono text-[10px] text-[var(--studio-text-muted)]">
            {formatDisplayUrl(url)}
          </div>
        </div>
      </button>

      <div className="flex shrink-0 items-center gap-0.5 pr-2">
        <StudioTooltip text={copyTooltip}>
          <button
            type="button"
            onClick={onCopy}
            aria-label={`${copyTooltip}: ${label}`}
            className="flex h-7 w-7 items-center justify-center rounded-lg transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] cursor-pointer"
            style={{
              color: copied
                ? 'var(--studio-status-success)'
                : 'var(--studio-text-muted)',
            }}
          >
            {copied ? <Check size={14} /> : <Copy size={14} />}
          </button>
        </StudioTooltip>

        <StudioTooltip text={openTooltip}>
          <button
            type="button"
            onClick={onOpen}
            aria-label={`${openTooltip}: ${label}`}
            className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--studio-text-muted)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            <ExternalLink size={14} />
          </button>
        </StudioTooltip>
      </div>
    </div>
  );
}

function QuickLinksListBody({
  groups,
  copiedKey,
  openTooltip,
  t,
  onCopy,
  onOpen,
}: {
  groups: readonly AccountQuickLinkGroup[];
  copiedKey: string | null;
  openTooltip: string;
  t: (key: I18nKey, params?: TranslationParams) => string;
  onCopy: (item: AccountQuickLinkItem) => void;
  onOpen: (url: string) => void;
}) {
  if (groups.length === 0) {
    return (
      <div className="py-10 text-center text-xs text-[var(--studio-text-muted)]">
        {t('accountsQuickLinksEmpty')}
      </div>
    );
  }
  return (
    <div className="space-y-4 pb-1">
      {groups.map((group) => (
        <section key={group.id} className="space-y-2">
          <div className="flex items-center justify-between px-0.5">
            <h3 className="text-[11px] font-semibold tracking-wide text-[var(--studio-text-muted)]">
              {t(group.titleKey)}
            </h3>
            <span className="font-mono text-[10px] text-[var(--studio-text-muted)]">
              {group.items.length}
            </span>
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {group.items.map((item) => (
              <QuickLinkCard
                key={item.id}
                item={item}
                label={t(item.labelKey)}
                desc={t(item.descKey)}
                copied={copiedKey === item.id}
                copyTooltip={t('accountsQuickLinksCopyTooltip')}
                openTooltip={openTooltip}
                onCopy={() => onCopy(item)}
                onOpen={() => onOpen(item.url)}
              />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function QuickLinksFilterBar({
  searchQuery,
  onSearchChange,
  browserSnapshot,
  effectiveTarget,
  accountEmail,
  onSelectTarget,
}: {
  searchQuery: string;
  onSearchChange: (next: string) => void;
  browserSnapshot: ReturnType<typeof useBrowserProfileStore.getState>['snapshot'];
  effectiveTarget: BrowserLaunchTarget;
  accountEmail: string;
  onSelectTarget: (target: BrowserLaunchTarget) => void;
}) {
  const { t, s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <StudioTextField
        value={searchQuery}
        onValueChange={onSearchChange}
        placeholder={t('accountsQuickLinksSearchPlaceholder')}
        leadingIcon={<Search size={14} className="text-[var(--studio-text-muted)]" />}
        clearable
        onClear={() => onSearchChange('')}
        height={34}
        fontSize={12}
        className="min-w-[200px] flex-1"
      />
      <div className="flex w-full items-center gap-1.5 sm:w-auto">
        <span className="shrink-0 text-[11px] text-[var(--studio-text-muted)]">{s.browserQuickLinksEnvLabel}</span>
        <BrowserTargetPicker
          snapshot={browserSnapshot}
          value={effectiveTarget}
          onChange={onSelectTarget}
          matchEmail={accountEmail}
          size="sm"
          align="right"
          className="flex-1 sm:w-[230px]"
        />
      </div>
    </div>
  );
}

export const AccountQuickLinksDialog: React.FC<AccountQuickLinksDialogProps> = ({
  account = null,
  onClose,
}) => {
  const { t, s } = useTranslation();
  const [searchQuery, setSearchQuery] = useState('');
  const { copiedKey, triggerCopy } = useCopyFeedback<string>(COPY_FEEDBACK_MS.link);
  const browserSnapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureBrowserLoaded = useBrowserProfileStore((st) => st.ensureLoaded);
  const openExternalUrl = useBrowserProfileStore((st) => st.openExternalUrl);
  const [selectedTarget, setSelectedTarget] = useState<BrowserLaunchTarget | null>(null);

  useEffect(() => {
    void ensureBrowserLoaded();
  }, [ensureBrowserLoaded]);

  const effectiveTarget = selectedTarget ?? resolveEffectiveTarget(browserSnapshot, account?.id);
  const accountEmail = account?.profile?.email || '';
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const targetDisplay = resolveTargetDisplay(browserSnapshot, effectiveTarget, s.browserSystemDefault);
  const openTooltip = !browserSnapshot && !selectedTarget
    ? s.browserPendingTarget
    : effectiveTarget.mode === 'system_default'
      ? t('accountsQuickLinksOpenTooltip')
      : t('browserQuickLinksOpenTooltipDynamic', { target: targetDisplay.label });
  const filteredGroups = useMemo(() => filterQuickLinkGroups(searchQuery, t), [searchQuery, t]);

  return (
    <StudioDialogScaffold
      title={t('accountsQuickLinksTitle')}
      subtitle={accountEmail ? t('browserQuickLinksFollowAccount', { email: displayMaskedEmail(accountEmail, privacy) }) : t('accountsQuickLinksSubtitle')}
      icon={<Link2 size={18} style={{ color: 'var(--studio-text-accent)' }} />}
      maxWidth={680}
      maxHeight="84vh"
      onDismiss={onClose}
      actionsClassName="justify-between"
      actions={
        <>
          <span className="min-w-0 truncate text-[11px] text-[var(--studio-text-muted)]">{t('accountsQuickLinksFooterHint')}</span>
          <StudioButton type="button" variant="outlined" size="sm" onClick={onClose}>{t('commonClose')}</StudioButton>
        </>
      }
    >
      <div className="space-y-4 py-1">
        <QuickLinksFilterBar
          searchQuery={searchQuery}
          onSearchChange={setSearchQuery}
          browserSnapshot={browserSnapshot}
          effectiveTarget={effectiveTarget}
          accountEmail={accountEmail}
          onSelectTarget={setSelectedTarget}
        />
        {account && (
          <BrowserLoginWarningBanner
            snapshot={browserSnapshot}
            target={effectiveTarget}
            accountEmail={accountEmail}
            hasExplicitBinding={Boolean(selectedTarget || browserSnapshot?.account_bindings[account.id])}
          />
        )}
        <QuickLinksListBody
          groups={filteredGroups}
          copiedKey={copiedKey}
          openTooltip={openTooltip}
          t={t}
          onCopy={(item) => void triggerCopy(item.id, item.url, t('accountsQuickLinksCopied', { label: t(item.labelKey) }))}
          onOpen={(url) => void openExternalUrl(url, { accountId: account?.id, overrideTarget: selectedTarget, silentSuccess: true })}
        />
      </div>
    </StudioDialogScaffold>
  );
};
