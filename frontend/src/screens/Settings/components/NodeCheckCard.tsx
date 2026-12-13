import { ScanLine } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { isNodeCheckRunning, useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import { SettingsCard, SettingRow } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';

export function NodeCheckCard() {
  const { s } = useTranslation();
  const stage = useNodeCheckStore((state) => state.snapshot.stage);
  const running = isNodeCheckRunning(stage);
  return (
    <SettingsCard title={s.nodeCheckTitle} icon={<ScanLine size={18} />}>
      <SettingRow icon={<ScanLine size={18} />} title={s.nodeCheckDescription} description={s.nodeCheckPrivacy}>
        <StudioButton size="sm" variant="tonal" onClick={() => useNodeCheckStore.getState().openDialog()}>
          {running ? s.nodeCheckResume : stage === 'idle' ? s.nodeCheckOpen : s.nodeCheckView}
        </StudioButton>
      </SettingRow>
    </SettingsCard>
  );
}
