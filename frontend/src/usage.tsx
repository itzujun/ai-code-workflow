import { Descriptions, Empty, Flex, Table, Typography } from 'antd';
import { formatMs } from './duration';
import { UsageChart } from './UsageChart';

export interface Usage {
  stage: 'prd' | 'td' | 'code' | 'fix' | 'review' | 'knowledge';
  calls: number;
  input_tokens: number; // 不含缓存
  cache_read_tokens: number;
  cache_write_tokens: number;
  output_tokens: number;
  duration_ms: number;
  partial: boolean;
}

export const stageNames: Record<Usage['stage'], string> = {
  prd: '需求（PRD）', td: '技术方案与用例', code: '编码', fix: '自动修复', review: 'AI 复审', knowledge: '知识库',
};

export const totalTokens = (items: Usage[]) =>
  items.reduce((n, u) => n + u.input_tokens + u.cache_read_tokens + u.cache_write_tokens + u.output_tokens, 0);

/** 12345 显示为 1.2 万。 */
export function formatTokens(n: number): string {
  if (n < 10_000) return n.toLocaleString('zh-CN');
  // 先舍入再选单位，避免出现“10000 万”
  const wan = Math.round(n / 1000) / 10;
  return wan < 10_000 ? `${wan} 万` : `${Math.round(n / 1_000_000) / 100} 亿`;
}

const sum = (items: Usage[], key: 'calls' | 'input_tokens' | 'cache_read_tokens' | 'cache_write_tokens' | 'output_tokens' | 'duration_ms') =>
  items.reduce((n, u) => n + u[key], 0);
const number = (n: number) => n.toLocaleString('zh-CN');

export function UsagePanel({ items, running = false }: { items: Usage[]; running?: boolean }) {
  if (items.length === 0) {
    return <Empty description={running ? 'AI 正在执行，完成第一步后开始显示用量' : '还没有用量记录。下次 AI 执行时开始统计'} />;
  }
  return (
    <Flex vertical gap={12}>
      <Descriptions
        size="small"
        items={[
          { key: 'total', label: '合计', children: `${number(totalTokens(items))} token` },
          { key: 'calls', label: 'AI 执行', children: `${sum(items, 'calls')} 次` },
          { key: 'time', label: 'AI 用时', children: formatMs(sum(items, 'duration_ms')) },
        ]}
      />
      <UsageChart items={items} />
      <Table<Usage>
        rowKey="stage"
        size="small"
        pagination={false}
        scroll={{ x: 680 }}
        dataSource={items}
        columns={[
          { title: '处理节点', render: (_, u) => stageNames[u.stage] + (u.partial ? ' *' : '') },
          { title: '次数', align: 'right', dataIndex: 'calls' },
          { title: '输入', align: 'right', render: (_, u) => number(u.input_tokens + u.cache_write_tokens) },
          { title: '输入（缓存命中）', align: 'right', render: (_, u) => number(u.cache_read_tokens) },
          { title: '输出', align: 'right', render: (_, u) => number(u.output_tokens) },
          { title: '合计', align: 'right', render: (_, u) => <strong>{number(totalTokens([u]))}</strong> },
          { title: '用时', align: 'right', render: (_, u) => formatMs(u.duration_ms) },
        ]}
      />
      <Typography.Text type="secondary">
        AI 执行过程中持续更新。编译、测试等检查不使用 AI，不消耗 token。
        {items.some((u) => u.partial) && (running ? ' 带 * 的步骤正在统计或曾被中断。' : ' 带 * 的步骤有执行被中断，实际用量可能更多。')}
      </Typography.Text>
    </Flex>
  );
}
