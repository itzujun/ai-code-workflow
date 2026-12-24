import { expect, test } from 'vitest';
import type { CheckRun, Job } from './api';
import { countActions, failedKinds, formatElapsed, jobSteps, toActivities } from './progress';

const events = ['说明：先看存储代码', '正在搜索 a', '正在搜索 b', '正在阅读 a.go', '正在阅读 b.go', '正在阅读 a.go', '正在修改 a.go', '正在执行测试：make test'].map(
  (content, id) => ({ id, content, created_at: '2026-01-01T00:00:00Z' }),
);
const job = (phases: string[], round = 0, type = 'code'): Job => ({
  type, status: 'running', error: '', progress: '', phases, round, started_at: '', phase_started_at: '',
});

test('合并连续的同类动作', () => {
  const list = toActivities(events);
  expect(list.map((a) => a.text)).toEqual([
    '先看存储代码', '在代码中搜索了 2 次', '阅读 a.go、b.go', '修改 a.go', '正在执行测试：make test',
  ]);
  expect(list.map((a) => a.narration)).toEqual([true, false, false, false, false]);
  expect(countActions(events)).toEqual({ read: 2, edited: 1, searches: 2 });
});

test('步骤位置：修复时回到编写，没有执行的检查不显示', () => {
  expect(jobSteps(job(['prepare', 'precheck', 'write', 'commit', 'check', 'write'], 1))).toMatchObject({
    current: 2, headline: 'AI 正在自动修复（第 1 轮，最多 3 轮）',
  });
  expect(jobSteps(job(['prepare', 'write']))).toMatchObject({ current: 1, titles: ['准备代码', 'AI 编写代码', '整理并提交', '编译和测试'] });
  expect(jobSteps(job(['prepare', 'write'], 0, 'generate_prd'))?.headline).toBe('AI 正在阅读代码并编写 PRD');
  expect(jobSteps(job([]))).toBeNull();
});

test('只取最近一组检查的失败项', () => {
  const run = (kind: CheckRun['kind'], passed: boolean, commit_sha: string) => ({ kind, passed, commit_sha, round: 0 }) as CheckRun;
  expect(failedKinds([run('test', false, 'b'), run('lint', false, 'b'), run('build', true, 'b'), run('scan', false, 'a')])).toEqual(['lint', 'test']);
  expect(failedKinds([])).toEqual([]);
});

test('运行时间保留秒', () => {
  expect([5000, 185_000, 3_720_000].map(formatElapsed)).toEqual(['5 秒', '3 分 5 秒', '1 小时 2 分']);
});
