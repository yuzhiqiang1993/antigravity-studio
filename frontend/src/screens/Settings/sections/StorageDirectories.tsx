import { Folder, FolderCog } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingRow, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';

export function StorageDirectories() {
  const { t, s } = useTranslation();
  const handleOpenDir = async () => {
    try {
      const dir = await StudioApi.getActivityDbDirectory();
      if (dir) {
        await StudioApi.revealInFileManager(dir);
      } else {
        notify.warning(s.settingsDataStorageUnavailable);
      }
    } catch (err: unknown) {
      notify.error(t('settingsDataOpenDirFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    }
  };

  const handleOpenConfigDir = async () => {
    try {
      const info = await StudioApi.getAppInfo();
      if (info?.data_dir) {
        await StudioApi.revealInFileManager(info.data_dir);
      } else {
        notify.warning(s.settingsDataStorageUnavailable);
      }
    } catch (err: unknown) {
      notify.error(t('settingsDataOpenDirFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    }
  };

  return (
    <>
      <div className="py-1">
        <SettingRow
          icon={<FolderCog size={18} />}
          title={s.settingsConfigDir || '应用配置目录'}
          description={s.settingsDataConfigDirDesc}
        >
          <button
            type="button"
            onClick={handleOpenConfigDir}
            className="px-3.5 py-1.5 rounded-xl border text-xs font-bold cursor-pointer transition-colors"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          >
            {s.settingsOpenDirectory || '打开目录'}
          </button>
        </SettingRow>
      </div>

      <SettingsDivider />

      <div className="py-1">
        <SettingRow
          icon={<Folder size={18} />}
          title={s.settingsActivityDbDirTitle || 'SQLite 本地数据库目录'}
          description={s.settingsStorageDescription || '存储所有调用审计日志、报文体与测速指标'}
        >
          <button
            type="button"
            onClick={handleOpenDir}
            className="px-3.5 py-1.5 rounded-xl border text-xs font-bold cursor-pointer transition-colors"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          >
            {s.settingsOpenDirectory || '打开目录'}
          </button>
        </SettingRow>
      </div>
    </>
  );
}
