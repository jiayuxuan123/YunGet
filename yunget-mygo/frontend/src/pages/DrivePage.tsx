import { useEffect, useMemo, useState } from 'react';
import { Layout, LayoutContent, LayoutFooter, LayoutHeader, LayoutPanel } from '@astryxdesign/core/Layout';
import { HStack, StackItem, VStack } from '@astryxdesign/core/Stack';
import { Heading } from '@astryxdesign/core/Heading';
import { Text } from '@astryxdesign/core/Text';
import { Button } from '@astryxdesign/core/Button';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Icon } from '@astryxdesign/core/Icon';
import { TextInput } from '@astryxdesign/core/TextInput';
import { TextArea } from '@astryxdesign/core/TextArea';
import { Badge } from '@astryxdesign/core/Badge';
import { StatusDot } from '@astryxdesign/core/StatusDot';
import { ProgressBar } from '@astryxdesign/core/ProgressBar';
import { Divider } from '@astryxdesign/core/Divider';
import { Toolbar } from '@astryxdesign/core/Toolbar';
import { Breadcrumbs, BreadcrumbItem } from '@astryxdesign/core/Breadcrumbs';
import { List, ListItem } from '@astryxdesign/core/List';
import { Table, pixel, proportional, type TableColumn } from '@astryxdesign/core/Table';
import { MetadataList, MetadataListItem } from '@astryxdesign/core/MetadataList';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Switch } from '@astryxdesign/core/Switch';
import { useToast } from '@astryxdesign/core/Toast';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  ArrowUpTrayIcon,
  CloudIcon,
  DocumentIcon,
  FolderIcon,
  FolderPlusIcon,
  GlobeAltIcon,
  KeyIcon,
  LinkIcon,
  PencilSquareIcon,
  ShareIcon,
  TrashIcon,
  UserCircleIcon,
} from '@heroicons/react/24/outline';
import { api } from '../api/mygo';
import type { Account, DriveKindDTO, ResolvedItem, ShareCreatedResult, WebDriveDTO } from '../types';
import { formatBytes } from '../utils/format';

interface DrivePageProps {
  drives: DriveKindDTO[];
  accounts: Account[];
  webDrives: WebDriveDTO[];
  hideUnlogged: boolean;
  onRefreshBootstrap: () => Promise<void>;
  onJumpToDownloads: () => void;
}

interface Crumb {
  id: string;
  name: string;
}

export function DrivePage({
  drives,
  accounts,
  webDrives,
  hideUnlogged,
  onRefreshBootstrap,
  onJumpToDownloads,
}: DrivePageProps) {
  const showToast = useToast();
  const personalDrives = useMemo(
    () =>
      drives.filter(
        (d) => d.supportsPersonalDrive && (!hideUnlogged || d.loggedIn),
      ),
    [drives, hideUnlogged],
  );
  const credentialPlatforms = useMemo(
    () => drives.filter((d) => !d.supportsPersonalDrive),
    [drives],
  );

  const [activeKey, setActiveKey] = useState<string>(() => {
    const firstLogged = drives.find((d) => d.supportsPersonalDrive && d.loggedIn);
    return firstLogged?.key || drives[0]?.key || 'quark';
  });
  const activeDrive = useMemo(
    () => drives.find((d) => d.key === activeKey) ?? drives[0],
    [drives, activeKey],
  );
  const activeAccounts = useMemo(
    () => accounts.filter((a) => a.platform === activeKey),
    [accounts, activeKey],
  );

  const [crumbs, setCrumbs] = useState<Crumb[]>([{ id: '', name: '根目录' }]);
  const [keyword, setKeyword] = useState('');
  const [items, setItems] = useState<ResolvedItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [selectedItem, setSelectedItem] = useState<ResolvedItem | null>(null);

  // Dialogs
  const [accountOpen, setAccountOpen] = useState(false);
  const [authMode, setAuthMode] = useState<'web' | 'cookie' | 'password' | 'accounts'>('web');
  const [cookieNick, setCookieNick] = useState('');
  const [cookieRemark, setCookieRemark] = useState('');
  const [cookieSecret, setCookieSecret] = useState('');
  const [addAsNew, setAddAsNew] = useState(false);
  const [pwdUser, setPwdUser] = useState('');
  const [pwdPass, setPwdPass] = useState('');
  const [authBusy, setAuthBusy] = useState(false);

  const [mkdirOpen, setMkdirOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');

  const [renameOpen, setRenameOpen] = useState(false);
  const [renameVal, setRenameVal] = useState('');

  const [shareOpen, setShareOpen] = useState(false);
  const [sharePwd, setSharePwd] = useState('');
  const [shareResult, setShareResult] = useState<ShareCreatedResult | null>(null);

  const currentParentId = crumbs[crumbs.length - 1]?.id ?? '';

  const loadDirectory = async (plat: string, parentId: string, kw: string) => {
    const drive = drives.find((d) => d.key === plat);
    if (!drive?.supportsPersonalDrive || !drive.loggedIn) {
      setItems([]);
      setSelectedItem(null);
      return;
    }
    setLoading(true);
    try {
      const res = await api.listDriveDir(plat, parentId, kw);
      setItems(res.items ?? []);
      setSelectedItem(null);
    } catch (err) {
      showToast({ body: `读取目录失败：${String(err)}`, type: 'error' });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    setCrumbs([{ id: '', name: '根目录' }]);
    setKeyword('');
    loadDirectory(activeKey, '', '');
  }, [activeKey, activeDrive?.loggedIn]);

  const enterFolder = (item: ResolvedItem) => {
    const next = [...crumbs, { id: item.id, name: item.name }];
    setCrumbs(next);
    loadDirectory(activeKey, item.id, '');
  };

  const jumpCrumb = (idx: number) => {
    const next = crumbs.slice(0, idx + 1);
    setCrumbs(next);
    loadDirectory(activeKey, next[next.length - 1].id, '');
  };

  const handleDownloadItem = async (item: ResolvedItem) => {
    try {
      const n = await api.enqueueItems([item], '');
      showToast({ body: `已提交 ${n} 个文件到下载队列` });
      onJumpToDownloads();
    } catch (err) {
      showToast({ body: `提交下载失败：${String(err)}`, type: 'error' });
    }
  };

  const handleUpload = async () => {
    try {
      const msg = await api.uploadLocalFile(activeKey, currentParentId);
      if (msg) {
        showToast({ body: `上传完成：${msg}` });
        await loadDirectory(activeKey, currentParentId, keyword);
      }
    } catch (err) {
      showToast({ body: `上传失败：${String(err)}`, type: 'error' });
    }
  };

  const handleCreateFolder = async () => {
    if (!newFolderName.trim()) return;
    try {
      await api.createFolder(activeKey, currentParentId, newFolderName.trim());
      setMkdirOpen(false);
      setNewFolderName('');
      showToast({ body: '已新建文件夹' });
      await loadDirectory(activeKey, currentParentId, keyword);
    } catch (err) {
      showToast({ body: `创建失败：${String(err)}`, type: 'error' });
    }
  };

  const handleRename = async () => {
    if (!selectedItem || !renameVal.trim()) return;
    try {
      await api.renameDriveItem(activeKey, selectedItem, renameVal.trim());
      setRenameOpen(false);
      showToast({ body: '重命名成功' });
      await loadDirectory(activeKey, currentParentId, keyword);
    } catch (err) {
      showToast({ body: `重命名失败：${String(err)}`, type: 'error' });
    }
  };

  const handleDelete = async (item: ResolvedItem) => {
    try {
      await api.deleteDriveItems(activeKey, [item]);
      showToast({ body: `已删除「${item.name}」` });
      setSelectedItem(null);
      await loadDirectory(activeKey, currentParentId, keyword);
    } catch (err) {
      showToast({ body: `删除失败：${String(err)}`, type: 'error' });
    }
  };

  const handleCreateShare = async () => {
    if (!selectedItem) return;
    try {
      const res = await api.createShareLink(activeKey, [selectedItem], sharePwd.trim(), 7);
      setShareResult(res);
      showToast({ body: '已生成网盘分享链接' });
    } catch (err) {
      showToast({ body: `分享失败：${String(err)}`, type: 'error' });
    }
  };

  const handleSaveCookie = async () => {
    if (!cookieSecret.trim()) {
      showToast({ body: '凭据不能为空', type: 'error' });
      return;
    }
    setAuthBusy(true);
    try {
      const nick = await api.saveAccountCookie(
        activeKey,
        cookieNick.trim(),
        cookieRemark.trim(),
        cookieSecret.trim(),
        addAsNew,
      );
      showToast({ body: `已保存账号：${nick}` });
      setCookieSecret('');
      setCookieNick('');
      setCookieRemark('');
      setAccountOpen(false);
      await onRefreshBootstrap();
      await loadDirectory(activeKey, '', '');
    } catch (err) {
      showToast({ body: `保存凭据失败：${String(err)}`, type: 'error' });
    } finally {
      setAuthBusy(false);
    }
  };

  const handlePasswordLogin = async () => {
    if (!pwdUser.trim() || !pwdPass) {
      showToast({ body: '请输入账号和密码', type: 'error' });
      return;
    }
    setAuthBusy(true);
    try {
      const nick = await api.loginWithPassword(activeKey, pwdUser.trim(), pwdPass);
      showToast({ body: `登录成功：${nick}` });
      setPwdPass('');
      setAccountOpen(false);
      await onRefreshBootstrap();
      await loadDirectory(activeKey, '', '');
    } catch (err) {
      showToast({ body: `登录失败：${String(err)}`, type: 'error' });
    } finally {
      setAuthBusy(false);
    }
  };

  const columns = useMemo<TableColumn<ResolvedItem>[]>(
    () => [
      {
        key: 'name',
        header: '名称',
        width: proportional(3, { minWidth: 220 }),
        renderCell: (item) => (
          <HStack gap={2} vAlign="center">
            <Icon icon={item.isDir ? FolderIcon : DocumentIcon} size="sm" />
            <Button
              label={item.name}
              variant="ghost"
              size="sm"
              onClick={() => {
                if (item.isDir) {
                  enterFolder(item);
                } else {
                  setSelectedItem(item);
                }
              }}
            />
          </HStack>
        ),
      },
      {
        key: 'size',
        header: '大小',
        width: pixel(100),
        align: 'end',
        renderCell: (item) => (
          <Text type="supporting" hasTabularNumbers>
            {item.isDir ? '—' : formatBytes(item.size)}
          </Text>
        ),
      },
      {
        key: 'modTime',
        header: '修改时间',
        width: pixel(140),
        renderCell: (item) => (
          <Text type="supporting" color="secondary" hasTabularNumbers>
            {item.modTime || '—'}
          </Text>
        ),
      },
      {
        key: 'actions',
        header: '操作',
        width: pixel(110),
        align: 'end',
        renderCell: (item) => (
          <HStack gap={1} hAlign="end">
            {!item.isDir && (
              <IconButton
                label="下载"
                tooltip="高速下载此文件"
                size="sm"
                variant="ghost"
                icon={<Icon icon={ArrowDownTrayIcon} size="sm" />}
                onClick={() => handleDownloadItem(item)}
              />
            )}
            <IconButton
              label="查看详情"
              tooltip="在右侧检视器查看详情"
              size="sm"
              variant="ghost"
              icon={<Icon icon={PencilSquareIcon} size="sm" />}
              onClick={() => setSelectedItem(item)}
            />
          </HStack>
        ),
      },
    ],
    [activeKey, crumbs],
  );

  const quotaPercent =
    activeDrive && activeDrive.totalBytes > 0
      ? Math.min(100, Math.round((activeDrive.usedBytes / activeDrive.totalBytes) * 100))
      : 0;

  return (
    <Layout
      height="fill"
      start={
        <LayoutPanel width={252} hasDivider padding={3} label="网盘列表">
          <VStack gap={3}>
            <VStack gap={1}>
              <Text type="supporting" color="secondary" weight="semibold">
                个人云盘 ({personalDrives.filter((d) => d.loggedIn).length}/{personalDrives.length})
              </Text>
              <List density="compact" edge="outset">
                {personalDrives.map((d) => (
                  <ListItem
                    key={d.key}
                    label={d.displayName}
                    description={
                      d.loggedIn
                        ? d.primaryNickname || `已连接 (${d.accountCount} 账号)`
                        : '未登录'
                    }
                    isSelected={d.key === activeKey}
                    startContent={
                      <StatusDot
                        variant={d.loggedIn ? 'success' : 'neutral'}
                        label={d.loggedIn ? '已登录' : '未登录'}
                      />
                    }
                    endContent={
                      d.accountCount > 1 ? <Badge label={`${d.accountCount}`} variant="blue" /> : undefined
                    }
                    onClick={() => setActiveKey(d.key)}
                  />
                ))}
              </List>
            </VStack>

            <Divider />

            <VStack gap={1}>
              <Text type="supporting" color="secondary" weight="semibold">
                视频与开发者凭据
              </Text>
              <List density="compact" edge="outset">
                {credentialPlatforms.map((d) => (
                  <ListItem
                    key={d.key}
                    label={d.displayName}
                    description={d.loggedIn ? d.primaryNickname || '已配置' : '未配置'}
                    isSelected={d.key === activeKey}
                    startContent={
                      <StatusDot
                        variant={d.loggedIn ? 'success' : 'neutral'}
                        label={d.loggedIn ? '已配置' : '未配置'}
                      />
                    }
                    onClick={() => {
                      setActiveKey(d.key);
                      setAuthMode('cookie');
                      setAccountOpen(true);
                    }}
                  />
                ))}
              </List>
            </VStack>

            <Divider />

            <VStack gap={1}>
              <Text type="supporting" color="secondary" weight="semibold">
                官方网页网盘（独立窗口）
              </Text>
              <List density="compact" edge="outset">
                {webDrives.map((wd) => (
                  <ListItem
                    key={wd.id}
                    label={wd.displayName}
                    startContent={<Icon icon={GlobeAltIcon} size="sm" />}
                    onClick={() => {
                      api.openWebDriveWindow(wd.id).catch((e) =>
                        showToast({ body: String(e), type: 'error' }),
                      );
                    }}
                  />
                ))}
              </List>
            </VStack>
          </VStack>
        </LayoutPanel>
      }
      content={
        <Layout
          height="fill"
          header={
            <LayoutHeader hasDivider padding={3}>
              <VStack gap={2}>
                <HStack hAlign="between" vAlign="center" gap={2}>
                  <HStack gap={2} vAlign="center">
                    <Heading level={3}>{activeDrive?.displayName ?? '网盘'}</Heading>
                    <Badge
                      label={activeDrive?.loggedIn ? activeDrive.primaryNickname || '已登录' : '未登录'}
                      variant={activeDrive?.loggedIn ? 'success' : 'neutral'}
                    />
                  </HStack>
                  <HStack gap={2}>
                    <Button
                      label={activeDrive?.loggedIn ? '账号与切换' : '登录账号'}
                      variant={activeDrive?.loggedIn ? 'secondary' : 'primary'}
                      size="sm"
                      icon={<Icon icon={UserCircleIcon} size="sm" />}
                      onClick={() => {
                        setAuthMode(activeDrive?.loggedIn ? 'accounts' : 'web');
                        setAccountOpen(true);
                      }}
                    />
                    {activeDrive?.supportsPersonalDrive && activeDrive.loggedIn && (
                      <>
                        <Button
                          label="上传文件"
                          variant="secondary"
                          size="sm"
                          icon={<Icon icon={ArrowUpTrayIcon} size="sm" />}
                          onClick={handleUpload}
                        />
                        <Button
                          label="新建文件夹"
                          variant="secondary"
                          size="sm"
                          icon={<Icon icon={FolderPlusIcon} size="sm" />}
                          onClick={() => setMkdirOpen(true)}
                        />
                      </>
                    )}
                  </HStack>
                </HStack>

                {activeDrive?.supportsPersonalDrive && activeDrive.loggedIn && (
                  <Toolbar
                    label="网盘浏览工具栏"
                    size="sm"
                    startContent={
                      <Breadcrumbs label="网盘目录路径" variant="supporting">
                        {crumbs.map((c, idx) => (
                          <BreadcrumbItem
                            key={`${c.id}-${idx}`}
                            isCurrent={idx === crumbs.length - 1}
                            onClick={() => jumpCrumb(idx)}
                          >
                            {c.name}
                          </BreadcrumbItem>
                        ))}
                      </Breadcrumbs>
                    }
                    endContent={
                      <HStack gap={1.5} vAlign="center">
                        <TextInput
                          label="搜索当前网盘"
                          isLabelHidden
                          size="sm"
                          placeholder="搜索文件名..."
                          value={keyword}
                          onChange={setKeyword}
                          onEnter={() => loadDirectory(activeKey, currentParentId, keyword)}
                          hasClear
                          width={180}
                        />
                        <IconButton
                          label="刷新目录"
                          tooltip="刷新当前目录"
                          size="sm"
                          variant="ghost"
                          isLoading={loading}
                          icon={<Icon icon={ArrowPathIcon} size="sm" />}
                          onClick={() => loadDirectory(activeKey, currentParentId, keyword)}
                        />
                      </HStack>
                    }
                  />
                )}
              </VStack>
            </LayoutHeader>
          }
          content={
            <LayoutContent padding={activeDrive?.loggedIn && activeDrive.supportsPersonalDrive ? 0 : 6}>
              {!activeDrive?.supportsPersonalDrive ? (
                <EmptyState
                  icon={<Icon icon={KeyIcon} size="lg" />}
                  title={`${activeDrive?.displayName ?? ''} 凭据配置`}
                  description={activeDrive?.credentialHint || '配置此平台 Cookie 或 Token 以解锁更高清晰度与 API 限额。'}
                  actions={
                    <HStack gap={2}>
                      {activeDrive?.webLoginUrl && (
                        <Button
                          label="内置浏览器登录"
                          variant="primary"
                          onClick={() => api.openWebLoginWindow(activeKey)}
                        />
                      )}
                      <Button
                        label="粘贴凭据"
                        variant="secondary"
                        onClick={() => {
                          setAuthMode('cookie');
                          setAccountOpen(true);
                        }}
                      />
                    </HStack>
                  }
                />
              ) : !activeDrive.loggedIn ? (
                <EmptyState
                  icon={<Icon icon={CloudIcon} size="lg" />}
                  title={`尚未登录 ${activeDrive.displayName}`}
                  description={activeDrive.credentialHint}
                  actions={
                    <HStack gap={2}>
                      {activeDrive.webLoginUrl && (
                        <Button
                          label="网页 / 扫码自动登录"
                          variant="primary"
                          onClick={() => {
                            api
                              .openWebLoginWindow(activeKey)
                              .then(() => showToast({ body: '已打开登录窗口，登录完成后将自动捕获保存' }))
                              .catch((e) => showToast({ body: String(e), type: 'error' }));
                          }}
                        />
                      )}
                      <Button
                        label="手动输入凭据 / 账密"
                        variant="secondary"
                        onClick={() => {
                          setAuthMode(activeDrive.supportsPasswordLogin ? 'password' : 'cookie');
                          setAccountOpen(true);
                        }}
                      />
                    </HStack>
                  }
                />
              ) : (
                <Table
                  data={items}
                  columns={columns}
                  idKey="id"
                  density="balanced"
                  hasHover
                  emptyState={
                    <EmptyState
                      isCompact
                      icon={<Icon icon={FolderIcon} size="md" />}
                      title={loading ? '正在加载目录...' : '当前目录为空'}
                      description={loading ? '请稍候' : '可点击上方「上传文件」或「新建文件夹」'}
                    />
                  }
                />
              )}
            </LayoutContent>
          }
          footer={
            activeDrive?.totalBytes ? (
              <LayoutFooter hasDivider padding={3}>
                <HStack gap={3} vAlign="center">
                  <Text type="supporting" color="secondary">
                    空间配额
                  </Text>
                  <StackItem size="fill">
                    <ProgressBar
                      label="网盘空间"
                      isLabelHidden
                      value={quotaPercent}
                      max={100}
                      variant={quotaPercent > 90 ? 'warning' : 'accent'}
                    />
                  </StackItem>
                  <Text type="supporting" hasTabularNumbers>
                    {formatBytes(activeDrive.usedBytes)} / {formatBytes(activeDrive.totalBytes)} ({quotaPercent}%)
                  </Text>
                </HStack>
              </LayoutFooter>
            ) : undefined
          }
        />
      }
      end={
        <LayoutPanel width={290} hasDivider padding={4} label="文件详情检视器">
          {selectedItem ? (
            <VStack gap={4}>
              <VStack gap={1}>
                <HStack gap={2} vAlign="center">
                  <Icon icon={selectedItem.isDir ? FolderIcon : DocumentIcon} size="md" />
                  <Heading level={4} maxLines={2}>
                    {selectedItem.name}
                  </Heading>
                </HStack>
                <Text type="supporting" color="secondary">
                  {selectedItem.isDir ? '云端文件夹' : formatBytes(selectedItem.size)}
                </Text>
              </VStack>

              <Divider />

              <MetadataList>
                <MetadataListItem label="所属网盘">
                  {activeDrive?.displayName ?? selectedItem.platform}
                </MetadataListItem>
                <MetadataListItem label="文件大小">
                  {selectedItem.isDir ? '目录' : formatBytes(selectedItem.size)}
                </MetadataListItem>
                <MetadataListItem label="修改时间">
                  {selectedItem.modTime || '—'}
                </MetadataListItem>
                <MetadataListItem label="对象 ID">
                  <Text type="supporting" maxLines={1}>
                    {selectedItem.id}
                  </Text>
                </MetadataListItem>
              </MetadataList>

              <Divider />

              <VStack gap={2}>
                {!selectedItem.isDir && (
                  <Button
                    label="高速下载此文件"
                    variant="primary"
                    width="100%"
                    icon={<Icon icon={ArrowDownTrayIcon} size="sm" />}
                    onClick={() => handleDownloadItem(selectedItem)}
                  />
                )}
                {!selectedItem.isDir && (
                  <Button
                    label="复制直链"
                    variant="secondary"
                    width="100%"
                    icon={<Icon icon={LinkIcon} size="sm" />}
                    onClick={async () => {
                      try {
                        const ex = await api.exportDirectLink(selectedItem);
                        await api.writeClipboard(ex.url);
                        showToast({ body: '已复制文件直链到剪贴板' });
                      } catch (e) {
                        showToast({ body: `获取直链失败：${String(e)}`, type: 'error' });
                      }
                    }}
                  />
                )}
                <Button
                  label="创建分享链接"
                  variant="secondary"
                  width="100%"
                  icon={<Icon icon={ShareIcon} size="sm" />}
                  onClick={() => {
                    setShareResult(null);
                    setSharePwd('');
                    setShareOpen(true);
                  }}
                />
                <Button
                  label="重命名"
                  variant="secondary"
                  width="100%"
                  icon={<Icon icon={PencilSquareIcon} size="sm" />}
                  onClick={() => {
                    setRenameVal(selectedItem.name);
                    setRenameOpen(true);
                  }}
                />
                <Button
                  label="删除"
                  variant="destructive"
                  width="100%"
                  icon={<Icon icon={TrashIcon} size="sm" />}
                  onClick={() => handleDelete(selectedItem)}
                />
              </VStack>
            </VStack>
          ) : (
            <EmptyState
              isCompact
              icon={<Icon icon={DocumentIcon} size="md" />}
              title="未选择文件"
              description="点击文件列表中的项目或检视按钮，即可查看详情并执行下载、分享、重命名与删除操作。"
            />
          )}
        </LayoutPanel>
      }
    >
      {/* 账号与登录管理对话框 */}
      <Dialog isOpen={accountOpen} onOpenChange={setAccountOpen} width={560} padding={0} purpose="form">
        <Layout
          header={
            <DialogHeader
              title={`${activeDrive?.displayName ?? ''} — 账号与登录`}
              subtitle={activeDrive?.credentialHint}
              onOpenChange={setAccountOpen}
              hasDivider
            />
          }
          content={
            <LayoutContent padding={4}>
              <VStack gap={4}>
                <SegmentedControl
                  label="登录方式"
                  layout="fill"
                  size="sm"
                  value={authMode}
                  onChange={(v) => setAuthMode(v as 'web' | 'cookie' | 'password' | 'accounts')}
                >
                  <SegmentedControlItem label="网页扫码" value="web" />
                  <SegmentedControlItem label="粘贴凭据" value="cookie" />
                  {activeDrive?.supportsPasswordLogin && (
                    <SegmentedControlItem label="账密直登" value="password" />
                  )}
                  <SegmentedControlItem label={`已存账号 (${activeAccounts.length})`} value="accounts" />
                </SegmentedControl>

                {authMode === 'web' && (
                  <VStack gap={3}>
                    <Text type="body">
                      点击下方按钮将弹出独立内置 WebView2 浏览器窗口，完成扫码或账号登录后，云取会自动识别并安全加密保存登录态，无需手动抓包。
                    </Text>
                    <Button
                      label={`打开 ${activeDrive?.displayName ?? ''} 登录窗口`}
                      variant="primary"
                      icon={<Icon icon={GlobeAltIcon} size="sm" />}
                      onClick={() => {
                        api
                          .openWebLoginWindow(activeKey)
                          .then(() => {
                            showToast({ body: '已打开网页登录窗口，登录成功后将自动刷新' });
                            setAccountOpen(false);
                          })
                          .catch((e) => showToast({ body: String(e), type: 'error' }));
                      }}
                    />
                  </VStack>
                )}

                {authMode === 'cookie' && (
                  <VStack gap={3}>
                    <TextArea
                      label={activeDrive?.credentialLabel || 'Cookie / Token'}
                      placeholder="请粘贴完整凭据..."
                      value={cookieSecret}
                      onChange={setCookieSecret}
                      rows={4}
                      isRequired
                      width="100%"
                    />
                    <HStack gap={2}>
                      <StackItem size="fill">
                        <TextInput
                          label="昵称（可选）"
                          placeholder="留空自动校验"
                          value={cookieNick}
                          onChange={setCookieNick}
                          width="100%"
                        />
                      </StackItem>
                      <StackItem size="fill">
                        <TextInput
                          label="备注（可选）"
                          placeholder="如：主力会员号"
                          value={cookieRemark}
                          onChange={setCookieRemark}
                          width="100%"
                        />
                      </StackItem>
                    </HStack>
                    <Switch
                      label="作为新账号追加（保留当前已登录账号，支持多账号切换）"
                      value={addAsNew}
                      onChange={setAddAsNew}
                      labelPosition="start"
                      labelSpacing="spread"
                      width="100%"
                    />
                  </VStack>
                )}

                {authMode === 'password' && (
                  <VStack gap={3}>
                    <TextInput
                      label="手机号 / 账号"
                      value={pwdUser}
                      onChange={setPwdUser}
                      isRequired
                      width="100%"
                    />
                    <TextInput
                      label="密码"
                      type="password"
                      value={pwdPass}
                      onChange={setPwdPass}
                      isRequired
                      width="100%"
                    />
                  </VStack>
                )}

                {authMode === 'accounts' && (
                  <VStack gap={2}>
                    {activeAccounts.length === 0 ? (
                      <EmptyState
                        isCompact
                        title="尚未保存此平台账号"
                        description="请切换到「网页扫码」或「粘贴凭据」添加账号。"
                      />
                    ) : (
                      <List hasDividers density="balanced" edge="outset">
                        {activeAccounts.map((acc) => (
                          <ListItem
                            key={acc.id}
                            label={acc.remark ? `${acc.nickname}（${acc.remark}）` : acc.nickname}
                            description={acc.isPrimary ? '当前主账号' : '备用账号'}
                            startContent={
                              <StatusDot
                                variant={acc.isPrimary ? 'success' : 'neutral'}
                                label={acc.isPrimary ? '主账号' : '备用'}
                              />
                            }
                            endContent={
                              <HStack gap={1}>
                                {!acc.isPrimary && (
                                  <Button
                                    label="设为主账号"
                                    size="sm"
                                    variant="secondary"
                                    onClick={async () => {
                                      await api.setPrimaryAccount(activeKey, acc.id);
                                      await onRefreshBootstrap();
                                      showToast({ body: `已切换主账号为 ${acc.nickname}` });
                                    }}
                                  />
                                )}
                                <IconButton
                                  label="移除账号"
                                  size="sm"
                                  variant="ghost"
                                  icon={<Icon icon={TrashIcon} size="sm" />}
                                  onClick={async () => {
                                    await api.deleteAccountById(acc.id);
                                    await onRefreshBootstrap();
                                    showToast({ body: '已删除账号凭据' });
                                  }}
                                />
                              </HStack>
                            }
                          />
                        ))}
                      </List>
                    )}
                  </VStack>
                )}
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="关闭" variant="ghost" onClick={() => setAccountOpen(false)} />
                {authMode === 'cookie' && (
                  <Button
                    label="验证并保存"
                    variant="primary"
                    isLoading={authBusy}
                    onClick={handleSaveCookie}
                  />
                )}
                {authMode === 'password' && (
                  <Button
                    label="登录"
                    variant="primary"
                    isLoading={authBusy}
                    onClick={handlePasswordLogin}
                  />
                )}
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* 新建文件夹对话框 */}
      <Dialog isOpen={mkdirOpen} onOpenChange={setMkdirOpen} width={420} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="新建云端文件夹" onOpenChange={setMkdirOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <TextInput
                label="文件夹名称"
                placeholder="输入新文件夹名"
                value={newFolderName}
                onChange={setNewFolderName}
                onEnter={handleCreateFolder}
                hasAutoFocus
                width="100%"
              />
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setMkdirOpen(false)} />
                <Button label="创建" variant="primary" onClick={handleCreateFolder} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* 重命名对话框 */}
      <Dialog isOpen={renameOpen} onOpenChange={setRenameOpen} width={420} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="重命名" onOpenChange={setRenameOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <TextInput
                label="新名称"
                value={renameVal}
                onChange={setRenameVal}
                onEnter={handleRename}
                hasAutoFocus
                width="100%"
              />
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setRenameOpen(false)} />
                <Button label="保存" variant="primary" onClick={handleRename} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* 创建分享对话框 */}
      <Dialog isOpen={shareOpen} onOpenChange={setShareOpen} width={460} padding={0}>
        <Layout
          header={
            <DialogHeader
              title="创建网盘分享链接"
              subtitle={selectedItem?.name}
              onOpenChange={setShareOpen}
              hasDivider
            />
          }
          content={
            <LayoutContent padding={4}>
              {shareResult ? (
                <VStack gap={3}>
                  <TextInput label="分享链接" value={shareResult.URL} isReadOnly width="100%" />
                  {shareResult.Passcode && (
                    <TextInput label="提取码" value={shareResult.Passcode} isReadOnly width="100%" />
                  )}
                  <Button
                    label="复制分享口令"
                    variant="primary"
                    onClick={async () => {
                      const txt = shareResult.Passcode
                        ? `${shareResult.URL} 提取码: ${shareResult.Passcode}`
                        : shareResult.URL;
                      await api.writeClipboard(txt);
                      showToast({ body: '已复制分享口令' });
                    }}
                  />
                </VStack>
              ) : (
                <TextInput
                  label="自定义提取码（留空随机）"
                  placeholder="例如 6688"
                  value={sharePwd}
                  onChange={setSharePwd}
                  width="100%"
                />
              )}
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="关闭" variant="ghost" onClick={() => setShareOpen(false)} />
                {!shareResult && (
                  <Button label="立即生成" variant="primary" onClick={handleCreateShare} />
                )}
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>
    </Layout>
  );
}
