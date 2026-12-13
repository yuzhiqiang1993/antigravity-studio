import { Folder, FolderCog } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingRow, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';

export function StorageDirectories() {
  const { t, s } = useTranslation();
  const openDirectoryButton = (target: 'config' | 'activity') => {
    const open = async () => {
      try {
        const dir = target === 'config'
          ? (await StudioApi.getAppInfo())?.data_dir
          : await StudioApi.getActivityDbDirectory();
        if (dir) {
          await StudioApi.revealInFileManager(dir);
        } else {
          notify.warning(s.settingsDataStorageUnavailable);
        }
      } catch (err: unknown) {
        notify.error(t('settingsDataOpenDirFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
      }
    };

    return (
      <button
        type="button"
        onClick={open}
        className="px-3.5 py-1.5 rounded-xl border text-xs font-bold cursor-pointer transition-colors"
        style={{
          borderColor: 'var(--md-sys-color-outline-variant)',
          color: 'var(--md-sys-color-on-surface)',
        }}
      >
        {s.settingsOpenDirectory}
      </button>
    );
  };

  return (
    <>
      <div className="py-1">
        <SettingRow
          icon={<FolderCog size={18} />}
          title={s.settingsConfigDir}
          description={s.settingsDataConfigDirDesc}
        >
          {openDirectoryButton('config')}
        </SettingRow>
      </div>

      <SettingsDivider />

      <div className="py-1">
        <SettingRow
          icon={<Folder size={18} />}
          title={s.settingsActivityDbDirTitle}
          description={s.settingsStorageDescription}
        >
          {openDirectoryButton('activity')}
        </SettingRow>
      </div>
    </>
  );
}
