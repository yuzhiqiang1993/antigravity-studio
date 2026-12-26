import { StudioService } from "../../mygo";
import type {
  AddCustomBrowserRequest,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  CreateManagedBrowserProfileRequest,
  CustomBrowserEntry,
  ExternalURLOpenResult,
  ManagedBrowserProfile,
  UpdateManagedBrowserProfileRequest,
} from "../../types/ipc";

export const browserApi = {
  listBrowserEnvironment: (): Promise<BrowserEnvironmentSnapshot> =>
    StudioService.listBrowserEnvironment(),

  openExternalURLForAccount: (
    targetURL: string,
    accountID: string = "",
    overrideTarget: BrowserLaunchTarget | null = null,
  ): Promise<ExternalURLOpenResult> =>
    StudioService.openExternalURLForAccount(targetURL, accountID, overrideTarget),

  launchBrowserProfileSession: (
    accountID: string = "",
    overrideTarget: BrowserLaunchTarget | null = null,
    primaryURL: string = "",
  ): Promise<ExternalURLOpenResult> =>
    StudioService.launchBrowserProfileSession(accountID, overrideTarget, primaryURL),

  setDefaultExternalBrowser: (target: BrowserLaunchTarget): Promise<void> =>
    StudioService.setDefaultExternalBrowser(target),

  bindAccountBrowserProfile: (accountID: string, target: BrowserLaunchTarget): Promise<void> =>
    StudioService.bindAccountBrowserProfile(accountID, target),

  createManagedBrowserProfile: (
    req: CreateManagedBrowserProfileRequest,
  ): Promise<ManagedBrowserProfile> => StudioService.createManagedBrowserProfile(req),

  updateManagedBrowserProfile: (
    req: UpdateManagedBrowserProfileRequest,
  ): Promise<ManagedBrowserProfile> => StudioService.updateManagedBrowserProfile(req),

  deleteManagedBrowserProfile: (profileID: string): Promise<void> =>
    StudioService.deleteManagedBrowserProfile(profileID),

  clearManagedBrowserProfileCache: (profileID: string): Promise<number> =>
    StudioService.clearManagedBrowserProfileCache(profileID),

  closeManagedBrowserProfile: (profileID: string): Promise<void> =>
    StudioService.closeManagedBrowserProfile(profileID),

  closeAllManagedBrowserProfiles: (): Promise<number> =>
    StudioService.closeAllManagedBrowserProfiles(),

  setBrowserProfilesRootDir: (dir: string): Promise<void> =>
    StudioService.setBrowserProfilesRootDir(dir),

  setBrowserLaunchURLs: (urls: string[]): Promise<void> =>
    StudioService.setBrowserLaunchURLs(urls),

  addCustomBrowser: (req: AddCustomBrowserRequest): Promise<CustomBrowserEntry> =>
    StudioService.addCustomBrowser(req),

  removeCustomBrowser: (browserID: string): Promise<void> =>
    StudioService.removeCustomBrowser(browserID),

  pickBrowserExecutable: (title: string): Promise<string> =>
    StudioService.pickBrowserExecutable(title),

  pickBrowserProfilesDirectory: (title: string): Promise<string> =>
    StudioService.pickBrowserProfilesDirectory(title),
};
