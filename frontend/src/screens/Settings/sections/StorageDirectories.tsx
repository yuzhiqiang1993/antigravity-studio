import { Folder, FolderCog } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingTile } from '../../../components/ui/SettingRow';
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
        className="h-8 px-3 rounded-lg border text-[12px] font-semibold cursor-pointer transition-[border-color,color] duration-150 hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)',
          color: 'var(--studio-text-primary)',
        }}
      >
        {s.settingsOpenDirectory}
      </button>
    );
  };

  return (
    <div className="grid grid-cols-1 gap-3 @[820px]:grid-cols-2">
      <SettingTile
        icon={<FolderCog size={16} />}
        title={s.settingsConfigDir}
        description={s.settingsDataConfigDirDesc}
      >
        {openDirectoryButton('config')}
      </SettingTile>

      <SettingTile
        icon={<Folder size={16} />}
        title={s.settingsActivityDbDirTitle}
        description={s.settingsStorageDescription}
      >
        {openDirectoryButton('activity')}
      </SettingTile>
    </div>
  );
}
