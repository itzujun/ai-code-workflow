import { expect, test } from 'vitest';
import type { CheckRun, Job } from './api';
import { countActions, describeEstimate, failedKinds, formatElapsed, jobSteps, toActivities } from './progress';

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
  const run = (kind: CheckRun['kind'], passed: boolean, commit_sha: string, job_id = 1) =>
    ({ kind, passed, commit_sha, round: 0, job_id }) as CheckRun;
  expect(failedKinds([run('test', false, 'b'), run('lint', false, 'b'), run('build', true, 'b'), run('scan', false, 'a')])).toEqual(['lint', 'test']);
  expect(failedKinds([run('build', false, '', 2), run('build', false, '', 1)])).toEqual(['build']);
  expect(failedKinds([run('build', false, '', 2), run('lint', false, '', 1)], 2)).toEqual(['build']);
  expect(failedKinds([run('build', false, '', 1)], 2)).toEqual([]);
  expect(failedKinds([])).toEqual([]);
});

test('运行时间保留秒', () => {
  expect([5000, 185_000, 3_720_000].map(formatElapsed)).toEqual(['5 秒', '3 分 5 秒', '1 小时 2 分']);
});

test('时间预期来自以往用时，超过后提示', () => {
  const e = { samples: 3, min_ms: 81_000, max_ms: 148_000, limit_ms: 1_800_000 };
  expect(describeEstimate(e, 74_000)).toEqual({
    text: '预计还需 1 分 14 秒以内（以往 3 次用时 1 分 21 秒 到 2 分 28 秒，仅供参考）', percent: 50, late: false,
  });
  expect(describeEstimate(e, 147_999).percent).toBe(95);
  expect(describeEstimate(e, 500_000)).toMatchObject({ percent: null, late: true });
  expect(describeEstimate({ ...e, samples: 0 }, 0).text).toBe('还没有以往用时可以参考。单次 AI 执行最长 30 分钟，到时会自动停止');
});
