import { useMemo, useState } from 'react';
import { Layout, LayoutContent, LayoutFooter, LayoutHeader, LayoutPanel } from '@astryxdesign/core/Layout';
import { HStack, StackItem, VStack } from '@astryxdesign/core/Stack';
import { Card } from '@astryxdesign/core/Card';
import { Heading } from '@astryxdesign/core/Heading';
import { Text } from '@astryxdesign/core/Text';
import { Button } from '@astryxdesign/core/Button';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Icon } from '@astryxdesign/core/Icon';
import { TextInput } from '@astryxdesign/core/TextInput';
import { TextArea } from '@astryxdesign/core/TextArea';
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput';
import { Badge } from '@astryxdesign/core/Badge';
import { Banner } from '@astryxdesign/core/Banner';
import { Table, pixel, proportional, type TableColumn } from '@astryxdesign/core/Table';
import { List, ListItem } from '@astryxdesign/core/List';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { Divider } from '@astryxdesign/core/Divider';
import { useToast } from '@astryxdesign/core/Toast';
import {
  ArrowDownTrayIcon,
  BookmarkIcon,
  ClipboardDocumentIcon,
  CloudArrowUpIcon,
  ClockIcon,
  DocumentDuplicateIcon,
  FolderIcon,
  DocumentIcon,
  LinkIcon,
  MagnifyingGlassIcon,
  PlusIcon,
  SparklesIcon,
  TrashIcon,
  StarIcon,
} from '@heroicons/react/24/outline';
import { api } from '../api/mygo';
import type { Bookmark, ExportLinkDTO, HistoryRecord, ResolvedItem } from '../types';
import { formatBytes, formatTimestamp } from '../utils/format';

interface ResolvePageProps {
  bookmarks: Bookmark[];
  history: HistoryRecord[];
  incomingLink?: string;
  onConsumeIncoming?: () => void;
  onRefreshBootstrap: () => Promise<void>;
  onJumpToDownloads: () => void;
  onOpenDirectModal: () => void;
}

export function ResolvePage({
  bookmarks,
  history,
  incomingLink,
  onConsumeIncoming,
  onRefreshBootstrap,
  onJumpToDownloads,
  onOpenDirectModal,
}: ResolvePageProps) {
  const showToast = useToast();
  const [input, setInput] = useState('');
  const [passcode, setPasscode] = useState('');
  const [resolving, setResolving] = useState(false);
  const [enqueueing, setEnqueueing] = useState(false);
  const [items, setItems] = useState<ResolvedItem[]>([]);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [notice, setNotice] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [railTab, setRailTab] = useState<'bookmarks' | 'history'>('bookmarks');

  // Export direct link modal
  const [exportOpen, setExportOpen] = useState(false);
  const [exportItem, setExportItem] = useState<ResolvedItem | null>(null);
  const [exportData, setExportData] = useState<ExportLinkDTO | null>(null);
  const [exportLoading, setExportLoading] = useState(false);

  // Add bookmark modal
  const [bmOpen, setBmOpen] = useState(false);
  const [bmTitle, setBmTitle] = useState('');
  const [bmLink, setBmLink] = useState('');
  const [bmPwd, setBmPwd] = useState('');
  const [bmCategory, setBmCategory] = useState('未分类');

  // Pick up incoming relay link if pushed
  if (incomingLink && incomingLink !== input) {
    setInput(incomingLink);
    onConsumeIncoming?.();
  }

  const downloadableItems = useMemo(() => items.filter((it) => !it.isDir), [items]);
  const allSelected =
    downloadableItems.length > 0 && downloadableItems.every((it) => selectedIds.has(it.id));

  const runResolve = async (targetInput?: string, targetPwd?: string) => {
    const raw = (targetInput ?? input).trim();
    const pwd = (targetPwd ?? passcode).trim();
    if (!raw) {
      showToast({ body: '请先输入或粘贴分享链接、视频地址或直链', type: 'error' });
      return;
    }
    setResolving(true);
    setErrorMsg('');
    setNotice('');
    try {
      const res = await api.resolve(raw, pwd);
      const list = res.items ?? [];
      setItems(list);
      setNotice(res.notice ?? '');
      setSelectedIds(new Set(list.filter((x) => !x.isDir).map((x) => x.id)));
      if (list.length === 0) {
        setNotice(res.notice || '解析完成，但未返回可下载文件');
      } else {
        showToast({ body: `解析成功，共发现 ${list.length} 项文件` });
      }
      await onRefreshBootstrap();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setErrorMsg(msg);
      showToast({ body: `解析失败：${msg}`, type: 'error' });
    } finally {
      setResolving(false);
    }
  };

  const handlePasteAndResolve = async () => {
    try {
      const clip = (await api.readClipboard()).trim();
      if (!clip) {
        showToast({ body: '剪贴板为空', type: 'error' });
        return;
      }
      setInput(clip);
      await runResolve(clip, passcode);
    } catch (err) {
      showToast({ body: `读取剪贴板失败：${String(err)}`, type: 'error' });
    }
  };

  const toggleSelect = (id: string, checked: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(new Set(downloadableItems.map((x) => x.id)));
    }
  };

  const handleEnqueue = async (targetList: ResolvedItem[]) => {
    const files = targetList.filter((x) => !x.isDir);
    if (files.length === 0) {
      showToast({ body: '请至少选择一个文件', type: 'error' });
      return;
    }
    setEnqueueing(true);
    try {
      const count = await api.enqueueItems(files, '');
      showToast({ body: `已提交 ${count} 个任务到 TurboDL 下载队列` });
      onJumpToDownloads();
    } catch (err) {
      showToast({ body: `提交下载失败：${String(err)}`, type: 'error' });
    } finally {
      setEnqueueing(false);
    }
  };

  const handleExportLink = async (item: ResolvedItem) => {
    setExportItem(item);
    setExportData(null);
    setExportOpen(true);
    setExportLoading(true);
    try {
      const data = await api.exportDirectLink(item);
      setExportData(data);
    } catch (err) {
      showToast({ body: `获取直链失败：${String(err)}`, type: 'error' });
      setExportOpen(false);
    } finally {
      setExportLoading(false);
    }
  };

  const handleSaveToDrive = async (item: ResolvedItem) => {
    try {
      await api.saveShareToDrive(item, '');
      showToast({ body: `已转存「${item.name}」到个人网盘根目录` });
    } catch (err) {
      showToast({ body: `转存失败：${String(err)}`, type: 'error' });
    }
  };

  const handleCopy = async (text: string, label: string) => {
    await api.writeClipboard(text);
    showToast({ body: `已复制 ${label}` });
  };

  const openAddBookmark = () => {
    setBmLink(input.trim());
    setBmPwd(passcode.trim());
    setBmTitle(items[0]?.name || '');
    setBmOpen(true);
  };

  const handleCreateBookmark = async () => {
    if (!bmLink.trim()) {
      showToast({ body: '链接不能为空', type: 'error' });
      return;
    }
    await api.addBookmark(
      bmLink.trim(),
      bmTitle.trim() || bmLink.trim(),
      items[0]?.platform || '',
      bmPwd.trim(),
      bmCategory,
      bmTitle.trim().slice(0, 10),
      true,
    );
    setBmOpen(false);
    showToast({ body: '已添加到快捷收藏' });
    await onRefreshBootstrap();
  };

  const columns = useMemo<TableColumn<ResolvedItem>[]>(
    () => [
      {
        key: 'select',
        header: '选',
        width: pixel(46),
        align: 'center',
        renderCell: (item) =>
          item.isDir ? (
            <Icon icon={FolderIcon} size="sm" />
          ) : (
            <CheckboxInput
              label={`选择 ${item.name}`}
              isLabelHidden
              value={selectedIds.has(item.id)}
              onChange={(checked) => toggleSelect(item.id, checked)}
            />
          ),
      },
      {
        key: 'name',
        header: '文件名称',
        width: proportional(3, { minWidth: 220 }),
        renderCell: (item) => (
          <HStack gap={2} vAlign="center">
            <Icon icon={item.isDir ? FolderIcon : DocumentIcon} size="sm" />
            <StackItem size="fill">
              <VStack gap={0.5}>
                <Text type="body" maxLines={1}>
                  {item.name}
                </Text>
                {(item.quality || item.isHls || item.modTime) && (
                  <HStack gap={1.5} vAlign="center">
                    {item.quality && <Badge label={item.quality} variant="blue" />}
                    {item.isHls && <Badge label="HLS 流媒体" variant="purple" />}
                    {item.modTime && (
                      <Text type="supporting" color="secondary">
                        {item.modTime}
                      </Text>
                    )}
                  </HStack>
                )}
              </VStack>
            </StackItem>
          </HStack>
        ),
      },
      {
        key: 'size',
        header: '大小',
        width: pixel(104),
        align: 'end',
        renderCell: (item) => (
          <Text type="supporting" hasTabularNumbers>
            {item.isDir ? '文件夹' : formatBytes(item.size)}
          </Text>
        ),
      },
      {
        key: 'platform',
        header: '来源',
        width: pixel(96),
        renderCell: (item) => <Badge label={item.platform || '直链'} variant="neutral" />,
      },
      {
        key: 'actions',
        header: '操作',
        width: pixel(150),
        align: 'end',
        renderCell: (item) =>
          item.isDir ? null : (
            <HStack gap={1} hAlign="end">
              <IconButton
                label="加入下载"
                tooltip="加入 TurboDL 下载队列"
                size="sm"
                variant="ghost"
                icon={<Icon icon={ArrowDownTrayIcon} size="sm" />}
                onClick={() => handleEnqueue([item])}
              />
              <IconButton
                label="导出直链"
                tooltip="导出直链 / cURL / aria2"
                size="sm"
                variant="ghost"
                icon={<Icon icon={LinkIcon} size="sm" />}
                onClick={() => handleExportLink(item)}
              />
              {item.shareId && (
                <IconButton
                  label="转存网盘"
                  tooltip="转存至我的个人网盘"
                  size="sm"
                  variant="ghost"
                  icon={<Icon icon={CloudArrowUpIcon} size="sm" />}
                  onClick={() => handleSaveToDrive(item)}
                />
              )}
            </HStack>
          ),
      },
    ],
    [selectedIds],
  );

  const selectedList = useMemo(
    () => downloadableItems.filter((it) => selectedIds.has(it.id)),
    [downloadableItems, selectedIds],
  );

  return (
    <Layout
      height="fill"
      header={
        <LayoutHeader hasDivider padding={4}>
          <HStack hAlign="between" vAlign="center" gap={3}>
            <VStack gap={0.5}>
              <Heading level={2}>解析工作台</Heading>
              <Text type="supporting" color="secondary">
                支持 12+ 主流网盘分享、视频平台、GitHub 资产、磁力链接与 moejs 插件直链解析
              </Text>
            </VStack>
            <HStack gap={2}>
              <Button
                label="粘贴并解析"
                variant="secondary"
                size="sm"
                icon={<Icon icon={ClipboardDocumentIcon} size="sm" />}
                onClick={handlePasteAndResolve}
              />
              <Button
                label="新建直链 / 磁力"
                variant="primary"
                size="sm"
                icon={<Icon icon={PlusIcon} size="sm" />}
                onClick={onOpenDirectModal}
              />
            </HStack>
          </HStack>
        </LayoutHeader>
      }
      content={
        <LayoutContent padding={5}>
          <VStack gap={4}>
            <Card padding={4}>
              <VStack gap={3}>
                <HStack gap={2} vAlign="end">
                  <StackItem size="fill">
                    <TextInput
                      label="分享链接 / 口令 / 视频地址 / 直链"
                      placeholder="粘贴夸克、百度、UC、迅雷、123、115、移动、蓝奏、城通、B站、抖音、小红书或 GitHub 链接..."
                      value={input}
                      onChange={setInput}
                      onEnter={() => runResolve()}
                      hasClear
                      width="100%"
                      startIcon={LinkIcon}
                    />
                  </StackItem>
                  <TextInput
                    label="提取码"
                    placeholder="可选"
                    value={passcode}
                    onChange={setPasscode}
                    onEnter={() => runResolve()}
                    width={120}
                  />
                  <Button
                    label="开始解析"
                    variant="primary"
                    icon={<Icon icon={SparklesIcon} size="sm" />}
                    isLoading={resolving}
                    onClick={() => runResolve()}
                  />
                </HStack>
                <HStack hAlign="between" vAlign="center" wrap="wrap" gap={2}>
                  <HStack gap={1.5} wrap="wrap">
                    <Badge label="夸克 / UC / 百度" variant="neutral" />
                    <Badge label="迅雷 / 123 / 115 / 移动" variant="neutral" />
                    <Badge label="蓝奏 / 城通 / 光鸭 / 小飞机" variant="neutral" />
                    <Badge label="B站 / 抖音 / 小红书 / GitHub" variant="neutral" />
                  </HStack>
                  <Button
                    label="收藏当前链接"
                    variant="ghost"
                    size="sm"
                    icon={<Icon icon={BookmarkIcon} size="sm" />}
                    onClick={openAddBookmark}
                  />
                </HStack>
              </VStack>
            </Card>

            {errorMsg && (
              <Banner
                status="error"
                title="解析未成功"
                description={errorMsg}
                isDismissable
                onDismiss={() => setErrorMsg('')}
              />
            )}

            {notice && !errorMsg && (
              <Banner
                status="info"
                title="解析提示"
                description={notice}
                isDismissable
                onDismiss={() => setNotice('')}
              />
            )}

            <Card padding={0}>
              <Layout
                height="auto"
                header={
                  <LayoutHeader hasDivider padding={3}>
                    <HStack hAlign="between" vAlign="center" gap={2}>
                      <HStack gap={2} vAlign="center">
                        <Heading level={4}>解析结果</Heading>
                        <Badge
                          label={items.length > 0 ? `已选 ${selectedList.length} / ${downloadableItems.length}` : '待解析'}
                          variant={selectedList.length > 0 ? 'blue' : 'neutral'}
                        />
                      </HStack>
                      <HStack gap={2}>
                        {downloadableItems.length > 0 && (
                          <Button
                            label={allSelected ? '取消全选' : '全选文件'}
                            variant="ghost"
                            size="sm"
                            onClick={toggleSelectAll}
                          />
                        )}
                        <Button
                          label={`批量下载 (${selectedList.length})`}
                          variant="primary"
                          size="sm"
                          icon={<Icon icon={ArrowDownTrayIcon} size="sm" />}
                          isDisabled={selectedList.length === 0}
                          isLoading={enqueueing}
                          onClick={() => handleEnqueue(selectedList)}
                        />
                      </HStack>
                    </HStack>
                  </LayoutHeader>
                }
                content={
                  items.length === 0 ? (
                    <LayoutContent padding={6}>
                      <EmptyState
                        icon={<Icon icon={MagnifyingGlassIcon} size="lg" />}
                        title="等待解析链接"
                        description="在上方输入网盘分享口令、视频页链接或直链，点击「开始解析」即可提取可下载文件与高速直链。"
                        actions={
                          <Button
                            label="从剪贴板一键解析"
                            variant="secondary"
                            icon={<Icon icon={ClipboardDocumentIcon} size="sm" />}
                            onClick={handlePasteAndResolve}
                          />
                        }
                      />
                    </LayoutContent>
                  ) : (
                    <Table
                      data={items}
                      columns={columns}
                      idKey="id"
                      density="balanced"
                      hasHover
                    />
                  )
                }
              />
            </Card>
          </VStack>
        </LayoutContent>
      }
      end={
        <LayoutPanel width={310} hasDivider padding={3} label="收藏与历史">
          <VStack gap={3}>
            <SegmentedControl
              label="右侧导航"
              layout="fill"
              size="sm"
              value={railTab}
              onChange={(v) => setRailTab(v as 'bookmarks' | 'history')}
            >
              <SegmentedControlItem label={`快捷收藏 (${bookmarks.length})`} value="bookmarks" />
              <SegmentedControlItem label={`历史 (${history.length})`} value="history" />
            </SegmentedControl>

            {railTab === 'bookmarks' ? (
              <VStack gap={2}>
                <HStack hAlign="between" vAlign="center">
                  <Text type="supporting" color="secondary">
                    点击即可填入并解析
                  </Text>
                  <Button
                    label="新增"
                    variant="ghost"
                    size="sm"
                    icon={<Icon icon={PlusIcon} size="sm" />}
                    onClick={openAddBookmark}
                  />
                </HStack>
                {bookmarks.length === 0 ? (
                  <EmptyState
                    isCompact
                    icon={<Icon icon={BookmarkIcon} size="md" />}
                    title="暂无收藏"
                    description="常用资源分享页可加入收藏，随时一键回填解析。"
                  />
                ) : (
                  <List hasDividers density="compact" edge="outset">
                    {bookmarks.map((bm) => (
                      <ListItem
                        key={bm.id}
                        label={bm.title || bm.link}
                        description={`${bm.category}${bm.pwd ? ` · 码 ${bm.pwd}` : ''}`}
                        startContent={<Icon icon={bm.homePinned ? StarIcon : BookmarkIcon} size="sm" />}
                        onClick={() => {
                          setInput(bm.link);
                          setPasscode(bm.pwd || '');
                          runResolve(bm.link, bm.pwd || '');
                        }}
                        endContent={
                          <IconButton
                            label="删除收藏"
                            size="sm"
                            variant="ghost"
                            icon={<Icon icon={TrashIcon} size="sm" />}
                            onClick={(e) => {
                              e.stopPropagation();
                              api.deleteBookmark(bm.id).then(onRefreshBootstrap);
                            }}
                          />
                        }
                      />
                    ))}
                  </List>
                )}
              </VStack>
            ) : (
              <VStack gap={2}>
                <HStack hAlign="between" vAlign="center">
                  <Text type="supporting" color="secondary">
                    最近解析记录
                  </Text>
                  {history.length > 0 && (
                    <Button
                      label="清空"
                      variant="ghost"
                      size="sm"
                      onClick={() => api.clearHistory().then(onRefreshBootstrap)}
                    />
                  )}
                </HStack>
                {history.length === 0 ? (
                  <EmptyState
                    isCompact
                    icon={<Icon icon={ClockIcon} size="md" />}
                    title="暂无解析历史"
                    description="解析过的链接会自动保留在这里，方便二次下载。"
                  />
                ) : (
                  <List hasDividers density="compact" edge="outset">
                    {history.slice(0, 30).map((h) => (
                      <ListItem
                        key={h.id}
                        label={h.title || h.input}
                        description={`${h.platformLabel || '直链'} · ${formatTimestamp(h.timestamp)}`}
                        onClick={() => {
                          setInput(h.input);
                          setPasscode(h.passcode || '');
                          runResolve(h.input, h.passcode || '');
                        }}
                        endContent={
                          <IconButton
                            label="移除记录"
                            size="sm"
                            variant="ghost"
                            icon={<Icon icon={TrashIcon} size="sm" />}
                            onClick={(e) => {
                              e.stopPropagation();
                              api.removeHistory(h.id).then(onRefreshBootstrap);
                            }}
                          />
                        }
                      />
                    ))}
                  </List>
                )}
              </VStack>
            )}
          </VStack>
        </LayoutPanel>
      }
    >
      {/* 导出直链对话框 */}
      <Dialog isOpen={exportOpen} onOpenChange={setExportOpen} width={620} padding={0}>
        <Layout
          header={
            <DialogHeader
              title="导出下载直链"
              subtitle={exportItem?.name}
              onOpenChange={setExportOpen}
              hasDivider
            />
          }
          content={
            <LayoutContent padding={4}>
              {exportLoading || !exportData ? (
                <Text type="supporting" color="secondary">
                  正在向网盘签发高速下载直链...
                </Text>
              ) : (
                <VStack gap={3}>
                  {exportData.hasHeaders && (
                    <Banner
                      status="warning"
                      title="此直链需要携带请求头"
                      description="直接复制到浏览器可能 403，建议使用下方 cURL 或 aria2 命令下载。"
                    />
                  )}
                  <TextArea
                    label="原始直链 URL"
                    value={exportData.url}
                    isReadOnly
                    rows={2}
                    width="100%"
                  />
                  <HStack gap={2}>
                    <Button
                      label="复制原始直链"
                      size="sm"
                      variant="secondary"
                      icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                      onClick={() => handleCopy(exportData.url, '原始直链')}
                    />
                    <Button
                      label="复制 cURL 命令"
                      size="sm"
                      variant="secondary"
                      icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                      onClick={() => handleCopy(exportData.curl, 'cURL 命令')}
                    />
                    <Button
                      label="复制 aria2c 命令"
                      size="sm"
                      variant="primary"
                      icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                      onClick={() => handleCopy(exportData.aria2, 'aria2 命令')}
                    />
                  </HStack>
                  <Divider />
                  <TextArea
                    label="aria2c 命令预览"
                    value={exportData.aria2}
                    isReadOnly
                    rows={3}
                    width="100%"
                  />
                </VStack>
              )}
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end">
                <Button label="关闭" variant="secondary" onClick={() => setExportOpen(false)} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* 新增收藏对话框 */}
      <Dialog isOpen={bmOpen} onOpenChange={setBmOpen} width={480} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="添加到快捷收藏" onOpenChange={setBmOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <VStack gap={3}>
                <TextInput
                  label="标题"
                  placeholder="给资源起个好记的名字"
                  value={bmTitle}
                  onChange={setBmTitle}
                  width="100%"
                />
                <TextInput
                  label="链接地址"
                  placeholder="https://..."
                  value={bmLink}
                  onChange={setBmLink}
                  isRequired
                  width="100%"
                />
                <HStack gap={2}>
                  <StackItem size="fill">
                    <TextInput
                      label="提取码"
                      placeholder="可选"
                      value={bmPwd}
                      onChange={setBmPwd}
                      width="100%"
                    />
                  </StackItem>
                  <StackItem size="fill">
                    <TextInput
                      label="分类"
                      placeholder="软件 / 视频 / 文档"
                      value={bmCategory}
                      onChange={setBmCategory}
                      width="100%"
                    />
                  </StackItem>
                </HStack>
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setBmOpen(false)} />
                <Button label="保存收藏" variant="primary" onClick={handleCreateBookmark} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>
    </Layout>
  );
}
