import type {
  Announcement,
  Bookmark,
  BootstrapDTO,
  DriveListDTO,
  ExportLinkDTO,
  InstalledPlugin,
  LogEntry,
  MarketIndex,
  ResolvedItem,
  ResolveResultDTO,
  Settings,
  ShareCreatedResult,
  TasksSnapshotDTO,
  UpdateInfoDTO,
} from '../types';

interface MyGoBridge {
  call: <T = unknown>(method: string, ...args: unknown[]) => Promise<T>;
  on?: <T = unknown>(event: string, handler: (payload: T) => void) => () => void;
}

declare global {
  interface Window {
    mygo?: MyGoBridge;
  }
}

export function isMyGoHost(): boolean {
  return typeof window !== 'undefined' && typeof window.mygo?.call === 'function';
}

// ---------- Standalone Preview / Visual-QA Mock State ----------
let mockState: BootstrapDTO = {
  version: '2.7.49',
  communityUrl: 'https://community.yunget.yunl.us.ci/',
  developerUrl: 'https://community.yunget.yunl.us.ci/admin',
  dataDir: 'C:\\Users\\User\\AppData\\Roaming\\YunGet',
  settings: {
    downloadDir: 'D:\\Downloads\\YunGet',
    themeMode: 'system',
    httpPolicy: 0,
    maxConcurrentTasks: 4,
    globalThreads: 64,
    speedLimitMbPerSec: 0,
    proxyUrl: '',
    dohUrl: '',
    sftpUsername: '',
    sftpPassword: '',
    sftpKnownHosts: '',
    sftpPublicKey: '',
    sftpPrivateKey: '',
    conflictPolicy: 'rename',
    githubMirrorPrefix: '',
    windowWidth: 1280,
    windowHeight: 820,
    minimizeToTray: true,
    systemNotifications: true,
    clipboardMonitor: false,
    preventSleepWhileDownloading: true,
    postDownloadAction: 'none',
    relayEnabled: true,
    relayPort: 18799,
    relayAllowLan: false,
    relayToken: '',
    webdavUrl: '',
    webdavUser: '',
    webdavPasswordEnc: '',
    providerSafeCapEnabled: true,
    providerThreadOverrides: { baidu: 4, quark: 64, xunlei: 8 },
    concurrencyNoticeSeenVer: 1,
    liquidGlassEnabled: false,
    uiStyle: 'modern',
    contrastLevel: 0,
    motionLevel: 1,
    fileNameMultiLine: false,
    hideUnloggedDrives: false,
    showSettingHints: true,
    cloudThumbnails: true,
    autoRetryFailed: true,
    retryCount: 3,
    engineImpl: 'turbodl-native',
    prewarmConnections: true,
    slowStartEnabled: false,
    dynamicSplit: true,
    tailStealing: true,
    adaptiveThroughput: true,
    connectTimeoutSec: 15,
    readTimeoutSec: 30,
    ignoreSslCert: false,
    anonymousAnalyticsEnabled: true,
    installId: 'preview-install-id',
    notificationShowSpeed: true,
    autoUiDensity: true,
  },
  drives: [
    {
      key: 'quark',
      displayName: '夸克网盘',
      credentialLabel: 'Cookie',
      credentialHint: '从 pan.quark.cn 复制完整 Cookie，或点击网页登录自动抓取',
      supportsPersonalDrive: true,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://pan.quark.cn',
      loggedIn: true,
      primaryNickname: '云取主力号',
      usedBytes: 1825361100800,
      totalBytes: 6597069766656,
      accountCount: 2,
    },
    {
      key: 'baidu',
      displayName: '百度网盘',
      credentialLabel: 'Cookie',
      credentialHint: '含 BDUSS / STOKEN 的完整 Cookie（默认安全并发 4）',
      supportsPersonalDrive: true,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://pan.baidu.com',
      loggedIn: true,
      primaryNickname: '百度测试号',
      usedBytes: 742000000000,
      totalBytes: 2199023255552,
      accountCount: 1,
    },
    {
      key: 'uc',
      displayName: 'UC 网盘',
      credentialLabel: 'Cookie',
      credentialHint: '从 drive.uc.cn 复制完整 Cookie 或使用内置网页登录',
      supportsPersonalDrive: true,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://drive.uc.cn',
      loggedIn: false,
      primaryNickname: '',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 0,
    },
    {
      key: 'xunlei',
      displayName: '迅雷云盘',
      credentialLabel: 'AccessToken / 网页凭据',
      credentialHint: '支持账号密码登录、网页登录或粘贴凭据 JSON',
      supportsPersonalDrive: true,
      supportsPasswordLogin: true,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://pan.xunlei.com',
      loggedIn: true,
      primaryNickname: '迅雷会员号',
      usedBytes: 420000000000,
      totalBytes: 6597069766656,
      accountCount: 1,
    },
    {
      key: 'c139',
      displayName: '移动云盘',
      credentialLabel: 'Cookie',
      credentialHint: '从 yun.139.com 网页登录后自动抓取或粘贴 Cookie',
      supportsPersonalDrive: true,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://yun.139.com',
      loggedIn: false,
      primaryNickname: '',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 0,
    },
    {
      key: 'pan123',
      displayName: '123 云盘',
      credentialLabel: 'Bearer Token',
      credentialHint: '支持账号密码直登或粘贴 authorization Token',
      supportsPersonalDrive: true,
      supportsPasswordLogin: true,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://www.123pan.com',
      loggedIn: false,
      primaryNickname: '',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 0,
    },
    {
      key: 'pan115',
      displayName: '115 网盘',
      credentialLabel: 'Cookie',
      credentialHint: '含 UID / CID / SEID 的 115.com 完整 Cookie',
      supportsPersonalDrive: true,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: false,
      webLoginUrl: 'https://115.com',
      loggedIn: false,
      primaryNickname: '',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 0,
    },
    {
      key: 'bilibili',
      displayName: '哔哩哔哩',
      credentialLabel: 'Cookie (SESSDATA)',
      credentialHint: '用于解锁 4K / 高码率视频解析',
      supportsPersonalDrive: false,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: true,
      webLoginUrl: 'https://www.bilibili.com',
      loggedIn: true,
      primaryNickname: 'B站大会员',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 1,
    },
    {
      key: 'github',
      displayName: 'GitHub Token',
      credentialLabel: 'Personal Access Token',
      credentialHint: '提升 GitHub API 限额与 Release 资产解析速率',
      supportsPersonalDrive: false,
      supportsPasswordLogin: false,
      supportsSmsLogin: false,
      isVideoPlatform: true,
      webLoginUrl: 'https://github.com/settings/tokens',
      loggedIn: false,
      primaryNickname: '',
      usedBytes: 0,
      totalBytes: 0,
      accountCount: 0,
    },
  ],
  accounts: [
    {
      id: 'acc-1',
      platform: 'quark',
      nickname: '云取主力号',
      remark: 'SVIP 6TB',
      secretEnc: '***',
      usedBytes: 1825361100800,
      totalBytes: 6597069766656,
      isPrimary: true,
      updatedAt: Date.now() - 3600_000,
    },
    {
      id: 'acc-2',
      platform: 'quark',
      nickname: '备用小号',
      remark: '转存专用',
      secretEnc: '***',
      usedBytes: 120000000000,
      totalBytes: 1099511627776,
      isPrimary: false,
      updatedAt: Date.now() - 86400_000,
    },
    {
      id: 'acc-3',
      platform: 'baidu',
      nickname: '百度测试号',
      secretEnc: '***',
      usedBytes: 742000000000,
      totalBytes: 2199023255552,
      isPrimary: true,
      updatedAt: Date.now() - 7200_000,
    },
  ],
  webDrives: [
    { id: 'quark-web', displayName: '夸克官方网页版', entryUrl: 'https://pan.quark.cn' },
    { id: 'baidu-web', displayName: '百度网盘网页版', entryUrl: 'https://pan.baidu.com' },
    { id: 'uc-web', displayName: 'UC 网盘网页版', entryUrl: 'https://drive.uc.cn' },
    { id: 'xunlei-web', displayName: '迅雷云盘网页版', entryUrl: 'https://pan.xunlei.com' },
    { id: 'pan123-web', displayName: '123 云盘网页版', entryUrl: 'https://www.123pan.com' },
    { id: 'weiyun-web', displayName: '腾讯微云网页版', entryUrl: 'https://www.weiyun.com' },
  ],
  tasks: [
    {
      id: 't-1001',
      engineTaskId: 1,
      fileName: 'Ubuntu-24.04.2-desktop-amd64.iso',
      url: 'https://releases.ubuntu.com/24.04/ubuntu-24.04.2-desktop-amd64.iso',
      platform: 'quark',
      sourceLabel: '夸克网盘',
      savePath: 'D:\\Downloads\\YunGet\\Ubuntu-24.04.2-desktop-amd64.iso',
      totalBytes: 6174015488,
      downloaded: 3890000000,
      speedBytesSec: 58_400_000,
      activeConns: 32,
      connections: 64,
      state: 2,
      stateLabel: '下载中',
      fileExists: true,
      createdAt: Date.now() - 120_000,
    },
    {
      id: 't-1002',
      engineTaskId: 2,
      fileName: '4K_HDR_Cinema_Demo_60fps.mkv',
      url: 'https://pan.baidu.com/s/demo-video',
      platform: 'baidu',
      sourceLabel: '百度网盘',
      savePath: 'D:\\Downloads\\YunGet\\4K_HDR_Cinema_Demo_60fps.mkv',
      totalBytes: 2480000000,
      downloaded: 2480000000,
      speedBytesSec: 0,
      activeConns: 0,
      connections: 4,
      state: 6,
      stateLabel: '已完成',
      fileExists: true,
      createdAt: Date.now() - 900_000,
    },
    {
      id: 't-1003',
      engineTaskId: 3,
      fileName: 'Android-SDK-NDK-28.2.zip',
      url: 'https://github.com/android/ndk/releases/download/r28/ndk.zip',
      platform: 'direct',
      sourceLabel: 'GitHub 直链',
      savePath: 'D:\\Downloads\\YunGet\\Android-SDK-NDK-28.2.zip',
      totalBytes: 1280000000,
      downloaded: 520000000,
      speedBytesSec: 0,
      activeConns: 0,
      connections: 16,
      state: 4,
      stateLabel: '已暂停',
      fileExists: true,
      createdAt: Date.now() - 600_000,
    },
  ],
  stats: {
    activeCount: 1,
    doneCount: 1,
    issueCount: 1,
    totalSpeed: 58_400_000,
    engineBackend: 'TurboDL C++20 Native (v0.5.10)',
    nativeLoaded: true,
    relayRunning: true,
    relayPort: 18799,
  },
  bookmarks: [
    {
      id: 'bm-1',
      link: 'https://pan.quark.cn/s/demo2026design',
      title: '桌面设计素材合集（每日更新）',
      platform: 'quark',
      pwd: '8888',
      category: '软件',
      homePinned: true,
      homeLabel: '设计素材',
      createdAt: Date.now() - 86400_000,
    },
    {
      id: 'bm-2',
      link: 'https://github.com/jiayuxuan123/YunGet/releases',
      title: 'YunGet 官方版本发布页',
      platform: 'github',
      category: '软件',
      homePinned: true,
      homeLabel: '云取发布',
      createdAt: Date.now() - 172800_000,
    },
  ],
  history: [
    {
      id: 'h-1',
      input: 'https://pan.quark.cn/s/a1b2c3d4e5f6',
      passcode: '6688',
      title: 'Ubuntu-24.04.2-desktop-amd64.iso',
      platformLabel: '夸克网盘',
      timestamp: Date.now() - 180_000,
    },
    {
      id: 'h-2',
      input: 'https://www.bilibili.com/video/BV1xx411c7mD',
      title: '4K HDR 画质演示片',
      platformLabel: '哔哩哔哩',
      timestamp: Date.now() - 1800_000,
    },
  ],
  plugins: [
    {
      id: 'com.yunget.sample-resolver',
      name: '通用直链探测增强',
      version: '1.2.0',
      enabled: true,
      scriptPath: 'plugins/sample-resolver.js',
      scriptSha256: 'a94a8fe5ccb19ba61c4c0873d391e987',
      sourceKind: 'market',
      sourceUri: 'https://yunget.yunl.us.ci/plugins/index.json',
      trustLevel: 'official',
      permissions: ['http', 'log'],
      installedAt: Date.now() - 3600_000,
    },
  ],
  pluginSources: [
    {
      id: 'src-official',
      name: '云取官方插件源',
      indexUrl: 'https://yunget.yunl.us.ci/plugins/index.json',
      mirrorPrefix: '',
      trustLevel: 'official',
      enabled: true,
    },
  ],
  providerPolicies: [
    { key: 'baidu', displayName: '百度网盘', defaultSafeCap: 4, strictThrottle: true, override: 4 },
    { key: 'xunlei', displayName: '迅雷网盘', defaultSafeCap: 8, strictThrottle: true, override: 8 },
    { key: 'uc', displayName: 'UC 网盘', defaultSafeCap: 16, strictThrottle: true, override: 0 },
    { key: 'pan115', displayName: '115 网盘', defaultSafeCap: 16, strictThrottle: true, override: 0 },
    { key: 'quark', displayName: '夸克网盘', defaultSafeCap: 64, strictThrottle: false, override: 64 },
    { key: 'pan123', displayName: '123 云盘', defaultSafeCap: 32, strictThrottle: false, override: 0 },
    { key: 'c139', displayName: '139 移动云盘', defaultSafeCap: 32, strictThrottle: false, override: 0 },
  ],
  logs: [
    { time: '13:30:02', level: 'INFO', category: 'engine', message: 'TurboDL C++20 原生动态库加载成功（支持 HTTP/3 + 512 并发 + 磁力 BT）' },
    { time: '13:30:05', level: 'INFO', category: 'relay', message: '浏览器伴侣中继服务已监听 http://127.0.0.1:18799' },
    { time: '13:31:18', level: 'INFO', category: 'resolve', message: '解析成功：Ubuntu-24.04.2-desktop-amd64.iso（2 项）' },
  ],
};

async function invoke<T>(method: string, ...args: unknown[]): Promise<T> {
  if (isMyGoHost()) {
    return window.mygo!.call<T>(`YunGet.${method}`, ...args);
  }
  return mockCall<T>(method, ...args);
}

async function mockCall<T>(method: string, ...args: unknown[]): Promise<T> {
  switch (method) {
    case 'GetBootstrap':
      return structuredClone(mockState) as T;
    case 'GetTasks':
      return structuredClone({ tasks: mockState.tasks, stats: mockState.stats }) as T;
    case 'ReadClipboard':
      return 'https://pan.quark.cn/s/demo2026design?pwd=8888' as T;
    case 'WriteClipboard':
      if (navigator.clipboard && typeof args[0] === 'string') {
        navigator.clipboard.writeText(args[0]).catch(() => {});
      }
      return undefined as T;
    case 'Resolve': {
      const text = String(args[0] ?? '').trim();
      if (!text) throw new Error('请输入分享链接、口令或直链');
      const items: ResolvedItem[] = [
        {
          id: 'res-1',
          name: 'YunGet-Windows-Desktop-2.7.49.zip',
          size: 48_500_000,
          isDir: false,
          url: 'https://cdn.example.com/YunGet-Windows-Desktop-2.7.49.zip',
          platform: 'quark',
          modTime: '2026-11-27 12:00',
        },
        {
          id: 'res-2',
          name: 'TurboDL_Engine_Guide.pdf',
          size: 6_240_000,
          isDir: false,
          url: 'https://cdn.example.com/TurboDL_Engine_Guide.pdf',
          platform: 'quark',
          modTime: '2026-11-27 11:30',
        },
      ];
      return {
        parsed: { Kind: 'share', Platform: 'quark', ShareID: 'demo', Password: String(args[1] ?? ''), RawURL: text },
        items,
        notice: '预览模式演示解析结果（实际运行由 Go 后端直连网盘接口）',
      } as T;
    }
    case 'EnqueueItems': {
      const list = (args[0] as ResolvedItem[]) ?? [];
      for (const it of list) {
        mockState.tasks.unshift({
          id: `t-${Date.now()}-${Math.random().toString(16).slice(2, 6)}`,
          fileName: it.name,
          url: it.url,
          platform: it.platform || 'direct',
          sourceLabel: it.platform === 'quark' ? '夸克网盘' : '直链下载',
          savePath: `${mockState.settings.downloadDir}\\${it.name}`,
          totalBytes: it.size || 100_000_000,
          downloaded: Math.floor((it.size || 100_000_000) * 0.2),
          speedBytesSec: 24_500_000,
          activeConns: 16,
          connections: 32,
          state: 2,
          stateLabel: '下载中',
          fileExists: true,
          createdAt: Date.now(),
        });
      }
      mockState.stats.activeCount = mockState.tasks.filter((t) => t.state <= 2 || t.state === 5).length;
      return list.length as T;
    }
    case 'ExportDirectLink': {
      const it = args[0] as ResolvedItem;
      const u = it.url || 'https://dl.example.com/file.bin';
      return {
        url: u,
        curl: `curl -L -o "${it.name}" "${u}"`,
        aria2: `aria2c -x 16 -s 16 -o "${it.name}" "${u}"`,
        hasHeaders: true,
        headers: { Referer: 'https://pan.quark.cn/' },
      } as T;
    }
    case 'ListDriveDir': {
      const plat = String(args[0] ?? 'quark');
      const items: ResolvedItem[] = [
        { id: 'dir-1', name: '常用软件与工具', size: 0, isDir: true, url: '', platform: plat, modTime: '2026-11-26 20:15' },
        { id: 'dir-2', name: '4K 演示素材库', size: 0, isDir: true, url: '', platform: plat, modTime: '2026-11-25 18:40' },
        { id: 'file-1', name: 'YunGet-2.7.49-Release-Notes.md', size: 18_420, isDir: false, url: 'https://dl.example.com/notes.md', platform: plat, modTime: '2026-11-27 10:05' },
        { id: 'file-2', name: 'TurboDL-Benchmark-Dataset.tar.zst', size: 1_450_000_000, isDir: false, url: 'https://dl.example.com/bench.tar.zst', platform: plat, modTime: '2026-11-24 14:22' },
      ];
      return { items, quota: { UsedBytes: 1825361100800, TotalBytes: 6597069766656 } } as T;
    }
    case 'PauseTask': {
      const id = String(args[0]);
      const t = mockState.tasks.find((x) => x.id === id);
      if (t) {
        t.state = 4;
        t.stateLabel = '已暂停';
        t.speedBytesSec = 0;
        t.activeConns = 0;
      }
      return undefined as T;
    }
    case 'ResumeTask': {
      const id = String(args[0]);
      const t = mockState.tasks.find((x) => x.id === id);
      if (t) {
        t.state = 2;
        t.stateLabel = '下载中';
        t.speedBytesSec = 36_800_000;
        t.activeConns = 16;
      }
      return undefined as T;
    }
    case 'RemoveTask': {
      const id = String(args[0]);
      mockState.tasks = mockState.tasks.filter((x) => x.id !== id);
      return undefined as T;
    }
    case 'UpdateSettings': {
      mockState.settings = { ...mockState.settings, ...(args[0] as Settings) };
      return structuredClone(mockState.settings) as T;
    }
    case 'FetchAnnouncements':
      return [
        {
          id: 'ann-2749',
          title: '云取 2.7.49 桌面版全新升级 Astryx 界面',
          body: 'Windows 桌面版正式搭载 Astryx 设计系统与 TurboDL C++20 原生引擎，支持完整个人网盘管理、多账号切换、直链导出与浏览器伴侣中继。',
          date: '2026-11-27',
          pinned: true,
          important: true,
        },
      ] as T;
    case 'CheckUpdate':
      return {
        currentVersion: '2.7.49',
        latestVersion: '2.7.49',
        hasUpdate: false,
        releaseUrl: 'https://github.com/jiayuxuan123/YunGet/releases',
        notes: '当前已是最新 2.7.49 版本。',
      } as T;
    case 'CreateShareLink':
      return { URL: 'https://pan.quark.cn/s/share-demo', Passcode: '6688' } as T;
    case 'ExportConfigJSON':
      return JSON.stringify(mockState.settings, null, 2) as T;
    case 'ExportLogsToClipboard':
      return mockState.logs.length as T;
    case 'GetLogs':
      return structuredClone(mockState.logs) as T;
    default:
      return undefined as T;
  }
}

export const api = {
  getBootstrap: () => invoke<BootstrapDTO>('GetBootstrap'),
  getTasks: () => invoke<TasksSnapshotDTO>('GetTasks'),
  readClipboard: () => invoke<string>('ReadClipboard'),
  writeClipboard: (text: string) => invoke<void>('WriteClipboard', text),
  resolve: (text: string, passcode: string) => invoke<ResolveResultDTO>('Resolve', text, passcode),
  enqueueItems: (items: ResolvedItem[], destDir = '') => invoke<number>('EnqueueItems', items, destDir),
  addDirectDownload: (rawUrl: string, fileName = '', destDir = '') =>
    invoke<void>('AddDirectDownload', rawUrl, fileName, destDir),
  exportDirectLink: (item: ResolvedItem) => invoke<ExportLinkDTO>('ExportDirectLink', item),
  saveShareToDrive: (item: ResolvedItem, targetDirId = '') =>
    invoke<void>('SaveShareToDrive', item, targetDirId),
  pauseTask: (id: string) => invoke<void>('PauseTask', id),
  resumeTask: (id: string) => invoke<void>('ResumeTask', id),
  pauseAll: () => invoke<void>('PauseAll'),
  resumeAll: () => invoke<void>('ResumeAll'),
  removeTask: (id: string, deleteLocal: boolean) => invoke<void>('RemoveTask', id, deleteLocal),
  removeAllTasks: (deleteLocal: boolean) => invoke<void>('RemoveAllTasks', deleteLocal),
  openTaskFile: (id: string) => invoke<void>('OpenTaskFile', id),
  openTaskFolder: (id: string) => invoke<void>('OpenTaskFolder', id),
  openDownloadDir: () => invoke<void>('OpenDownloadDir'),
  pickDownloadDir: () => invoke<string>('PickDownloadDir'),
  listDriveDir: (plat: string, parentId = '', keyword = '') =>
    invoke<DriveListDTO>('ListDriveDir', plat, parentId, keyword),
  createFolder: (plat: string, parentId: string, name: string) =>
    invoke<void>('CreateFolder', plat, parentId, name),
  renameDriveItem: (plat: string, item: ResolvedItem, newName: string) =>
    invoke<void>('RenameDriveItem', plat, item, newName),
  deleteDriveItems: (plat: string, items: ResolvedItem[]) =>
    invoke<void>('DeleteDriveItems', plat, items),
  moveDriveItems: (plat: string, items: ResolvedItem[], destParentId: string) =>
    invoke<void>('MoveDriveItems', plat, items, destParentId),
  createShareLink: (plat: string, items: ResolvedItem[], passcode = '', expireDays = 7) =>
    invoke<ShareCreatedResult>('CreateShareLink', plat, items, passcode, expireDays),
  uploadLocalFile: (plat: string, parentId = '') => invoke<string>('UploadLocalFile', plat, parentId),
  saveAccountCookie: (
    plat: string,
    nickname: string,
    remark: string,
    secret: string,
    addAsNew: boolean,
  ) => invoke<string>('SaveAccountCookie', plat, nickname, remark, secret, addAsNew),
  loginWithPassword: (plat: string, username: string, password: string) =>
    invoke<string>('LoginWithPassword', plat, username, password),
  sendSmsCode: (plat: string, phone: string) => invoke<void>('SendSmsCode', plat, phone),
  loginWithSms: (plat: string, code: string) => invoke<string>('LoginWithSms', plat, code),
  setPrimaryAccount: (plat: string, id: string) => invoke<void>('SetPrimaryAccount', plat, id),
  updateAccountRemark: (id: string, remark: string) => invoke<void>('UpdateAccountRemark', id, remark),
  deleteAccountById: (id: string) => invoke<void>('DeleteAccountByID', id),
  openWebLoginWindow: (plat: string) => invoke<void>('OpenWebLoginWindow', plat),
  openWebDriveWindow: (id: string) => invoke<void>('OpenWebDriveWindow', id),
  openCommunityWindow: (subPath = '') => invoke<void>('OpenCommunityWindow', subPath),
  openExternalUrl: (rawUrl: string) => invoke<void>('OpenExternalURL', rawUrl),
  addBookmark: (
    link: string,
    title: string,
    plat = '',
    pwd = '',
    category = '未分类',
    homeLabel = '',
    pinned = true,
  ) => invoke<Bookmark>('AddBookmark', link, title, plat, pwd, category, homeLabel, pinned),
  deleteBookmark: (id: string) => invoke<void>('DeleteBookmark', id),
  toggleBookmarkPin: (id: string) => invoke<void>('ToggleBookmarkPin', id),
  clearHistory: () => invoke<void>('ClearHistory'),
  removeHistory: (id: string) => invoke<void>('RemoveHistory', id),
  updateSettings: (next: Settings) => invoke<Settings>('UpdateSettings', next),
  resetProviderCaps: () => invoke<Settings>('ResetProviderCaps'),
  exportConfigJson: () => invoke<string>('ExportConfigJSON'),
  importConfigJson: (raw: string) => invoke<void>('ImportConfigJSON', raw),
  uploadWebdav: (url: string, user: string, password: string) =>
    invoke<void>('UploadWebDAV', url, user, password),
  restoreWebdav: (url: string, user: string, password: string) =>
    invoke<void>('RestoreWebDAV', url, user, password),
  listPlugins: () => invoke<InstalledPlugin[]>('ListPlugins'),
  togglePlugin: (id: string, enabled: boolean) => invoke<void>('TogglePlugin', id, enabled),
  installPluginScript: (id: string, name: string, version: string, script: string) =>
    invoke<InstalledPlugin>('InstallPluginScript', id, name, version, script),
  uninstallPlugin: (id: string) => invoke<void>('UninstallPlugin', id),
  rollbackPlugin: (id: string) => invoke<InstalledPlugin>('RollbackPlugin', id),
  addPluginSource: (name: string, indexUrl: string, mirror = '') =>
    invoke<void>('AddPluginSource', name, indexUrl, mirror),
  removePluginSource: (id: string) => invoke<void>('RemovePluginSource', id),
  fetchPluginMarket: (sourceId: string) => invoke<MarketIndex>('FetchPluginMarket', sourceId),
  fetchAnnouncements: () => invoke<Announcement[]>('FetchAnnouncements'),
  markAnnouncementRead: (id: string) => invoke<void>('MarkAnnouncementRead', id),
  getLogs: () => invoke<LogEntry[]>('GetLogs'),
  clearLogs: () => invoke<void>('ClearLogs'),
  exportLogsToClipboard: () => invoke<number>('ExportLogsToClipboard'),
  checkUpdate: () => invoke<UpdateInfoDTO>('CheckUpdate'),
  onEvent: <T = unknown>(name: string, handler: (payload: T) => void): (() => void) => {
    if (typeof window !== 'undefined' && typeof window.mygo?.on === 'function') {
      return window.mygo.on<T>(name, handler);
    }
    return () => {};
  },
};
