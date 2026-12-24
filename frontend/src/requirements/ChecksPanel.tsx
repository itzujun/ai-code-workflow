import { Collapse, Empty, Flex, Tag, Typography } from 'antd';
import type { CheckRun, JobEvent } from './api';

const kinds: Record<CheckRun['kind'], string> = {
  format: '整理', build: '编译', lint: 'Lint', test: '测试', scan: '安全扫描', cases: '自测用例对应关系',
};

export function ChecksPanel({ items }: { items: CheckRun[] }) {
  if (items.length === 0) return <Empty description="还没有执行检查" />;
  return (
    <Collapse
      size="small"
      items={items.map((c) => ({
        key: c.id,
        label: (
          <Flex gap={8} wrap align="center">
            <Tag color={c.passed ? 'success' : 'error'}>{c.passed ? '通过' : '未通过'}</Tag>
            <span>{kinds[c.kind]}</span>
            <Tag>{c.is_baseline ? '原有代码' : c.round > 0 ? `第 ${c.round} 轮修复` : '首次检查'}</Tag>
            <Typography.Text type="secondary">
              {(c.duration_ms / 1000).toFixed(1)} 秒 · {c.commit_sha.slice(0, 8)}
            </Typography.Text>
          </Flex>
        ),
        children: (
          <>
            {c.command && <Typography.Text code>{c.command}</Typography.Text>}
            <pre style={{ margin: '8px 0 0', maxHeight: 400, overflow: 'auto', whiteSpace: 'pre-wrap', fontSize: 12 }}>
              {c.output || '没有输出'}
            </pre>
          </>
        ),
      }))}
    />
  );
}

export function EventsPanel({ items }: { items: JobEvent[] }) {
  if (items.length === 0) return <Empty description="还没有日志" />;
  return (
    <div style={{ maxHeight: 500, overflow: 'auto', fontFamily: 'monospace', fontSize: 12, lineHeight: 1.8 }}>
      {items.map((e) => (
        <div key={e.id}>
          <Typography.Text type="secondary">{new Date(e.created_at).toLocaleTimeString('zh-CN')}</Typography.Text> {e.content}
        </div>
      ))}
    </div>
  );
}
