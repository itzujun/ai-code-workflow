import { render, screen } from '@testing-library/react';
import { expect, test } from 'vitest';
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
