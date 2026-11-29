import { useState } from 'react';
import { Layout, LayoutContent, LayoutFooter, LayoutHeader, LayoutPanel } from '@astryxdesign/core/Layout';
import { HStack, StackItem, VStack } from '@astryxdesign/core/Stack';
import { Card } from '@astryxdesign/core/Card';
import { Heading } from '@astryxdesign/core/Heading';
import { Text } from '@astryxdesign/core/Text';
import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { TextInput } from '@astryxdesign/core/TextInput';
import { TextArea } from '@astryxdesign/core/TextArea';
import { Switch } from '@astryxdesign/core/Switch';
import { Selector } from '@astryxdesign/core/Selector';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { List, ListItem } from '@astryxdesign/core/List';
import { Badge } from '@astryxdesign/core/Badge';
import { Banner } from '@astryxdesign/core/Banner';
import { Divider } from '@astryxdesign/core/Divider';
import { MetadataList, MetadataListItem } from '@astryxdesign/core/MetadataList';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { useToast } from '@astryxdesign/core/Toast';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  CloudArrowUpIcon,
  CpuChipIcon,
  DocumentDuplicateIcon,
  DocumentTextIcon,
  FolderOpenIcon,
  GlobeAltIcon,
  InformationCircleIcon,
  LinkIcon,
  PaintBrushIcon,
  ShieldCheckIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import { api } from '../api/mygo';
import type {
  LogEntry,
  ProviderPolicyDTO,
  Settings,
  TaskStatsDTO,
  ThemeModeSetting,
  UpdateInfoDTO,
} from '../types';

interface SettingsPageProps {
  version: string;
  settings: Settings;
  providerPolicies: ProviderPolicyDTO[];
  stats: TaskStatsDTO;
  logs: LogEntry[];
  communityUrl: string;
  developerUrl: string;
  dataDir: string;
  onSettingsChanged: (next: Settings) => void;
  onRefreshBootstrap: () => Promise<void>;
}

type SettingsSection =
  | 'download'
  | 'providers'
  | 'engine'
  | 'network'
  | 'sync'
  | 'relay'
  | 'appearance'
  | 'logs'
  | 'about';

const SECTIONS: { key: SettingsSection; label: string; icon: typeof ArrowDownTrayIcon }[] = [
  { key: 'download', label: '下载与常规', icon: ArrowDownTrayIcon },
  { key: 'providers', label: '分网盘安全策略', icon: ShieldCheckIcon },
  { key: 'engine', label: '引擎高级参数', icon: CpuChipIcon },
  { key: 'network', label: '网络与代理', icon: GlobeAltIcon },
  { key: 'sync', label: '同步与备份', icon: CloudArrowUpIcon },
  { key: 'relay', label: '浏览器伴侣中继', icon: LinkIcon },
  { key: 'appearance', label: '外观与偏好', icon: PaintBrushIcon },
  { key: 'logs', label: '日志与诊断', icon: DocumentTextIcon },
  { key: 'about', label: '更新与关于', icon: InformationCircleIcon },
];

export function SettingsPage({
  version,
  settings,
  providerPolicies,
  stats,
  logs,
  communityUrl,
  developerUrl,
  dataDir,
  onSettingsChanged,
  onRefreshBootstrap,
}: SettingsPageProps) {
  const showToast = useToast();
  const [section, setSection] = useState<SettingsSection>('download');
  const [saving, setSaving] = useState(false);

  // Sync / WebDAV inputs
  const [webdavUrl, setWebdavUrl] = useState(settings.webdavUrl || '');
  const [webdavUser, setWebdavUser] = useState(settings.webdavUser || '');
  const [webdavPass, setWebdavPass] = useState('');
  const [syncBusy, setSyncBusy] = useState(false);

  // Config JSON import dialog
  const [importOpen, setImportOpen] = useState(false);
  const [importJson, setImportJson] = useState('');

  // Update check
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfoDTO | null>(null);

  // Logs filter
  const [logLevel, setLogLevel] = useState<'ALL' | 'INFO' | 'WARN' | 'ERROR'>('ALL');
  const [liveLogs, setLiveLogs] = useState<LogEntry[]>(logs);

  const patchSettings = async (patch: Partial<Settings>, toastMsg?: string) => {
    setSaving(true);
    try {
      const merged: Settings = { ...settings, ...patch };
      const saved = await api.updateSettings(merged);
      onSettingsChanged(saved);
      if (toastMsg) showToast({ body: toastMsg });
    } catch (err) {
      showToast({ body: `保存设置失败：${String(err)}`, type: 'error' });
    } finally {
      setSaving(false);
    }
  };

  const handlePickDownloadDir = async () => {
    try {
      const dir = await api.pickDownloadDir();
      if (dir) {
        await patchSettings({ downloadDir: dir }, `下载目录已切换至 ${dir}`);
      }
    } catch (err) {
      showToast({ body: `选择目录失败：${String(err)}`, type: 'error' });
    }
  };

  const handleProviderOverride = async (key: string, val: number) => {
    const nextOverrides = { ...(settings.providerThreadOverrides || {}) };
    if (val < 0) {
      delete nextOverrides[key];
    } else {
      nextOverrides[key] = val;
    }
    await patchSettings({ providerThreadOverrides: nextOverrides }, '已更新分网盘线程策略');
    await onRefreshBootstrap();
  };

  const handleResetCaps = async () => {
    const saved = await api.resetProviderCaps();
    onSettingsChanged(saved);
    await onRefreshBootstrap();
    showToast({ body: '已恢复全部分网盘默认安全并发上限' });
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const info = await api.checkUpdate();
      setUpdateInfo(info);
      showToast({
        body: info.hasUpdate
          ? `发现新版本 v${info.latestVersion}`
          : `当前 v${info.currentVersion} 已是最新版本`,
      });
    } catch (err) {
      showToast({ body: `检查更新失败：${String(err)}`, type: 'error' });
    } finally {
      setCheckingUpdate(false);
    }
  };

  const filteredLogs = (liveLogs.length > 0 ? liveLogs : logs).filter(
    (l) => logLevel === 'ALL' || l.level.toUpperCase() === logLevel,
  );

  return (
    <Layout
      height="fill"
      start={
        <LayoutPanel width={220} hasDivider padding={3} label="设置分类">
          <VStack gap={2}>
            <Heading level={4}>系统设置</Heading>
            <List density="compact" edge="outset">
              {SECTIONS.map((s) => (
                <ListItem
                  key={s.key}
                  label={s.label}
                  isSelected={section === s.key}
                  startContent={<Icon icon={s.icon} size="sm" />}
                  onClick={() => setSection(s.key)}
                />
              ))}
            </List>
          </VStack>
        </LayoutPanel>
      }
      content={
        <LayoutContent padding={5}>
          <VStack gap={4} maxWidth={780}>
            {section === 'download' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>下载与常规</Heading>
                  <Text type="supporting" color="secondary">
                    配置下载存储路径、全局并发度、限速与桌面驻留行为（修改即刻保存生效）
                  </Text>
                </VStack>

                <Card padding={4}>
                  <VStack gap={4}>
                    <HStack gap={2} vAlign="end">
                      <StackItem size="fill">
                        <TextInput
                          label="默认下载目录"
                          value={settings.downloadDir}
                          onChange={(v) => patchSettings({ downloadDir: v })}
                          width="100%"
                        />
                      </StackItem>
                      <Button
                        label="浏览目录"
                        variant="secondary"
                        icon={<Icon icon={FolderOpenIcon} size="sm" />}
                        onClick={handlePickDownloadDir}
                      />
                    </HStack>

                    <HStack gap={3}>
                      <StackItem size="fill">
                        <Selector
                          label="同时最大下载任务数"
                          value={String(settings.maxConcurrentTasks || 4)}
                          onChange={(v) => v && patchSettings({ maxConcurrentTasks: Number(v) }, '已更新同时任务数')}
                          options={['1', '2', '3', '4', '6', '8', '12'].map((n) => ({
                            value: n,
                            label: `${n} 个并行任务`,
                          }))}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <Selector
                          label="全局默认并发线程数"
                          value={String(settings.globalThreads || 64)}
                          onChange={(v) => v && patchSettings({ globalThreads: Number(v) }, '已更新全局线程数')}
                          options={[
                            { value: '4', label: '4 线程（保守）' },
                            { value: '8', label: '8 线程' },
                            { value: '16', label: '16 线程（均衡）' },
                            { value: '32', label: '32 线程（高速）' },
                            { value: '64', label: '64 线程（推荐）' },
                            { value: '128', label: '128 线程（极速）' },
                            { value: '256', label: '256 线程' },
                            { value: '512', label: '512 线程（原生满血）' },
                          ]}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>

                    <HStack gap={3}>
                      <StackItem size="fill">
                        <TextInput
                          label="全局限速（MB/s，0 为不限速）"
                          value={String(settings.speedLimitMbPerSec ?? 0)}
                          onChange={(v) => {
                            const num = Number(v);
                            if (!Number.isNaN(num) && num >= 0) {
                              patchSettings({ speedLimitMbPerSec: num });
                            }
                          }}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <Selector
                          label="同名文件冲突策略"
                          value={settings.conflictPolicy || 'rename'}
                          onChange={(v) => v && patchSettings({ conflictPolicy: v }, '已更新冲突策略')}
                          options={[
                            { value: 'rename', label: '自动重命名保留两份' },
                            { value: 'overwrite', label: '直接覆盖旧文件' },
                            { value: 'skip', label: '跳过已存在文件' },
                          ]}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>

                    <Divider />

                    <Switch
                      label="失败任务自动重试"
                      description="遇到临时网络波动或 5xx 错误自动按退避策略重试"
                      value={Boolean(settings.autoRetryFailed)}
                      onChange={(v) => patchSettings({ autoRetryFailed: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="下载期间阻止系统休眠"
                      description="活跃任务传输期间保持 Windows 唤醒"
                      value={Boolean(settings.preventSleepWhileDownloading)}
                      onChange={(v) => patchSettings({ preventSleepWhileDownloading: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="关闭窗口时最小化到系统托盘"
                      value={Boolean(settings.minimizeToTray)}
                      onChange={(v) => patchSettings({ minimizeToTray: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="下载完成发送桌面通知"
                      value={Boolean(settings.systemNotifications)}
                      onChange={(v) => patchSettings({ systemNotifications: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="自动监听剪贴板分享链接"
                      value={Boolean(settings.clipboardMonitor)}
                      onChange={(v) => patchSettings({ clipboardMonitor: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                  </VStack>
                </Card>
              </>
            )}

            {section === 'providers' && (
              <>
                <HStack hAlign="between" vAlign="center">
                  <VStack gap={0.5}>
                    <Heading level={2}>分网盘安全策略</Heading>
                    <Text type="supporting" color="secondary">
                      自动按网盘风控特征限制最大并发连接数（如百度默认 4 线程、迅雷 8 线程），降低限速与封号风险
                    </Text>
                  </VStack>
                  <Button
                    label="恢复默认安全上限"
                    variant="secondary"
                    size="sm"
                    onClick={handleResetCaps}
                  />
                </HStack>

                <Card padding={4}>
                  <VStack gap={3}>
                    <Switch
                      label="启用分网盘安全并发保护"
                      description="关闭后所有网盘将直接采用全局线程上限（请谨慎）"
                      value={Boolean(settings.providerSafeCapEnabled)}
                      onChange={(v) => patchSettings({ providerSafeCapEnabled: v }, '已更新保护开关')}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Divider />
                    <VStack gap={3}>
                      {providerPolicies.map((p) => {
                        const ov = settings.providerThreadOverrides?.[p.key];
                        const curValue = ov === undefined ? 'default' : String(ov);
                        return (
                          <HStack key={p.key} hAlign="between" vAlign="center" gap={3}>
                            <VStack gap={0.5}>
                              <HStack gap={1.5} vAlign="center">
                                <Text type="body" weight="semibold">
                                  {p.displayName}
                                </Text>
                                {p.strictThrottle && <Badge label="严控限流" variant="warning" />}
                              </HStack>
                              <Text type="supporting" color="secondary">
                                推荐安全上限：{p.defaultSafeCap} 线程
                              </Text>
                            </VStack>
                            <Selector
                              label={`${p.displayName} 并发上限`}
                              isLabelHidden
                              size="sm"
                              width={170}
                              value={curValue}
                              onChange={(v) => {
                                if (!v) return;
                                handleProviderOverride(p.key, v === 'default' ? -1 : Number(v));
                              }}
                              options={[
                                { value: 'default', label: `安全默认 (${p.defaultSafeCap})` },
                                { value: '0', label: '跟随全局线程' },
                                { value: '2', label: '2 线程' },
                                { value: '4', label: '4 线程' },
                                { value: '8', label: '8 线程' },
                                { value: '16', label: '16 线程' },
                                { value: '32', label: '32 线程' },
                                { value: '64', label: '64 线程' },
                              ]}
                            />
                          </HStack>
                        );
                      })}
                    </VStack>
                  </VStack>
                </Card>
              </>
            )}

            {section === 'engine' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>引擎高级参数</Heading>
                  <Text type="supporting" color="secondary">
                    当前内核：{stats.engineBackend}（{stats.nativeLoaded ? 'C++20 原生库已就绪' : '纯 Go 兜底模式'}）
                  </Text>
                </VStack>
                <Card padding={4}>
                  <VStack gap={4}>
                    <HStack gap={3}>
                      <StackItem size="fill">
                        <Selector
                          label="HTTP 协议协商策略"
                          value={String(settings.httpPolicy ?? 0)}
                          onChange={(v) => v && patchSettings({ httpPolicy: Number(v) }, '已更新协议策略')}
                          options={[
                            { value: '0', label: '自动协商（推荐）' },
                            { value: '1', label: '强制 HTTP/1.1' },
                            { value: '2', label: '优先 HTTP/2' },
                            { value: '3', label: '优先 HTTP/3 (QUIC)' },
                          ]}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="失败重试次数"
                          value={String(settings.retryCount ?? 3)}
                          onChange={(v) => {
                            const n = Number(v);
                            if (!Number.isNaN(n) && n >= 0 && n <= 20) patchSettings({ retryCount: n });
                          }}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                    <HStack gap={3}>
                      <StackItem size="fill">
                        <TextInput
                          label="连接超时（秒）"
                          value={String(settings.connectTimeoutSec ?? 15)}
                          onChange={(v) => {
                            const n = Number(v);
                            if (!Number.isNaN(n) && n > 0) patchSettings({ connectTimeoutSec: n });
                          }}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="读取超时（秒）"
                          value={String(settings.readTimeoutSec ?? 30)}
                          onChange={(v) => {
                            const n = Number(v);
                            if (!Number.isNaN(n) && n > 0) patchSettings({ readTimeoutSec: n });
                          }}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                    <Divider />
                    <Switch
                      label="连接池预热"
                      description="提前建立 TLS 握手以降低高并发分片启动延迟"
                      value={Boolean(settings.prewarmConnections)}
                      onChange={(v) => patchSettings({ prewarmConnections: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="动态分片拆分与尾部窃取（Tail Stealing）"
                      description="空闲线程自动接管慢速尾部区块，缩短大文件收尾时间"
                      value={Boolean(settings.dynamicSplit)}
                      onChange={(v) => patchSettings({ dynamicSplit: v, tailStealing: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="慢启动渐进加压"
                      value={Boolean(settings.slowStartEnabled)}
                      onChange={(v) => patchSettings({ slowStartEnabled: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="自适应吞吐调控"
                      value={Boolean(settings.adaptiveThroughput)}
                      onChange={(v) => patchSettings({ adaptiveThroughput: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="忽略自签名 SSL 证书（仅内网/调试）"
                      value={Boolean(settings.ignoreSslCert)}
                      onChange={(v) => patchSettings({ ignoreSslCert: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                  </VStack>
                </Card>
              </>
            )}

            {section === 'network' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>网络与代理</Heading>
                  <Text type="supporting" color="secondary">
                    自定义出站代理、DNS-over-HTTPS、GitHub 下载加速镜像与 SFTP 认证参数
                  </Text>
                </VStack>
                <Card padding={4}>
                  <VStack gap={3}>
                    <TextInput
                      label="HTTP / SOCKS5 代理地址"
                      placeholder="例如：http://127.0.0.1:7897（留空跟随系统直连）"
                      value={settings.proxyUrl}
                      onChange={(v) => patchSettings({ proxyUrl: v })}
                      width="100%"
                    />
                    <TextInput
                      label="DoH（DNS over HTTPS）端点"
                      placeholder="例如：https://dns.alidns.com/dns-query"
                      value={settings.dohUrl}
                      onChange={(v) => patchSettings({ dohUrl: v })}
                      width="100%"
                    />
                    <TextInput
                      label="GitHub 加速镜像前缀"
                      placeholder="例如：https://gh-proxy.com/"
                      value={settings.githubMirrorPrefix}
                      onChange={(v) => patchSettings({ githubMirrorPrefix: v })}
                      width="100%"
                    />
                    <Divider />
                    <Heading level={4}>SFTP 传输认证（可选）</Heading>
                    <HStack gap={2}>
                      <StackItem size="fill">
                        <TextInput
                          label="SFTP 用户名"
                          value={settings.sftpUsername}
                          onChange={(v) => patchSettings({ sftpUsername: v })}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="SFTP 密码"
                          type="password"
                          value={settings.sftpPassword}
                          onChange={(v) => patchSettings({ sftpPassword: v })}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                  </VStack>
                </Card>
              </>
            )}

            {section === 'sync' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>同步与备份</Heading>
                  <Text type="supporting" color="secondary">
                    支持 WebDAV 加密云同步（与安卓版云取互通）以及本地 JSON 配置导入导出
                  </Text>
                </VStack>

                <Card padding={4}>
                  <VStack gap={3}>
                    <Heading level={4}>WebDAV 云端加密同步</Heading>
                    <TextInput
                      label="WebDAV 服务器地址"
                      placeholder="https://dav.jianguoyun.com/dav/YunGet/"
                      value={webdavUrl}
                      onChange={setWebdavUrl}
                      width="100%"
                    />
                    <HStack gap={2}>
                      <StackItem size="fill">
                        <TextInput
                          label="账号"
                          value={webdavUser}
                          onChange={setWebdavUser}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="应用密码"
                          type="password"
                          placeholder="输入密码用于上传或恢复"
                          value={webdavPass}
                          onChange={setWebdavPass}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                    <HStack gap={2}>
                      <Button
                        label="上传备份至 WebDAV"
                        variant="primary"
                        isLoading={syncBusy}
                        onClick={async () => {
                          setSyncBusy(true);
                          try {
                            await api.uploadWebdav(webdavUrl, webdavUser, webdavPass);
                            await patchSettings({ webdavUrl, webdavUser });
                            showToast({ body: '已将加密配置与凭据备份上传到 WebDAV' });
                          } catch (e) {
                            showToast({ body: `WebDAV 上传失败：${String(e)}`, type: 'error' });
                          } finally {
                            setSyncBusy(false);
                          }
                        }}
                      />
                      <Button
                        label="从 WebDAV 恢复"
                        variant="secondary"
                        isLoading={syncBusy}
                        onClick={async () => {
                          setSyncBusy(true);
                          try {
                            await api.restoreWebdav(webdavUrl, webdavUser, webdavPass);
                            await onRefreshBootstrap();
                            showToast({ body: '已从 WebDAV 恢复全部设置与账号' });
                          } catch (e) {
                            showToast({ body: `WebDAV 恢复失败：${String(e)}`, type: 'error' });
                          } finally {
                            setSyncBusy(false);
                          }
                        }}
                      />
                    </HStack>
                  </VStack>
                </Card>

                <Card padding={4}>
                  <VStack gap={3}>
                    <Heading level={4}>本地配置 JSON 导入 / 导出</Heading>
                    <HStack gap={2}>
                      <Button
                        label="复制导出配置 JSON"
                        variant="secondary"
                        icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                        onClick={async () => {
                          const raw = await api.exportConfigJson();
                          await api.writeClipboard(raw);
                          showToast({ body: '已复制当前配置 JSON 到剪贴板' });
                        }}
                      />
                      <Button
                        label="导入配置 JSON"
                        variant="secondary"
                        onClick={() => setImportOpen(true)}
                      />
                    </HStack>
                  </VStack>
                </Card>
              </>
            )}

            {section === 'relay' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>浏览器伴侣中继</Heading>
                  <Text type="supporting" color="secondary">
                    接收 Chrome/Edge 伴侣扩展与安卓端推送的链接，自动唤起桌面端解析下载
                  </Text>
                </VStack>
                <Card padding={4}>
                  <VStack gap={3}>
                    <Switch
                      label="启用本地中继服务"
                      description={
                        stats.relayRunning
                          ? `运行中：http://127.0.0.1:${stats.relayPort}`
                          : '未运行'
                      }
                      value={Boolean(settings.relayEnabled)}
                      onChange={(v) => patchSettings({ relayEnabled: v }, v ? '已启动中继服务' : '已停止中继服务')}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <HStack gap={2}>
                      <StackItem size="fill">
                        <TextInput
                          label="监听端口"
                          value={String(settings.relayPort || 18799)}
                          onChange={(v) => {
                            const p = Number(v);
                            if (!Number.isNaN(p) && p >= 1024 && p <= 65535) {
                              patchSettings({ relayPort: p });
                            }
                          }}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="局域网访问 Token（可选）"
                          value={settings.relayToken}
                          onChange={(v) => patchSettings({ relayToken: v })}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                    <Switch
                      label="允许局域网设备（安卓端云取）推送任务"
                      value={Boolean(settings.relayAllowLan)}
                      onChange={(v) => patchSettings({ relayAllowLan: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                  </VStack>
                </Card>
              </>
            )}

            {section === 'appearance' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>外观与偏好</Heading>
                  <Text type="supporting" color="secondary">
                    基于 Astryx Design System 原生明暗主题与界面密度偏好
                  </Text>
                </VStack>
                <Card padding={4}>
                  <VStack gap={4}>
                    <VStack gap={1.5}>
                      <Text type="body" weight="semibold">
                        主题外观模式
                      </Text>
                      <SegmentedControl
                        label="主题模式"
                        value={settings.themeMode || 'system'}
                        onChange={(v) =>
                          patchSettings({ themeMode: v as ThemeModeSetting }, '已切换主题模式')
                        }
                      >
                        <SegmentedControlItem label="跟随系统" value="system" />
                        <SegmentedControlItem label="浅色模式" value="light" />
                        <SegmentedControlItem label="深色模式" value="dark" />
                      </SegmentedControl>
                    </VStack>
                    <Divider />
                    <Switch
                      label="在网盘列表中隐藏未登录平台"
                      value={Boolean(settings.hideUnloggedDrives)}
                      onChange={(v) => patchSettings({ hideUnloggedDrives: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="允许长文件名多行换行显示"
                      value={Boolean(settings.fileNameMultiLine)}
                      onChange={(v) => patchSettings({ fileNameMultiLine: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                    <Switch
                      label="发送匿名使用统计（不含任何链接或账号信息）"
                      value={Boolean(settings.anonymousAnalyticsEnabled)}
                      onChange={(v) => patchSettings({ anonymousAnalyticsEnabled: v })}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                  </VStack>
                </Card>
              </>
            )}

            {section === 'logs' && (
              <>
                <HStack hAlign="between" vAlign="center">
                  <VStack gap={0.5}>
                    <Heading level={2}>实时日志与诊断</Heading>
                    <Text type="supporting" color="secondary">
                      最近 {filteredLogs.length} 条运行日志（已脱敏，不含 Cookie/Token）
                    </Text>
                  </VStack>
                  <HStack gap={1.5}>
                    <Button
                      label="刷新"
                      size="sm"
                      variant="secondary"
                      icon={<Icon icon={ArrowPathIcon} size="sm" />}
                      onClick={async () => setLiveLogs(await api.getLogs())}
                    />
                    <Button
                      label="复制全部"
                      size="sm"
                      variant="secondary"
                      icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                      onClick={async () => {
                        const n = await api.exportLogsToClipboard();
                        showToast({ body: `已复制 ${n} 条日志到剪贴板` });
                      }}
                    />
                    <Button
                      label="清空"
                      size="sm"
                      variant="ghost"
                      icon={<Icon icon={TrashIcon} size="sm" />}
                      onClick={async () => {
                        await api.clearLogs();
                        setLiveLogs([]);
                        showToast({ body: '已清空运行日志' });
                      }}
                    />
                  </HStack>
                </HStack>

                <SegmentedControl
                  label="日志级别过滤"
                  size="sm"
                  value={logLevel}
                  onChange={(v) => setLogLevel(v as 'ALL' | 'INFO' | 'WARN' | 'ERROR')}
                >
                  <SegmentedControlItem label="全部" value="ALL" />
                  <SegmentedControlItem label="INFO" value="INFO" />
                  <SegmentedControlItem label="WARN" value="WARN" />
                  <SegmentedControlItem label="ERROR" value="ERROR" />
                </SegmentedControl>

                <Card padding={3}>
                  <List hasDividers density="compact" edge="flush">
                    {filteredLogs.slice(0, 80).map((l, idx) => (
                      <ListItem
                        key={`${l.time}-${idx}`}
                        label={l.message}
                        description={`${l.time} · ${l.category}`}
                        endContent={
                          <Badge
                            label={l.level}
                            variant={
                              l.level === 'ERROR'
                                ? 'error'
                                : l.level === 'WARN'
                                  ? 'warning'
                                  : 'neutral'
                            }
                          />
                        }
                      />
                    ))}
                  </List>
                </Card>
              </>
            )}

            {section === 'about' && (
              <>
                <VStack gap={0.5}>
                  <Heading level={2}>更新与关于</Heading>
                  <Text type="supporting" color="secondary">
                    云取 YunGet Windows 桌面版 · Astryx Design System + MyGo + TurboDL C++20
                  </Text>
                </VStack>

                <Card padding={4}>
                  <VStack gap={4}>
                    <MetadataList>
                      <MetadataListItem label="当前版本">v{version}</MetadataListItem>
                      <MetadataListItem label="下载内核">{stats.engineBackend}</MetadataListItem>
                      <MetadataListItem label="数据目录">{dataDir}</MetadataListItem>
                      <MetadataListItem label="官方网站">https://yunget.yunl.us.ci/</MetadataListItem>
                      <MetadataListItem label="官方社区">{communityUrl}</MetadataListItem>
                    </MetadataList>

                    {updateInfo && (
                      <Banner
                        status={updateInfo.hasUpdate ? 'info' : 'success'}
                        title={
                          updateInfo.hasUpdate
                            ? `发现新版本 v${updateInfo.latestVersion}`
                            : `当前已是最新版本 v${updateInfo.currentVersion}`
                        }
                        description={updateInfo.notes?.slice(0, 200)}
                      />
                    )}

                    <HStack gap={2} wrap="wrap">
                      <Button
                        label="检查新版本"
                        variant="primary"
                        isLoading={checkingUpdate}
                        onClick={handleCheckUpdate}
                      />
                      <Button
                        label="访问云取官网"
                        variant="secondary"
                        onClick={() => api.openExternalUrl('https://yunget.yunl.us.ci/')}
                      />
                      <Button
                        label="打开官方社区"
                        variant="secondary"
                        onClick={() => api.openCommunityWindow('')}
                      />
                      <Button
                        label="开发者后台 (/admin)"
                        variant="ghost"
                        onClick={() => api.openCommunityWindow(developerUrl)}
                      />
                    </HStack>
                  </VStack>
                </Card>
              </>
            )}

            {saving && (
              <Text type="supporting" color="secondary">
                正在保存设置...
              </Text>
            )}
          </VStack>
        </LayoutContent>
      }
    >
      {/* 导入 JSON 对话框 */}
      <Dialog isOpen={importOpen} onOpenChange={setImportOpen} width={540} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="导入配置 JSON" onOpenChange={setImportOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <TextArea
                label="粘贴此前导出的配置 JSON"
                value={importJson}
                onChange={setImportJson}
                rows={8}
                width="100%"
              />
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setImportOpen(false)} />
                <Button
                  label="确认导入"
                  variant="primary"
                  onClick={async () => {
                    try {
                      await api.importConfigJson(importJson);
                      setImportOpen(false);
                      setImportJson('');
                      await onRefreshBootstrap();
                      showToast({ body: '已成功导入配置' });
                    } catch (e) {
                      showToast({ body: `导入失败：${String(e)}`, type: 'error' });
                    }
                  }}
                />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>
    </Layout>
  );
}
