import { useState } from 'react';
import { ScanLine } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { useNodeCheckStore } from '../../../stores/useNodeCheckStore';
import { SettingsCard, SettingRow } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { NodeCheckDialog } from '../dialogs/NodeCheckDialog';

export function NodeCheckCard() {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);
  const stage = useNodeCheckStore((state) => state.snapshot.stage);
  const running = ['preparing', 'screening', 'deep', 'waiting', 'cancelling'].includes(stage);
  return (
    <>
      <SettingsCard title={s.nodeCheckTitle} icon={<ScanLine size={18} />}>
        <SettingRow icon={<ScanLine size={18} />} title={s.nodeCheckDescription} description={s.nodeCheckPrivacy}>
          <StudioButton size="sm" variant="tonal" onClick={() => setOpen(true)}>
            {running ? s.nodeCheckResume : stage === 'idle' ? s.nodeCheckOpen : s.nodeCheckView}
          </StudioButton>
        </SettingRow>
      </SettingsCard>
      {open && <NodeCheckDialog onDismiss={() => setOpen(false)} />}
    </>
  );
}
