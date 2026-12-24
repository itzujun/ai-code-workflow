import { useQuery } from '@tanstack/react-query';
import { Alert, Card, Empty, Flex, Segmented, Select, Spin, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import { listRepos } from '../repos/api';
import { listRepoCases, statusView, type CaseResult, type RepoCase } from '../requirements/api';
import { CaseDetail, caseState } from '../requirements/TestCasesPanel';

const formatTime = (s: string) => new Date(s).toLocaleString('zh-CN', { hour12: false });

/** 查看仓库中某个需求的测试用例和执行情况。 */
export function CasesPage({ repoId }: { repoId?: number }) {
  const repos = useQuery({ queryKey: ['repos'], queryFn: listRepos });
  const ready = repos.data?.filter((r) => r.clone_status === 'ready') ?? [];
  const selected = repoId ?? ready[0]?.id;
  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="center" gap={16} wrap>
        <Typography.Title level={3} style={{ margin: 0 }}>
          测试用例
        </Typography.Title>
        <Select
          aria-label="选择仓库"
          style={{ minWidth: 260 }}
          loading={repos.isPending}
          value={selected}
          placeholder="选择仓库"
          options={ready.map((r) => ({ value: r.id, label: r.canonical_url.replace('github.com/', '') }))}
          onChange={(id: number) => {
            window.location.hash = `cases/${id}`;
          }}
        />
      </Flex>
      {repos.error && <Alert type="error" showIcon title={repos.error.message} />}
      {repos.data && ready.length === 0 && <Empty description="没有可用的仓库，请先在仓库管理中添加" />}
      {selected !== undefined && <RepoCases key={selected} repoId={selected} />}
    </Flex>
  );
}

const isActive = (c: RepoCase) => c.requirement_status === 'coding' || c.requirement_status === 'checking';
const filters: { value: CaseResult | 'all'; label: string }[] = [
  { value: 'all', label: '全部' },
  { value: 'passed', label: '通过' },
  { value: 'failed', label: '失败' },
  { value: 'skipped', label: '跳过' },
  { value: '', label: '未执行' },
];

function RepoCases({ repoId }: { repoId: number }) {
  const query = useQuery({
    queryKey: ['repo-cases', repoId],
    queryFn: () => listRepoCases(repoId),
    refetchInterval: (q) => (q.state.data?.some(isActive) ? 3000 : false),
  });
  const [result, setResult] = useState<CaseResult | 'all'>('all');
  const [picked, setPicked] = useState<number>();

  if (!query.data) return query.error ? <Alert type="error" showIcon title={query.error.message} /> : <Spin />;
  if (query.data.length === 0) return <Empty description="还没有用例。需求确认后，与技术方案一起生成" />;
  const requirements = [...new Map(query.data.map((c) => [c.requirement_id, c]))];
  const current = query.data.find((c) => c.requirement_id === picked) ?? query.data[0]!; // 默认最新的需求
  const scoped = query.data.filter((c) => c.requirement_id === current.requirement_id);
  const count = (v: CaseResult | 'all') => (v === 'all' ? scoped : scoped.filter((c) => c.case.result === v)).length;
  return (
    <Card size="small">
      <Flex vertical gap={12}>
        {query.error && <Alert type="warning" showIcon title={`刷新失败：${query.error.message}`} />}
        <Flex gap={12} align="center" wrap>
          <Select
            aria-label="选择需求"
            showSearch={{ optionFilterProp: 'label' }}
            style={{ minWidth: 280 }}
            value={current.requirement_id}
            onChange={(id: number) => {
              setPicked(id);
              setResult('all');
            }}
            options={requirements.map(([id, c]) => ({ value: id, label: `#${id} ${c.requirement_title}` }))}
          />
          <Tag color={statusView[current.requirement_status].color}>{statusView[current.requirement_status].label}</Tag>
          <a href={`#requirements/${current.requirement_id}`}>查看需求</a>
        </Flex>
        <div>
          <Segmented
            value={result}
            onChange={setResult}
            options={filters.map((f) => ({ value: f.value, label: `${f.label} ${count(f.value)}` }))}
          />
        </div>
        <Table<RepoCase>
          rowKey={(c) => `${c.requirement_id}-${c.case.code}`}
          size="small"
          dataSource={scoped.filter((c) => result === 'all' || c.case.result === result)}
          pagination={{ defaultPageSize: 50, hideOnSinglePage: true }}
          scroll={{ x: 760 }}
          locale={{ emptyText: '没有符合条件的用例' }}
          expandable={{
            expandedRowRender: (c) => (
              <>
                <CaseDetail item={c.case} />
                <strong>执行记录</strong>
                {c.runs.length === 0 && <div>还没有执行</div>}
                {c.runs.map((run, i) => (
                  <div key={i} style={{ marginTop: 4 }}>
                    <Tag color={caseState({ ...c.case, result: run.result }).color}>{caseState({ ...c.case, result: run.result }).label}</Tag>
                    <Typography.Text type="secondary">
                      {formatTime(run.created_at)} · {run.author || '平台自动执行'} · {run.commit_sha.slice(0, 8)}
                      {run.note && ` · ${run.note}`}
                    </Typography.Text>
                  </div>
                ))}
              </>
            ),
          }}
          columns={[
            { title: '编号', width: 80, render: (_, c) => c.case.code },
            { title: '用例', render: (_, c) => c.case.title },
            { title: '优先级', width: 70, render: (_, c) => c.case.priority },
            { title: '类型', width: 60, render: (_, c) => (c.case.kind === 'auto' ? '自动' : '手工') },
            {
              title: '当前结果',
              width: 100,
              render: (_, c) => {
                const state = caseState(c.case, c.requirement_status === 'checking');
                return <Tag color={state.color}>{state.label}</Tag>;
              },
            },
            { title: '最近执行', width: 170, render: (_, c) => (c.runs[0] ? formatTime(c.runs[0].created_at) : '-') },
          ]}
        />
      </Flex>
    </Card>
  );
}
