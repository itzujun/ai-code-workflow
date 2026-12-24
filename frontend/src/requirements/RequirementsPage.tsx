import { PlusOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { Alert, Button, Empty, Flex, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import { listRequirements, statusView, taskTypes, type Requirement } from './api';
import { CreateRequirementModal } from './CreateRequirementModal';

export function RequirementsPage() {
  const [creating, setCreating] = useState(false);
  const items = useQuery({ queryKey: ['requirements'], queryFn: listRequirements });

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="center">
        <Typography.Title level={3} style={{ margin: 0 }}>
          需求
        </Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreating(true)}>
          新建需求
        </Button>
      </Flex>
      {items.error && <Alert type="error" showIcon title={items.error.message} />}
      <Table<Requirement>
        rowKey="id"
        dataSource={items.data}
        loading={items.isPending}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        scroll={{ x: 900 }}
        locale={{ emptyText: <Empty description="还没有需求，先新建一个" /> }}
        columns={[
          { title: '编号', width: 80, render: (_, r) => `#${r.id}` },
          { title: '标题', render: (_, r) => <a href={`#requirements/${r.id}`}>{r.title}</a> },
          {
            title: '状态',
            width: 110,
            render: (_, r) => <Tag color={statusView[r.status].color}>{statusView[r.status].label}</Tag>,
          },
          { title: '类型', width: 140, render: (_, r) => `${taskTypes[r.task_type].label} · ${r.risk_level}` },
          { title: '仓库', width: 200, dataIndex: 'repo' },
          { title: '基准分支', width: 140, dataIndex: 'base_branch' },
          { title: '提交人', width: 110, dataIndex: 'created_by' },
        ]}
      />
      {creating && (
        <CreateRequirementModal
          onClose={(id) => {
            setCreating(false);
            if (id) window.location.hash = `requirements/${id}`;
          }}
        />
      )}
    </Flex>
  );
}
