import { useMutation } from '@tanstack/react-query';
import { Alert, Button, Flex, Form, Input, Modal, Space, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import { markCase, type CaseResult, type TestCase } from './api';

const results: Record<CaseResult, { label: string; color: string }> = {
  passed: { label: '通过', color: 'success' },
  failed: { label: '失败', color: 'error' },
  skipped: { label: '跳过', color: 'default' },
  '': { label: '待验证', color: 'warning' },
};

/** 用例的当前状态。自动用例由平台执行，不需要用户验证。 */
export function caseState(c: TestCase, checking = false): { label: string; color: string } {
  if (c.result || c.kind === 'manual') return results[c.result ?? ''];
  return checking ? { label: '执行中', color: 'processing' } : { label: '待执行', color: 'default' };
}

export function CaseDetail({ item: c }: { item: TestCase }) {
  return (
    <>
      {c.preconditions && <p>前置条件：{c.preconditions}</p>}
      <ol>
        {c.steps.map((s, i) => (
          <li key={i}>{s}</li>
        ))}
      </ol>
      <p>预期结果：{c.expected}</p>
      {c.test_ref && (
        <p>
          对应测试：<Typography.Text code>{c.test_ref}</Typography.Text>
        </p>
      )}
      {c.note && <p>备注：{c.note}</p>}
    </>
  );
}

interface Props {
  requirementId: number;
  items: TestCase[];
  canMark: boolean;
  checking?: boolean; // 正在执行测试
  onChanged: () => Promise<unknown>;
}

export function TestCasesPanel({ requirementId, items, canMark, checking, onChanged }: Props) {
  const [marking, setMarking] = useState<{ code: string; result: 'failed' | 'skipped' } | null>(null);
  const [form] = Form.useForm<{ note: string }>();
  const mark = useMutation({
    mutationFn: (v: { code: string; result: CaseResult; note?: string }) => markCase(requirementId, v.code, v.result, v.note),
    onSuccess: async () => {
      await onChanged();
      setMarking(null);
    },
  });

  return (
    <Flex vertical gap={12}>
      {canMark && items.some((c) => c.kind === 'manual' && !c.result) && (
        <Alert type="info" showIcon title="手工用例需要你亲自验证后标记结果。代码变化后，之前的结果会失效。" />
      )}
      {canMark && items.some((c) => c.kind === 'manual') && items.every((c) => c.result === 'passed' || c.result === 'skipped') && (
        <Alert type="success" showIcon title="自测用例已全部验证，请用页面上方的按钮继续下一步。" />
      )}
      {mark.error && <Alert type="error" showIcon title={mark.error.message} />}
      <Table<TestCase>
        rowKey="code"
        size="small"
        dataSource={items}
        pagination={false}
        scroll={{ x: 760 }}
        locale={{ emptyText: '确认需求后，与技术方案一起生成' }}
        expandable={{
          expandedRowRender: (c) => <CaseDetail item={c} />,
        }}
        columns={[
          { title: '编号', width: 80, dataIndex: 'code' },
          { title: '用例', dataIndex: 'title' },
          { title: '验收标准', width: 110, render: (_, c) => c.ac_codes.join('、') },
          { title: '优先级', width: 70, dataIndex: 'priority' },
          { title: '类型', width: 60, render: (_, c) => (c.kind === 'auto' ? '自动' : '手工') },
          {
            title: '结果',
            width: 90,
            render: (_, c) => <Tag color={caseState(c, checking).color}>{caseState(c, checking).label}</Tag>,
          },
          {
            title: '验证',
            width: 190,
            hidden: !canMark,
            render: (_, c) =>
              c.kind === 'manual' && (
                <Space size={4}>
                  <Button
                    size="small"
                    disabled={c.result === 'passed'}
                    loading={mark.isPending && mark.variables.code === c.code && mark.variables.result === 'passed'}
                    onClick={() => mark.mutate({ code: c.code, result: 'passed' })}
                  >
                    {c.result === 'passed' ? '已通过' : '通过'}
                  </Button>
                  <Button size="small" danger onClick={() => setMarking({ code: c.code, result: 'failed' })}>
                    失败
                  </Button>
                  <Button size="small" onClick={() => setMarking({ code: c.code, result: 'skipped' })}>
                    跳过
                  </Button>
                </Space>
              ),
          },
        ]}
      />
      {marking && (
        <Modal
          title={`${marking.code}：${results[marking.result].label}`}
          open
          onCancel={() => setMarking(null)}
          onOk={form.submit}
          okText="保存"
          cancelText="取消"
          confirmLoading={mark.isPending}
        >
          <Form form={form} layout="vertical" onFinish={({ note }) => mark.mutate({ ...marking, note })}>
            <Form.Item
              name="note"
              label="原因"
              extra={marking.result === 'failed' ? '保存后，请在对话中说明问题，让 AI 修复。' : undefined}
              rules={[{ required: true, whitespace: true, message: '请填写原因' }, { max: 2000 }]}
            >
              <Input.TextArea rows={3} />
            </Form.Item>
          </Form>
        </Modal>
      )}
    </Flex>
  );
}
