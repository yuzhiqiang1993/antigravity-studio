
import { useTranslation } from '../../i18n';
import { StudioButton } from './StudioButton';

export function DialogGotItButton({ onDismiss }: { onDismiss: () => void }) {
  const { s } = useTranslation();
  return (
    <StudioButton variant="primary" size="sm" onClick={onDismiss}>
      {s.commonGotIt}
    </StudioButton>
  );
}
