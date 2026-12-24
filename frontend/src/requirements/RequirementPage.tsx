import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Col, Flex, Input, Popconfirm, Row, Space, Spin, Steps, Table, Tabs, Tag, Typography } from 'antd';
import { useEffect, useRef, useState } from 'react';
import {
  act, approve, getRequirement, sendMessage, statusView, taskTypes, type Detail, type DocType, type Status, type TestCase,
} from './api';
import { DocumentPanel } from './DocumentPanel';
import { Markdown } from './Markdown';

const steps = ['需求', '技术方案', '编码', '检查', '评审', '合并'];
const stepOf: Partial<Record<Status, number>> = {
  clarifying: 0, planning: 1, coding: 2, checking: 3, reviewing: 4, merging: 5, done: 6,
};
const isBusy = (d?: Detail) => d?.job?.status === 'queued' || d?.job?.status === 'running';

export function RequirementPage({ id }: { id: number }) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ['requirements', id],
    queryFn: () => getRequirement(id),
    refetchInterval: (q) => (isBusy(q.state.data) ? 1500 : false),
  });
  const refresh = () => client.invalidateQueries({ queryKey: ['requirements'] });
  const run = useMutation({ mutationFn: (fn: () => Promise<unknown>) => fn(), onSettled: refresh });

  if (!query.data) {
    return query.error ? <Alert type="error" showIcon title={query.error.message} /> : <Spin />;
  }
  const { requirement: r, documents, test_cases, job } = query.data;
  const stage: DocType | null = r.status === 'clarifying' ? 'prd' : r.status === 'planning' ? 'td' : null;
  const busy = isBusy(query.data);
  const current = documents.find((d) => d.type === stage);
  const blocked = busy || job?.status === 'failed' || !current || current.questions.length > 0;
  const step = stepOf[r.status];

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="start" gap={16} wrap>
        <div>
          <a href="#requirements">← 返回需求列表</a>
          <Typography.Title level={3} style={{ margin: '4px 0' }}>
            #{r.id} {r.title} <Tag color={statusView[r.status].color}>{statusView[r.status].label}</Tag>
          </Typography.Title>
          <Typography.Text type="secondary">
            {taskTypes[r.task_type].label} · {r.risk_level} · {r.repo} · {r.base_branch} → {r.work_branch} · {r.created_by}
          </Typography.Text>
        </div>
        <Space wrap>
          {(stage || r.status === 'coding') && (
            <Popconfirm title="取消后不能恢复，确定取消这个需求吗？" okText="取消需求" cancelText="返回" onConfirm={() => run.mutate(() => act(id, 'cancel'))}>
              <Button danger>取消需求</Button>
            </Popconfirm>
          )}
          {stage === 'td' && (
            <Button disabled={busy} onClick={() => run.mutate(() => act(id, 'reopen'))}>
              退回修改 PRD
            </Button>
          )}
          {stage && (
            <Button
              type="primary"
              disabled={blocked}
              loading={run.isPending}
              onClick={() => current && run.mutate(() => approve(id, current.id))}
            >
              {stage === 'prd' ? '确认需求，生成技术方案' : '确认技术方案'}
            </Button>
          )}
        </Space>
      </Flex>
      {step !== undefined && <Steps size="small" current={step} items={steps.map((title) => ({ title }))} />}
      {run.error && <Alert type="error" showIcon title={run.error.message} />}
      {query.error && <Alert type="warning" showIcon title={`刷新失败：${query.error.message}`} />}
      {r.status === 'coding' && (
        <Alert type="info" showIcon title="需求和技术方案已确认" description="AI 编码功能正在开发，完成后可以从这里继续。" />
      )}
      {job?.status === 'failed' && stage && (
        <Alert
          type="error"
          showIcon
          title="AI 执行失败"
          description={<span style={{ whiteSpace: 'pre-wrap' }}>{job.error}</span>}
          action={<Button onClick={() => run.mutate(() => act(id, 'retry'))}>重试</Button>}
        />
      )}
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={9}>
          <Card title="对话" size="small">
            <Chat detail={query.data} stage={stage} onSent={refresh} />
          </Card>
        </Col>
        <Col xs={24} lg={15}>
          <Card size="small">
            <Tabs
              key={stage ?? 'td'}
              defaultActiveKey={stage ?? 'td'}
              items={[
                ...(['prd', 'td'] as const).map((type) => ({
                  key: type,
                  label: type === 'prd' ? 'PRD 需求文档' : 'TD 技术方案',
                  children: (
                    <DocumentPanel
                      requirementId={id}
                      docs={documents.filter((d) => d.type === type)}
                      editable={stage === type && !busy}
                      onChanged={refresh}
                    />
                  ),
                })),
                { key: 'cases', label: `自测用例（${test_cases.length}）`, children: <TestCases items={test_cases} /> },
              ]}
            />
          </Card>
        </Col>
      </Row>
    </Flex>
  );
}

function Chat({ detail, stage, onSent }: { detail: Detail; stage: DocType | null; onSent: () => Promise<unknown> }) {
  const { requirement: r, messages, job } = detail;
  const [text, setText] = useState('');
  const end = useRef<HTMLDivElement>(null);
  const busy = isBusy(detail);
  const send = useMutation({
    mutationFn: () => sendMessage(r.id, text),
    onSuccess: async () => {
      setText('');
      await onSent();
    },
  });

  useEffect(() => {
    end.current?.scrollIntoView?.({ block: 'nearest' });
  }, [messages.length, busy]);

  return (
    <Flex vertical gap={12}>
      <Flex vertical gap={12} style={{ maxHeight: 520, overflowY: 'auto' }}>
        <Bubble author={r.created_by} content={r.description} mine />
        {messages.map((m) => (
          <Bubble key={m.id} author={m.author} content={m.content} mine={m.role === 'user'} />
        ))}
        {busy && (
          <Space>
            <Spin size="small" />
            <Typography.Text type="secondary">{job?.progress || '等待执行'}</Typography.Text>
          </Space>
        )}
        <div ref={end} />
      </Flex>
      {send.error && <Alert type="error" showIcon title={send.error.message} />}
      {stage && (
        <>
          <Input.TextArea
            aria-label="消息"
            rows={3}
            maxLength={20000}
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={stage === 'prd' ? '回答问题，或说明要修改的内容' : '说明对技术方案或用例的修改意见'}
          />
          <Button type="primary" disabled={busy || !text.trim()} loading={send.isPending} onClick={() => send.mutate()}>
            发送
          </Button>
        </>
      )}
    </Flex>
  );
}

function Bubble({ author, content, mine }: { author: string; content: string; mine: boolean }) {
  return (
    <div style={{ padding: 12, borderRadius: 8, background: mine ? '#e6f4ff' : '#f5f5f5' }}>
      <Typography.Text type="secondary">{author}</Typography.Text>
      <Markdown>{content}</Markdown>
    </div>
  );
}

function TestCases({ items }: { items: TestCase[] }) {
  return (
    <Table<TestCase>
      rowKey="code"
      size="small"
      dataSource={items}
      pagination={false}
      scroll={{ x: 600 }}
      locale={{ emptyText: '确认需求后，与技术方案一起生成' }}
      expandable={{
        expandedRowRender: (c) => (
          <>
            {c.preconditions && <p>前置条件：{c.preconditions}</p>}
            <ol>
              {c.steps.map((s, i) => (
                <li key={i}>{s}</li>
              ))}
            </ol>
            <p>预期结果：{c.expected}</p>
          </>
        ),
      }}
      columns={[
        { title: '编号', width: 80, dataIndex: 'code' },
        { title: '用例', dataIndex: 'title' },
        { title: '验收标准', width: 120, render: (_, c) => c.ac_codes.join('、') },
        { title: '优先级', width: 80, dataIndex: 'priority' },
        { title: '类型', width: 80, render: (_, c) => (c.kind === 'auto' ? '自动' : '手工') },
      ]}
    />
  );
}
