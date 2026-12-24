import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Empty, Flex, Input, Select, Space, Spin, Tabs, Tag, Typography } from 'antd';
import { useState } from 'react';
import { Markdown } from '../Markdown';
import { listRepos } from '../repos/api';
import { formatTokens, totalTokens } from '../usage';
import { cancelKnowledge, generateKnowledge, getKnowledge, saveKnowledge, type Knowledge, type KnowledgeDoc } from './api';

export function KnowledgePage({ repoId }: { repoId?: number }) {
  const repos = useQuery({ queryKey: ['repos'], queryFn: listRepos });
  const ready = repos.data?.filter((r) => r.clone_status === 'ready') ?? [];
  const selected = repoId ?? ready[0]?.id;

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="center" gap={16} wrap>
        <Typography.Title level={3} style={{ margin: 0 }}>
          知识库
        </Typography.Title>
        <Select
          aria-label="选择仓库"
          style={{ minWidth: 260 }}
          loading={repos.isPending}
          value={selected}
          placeholder="选择仓库"
          options={ready.map((r) => ({ value: r.id, label: r.canonical_url.replace('github.com/', '') }))}
          onChange={(id: number) => {
            window.location.hash = `knowledge/${id}`;
          }}
        />
      </Flex>
      {repos.error && <Alert type="error" showIcon title={repos.error.message} />}
      {repos.data && ready.length === 0 && <Empty description="没有可用的仓库，请先在仓库管理中添加" />}
      {selected !== undefined && <RepoKnowledge key={selected} repoId={selected} />}
    </Flex>
  );
}

function RepoKnowledge({ repoId }: { repoId: number }) {
  const client = useQueryClient();
  const queryKey = ['knowledge', repoId];
  const query = useQuery({
    queryKey,
    queryFn: () => getKnowledge(repoId),
    refetchInterval: (q) => (isBusy(q.state.data) ? 1500 : false),
  });
  const refresh = () => client.invalidateQueries({ queryKey });
  const run = useMutation({ mutationFn: (fn: (id: number) => Promise<unknown>) => fn(repoId), onSettled: refresh });

  if (!query.data) return query.error ? <Alert type="error" showIcon title={query.error.message} /> : <Spin />;
  const { items, branch, current_sha, job, usage = [] } = query.data;
  const busy = isBusy(query.data);
  const done = items.filter((d) => d.id !== 0);
  const outdated = done.filter((d) => d.commit_sha !== current_sha).length;

  function download() {
    const text = done.map((d) => `# ${d.title}\n\n${d.content}`).join('\n\n');
    const url = URL.createObjectURL(new Blob([text], { type: 'text/markdown' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `knowledge-${repoId}.md`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <>
      <Flex justify="space-between" align="center" gap={16} wrap>
        <Typography.Text type="secondary">
          分支 {branch} · 已生成 {done.length}/{items.length} 个主题。生成 PRD、技术方案和代码时会自动参考。
          {usage.length > 0 && `累计使用 ${formatTokens(totalTokens(usage))} token${usage.some((u) => u.partial) ? '以上' : ''}。`}
        </Typography.Text>
        <Space>
          {done.length > 0 && <Button onClick={download}>下载</Button>}
          {busy ? (
            <Button danger loading={run.isPending} onClick={() => run.mutate(cancelKnowledge)}>
              停止
            </Button>
          ) : (
            <Button type="primary" loading={run.isPending} onClick={() => run.mutate(generateKnowledge)}>
              {done.length === 0 ? '生成知识库' : done.length < items.length ? '继续生成' : outdated > 0 ? '更新知识库' : '重新生成'}
            </Button>
          )}
        </Space>
      </Flex>
      {run.error && <Alert type="error" showIcon title={run.error.message} />}
      {busy && (
        <Alert type="info" icon={<Spin size="small" />} showIcon title={job?.progress || '等待执行'} />
      )}
      {!busy && job?.status === 'failed' && <Alert type="error" showIcon title="知识库没有全部生成" description={job.error} />}
      {!busy && outdated > 0 && (
        <Alert type="warning" showIcon title={`代码已更新，有 ${outdated} 个主题可能过时，建议更新知识库`} />
      )}
      <Card size="small">
        <Tabs
          items={items.map((d) => ({
            key: d.topic,
            label: d.title,
            children: <TopicPanel repoId={repoId} doc={d} currentSha={current_sha} onChanged={refresh} />,
          }))}
        />
      </Card>
    </>
  );
}

const isBusy = (k?: Knowledge) => k?.job?.status === 'queued' || k?.job?.status === 'running';

interface PanelProps {
  repoId: number;
  doc: KnowledgeDoc;
  currentSha: string;
  onChanged: () => Promise<unknown>;
}

function TopicPanel({ repoId, doc, currentSha, onChanged }: PanelProps) {
  // 记录开始编辑时的版本：期间有新版本时由后端拒绝，不会覆盖
  const [draft, setDraft] = useState<{ baseId: number; text: string } | null>(null);
  const save = useMutation({
    mutationFn: (d: { baseId: number; text: string }) => saveKnowledge(repoId, doc.topic, d.baseId, d.text),
    onSuccess: async () => {
      await onChanged();
      setDraft(null);
    },
  });

  if (doc.id === 0) return <Empty description="还没有生成" />;
  if (draft) {
    return (
      <Flex vertical gap={12}>
        {save.error && <Alert type="error" showIcon title={save.error.message} />}
        <Input.TextArea
          aria-label="编辑知识库"
          autoSize={{ minRows: 16, maxRows: 32 }}
          style={{ fontFamily: 'monospace' }}
          value={draft.text}
          onChange={(e) => setDraft({ ...draft, text: e.target.value })}
        />
        <Space>
          <Button type="primary" loading={save.isPending} onClick={() => save.mutate(draft)}>
            保存
          </Button>
          <Button
            onClick={() => {
              setDraft(null);
              save.reset();
            }}
          >
            放弃修改
          </Button>
        </Space>
      </Flex>
    );
  }
  return (
    <Flex vertical gap={12}>
      <Flex justify="space-between" gap={8} wrap>
        <Space wrap>
          <Tag>v{doc.version}</Tag>
          <Tag>{doc.source === 'ai' ? 'AI 生成' : '人工编辑'}</Tag>
          {doc.commit_sha !== currentSha && <Tag color="warning">可能过时</Tag>}
          <Typography.Text type="secondary">
            {new Date(doc.created_at).toLocaleString('zh-CN')} · {doc.branch} · {doc.commit_sha.slice(0, 8)}
          </Typography.Text>
        </Space>
        <Button size="small" onClick={() => setDraft({ baseId: doc.id, text: doc.content })}>
          编辑
        </Button>
      </Flex>
      <Markdown>{doc.content}</Markdown>
      {doc.sources.length > 0 && (
        <Typography.Paragraph type="secondary" style={{ margin: 0 }}>
          参考文件：
          {doc.sources.map((f) => (
            <Typography.Text key={f} code>
              {f}
            </Typography.Text>
          ))}
        </Typography.Paragraph>
      )}
    </Flex>
  );
}
