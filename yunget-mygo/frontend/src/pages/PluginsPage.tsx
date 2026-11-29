import { useState } from 'react';
import { Layout, LayoutContent, LayoutFooter, LayoutHeader } from '@astryxdesign/core/Layout';
import { HStack, StackItem, VStack } from '@astryxdesign/core/Stack';
import { Card } from '@astryxdesign/core/Card';
import { Heading } from '@astryxdesign/core/Heading';
import { Text } from '@astryxdesign/core/Text';
import { Button } from '@astryxdesign/core/Button';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Icon } from '@astryxdesign/core/Icon';
import { Badge } from '@astryxdesign/core/Badge';
import { Switch } from '@astryxdesign/core/Switch';
import { TextInput } from '@astryxdesign/core/TextInput';
import { TextArea } from '@astryxdesign/core/TextArea';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { List, ListItem } from '@astryxdesign/core/List';
import { Divider } from '@astryxdesign/core/Divider';
import { useToast } from '@astryxdesign/core/Toast';
import {
  ArrowPathIcon,
  ArrowUturnLeftIcon,
  CodeBracketIcon,
  GlobeAltIcon,
  PlusIcon,
  PuzzlePieceIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import { api } from '../api/mygo';
import type { InstalledPlugin, MarketIndex, PluginSource } from '../types';
import { formatTimestamp } from '../utils/format';

interface PluginsPageProps {
  plugins: InstalledPlugin[];
  sources: PluginSource[];
  onRefreshBootstrap: () => Promise<void>;
}

const SAMPLE_PLUGIN_SCRIPT = `// YunGet moejs L1 插件示例
registerParser({
  name: '示例解析器',
  priority: 50,
  match: function(url) {
    return /^https:\\/\\/example\\.com\\/files\\//.test(url);
  },
  parse: function(ctx) {
    return [{
      url: ctx.input,
      fileName: 'example-file.bin',
      platform: 'plugin'
    }];
  }
});`;

export function PluginsPage({ plugins, sources, onRefreshBootstrap }: PluginsPageProps) {
  const showToast = useToast();
  const [tab, setTab] = useState<'installed' | 'market'>('installed');

  // Install script modal
  const [installOpen, setInstallOpen] = useState(false);
  const [pId, setPId] = useState('');
  const [pName, setPName] = useState('');
  const [pVer, setPVer] = useState('1.0.0');
  const [pScript, setPScript] = useState('');
  const [installing, setInstalling] = useState(false);

  // Market & sources
  const [sourceOpen, setSourceOpen] = useState(false);
  const [srcName, setSrcName] = useState('');
  const [srcUrl, setSrcUrl] = useState('');
  const [srcMirror, setSrcMirror] = useState('');
  const [marketIdx, setMarketIdx] = useState<MarketIndex | null>(null);
  const [fetchingSrc, setFetchingSrc] = useState<string | null>(null);

  const handleToggle = async (p: InstalledPlugin, enabled: boolean) => {
    try {
      await api.togglePlugin(p.id, enabled);
      showToast({ body: `${p.name} 已${enabled ? '启用' : '停用'}` });
      await onRefreshBootstrap();
    } catch (err) {
      showToast({ body: `切换状态失败：${String(err)}`, type: 'error' });
    }
  };

  const handleInstallScript = async () => {
    if (!pId.trim() || !pName.trim() || !pScript.trim()) {
      showToast({ body: '请填写完整的插件 ID、名称与脚本代码', type: 'error' });
      return;
    }
    setInstalling(true);
    try {
      await api.installPluginScript(pId.trim(), pName.trim(), pVer.trim() || '1.0.0', pScript);
      setInstallOpen(false);
      setPId('');
      setPName('');
      setPScript('');
      showToast({ body: '插件脚本已安装并加载到 moejs 沙箱' });
      await onRefreshBootstrap();
    } catch (err) {
      showToast({ body: `安装失败：${String(err)}`, type: 'error' });
    } finally {
      setInstalling(false);
    }
  };

  const handleRollback = async (p: InstalledPlugin) => {
    try {
      await api.rollbackPlugin(p.id);
      showToast({ body: `已回滚 ${p.name} 至上一个快照版本` });
      await onRefreshBootstrap();
    } catch (err) {
      showToast({ body: `回滚失败：${String(err)}`, type: 'error' });
    }
  };

  const handleUninstall = async (p: InstalledPlugin) => {
    await api.uninstallPlugin(p.id);
    showToast({ body: `已卸载 ${p.name}` });
    await onRefreshBootstrap();
  };

  const handleAddSource = async () => {
    if (!srcName.trim() || !srcUrl.trim()) {
      showToast({ body: '请填写源名称和索引 JSON 地址', type: 'error' });
      return;
    }
    try {
      await api.addPluginSource(srcName.trim(), srcUrl.trim(), srcMirror.trim());
      setSourceOpen(false);
      setSrcName('');
      setSrcUrl('');
      setSrcMirror('');
      showToast({ body: '已新增插件源' });
      await onRefreshBootstrap();
    } catch (err) {
      showToast({ body: `添加失败：${String(err)}`, type: 'error' });
    }
  };

  const handleFetchSource = async (src: PluginSource) => {
    setFetchingSrc(src.id);
    try {
      const idx = await api.fetchPluginMarket(src.id);
      setMarketIdx(idx);
      showToast({ body: `已拉取「${idx.sourceName}」，共 ${idx.plugins?.length ?? 0} 个插件` });
    } catch (err) {
      showToast({ body: `拉取插件索引失败：${String(err)}`, type: 'error' });
    } finally {
      setFetchingSrc(null);
    }
  };

  return (
    <Layout
      height="fill"
      header={
        <LayoutHeader hasDivider padding={4}>
          <HStack hAlign="between" vAlign="center" gap={3}>
            <VStack gap={0.5}>
              <Heading level={2}>插件中心</Heading>
              <Text type="supporting" color="secondary">
                基于纯 Go moejs L1 隔离沙箱运行自定义链接解析脚本，支持版本回滚与多源市场
              </Text>
            </VStack>
            <HStack gap={2} vAlign="center">
              <SegmentedControl
                label="插件视图"
                size="sm"
                value={tab}
                onChange={(v) => setTab(v as 'installed' | 'market')}
              >
                <SegmentedControlItem label={`已安装 (${plugins.length})`} value="installed" />
                <SegmentedControlItem label={`插件源市场 (${sources.length})`} value="market" />
              </SegmentedControl>
              <Button
                label="安装 JS 脚本"
                variant="primary"
                size="sm"
                icon={<Icon icon={CodeBracketIcon} size="sm" />}
                onClick={() => setInstallOpen(true)}
              />
            </HStack>
          </HStack>
        </LayoutHeader>
      }
      content={
        <LayoutContent padding={5}>
          {tab === 'installed' ? (
            plugins.length === 0 ? (
              <EmptyState
                icon={<Icon icon={PuzzlePieceIcon} size="lg" />}
                title="尚未安装任何解析插件"
                description="你可以直接粘贴本地 JS 解析脚本，或切换到「插件源市场」在线拉取社区扩展。"
                actions={
                  <HStack gap={2}>
                    <Button
                      label="安装本地 JS 脚本"
                      variant="primary"
                      icon={<Icon icon={PlusIcon} size="sm" />}
                      onClick={() => setInstallOpen(true)}
                    />
                    <Button
                      label="浏览插件源"
                      variant="secondary"
                      onClick={() => setTab('market')}
                    />
                  </HStack>
                }
              />
            ) : (
              <VStack gap={3}>
                {plugins.map((p) => (
                  <Card key={p.id} padding={4}>
                    <HStack hAlign="between" vAlign="center" gap={4}>
                      <StackItem size="fill">
                        <VStack gap={1}>
                          <HStack gap={2} vAlign="center" wrap="wrap">
                            <Heading level={4}>{p.name}</Heading>
                            <Badge label={`v${p.version}`} variant="blue" />
                            <Badge
                              label={p.trustLevel === 'official' ? '官方签名' : p.trustLevel || '社区'}
                              variant={p.trustLevel === 'official' ? 'success' : 'neutral'}
                            />
                            <Badge label={p.enabled ? '运行中' : '已停用'} variant={p.enabled ? 'success' : 'neutral'} />
                          </HStack>
                          <Text type="supporting" color="secondary">
                            ID：{p.id} · 安装于 {formatTimestamp(p.installedAt)} · 权限：
                            {(p.permissions ?? []).join(', ') || '基础沙箱'}
                          </Text>
                        </VStack>
                      </StackItem>
                      <HStack gap={2} vAlign="center">
                        <Switch
                          label={`启用 ${p.name}`}
                          isLabelHidden
                          value={p.enabled}
                          onChange={(checked) => handleToggle(p, checked)}
                        />
                        <IconButton
                          label="回滚上一版本"
                          tooltip="回滚到上一个快照版本"
                          size="sm"
                          variant="secondary"
                          icon={<Icon icon={ArrowUturnLeftIcon} size="sm" />}
                          onClick={() => handleRollback(p)}
                        />
                        <IconButton
                          label="卸载插件"
                          tooltip="卸载插件"
                          size="sm"
                          variant="ghost"
                          icon={<Icon icon={TrashIcon} size="sm" />}
                          onClick={() => handleUninstall(p)}
                        />
                      </HStack>
                    </HStack>
                  </Card>
                ))}
              </VStack>
            )
          ) : (
            <VStack gap={4}>
              <Card padding={4}>
                <VStack gap={3}>
                  <HStack hAlign="between" vAlign="center">
                    <Heading level={4}>已订阅插件源</Heading>
                    <Button
                      label="新增插件源"
                      size="sm"
                      variant="secondary"
                      icon={<Icon icon={PlusIcon} size="sm" />}
                      onClick={() => setSourceOpen(true)}
                    />
                  </HStack>
                  {sources.length === 0 ? (
                    <EmptyState
                      isCompact
                      title="暂无插件源"
                      description="添加 JSON 索引地址即可在线拉取社区解析插件。"
                    />
                  ) : (
                    <List hasDividers density="balanced" edge="outset">
                      {sources.map((src) => (
                        <ListItem
                          key={src.id}
                          label={src.name}
                          description={src.indexUrl}
                          startContent={<Icon icon={GlobeAltIcon} size="sm" />}
                          endContent={
                            <HStack gap={1.5}>
                              <Button
                                label="拉取列表"
                                size="sm"
                                variant="secondary"
                                isLoading={fetchingSrc === src.id}
                                icon={<Icon icon={ArrowPathIcon} size="sm" />}
                                onClick={() => handleFetchSource(src)}
                              />
                              <IconButton
                                label="移除源"
                                size="sm"
                                variant="ghost"
                                icon={<Icon icon={TrashIcon} size="sm" />}
                                onClick={() => api.removePluginSource(src.id).then(onRefreshBootstrap)}
                              />
                            </HStack>
                          }
                        />
                      ))}
                    </List>
                  )}
                </VStack>
              </Card>

              {marketIdx && (
                <Card padding={4}>
                  <VStack gap={3}>
                    <HStack hAlign="between" vAlign="center">
                      <Heading level={4}>{marketIdx.sourceName}</Heading>
                      <Badge label={`${marketIdx.plugins?.length ?? 0} 个可用插件`} variant="info" />
                    </HStack>
                    <Divider />
                    {(marketIdx.plugins ?? []).length === 0 ? (
                      <EmptyState isCompact title="该源当前没有可用插件" />
                    ) : (
                      <List hasDividers density="balanced" edge="outset">
                        {marketIdx.plugins.map((mp) => (
                          <ListItem
                            key={mp.id}
                            label={mp.name}
                            description={`${mp.description || mp.id} · 最新 v${mp.versions?.[0]?.version || '1.0.0'}`}
                            endContent={
                              <Badge label={mp.author || '社区'} variant="neutral" />
                            }
                          />
                        ))}
                      </List>
                    )}
                  </VStack>
                </Card>
              )}
            </VStack>
          )}
        </LayoutContent>
      }
    >
      {/* 安装本地 JS 脚本对话框 */}
      <Dialog isOpen={installOpen} onOpenChange={setInstallOpen} width={640} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="安装本地 moejs 解析插件" onOpenChange={setInstallOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <VStack gap={3}>
                <HStack gap={2}>
                  <StackItem size="fill">
                    <TextInput
                      label="插件 ID"
                      placeholder="com.example.my-parser"
                      value={pId}
                      onChange={setPId}
                      isRequired
                      width="100%"
                    />
                  </StackItem>
                  <StackItem size="fill">
                    <TextInput
                      label="显示名称"
                      placeholder="自定义直链解析器"
                      value={pName}
                      onChange={setPName}
                      isRequired
                      width="100%"
                    />
                  </StackItem>
                  <TextInput
                    label="版本"
                    value={pVer}
                    onChange={setPVer}
                    width={100}
                  />
                </HStack>
                <HStack hAlign="end">
                  <Button
                    label="填入示例模板"
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      setPId((v) => v || 'com.yunget.custom-demo');
                      setPName((v) => v || '自定义示例解析器');
                      setPScript(SAMPLE_PLUGIN_SCRIPT);
                    }}
                  />
                </HStack>
                <TextArea
                  label="插件 JavaScript 脚本代码"
                  placeholder="粘贴符合 YunGet L1 插件规范的 JS 代码..."
                  value={pScript}
                  onChange={setPScript}
                  rows={10}
                  isRequired
                  width="100%"
                />
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setInstallOpen(false)} />
                <Button
                  label="安装并启用"
                  variant="primary"
                  isLoading={installing}
                  onClick={handleInstallScript}
                />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>

      {/* 新增插件源对话框 */}
      <Dialog isOpen={sourceOpen} onOpenChange={setSourceOpen} width={500} padding={0} purpose="form">
        <Layout
          header={<DialogHeader title="添加插件市场源" onOpenChange={setSourceOpen} hasDivider />}
          content={
            <LayoutContent padding={4}>
              <VStack gap={3}>
                <TextInput
                  label="源名称"
                  placeholder="例如：社区精选插件源"
                  value={srcName}
                  onChange={setSrcName}
                  isRequired
                  width="100%"
                />
                <TextInput
                  label="索引 JSON 地址"
                  placeholder="https://.../index.json"
                  value={srcUrl}
                  onChange={setSrcUrl}
                  isRequired
                  width="100%"
                />
                <TextInput
                  label="镜像前缀（可选）"
                  placeholder="留空则跟随全局 GitHub 镜像设置"
                  value={srcMirror}
                  onChange={setSrcMirror}
                  width="100%"
                />
              </VStack>
            </LayoutContent>
          }
          footer={
            <LayoutFooter hasDivider padding={3}>
              <HStack hAlign="end" gap={2}>
                <Button label="取消" variant="ghost" onClick={() => setSourceOpen(false)} />
                <Button label="添加源" variant="primary" onClick={handleAddSource} />
              </HStack>
            </LayoutFooter>
          }
        />
      </Dialog>
    </Layout>
  );
}
