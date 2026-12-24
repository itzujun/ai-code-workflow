import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test } from 'vitest';
import { axisTicks } from './UsageChart';
import { formatTokens, UsagePanel, type Usage } from './usage';

const usage: Usage = {
  stage: 'code', calls: 2, input_tokens: 1000, cache_read_tokens: 20000, cache_write_tokens: 5, output_tokens: 300, duration_ms: 61000, partial: false,
};

test('token 数量格式', () => {
  expect([9999, 12345, 99_999_999, 123_456_789].map(formatTokens)).toEqual(['9,999', '1.2 万', '1 亿', '1.23 亿']);
});

test('合计包含缓存，并说明被中断的步骤', () => {
  render(<UsagePanel items={[usage, { ...usage, stage: 'fix', calls: 1, partial: true }]} />);
  expect(screen.getByText('42,610 token')).toBeInTheDocument();
  expect(screen.getAllByText('21,305')).toHaveLength(2);
  expect(screen.getByText('自动修复 *')).toBeInTheDocument();
  expect(screen.getByText(/实际用量可能更多/)).toBeInTheDocument();
});

test('柱状图可以排除缓存，刻度随之变化', async () => {
  render(<UsagePanel items={[usage]} />);
  expect(screen.getByRole('img', { name: '编码：输入（缓存命中） 20,000，输入 1,005，输出 300' })).toHaveTextContent('2.1 万');
  expect(screen.getAllByText('无记录')).toHaveLength(3); // 四个处理节点始终显示
  await userEvent.click(screen.getByText('不含缓存'));
  expect(screen.getByRole('img', { name: '编码：输入 1,005，输出 300' })).toHaveTextContent('1,305');
});

test('刻度为整数并覆盖最大值', () => {
  expect(axisTicks(5_001_515)).toEqual([0, 2_000_000, 4_000_000, 6_000_000]);
  expect(axisTicks(1305)).toEqual([0, 500, 1000, 1500]);
  expect(axisTicks(3)).toEqual([0, 1, 2, 3]);
  expect(axisTicks(0)).toEqual([0, 1]);
});
