import { useCallback, useEffect, useMemo, useState } from 'react';
import { Theme } from '@astryxdesign/core/theme';
import { neutralTheme } from '@astryxdesign/theme-neutral/built';
import { AppShell } from '@astryxdesign/core/AppShell';
import {
  SideNav,
  SideNavHeading,
  SideNavItem,
  SideNavSection,
} from '@astryxdesign/core/SideNav';
import { NavIcon } from '@astryxdesign/core/NavIcon';
import { Icon } from '@astryxdesign/core/Icon';
import { Divider } from '@astryxdesign/core/Divider';
import { Badge } from '@astryxdesign/core/Badge';
import { StatusDot } from '@astryxdesign/core/StatusDot';
import { ToastViewport, useToast } from '@astryxdesign/core/Toast';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { Layout, LayoutContent, LayoutFooter } from '@astryxdesign/core/Layout';
import { HStack, VStack } from '@astryxdesign/core/Stack';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Button } from '@astryxdesign/core/Button';
import { Text } from '@astryxdesign/core/Text';
import { List, ListItem } from '@astryxdesign/core/List';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { Banner } from '@astryxdesign/core/Banner';
import {
  ArrowDownTrayIcon,
  BellIcon,
  ChatBubbleLeftRightIcon,
  CloudIcon,
  Cog6ToothIcon,
  CommandLineIcon,
  FolderOpenIcon,
  MoonIcon,
  PauseIcon,
  PlayIcon,
  PuzzlePieceIcon,
  SparklesIcon,
  SunIcon,
} from '@heroicons/react/24/outline';
import { api } from './api/mygo';
import type { Announcement, BootstrapDTO, Settings, TaskStatsDTO, TaskViewDTO, ThemeModeSetting } from './types';
import { formatSpeed } from './utils/format';
import { ResolvePage } from './pages/ResolvePage';
import { DrivePage } from './pages/DrivePage';
import { DownloadsPage } from './pages/DownloadsPage';
import { PluginsPage } from './pages/PluginsPage';
import { SettingsPage } from './pages/SettingsPage';

type NavTab = 'resolve' | 'drives' | 'downloads' | 'plugins' | 'settings';

function AppInner({
  themeMode,
  onChangeThemeMode,
}: {
  themeMode: ThemeModeSetting;
  onChangeThemeMode: (mode: ThemeModeSetting) => void;
}) {
  const showToast = useToast();
  const [boot, setBoot] = useState<BootstrapDTO | null>(null);
  const [tasks, setTasks] = useState<TaskViewDTO[]>([]);
  const [stats, setStats] = useState<TaskStatsDTO>({
    activeCount: 0,
    doneCount: 0,
    issueCount: 0,
    totalSpeed: 0,
    engineBackend: 'TurboDL',
    nativeLoaded: false,
    relayRunning: false,
    relayPort: 18799,
  });
  const [activeTab, setActiveTab] = useState<NavTab>('resolve');
  const [incomingLink, setIncomingLink] = useState('');

  // Global dialogs
  const [directOpen, setDirectOpen] = useState(false);
  const [directUrl, setDirectUrl] = useState('');
  const [directName, setDirectName] = useState('');
  const [directBusy, setDirectBusy] = useState(false);

  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdQuery, setCmdQuery] = useState('');

  const [annOpen, setAnnOpen] = useState(false);
  const [announcements, setAnnouncements] = useState<Announcement[]>([]);
  const [annLoading, setAnnLoading] = useState(false);

  const refreshBootstrap = useCallback(async () => {
    const data = await api.getBootstrap();
    setBoot(data);
    setTasks(data.tasks ?? []);
    setStats(data.stats);
    if (data.settings?.themeMode) {
      onChangeThemeMode(data.settings.themeMode);
    }
  }, [onChangeThemeMode]);

  const refreshTasks = useCallback(async () => {
    try {
      const snap = await api.getTasks();
      setTasks(snap.tasks ?? []);
      setStats(snap.stats);
    } catch {
      // ignore transient poll errors
    }
  }, []);

  useEffect(() => {
    refreshBootstrap().catch((err) => {
      showToast({ body: `初始化数据失败：${String(err)}`, type: 'error' });
    });
  }, [refreshBootstrap, showToast]);

  // 450ms task polling for smooth live progress & speed
  useEffect(() => {
    const timer = window.setInterval(() => {
      refreshTasks();
    }, 450);
    return () => window.clearInterval(timer);
  }, [refreshTasks]);

  // Subscribe to MyGo native events (relay push & WebView2 auto login)
  useEffect(() => {
    const offRelay = api.onEvent<{ url?: string; URL?: string }>('yunget:relay-link', (payload) => {
      const link = payload?.url || payload?.URL || '';
      if (link) {
        setIncomingLink(link);
        setActiveTab('resolve');
        showToast({ body: `收到浏览器伴侣推送链接：${link.slice(0, 48)}` });
      }
    });
    const offAcc = api.onEvent<{ platform?: string; nickname?: string }>(
      'yunget:account-updated',
      (payload) => {
        refreshBootstrap();
        showToast({ body: `已自动登录并保存：${payload?.nickname || payload?.platform || '网盘账号'}` });
      },
    );
    return () => {
      offRelay();
      offAcc();
    };
  }, [refreshBootstrap, showToast]);

  // Global Ctrl+K command palette shortcut
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdQuery('');
        setCmdOpen((open) => !open);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const handleSettingsChanged = useCallback(
    (next: Settings) => {
      setBoot((prev) => (prev ? { ...prev, settings: next } : prev));
      if (next.themeMode) {
        onChangeThemeMode(next.themeMode);
      }
    },
    [onChangeThemeMode],
  );

  const cycleTheme = async () => {
    const next: ThemeModeSetting =
      themeMode === 'light' ? 'dark' : themeMode === 'dark' ? 'system' : 'light';
    onChangeThemeMode(next);
    if (boot) {
      const saved = await api.updateSettings({ ...boot.settings, themeMode: next });
      setBoot((prev) => (prev ? { ...prev, settings: saved } : prev));
    }
  };

  const handleAddDirect = async () => {
    if (!directUrl.trim()) {
      showToast({ body: '请输入 HTTP / HTTPS / 磁力链接', type: 'error' });
      return;
    }
    setDirectBusy(true);
    try {
      await api.addDirectDownload(directUrl.trim(), directName.trim(), '');
      setDirectOpen(false);
      setDirectUrl('');
      setDirectName('');
      setActiveTab('downloads');
      await refreshTasks();
      showToast({ body: '已添加到 TurboDL 下载队列' });
    } catch (err) {
      showToast({ body: `新建下载失败：${String(err)}`, type: 'error' });
    } finally {
      setDirectBusy(false);
    }
  };

  const openAnnouncements = async () => {
    setAnnOpen(true);
    setAnnLoading(true);
    try {
      const list = await api.fetchAnnouncements();
      setAnnouncements(list ?? []);
    } catch (err) {
      showToast({ body: `拉取公告失败：${String(err)}`, type: 'error' });
    } finally {
      setAnnLoading(false);
    }
  };

  const loggedDriveCount = useMemo(
    () => (boot?.drives ?? []).filter((d) => d.supportsPersonalDrive && d.loggedIn).length,
    [boot],
  );

  const commandActions = useMemo(
    () => [
      { id: 'go-resolve', label: '前往：解析工作台', desc: '解析分享链接、视频与直链', run: () => setActiveTab('resolve') },
      { id: 'go-drives', label: '前往：网盘中心', desc: '管理 10+ 个人云盘、上传与分享', run: () => setActiveTab('drives') },
      { id: 'go-downloads', label: '前往：下载队列', desc: '查看实时传输速度与任务详情', run: () => setActiveTab('downloads') },
      { id: 'go-plugins', label: '前往：插件中心', desc: '管理 moejs L1 沙箱解析插件', run: () => setActiveTab('plugins') },
      { id: 'go-settings', label: '前往：系统设置', desc: '分网盘并发策略、代理、WebDAV 同步', run: () => setActiveTab('settings') },
      { id: 'new-direct', label: '新建直链 / 磁力下载', desc: '直接提交 HTTP/HTTPS/Magnet 链接', run: () => setDirectOpen(true) },
      { id: 'open-dir', label: '打开默认下载目录', desc: '在 Windows 资源管理器中定位', run: () => api.openDownloadDir() },
      { id: 'resume-all', label: '全部继续下载', desc: '恢复队列中全部暂停任务', run: () => api.resumeAll().then(refreshTasks) },
      { id: 'pause-all', label: '全部暂停下载', desc: '暂停当前正在传输的任务', run: () => api.pauseAll().then(refreshTasks) },
      { id: 'open-community', label: '打开云取官方社区', desc: '在独立内置窗口中访问社区', run: () => api.openCommunityWindow('') },
      { id: 'toggle-theme', label: '切换明暗主题', desc: `当前：${themeMode === 'dark' ? '深色' : themeMode === 'light' ? '浅色' : '跟随系统'}`, run: cycleTheme },
    ],
    [themeMode, refreshTasks],
  );

  const filteredCommands = useMemo(() => {
    const q = cmdQuery.trim().toLowerCase();
    if (!q) return commandActions;
    return commandActions.filter(
      (c) => c.label.toLowerCase().includes(q) || c.desc.toLowerCase().includes(q),
    );
  }, [commandActions, cmdQuery]);

  const themeLabel =
    themeMode === 'dark' ? '深色主题' : themeMode === 'light' ? '浅色主题' : '跟随系统';

  return (
    <>
      <AppShell
        contentPadding={0}
        sideNav={
          <SideNav
            collapsible
            resizable={{ defaultWidth: 244, minWidth: 210, maxWidth: 320 }}
            header={
              <SideNavHeading
                heading={`云取 YunGet ${boot?.version || '2.7.49'}`}
                icon={<NavIcon icon={<Icon icon={SparklesIcon} size="sm" />} />}
              />
            }
            footer={
              <SideNavSection title="运行状态" isHeaderHidden>
                <SideNavItem
                  label={themeLabel}
                  icon={themeMode === 'dark' ? MoonIcon : SunIcon}
                  onClick={cycleTheme}
                />
                <SideNavItem
                  label={stats.activeCount > 0 ? formatSpeed(stats.totalSpeed) : '引擎就绪'}
                  icon={ArrowDownTrayIcon}
                  endContent={
                    <StatusDot
                      variant={stats.nativeLoaded ? 'success' : 'accent'}
                      label={stats.engineBackend}
                    />
                  }
                  onClick={() => setActiveTab('downloads')}
                />
              </SideNavSection>
            }
          >
            <SideNavSection title="工作台" isHeaderHidden>
              <SideNavItem
                label="解析工作台"
                icon={SparklesIcon}
                isSelected={activeTab === 'resolve'}
                onClick={() => setActiveTab('resolve')}
              />
              <SideNavItem
                label="网盘中心"
                icon={CloudIcon}
                isSelected={activeTab === 'drives'}
                endContent={
                  loggedDriveCount > 0 ? (
                    <Badge label={`${loggedDriveCount}`} variant="success" />
                  ) : undefined
                }
                onClick={() => setActiveTab('drives')}
              />
              <SideNavItem
                label="下载队列"
                icon={ArrowDownTrayIcon}
                isSelected={activeTab === 'downloads'}
                endContent={
                  stats.activeCount > 0 ? (
                    <Badge label={`${stats.activeCount}`} variant="info" />
                  ) : undefined
                }
                onClick={() => setActiveTab('downloads')}
              />
              <SideNavItem
                label="插件中心"
                icon={PuzzlePieceIcon}
                isSelected={activeTab === 'plugins'}
                onClick={() => setActiveTab('plugins')}
              />
              <SideNavItem
                label="系统设置"
                icon={Cog6ToothIcon}
                isSelected={activeTab === 'settings'}
                onClick={() => setActiveTab('settings')}
              />
            </SideNavSection>

            <Divider />

            <SideNavSection title="快捷工具">
              <SideNavItem
                label="命令面板 (Ctrl+K)"
                icon={CommandLineIcon}
                onClick={() => {
                  setCmdQuery('');
                  setCmdOpen(true);
                }}
              />
              <SideNavItem
                label="官方公告"
                icon={BellIcon}
                onClick={openAnnouncements}
              />
              <SideNavItem
                label="云取官方社区"
                icon={ChatBubbleLeftRightIcon}
                onClick={() => api.openCommunityWindow('')}
              />
              <SideNavItem
                label="打开下载目录"
                icon={FolderOpenIcon}
                onClick={() => api.openDownloadDir()}
              />
            </SideNavSection>
          </SideNav>
        }
      >
        {!boot ? (
          <Layout height="fill">
            <LayoutContent padding={8}>
              <EmptyState title="正在初始化云取工作台..." description="正在加载本地设置与 TurboDL 引擎状态" />
            </LayoutContent>
          </Layout>
        ) : activeTab === 'resolve' ? (
          <ResolvePage
            bookmarks={boot.bookmarks ?? []}
            history={boot.history ?? []}
            incomingLink={incomingLink}
            onConsumeIncoming={() => setIncomingLink('')}
            onRefreshBootstrap={refreshBootstrap}
            onJumpToDownloads={() => setActiveTab('downloads')}
            onOpenDirectModal={() => setDirectOpen(true)}
          />
        ) : activeTab === 'drives' ? (
          <DrivePage
            drives={boot.drives ?? []}
            accounts={boot.accounts ?? []}
            webDrives={boot.webDrives ?? []}
            hideUnlogged={Boolean(boot.settings?.hideUnloggedDrives)}
            onRefreshBootstrap={refreshBootstrap}
            onJumpToDownloads={() => setActiveTab('downloads')}
          />
        ) : activeTab === 'downloads' ? (
          <DownloadsPage
            tasks={tasks}
            stats={stats}
            onRefreshTasks={refreshTasks}
            onOpenDirectModal={() => setDirectOpen(true)}
          />
        ) : activeTab === 'plugins' ? (
          <PluginsPage
            plugins={boot.plugins ?? []}
            sources={boot.pluginSources ?? []}
            onRefreshBootstrap={refreshBootstrap}
          />
        ) : (
          <SettingsPage
            version={boot.version}
            settings={boot.settings}
            providerPolicies={boot.providerPolicies ?? []}
            stats={stats}
            logs={boot.logs ?? []}
            communityUrl={boot.communityUrl}
            developerUrl={boot.developerUrl}
            dataDir={boot.dataDir}
            onSettingsChanged={handleSettingsChanged}
            onRefreshBootstrap={refreshBootstrap}
          />
        )}
      </AppShell>

      {/* 新建直链 / 磁力下载对话框 */}
      <Dialog isOpen={directOpen} onOpenChange={setDirectOpen} width={520} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="新建直链 / 磁力下载" onOpenChange={setDirectOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <VStack gap={3}>
                <TextInput
                  label="下载链接（HTTP / HTTPS / Magnet）"
                  placeholder="https://... 或 magnet:?xt=urn:btih:..."
                  value={directUrl}
                  onChange={setDirectUrl}
                  onEnter={handleAddDirect}
                  isRequired
                  hasAutoFocus
                  width="100%"
                />
                <TextInput
                  label="自定义文件名（可选）"
                  placeholder="留空自动识别文件名"
                  value={directName}
                  onChange={setDirectName}
                  onEnter={handleAddDirect}
                  width="100%"
                />
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setDirectOpen(false)} />
                <Button
                  label="开始下载"
                  variant="primary"
                  isLoading={directBusy}
                  onClick={handleAddDirect}
                />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* Ctrl+K 快捷命令面板 */}
      <Dialog isOpen={cmdOpen} onOpenChange={setCmdOpen} width={520} padding={0}>
        <Layout
          header={<DialogHeader title="快捷命令面板" subtitle="键盘 Ctrl+K 随时呼出" onOpenChange={setCmdOpen} hasDivider />}
          content={
            <LayoutContent padding={3}>
              <VStack gap={2}>
                <TextInput
                  label="搜索命令"
                  isLabelHidden
                  placeholder="输入页面名称或操作..."
                  value={cmdQuery}
                  onChange={setCmdQuery}
                  hasAutoFocus
                  hasClear
                  width="100%"
                />
                <List hasDividers density="compact" edge="outset">
                  {filteredCommands.map((c) => (
                    <ListItem
                      key={c.id}
                      label={c.label}
                      description={c.desc}
                      startContent={
                        <Icon
                          icon={
                            c.id === 'pause-all'
                              ? PauseIcon
                              : c.id === 'resume-all'
                                ? PlayIcon
                                : CommandLineIcon
                          }
                          size="sm"
                        />
                      }
                      onClick={() => {
                        setCmdOpen(false);
                        c.run();
                      }}
                    />
                  ))}
                </List>
              </VStack>
            </LayoutContent>
          }
        />
      </Dialog>

      {/* 官方公告对话框 */}
      <Dialog isOpen={annOpen} onOpenChange={setAnnOpen} width={560} padding={0}>
        <Layout
          header={<DialogHeader title="云取官方公告" onOpenChange={setAnnOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              {annLoading ? (
                <Text type="supporting" color="secondary">
                  正在拉取官方公告...
                </Text>
              ) : announcements.length === 0 ? (
                <EmptyState isCompact title="暂无公告" />
              ) : (
                <VStack gap={3}>
                  {announcements.map((a) => (
                    <Banner
                      key={a.id}
                      status={a.important ? 'warning' : 'info'}
                      title={`${a.title}（${a.date}）`}
                      description={a.body}
                    />
                  ))}
                </VStack>
              )}
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end">
                <Button label="知道了" variant="primary" onClick={() => setAnnOpen(false)} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      <ToastViewport position="bottomEnd" />
    </>
  );
}

export default function App() {
  const [themeMode, setThemeMode] = useState<ThemeModeSetting>('system');

  return (
    <Theme theme={neutralTheme} mode={themeMode}>
      <AppInner themeMode={themeMode} onChangeThemeMode={setThemeMode} />
    </Theme>
  );
}
