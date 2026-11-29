export type ThemeModeSetting = 'system' | 'light' | 'dark';

export interface Settings {
  downloadDir: string;
  themeMode: ThemeModeSetting;
  httpPolicy: number;
  maxConcurrentTasks: number;
  globalThreads: number;
  speedLimitMbPerSec: number;
  proxyUrl: string;
  dohUrl: string;
  sftpUsername: string;
  sftpPassword: string;
  sftpKnownHosts: string;
  sftpPublicKey: string;
  sftpPrivateKey: string;
  conflictPolicy: string;
  githubMirrorPrefix: string;
  windowWidth: number;
  windowHeight: number;
  minimizeToTray: boolean;
  systemNotifications: boolean;
  clipboardMonitor: boolean;
  preventSleepWhileDownloading: boolean;
  postDownloadAction: string;
  relayEnabled: boolean;
  relayPort: number;
  relayAllowLan: boolean;
  relayToken: string;
  webdavUrl: string;
  webdavUser: string;
  webdavPasswordEnc: string;
  providerSafeCapEnabled: boolean;
  providerThreadOverrides: Record<string, number>;
  concurrencyNoticeSeenVer: number;
  liquidGlassEnabled: boolean;
  uiStyle: string;
  themeColor?: string;
  contrastLevel?: number;
  motionLevel?: number;
  fileNameMultiLine?: boolean;
  hideUnloggedDrives?: boolean;
  showSettingHints?: boolean;
  cloudThumbnails?: boolean;
  driveOrder?: string[];
  autoRetryFailed?: boolean;
  retryCount?: number;
  dynamicColor?: boolean;
  engineImpl?: string;
  prewarmConnections?: boolean;
  slowStartEnabled?: boolean;
  dynamicSplit?: boolean;
  tailStealing?: boolean;
  adaptiveThroughput?: boolean;
  connectTimeoutSec?: number;
  readTimeoutSec?: number;
  pcPushEndpoint?: string;
  pcPushToken?: string;
  onboardingDone?: boolean;
  ignoreSslCert?: boolean;
  anonymousAnalyticsEnabled: boolean;
  installId: string;
  notificationShowSpeed: boolean;
  autoUiDensity: boolean;
  uiFontScale?: number;
  uiSpacingScale?: number;
  appIconVariant?: number;
  customSeedHex?: string;
  settingsSchemaVer?: number;
}

export interface DriveKindDTO {
  key: string;
  displayName: string;
  credentialLabel: string;
  credentialHint: string;
  supportsPersonalDrive: boolean;
  supportsPasswordLogin: boolean;
  supportsSmsLogin: boolean;
  isVideoPlatform: boolean;
  webLoginUrl: string;
  loggedIn: boolean;
  primaryNickname: string;
  usedBytes: number;
  totalBytes: number;
  accountCount: number;
}

export interface Account {
  id: string;
  platform: string;
  nickname: string;
  remark?: string;
  secretEnc: string;
  usedBytes: number;
  totalBytes: number;
  extra?: Record<string, string>;
  isPrimary: boolean;
  updatedAt: number;
}

export interface WebDriveDTO {
  id: string;
  displayName: string;
  entryUrl: string;
}

export interface ProviderPolicyDTO {
  key: string;
  displayName: string;
  defaultSafeCap: number;
  strictThrottle: boolean;
  override: number;
}

export interface TaskStatsDTO {
  activeCount: number;
  doneCount: number;
  issueCount: number;
  totalSpeed: number;
  engineBackend: string;
  nativeLoaded: boolean;
  relayRunning: boolean;
  relayPort: number;
}

export interface TaskViewDTO extends Record<string, unknown> {
  id: string;
  engineTaskId?: number;
  fileName: string;
  url: string;
  platform: string;
  sourceLabel?: string;
  savePath: string;
  headers?: Record<string, string>;
  totalBytes: number;
  downloaded: number;
  speedBytesSec: number;
  activeConns: number;
  connections: number;
  state: number;
  errorMessage?: string;
  sourceMeta?: Record<string, string>;
  createdAt: number;
  stateLabel: string;
  fileExists: boolean;
}

export interface TasksSnapshotDTO {
  tasks: TaskViewDTO[];
  stats: TaskStatsDTO;
}

export interface ParsedLink {
  Kind: string;
  Platform: string;
  ShareID: string;
  Password: string;
  RawURL: string;
}

export interface ResolvedItem extends Record<string, unknown> {
  id: string;
  name: string;
  size: number;
  isDir: boolean;
  url: string;
  platform: string;
  path?: string;
  modTime?: string;
  headers?: Record<string, string>;
  isHls?: boolean;
  quality?: string;
  fidToken?: string;
  shareId?: string;
  shareToken?: string;
  userId?: string;
  parentId?: string;
}

export interface ResolveResultDTO {
  parsed?: ParsedLink;
  items: ResolvedItem[];
  notice?: string;
}

export interface ExportLinkDTO {
  url: string;
  curl: string;
  aria2: string;
  hasHeaders: boolean;
  headers?: Record<string, string>;
}

export interface QuotaInfo {
  UsedBytes: number;
  TotalBytes: number;
}

export interface DriveListDTO {
  items: ResolvedItem[];
  quota?: QuotaInfo;
}

export interface ShareCreatedResult {
  URL: string;
  Passcode: string;
}

export interface Bookmark {
  id: string;
  link: string;
  title: string;
  platform?: string;
  pwd?: string;
  category: string;
  homePinned: boolean;
  homeLabel?: string;
  createdAt: number;
}

export interface HistoryRecord {
  id: string;
  input: string;
  passcode?: string;
  title?: string;
  platformLabel?: string;
  timestamp: number;
}

export interface InstalledPlugin {
  id: string;
  name: string;
  version: string;
  enabled: boolean;
  scriptPath: string;
  scriptSha256: string;
  sourceKind: string;
  sourceUri: string;
  trustLevel: string;
  permissions?: string[];
  installedAt: number;
}

export interface PluginSource {
  id: string;
  name: string;
  indexUrl: string;
  mirrorPrefix: string;
  trustLevel: string;
  enabled: boolean;
}

export interface MarketPluginVersion {
  version: string;
  scriptUrl?: string;
  sha256?: string;
  minAppVersion?: string;
  changelog?: string;
}

export interface MarketPlugin {
  id: string;
  name: string;
  description?: string;
  author?: string;
  homepage?: string;
  permissions?: string[];
  versions: MarketPluginVersion[];
}

export interface MarketIndex {
  schemaVersion: number;
  sourceId: string;
  sourceName: string;
  trustLevel: string;
  publicKeyUrl: string;
  plugins: MarketPlugin[];
}

export interface LogEntry {
  time: string;
  level: string;
  category: string;
  message: string;
}

export interface Announcement {
  id: string;
  title: string;
  body: string;
  date: string;
  pinned: boolean;
  important: boolean;
}

export interface UpdateInfoDTO {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  releaseUrl: string;
  notes: string;
}

export interface BootstrapDTO {
  version: string;
  settings: Settings;
  drives: DriveKindDTO[];
  accounts: Account[];
  webDrives: WebDriveDTO[];
  tasks: TaskViewDTO[];
  stats: TaskStatsDTO;
  bookmarks: Bookmark[];
  history: HistoryRecord[];
  plugins: InstalledPlugin[];
  pluginSources: PluginSource[];
  providerPolicies: ProviderPolicyDTO[];
  logs: LogEntry[];
  communityUrl: string;
  developerUrl: string;
  dataDir: string;
}
