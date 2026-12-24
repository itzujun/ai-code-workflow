import { expect, test } from 'vitest';
import type { Status, StatusEvent } from './api';
import { formatDuration, stepTimes } from './timeline';

const at = (m: number) => new Date(Date.UTC(2026, 0, 1, 0, m)).toISOString();
const events = (...list: [Status, number][]): StatusEvent[] => list.map(([status, m]) => ({ status, created_at: at(m) }));

test('反复修复时，编码从第一次开始算到最后一次离开', () => {
  const t = stepTimes(events(['clarifying', 0], ['planning', 5], ['coding', 9], ['checking', 12], ['coding', 13], ['checking', 15], ['reviewing', 16]));
  expect(t[0]).toEqual({ start: at(0), end: at(5) });
  expect(t[2]).toEqual({ start: at(9), end: at(15) });
  expect(t[3]).toEqual({ start: at(12), end: at(16) });
  expect(t[4]).toEqual({ start: at(16), end: null });
});

test('退回修改 PRD 后，技术方案的时间作废', () => {
  const t = stepTimes(events(['clarifying', 0], ['planning', 5], ['clarifying', 8]));
  expect(t).toEqual([{ start: at(0), end: null }]);
});

test('用时格式', () => {
  expect(formatDuration(at(0), at(0))).toBe('0 秒');
  expect(formatDuration(at(0), at(59))).toBe('59 分钟');
  expect(formatDuration(at(0), at(125))).toBe('2 小时 5 分钟');
  expect(formatDuration(at(0), at(26 * 60))).toBe('1 天 2 小时');
});
