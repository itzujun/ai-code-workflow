import { useEffect, useState } from 'react';
import type { CheckRun, Estimate, Job, JobEvent } from './api';

const NARRATION = '说明：';
const READ = '正在阅读 ';
const EDIT = '正在修改 ';
const SEARCH = '正在搜索 ';

export interface Activity {
  id: number;
  time: string;
  text: string;
  narration: boolean; // AI 对自己动作的说明
}

/** 把日志整理成易读的动态：连续的搜索或阅读合并为一条。 */
export function toActivities(events: JobEvent[]): Activity[] {
  const list: Activity[] = [];
  let kind = '';
  let items: string[] = [];
  for (const e of events) {
    const prefix = [READ, EDIT, SEARCH].find((p) => e.content.startsWith(p)) ?? '';
    if (prefix && prefix === kind) {
      const item = e.content.slice(prefix.length);
      if (prefix === SEARCH || !items.includes(item)) items.push(item);
      list.pop();
    } else {
      kind = prefix;
      items = prefix ? [e.content.slice(prefix.length)] : [];
    }
    const narration = e.content.startsWith(NARRATION);
    let text = narration ? e.content.slice(NARRATION.length) : e.content;
    if (prefix === SEARCH) text = items.length > 1 ? `在代码中搜索了 ${items.length} 次` : `在代码中搜索 ${items[0]}`;
    if (prefix === READ) text = `阅读 ${summarize(items)}`;
    if (prefix === EDIT) text = `修改 ${summarize(items)}`;
    list.push({ id: e.id, time: e.created_at, text, narration });
  }
  return list;
}

const summarize = (files: string[]) =>
  files.length > 3 ? `${files.slice(-3).join('、')} 等 ${files.length} 个文件` : files.join('、');

export function countActions(events: JobEvent[]) {
  const files = (prefix: string) => new Set(events.filter((e) => e.content.startsWith(prefix)).map((e) => e.content)).size;
  return { read: files(READ), edited: files(EDIT), searches: events.filter((e) => e.content.startsWith(SEARCH)).length };
}

/** 最近一组检查中没有通过的项目；check_runs 中新的在前。传入 jobId 时只看该次执行的检查。 */
export function failedKinds(runs: CheckRun[], jobId?: number): CheckRun['kind'][] {
  const list = jobId === undefined ? runs : runs.filter((c) => c.job_id === jobId);
  const [last] = list;
  if (!last) return [];
  const end = list.findIndex((c) => c.job_id !== last.job_id || c.commit_sha !== last.commit_sha || c.round !== last.round);
  const group = end < 0 ? list : list.slice(0, end);
  return [...new Set(group.filter((c) => !c.passed).map((c) => c.kind))].reverse();
}

const titles: Record<string, string> = {
  prepare: '准备代码', precheck: '检查现有代码', write: 'AI 编写代码', commit: '整理并提交', check: '编译和测试',
};

/** 本次执行的步骤和当前位置；旧任务没有阶段记录时返回 null。 */
export function jobSteps(job: Job): { titles: string[]; current: number; headline: string } | null {
  const phases = job.phases ?? [];
  const phase = phases.at(-1);
  if (!phase) return null;
  if (job.type === 'review') {
    return {
      titles: ['准备代码', 'AI 复审代码'],
      current: phase === 'prepare' ? 0 : 1,
      headline: phase === 'prepare' ? '正在准备代码' : 'AI 正在复审代码，只检查，不修改',
    };
  }
  if (job.type === 'pr' || job.type === 'merge') {
    return { titles: [], current: 0, headline: job.type === 'pr' ? '正在推送分支并提交 PR' : '正在检查 CI 并合并' };
  }
  if (job.type !== 'code') {
    const doc = job.type === 'generate_prd' ? 'PRD' : '技术方案和自测用例';
    return {
      titles: ['准备代码', `阅读代码并编写${job.type === 'generate_prd' ? ' PRD' : '技术方案'}`],
      current: phase === 'prepare' ? 0 : 1,
      headline: phase === 'prepare' ? '正在准备代码' : `AI 正在阅读代码并编写${doc === 'PRD' ? ' PRD' : doc}`,
    };
  }
  // 有未处理的消息或改动时不做修改前检查，因此只在执行过时显示
  const keys = ['prepare', 'precheck', 'write', 'commit', 'check'].filter((k) => k !== 'precheck' || phases.includes(k));
  const headlines: Record<string, string> = {
    prepare: '正在准备代码',
    precheck: '修改之前，先检查现有代码',
    write: job.round > 0 ? `AI 正在自动修复（第 ${job.round} 轮，最多 3 轮）` : 'AI 正在编写代码',
    commit: '正在整理并提交代码',
    check: '代码已写完，正在编译和测试',
  };
  return { titles: keys.map((k) => titles[k]!), current: keys.indexOf(phase), headline: headlines[phase] ?? 'AI 正在工作' };
}

/** 3 分 5 秒；用于正在增长的时间，因此保留秒。 */
export function formatElapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s} 秒`;
  if (s < 3600) return `${Math.floor(s / 60)} 分 ${s % 60} 秒`;
  return `${Math.floor(s / 3600)} 小时 ${Math.floor((s % 3600) / 60)} 分`;
}

/** 根据以往用时说明还需要多久；percent 为 null 时不显示进度条。 */
export function describeEstimate(e: Estimate, elapsed: number): { text: string; percent: number | null; late: boolean } {
  const limit = `单次 AI 执行最长 ${formatElapsed(e.limit_ms).replace(' 0 秒', '钟')}，到时会自动停止`;
  if (e.samples === 0) return { text: `还没有以往用时可以参考。${limit}`, percent: null, late: false };
  const range =
    e.samples === 1 ? `上次用时 ${formatElapsed(e.max_ms)}` : `以往 ${e.samples} 次用时 ${formatElapsed(e.min_ms)} 到 ${formatElapsed(e.max_ms)}`;
  if (elapsed > e.max_ms) return { text: `比以往都久（${range}）。${limit}`, percent: null, late: true };
  return {
    text: `预计还需 ${formatElapsed(e.max_ms - elapsed)}以内（${range}，仅供参考）`,
    percent: Math.min(95, Math.round((elapsed / e.max_ms) * 100)),
    late: false,
  };
}

/** 每秒更新的当前时间。 */
export function useNow(): number {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return now;
}
