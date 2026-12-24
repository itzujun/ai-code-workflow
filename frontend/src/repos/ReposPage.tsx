import { PlusOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Empty, Flex, Space, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import { AddRepoModal } from './AddRepoModal';
import { cloneRepo, kindLabels, listRepos, type CloneStatus, type Repo } from './api';
import { RepoSettingsDrawer } from './RepoSettingsDrawer';

const statusView: Record<CloneStatus, { label: string; color: string }> = {
  pending: { label: '等待克隆', color: 'default' },
  cloning: { label: '克隆中', color: 'processing' },
  ready: { label: '可用', color: 'success' },
  empty: { label: '空仓库', color: 'warning' },
  failed: { label: '克隆失败', color: 'error' },
};

const isActive = (r: Repo) => r.clone_status === 'pending' || r.clone_status === 'cloning';

export function ReposPage() {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Repo | null>(null);
  const client = useQueryClient();
  const repos = useQuery({
    queryKey: ['repos'],
    queryFn: listRepos,
    refetchInterval: (q) => (q.state.data?.some(isActive) ? 1500 : false),
  });
  const retry = useMutation({
    mutationFn: cloneRepo,
    onSettled: () => client.invalidateQueries({ queryKey: ['repos'] }),
  });
  const error = repos.error ?? retry.error;

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="center">
        <Typography.Title level={3} style={{ margin: 0 }}>
          仓库管理
        </Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setAdding(true)}>
          添加仓库
        </Button>
      </Flex>
      {error && <Alert type="error" showIcon title={error.message} />}
      <Table<Repo>
        rowKey="id"
        dataSource={repos.data}
        loading={repos.isPending}
        pagination={false}
        scroll={{ x: 800 }}
        locale={{ emptyText: <Empty description="还没有仓库，先添加一个" /> }}
        columns={[
          {
            title: '仓库',
            render: (_, r) => (
              <>
                <Typography.Text strong>{r.canonical_url.replace('github.com/', '')}</Typography.Text>
                <br />
                <Typography.Text type="secondary" copyable>
                  {r.git_url}
                </Typography.Text>
              </>
            ),
          },
          { title: '类型', width: 80, render: (_, r) => kindLabels[r.kind] },
          { title: '默认分支', width: 120, render: (_, r) => r.default_branch || '-' },
          {
            title: '状态',
            width: 280,
            render: (_, r) => (
              <>
                <Tag color={statusView[r.clone_status].color}>{statusView[r.clone_status].label}</Tag>
                {r.clone_error && (
                  <Typography.Paragraph type="secondary" style={{ margin: '4px 0 0', whiteSpace: 'pre-wrap' }}>
                    {r.clone_error}
                  </Typography.Paragraph>
                )}
              </>
            ),
          },
          {
            title: '测试命令',
            width: 180,
            render: (_, r) =>
              r.test_cmd ? <Typography.Text code>{r.test_cmd}</Typography.Text> : <Tag color="warning">未配置</Tag>,
          },
          {
            title: '操作',
            width: 160,
            render: (_, r) => (
              <Space>
                <Button size="small" onClick={() => setEditing(r)}>
                  配置
                </Button>
                {(r.clone_status === 'failed' || r.clone_status === 'empty') && (
                  <Button
                    size="small"
                    loading={retry.isPending && retry.variables === r.id}
                    onClick={() => retry.mutate(r.id)}
                  >
                    重试
                  </Button>
                )}
              </Space>
            ),
          },
        ]}
      />
      <AddRepoModal open={adding} onClose={() => setAdding(false)} />
      {editing && <RepoSettingsDrawer key={editing.id} repo={editing} onClose={() => setEditing(null)} />}
    </Flex>
  );
}
