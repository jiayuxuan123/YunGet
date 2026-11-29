import { useMemo, useState } from 'react';
import { Layout, LayoutContent, LayoutFooter, LayoutHeader } from '@astryxdesign/core/Layout';
import { HStack, StackItem, VStack } from '@astryxdesign/core/Stack';
import { Grid } from '@astryxdesign/core/Grid';
import { Card } from '@astryxdesign/core/Card';
import { Heading } from '@astryxdesign/core/Heading';
import { Text } from '@astryxdesign/core/Text';
import { Button } from '@astryxdesign/core/Button';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Icon } from '@astryxdesign/core/Icon';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Badge } from '@astryxdesign/core/Badge';
import { ProgressBar } from '@astryxdesign/core/ProgressBar';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Toolbar } from '@astryxdesign/core/Toolbar';
import { Table, pixel, proportional, type TableColumn } from '@astryxdesign/core/Table';
import { Drawer, DrawerHeader } from '@astryxdesign/core/Drawer';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { Switch } from '@astryxdesign/core/Switch';
import { MetadataList, MetadataListItem } from '@astryxdesign/core/MetadataList';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { Divider } from '@astryxdesign/core/Divider';
import { useToast } from '@astryxdesign/core/Toast';
import {
  ArrowDownTrayIcon,
  ArrowTopRightOnSquareIcon,
  DocumentDuplicateIcon,
  FolderOpenIcon,
  InformationCircleIcon,
  PauseIcon,
  PlayIcon,
  PlusIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import { api } from '../api/mygo';
import type { TaskStatsDTO, TaskViewDTO } from '../types';
import {
  formatBytes,
  formatEta,
  formatSpeed,
  formatTimestamp,
  isTaskActive,
  isTaskIssue,
  taskProgressVariant,
  taskStateBadgeVariant,
} from '../utils/format';

interface DownloadsPageProps {
  tasks: TaskViewDTO[];
  stats: TaskStatsDTO;
  onRefreshTasks: () => Promise<void>;
  onOpenDirectModal: () => void;
}

type FilterMode = 'all' | 'active' | 'done' | 'issues';

export function DownloadsPage({
  tasks,
  stats,
  onRefreshTasks,
  onOpenDirectModal,
}: DownloadsPageProps) {
  const showToast = useToast();
  const [filter, setFilter] = useState<FilterMode>('all');
  const [query, setQuery] = useState('');
  const [inspectedId, setInspectedId] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [clearOpen, setClearOpen] = useState(false);
  const [clearLocalFiles, setClearLocalFiles] = useState(false);

  const inspectedTask = useMemo(
    () => tasks.find((t) => t.id === inspectedId) ?? null,
    [tasks, inspectedId],
  );

  const filteredTasks = useMemo(() => {
    const q = query.trim().toLowerCase();
    return tasks.filter((t) => {
      if (filter === 'active' && !isTaskActive(t.state)) return false;
      if (filter === 'done' && t.state !== 6) return false;
      if (filter === 'issues' && !isTaskIssue(t.state)) return false;
      if (q && !t.fileName.toLowerCase().includes(q) && !(t.sourceLabel || '').toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  }, [tasks, filter, query]);

  const handlePauseResume = async (task: TaskViewDTO) => {
    try {
      if (isTaskActive(task.state)) {
        await api.pauseTask(task.id);
      } else {
        await api.resumeTask(task.id);
      }
      await onRefreshTasks();
    } catch (err) {
      showToast({ body: `操作失败：${String(err)}`, type: 'error' });
    }
  };

  const handleRemove = async (task: TaskViewDTO, deleteLocal: boolean) => {
    await api.removeTask(task.id, deleteLocal);
    if (inspectedId === task.id) setDrawerOpen(false);
    showToast({ body: deleteLocal ? '已删除任务及本地文件' : '已移除任务记录' });
    await onRefreshTasks();
  };

  const handleClearAll = async () => {
    await api.removeAllTasks(clearLocalFiles);
    setClearOpen(false);
    setDrawerOpen(false);
    showToast({ body: '已清空下载队列' });
    await onRefreshTasks();
  };

  const columns = useMemo<TableColumn<TaskViewDTO>[]>(
    () => [
      {
        key: 'fileName',
        header: '文件与来源',
        width: proportional(3, { minWidth: 230 }),
        renderCell: (t) => (
          <VStack gap={0.5}>
            <Text type="body" maxLines={1}>
              {t.fileName}
            </Text>
            <HStack gap={1.5} vAlign="center">
              <Badge label={t.sourceLabel || t.platform || '直链'} variant="neutral" />
              {t.errorMessage && (
                <Badge label={t.errorMessage} variant="error" />
              )}
            </HStack>
          </VStack>
        ),
      },
      {
        key: 'progress',
        header: '进度',
        width: proportional(2, { minWidth: 180 }),
        renderCell: (t) => {
          const pct =
            t.state === 6
              ? 100
              : t.totalBytes > 0
                ? Math.min(100, Math.round((t.downloaded / t.totalBytes) * 100))
                : 0;
          return (
            <VStack gap={1}>
              <ProgressBar
                label={`${t.fileName} 下载进度`}
                isLabelHidden
                value={pct}
                max={100}
                isIndeterminate={isTaskActive(t.state) && t.totalBytes <= 0}
                variant={taskProgressVariant(t.state)}
              />
              <HStack hAlign="between">
                <Text type="supporting" color="secondary" hasTabularNumbers>
                  {formatBytes(t.downloaded)} / {t.totalBytes > 0 ? formatBytes(t.totalBytes) : '未知'}
                </Text>
                <Text type="supporting" color="secondary" hasTabularNumbers>
                  {t.totalBytes > 0 || t.state === 6 ? `${pct}%` : '流式'}
                </Text>
              </HStack>
            </VStack>
          );
        },
      },
      {
        key: 'speed',
        header: '速率 / 并发',
        width: pixel(140),
        align: 'end',
        renderCell: (t) => (
          <VStack gap={0.5} hAlign="end">
            <Text type="body" hasTabularNumbers>
              {isTaskActive(t.state) ? formatSpeed(t.speedBytesSec) : '—'}
            </Text>
            <Text type="supporting" color="secondary" hasTabularNumbers>
              {isTaskActive(t.state)
                ? `${t.activeConns || t.connections} 线程 · ${formatEta(t.downloaded, t.totalBytes, t.speedBytesSec)}`
                : `${t.connections || 0} 线程`}
            </Text>
          </VStack>
        ),
      },
      {
        key: 'state',
        header: '状态',
        width: pixel(88),
        renderCell: (t) => (
          <Badge label={t.stateLabel} variant={taskStateBadgeVariant(t.state)} />
        ),
      },
      {
        key: 'actions',
        header: '操作',
        width: pixel(160),
        align: 'end',
        renderCell: (t) => (
          <HStack gap={0.5} hAlign="end">
            {t.state !== 6 && (
              <IconButton
                label={isTaskActive(t.state) ? '暂停' : '继续'}
                tooltip={isTaskActive(t.state) ? '暂停下载' : '继续下载'}
                size="sm"
                variant="ghost"
                icon={<Icon icon={isTaskActive(t.state) ? PauseIcon : PlayIcon} size="sm" />}
                onClick={() => handlePauseResume(t)}
              />
            )}
            {t.state === 6 && (
              <IconButton
                label="打开文件"
                tooltip="打开已下载文件"
                size="sm"
                variant="ghost"
                icon={<Icon icon={ArrowTopRightOnSquareIcon} size="sm" />}
                onClick={() =>
                  api.openTaskFile(t.id).catch((e) => showToast({ body: String(e), type: 'error' }))
                }
              />
            )}
            <IconButton
              label="打开目录"
              tooltip="在资源管理器中定位"
              size="sm"
              variant="ghost"
              icon={<Icon icon={FolderOpenIcon} size="sm" />}
              onClick={() =>
                api.openTaskFolder(t.id).catch((e) => showToast({ body: String(e), type: 'error' }))
              }
            />
            <IconButton
              label="任务详情"
              tooltip="查看详细信息"
              size="sm"
              variant="ghost"
              icon={<Icon icon={InformationCircleIcon} size="sm" />}
              onClick={() => {
                setInspectedId(t.id);
                setDrawerOpen(true);
              }}
            />
            <IconButton
              label="移除任务"
              tooltip="移除任务"
              size="sm"
              variant="ghost"
              icon={<Icon icon={TrashIcon} size="sm" />}
              onClick={() => handleRemove(t, false)}
            />
          </HStack>
        ),
      },
    ],
    [],
  );

  return (
    <Layout
      height="fill"
      header={
        <LayoutHeader hasDivider padding={4}>
          <VStack gap={3}>
            <HStack hAlign="between" vAlign="center" gap={3}>
              <VStack gap={0.5}>
                <Heading level={2}>下载队列</Heading>
                <Text type="supporting" color="secondary">
                  引擎：{stats.engineBackend}
                  {stats.relayRunning ? ` · 浏览器伴侣中继 :${stats.relayPort}` : ''}
                </Text>
              </VStack>
              <HStack gap={2} wrap="wrap">
                <Button
                  label="新建下载"
                  variant="primary"
                  size="sm"
                  icon={<Icon icon={PlusIcon} size="sm" />}
                  onClick={onOpenDirectModal}
                />
                <Button
                  label="打开下载目录"
                  variant="secondary"
                  size="sm"
                  icon={<Icon icon={FolderOpenIcon} size="sm" />}
                  onClick={() => api.openDownloadDir()}
                />
                <Button
                  label="全部继续"
                  variant="secondary"
                  size="sm"
                  icon={<Icon icon={PlayIcon} size="sm" />}
                  onClick={() => api.resumeAll().then(onRefreshTasks)}
                />
                <Button
                  label="全部暂停"
                  variant="secondary"
                  size="sm"
                  icon={<Icon icon={PauseIcon} size="sm" />}
                  onClick={() => api.pauseAll().then(onRefreshTasks)}
                />
                <Button
                  label="清空"
                  variant="ghost"
                  size="sm"
                  icon={<Icon icon={TrashIcon} size="sm" />}
                  isDisabled={tasks.length === 0}
                  onClick={() => setClearOpen(true)}
                />
              </HStack>
            </HStack>

            <Grid columns={{ minWidth: 180, max: 4 }} gap={3}>
              <Card variant="muted" padding={3}>
                <VStack gap={0.5}>
                  <Text type="supporting" color="secondary">
                    实时总速率
                  </Text>
                  <Heading level={3}>{formatSpeed(stats.totalSpeed)}</Heading>
                </VStack>
              </Card>
              <Card variant="muted" padding={3}>
                <VStack gap={0.5}>
                  <Text type="supporting" color="secondary">
                    正在下载
                  </Text>
                  <Heading level={3}>{stats.activeCount} 项</Heading>
                </VStack>
              </Card>
              <Card variant="muted" padding={3}>
                <VStack gap={0.5}>
                  <Text type="supporting" color="secondary">
                    已完成
                  </Text>
                  <Heading level={3}>{stats.doneCount} 项</Heading>
                </VStack>
              </Card>
              <Card variant="muted" padding={3}>
                <VStack gap={0.5}>
                  <Text type="supporting" color="secondary">
                    暂停 / 异常
                  </Text>
                  <Heading level={3}>{stats.issueCount} 项</Heading>
                </VStack>
              </Card>
            </Grid>

            <Toolbar
              label="任务筛选"
              size="sm"
              startContent={
                <SegmentedControl
                  label="筛选下载状态"
                  size="sm"
                  value={filter}
                  onChange={(v) => setFilter(v as FilterMode)}
                >
                  <SegmentedControlItem label={`全部 (${tasks.length})`} value="all" />
                  <SegmentedControlItem label={`进行中 (${stats.activeCount})`} value="active" />
                  <SegmentedControlItem label={`已完成 (${stats.doneCount})`} value="done" />
                  <SegmentedControlItem label={`暂停/异常 (${stats.issueCount})`} value="issues" />
                </SegmentedControl>
              }
              endContent={
                <TextInput
                  label="过滤任务"
                  isLabelHidden
                  size="sm"
                  placeholder="按文件名或来源筛选..."
                  value={query}
                  onChange={setQuery}
                  hasClear
                  width={220}
                />
              }
            />
          </VStack>
        </LayoutHeader>
      }
      content={
        <LayoutContent padding={0}>
          <Table
            data={filteredTasks}
            columns={columns}
            idKey="id"
            density="balanced"
            hasHover
            emptyState={
              <EmptyState
                icon={<Icon icon={ArrowDownTrayIcon} size="lg" />}
                title="当前筛选下暂无下载任务"
                description="可在「解析工作台」解析分享链接，或点击右上角「新建下载」直接添加 HTTP/HTTPS/磁力链接。"
                actions={
                  <Button
                    label="新建直链 / 磁力下载"
                    variant="primary"
                    icon={<Icon icon={PlusIcon} size="sm" />}
                    onClick={onOpenDirectModal}
                  />
                }
              />
            }
          />
        </LayoutContent>
      }
    >
      {/* 任务详情右侧抽屉 */}
      <Drawer
        isOpen={drawerOpen}
        onOpenChange={setDrawerOpen}
        label="任务详情"
        side="end"
        width={420}
        padding={0}
      >
        <Layout
          header={
            <DrawerHeader
              title="下载任务详情"
              subtitle={inspectedTask?.fileName}
              onOpenChange={setDrawerOpen}
              hasDivider
            />
          }
          content={
            <LayoutContent padding={4}>
              {inspectedTask && (
                <VStack gap={4}>
                  <MetadataList>
                    <MetadataListItem label="状态">
                      <Badge
                        label={inspectedTask.stateLabel}
                        variant={taskStateBadgeVariant(inspectedTask.state)}
                      />
                    </MetadataListItem>
                    <MetadataListItem label="来源平台">
                      {inspectedTask.sourceLabel || inspectedTask.platform}
                    </MetadataListItem>
                    <MetadataListItem label="已下载 / 总大小">
                      {formatBytes(inspectedTask.downloaded)} / {formatBytes(inspectedTask.totalBytes)}
                    </MetadataListItem>
                    <MetadataListItem label="并发连接">
                      {inspectedTask.activeConns} 活跃 / 上限 {inspectedTask.connections}
                    </MetadataListItem>
                    <MetadataListItem label="创建时间">
                      {formatTimestamp(inspectedTask.createdAt)}
                    </MetadataListItem>
                    <MetadataListItem label="保存路径">
                      <Text type="supporting">{inspectedTask.savePath}</Text>
                    </MetadataListItem>
                    <MetadataListItem label="下载链接">
                      <Text type="supporting" maxLines={3}>
                        {inspectedTask.url}
                      </Text>
                    </MetadataListItem>
                    {inspectedTask.errorMessage && (
                      <MetadataListItem label="错误信息">
                        <Badge label={inspectedTask.errorMessage} variant="error" />
                      </MetadataListItem>
                    )}
                  </MetadataList>

                  <Divider />

                  <VStack gap={2}>
                    <Button
                      label="复制下载链接"
                      variant="secondary"
                      width="100%"
                      icon={<Icon icon={DocumentDuplicateIcon} size="sm" />}
                      onClick={async () => {
                        await api.writeClipboard(inspectedTask.url);
                        showToast({ body: '已复制下载链接' });
                      }}
                    />
                    <Button
                      label="在资源管理器中打开"
                      variant="secondary"
                      width="100%"
                      icon={<Icon icon={FolderOpenIcon} size="sm" />}
                      onClick={() => api.openTaskFolder(inspectedTask.id)}
                    />
                    <Button
                      label="删除任务并删除本地文件"
                      variant="destructive"
                      width="100%"
                      icon={<Icon icon={TrashIcon} size="sm" />}
                      onClick={() => handleRemove(inspectedTask, true)}
                    />
                  </VStack>
                </VStack>
              )}
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end">
                <Button label="关闭" variant="secondary" onClick={() => setDrawerOpen(false)} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Drawer>

      {/* 清空队列确认对话框 */}
      <Dialog isOpen={clearOpen} onOpenChange={setClearOpen} width={440} padding={0}>
        <Layout
          header={<DialogHeader title="清空下载队列" onOpenChange={setClearOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <VStack gap={3}>
                <Text type="body">
                  确定要清空全部 {tasks.length} 条下载任务记录吗？正在下载的任务会被停止。
                </Text>
                <Switch
                  label="同时删除本地已下载/未完成文件"
                  value={clearLocalFiles}
                  onChange={setClearLocalFiles}
                  labelPosition="start"
                  labelSpacing="spread"
                  width="100%"
                />
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setClearOpen(false)} />
                <Button label="确认清空" variant="destructive" onClick={handleClearAll} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>
    </Layout>
  );
}
