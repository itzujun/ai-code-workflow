import type { Status, StatusEvent } from './api';

export const stepOf: Partial<Record<Status, number>> = {
  clarifying: 0, planning: 1, coding: 2, checking: 3, reviewing: 4, merging: 5, done: 6,
};

export interface StepTime {
  start: string;
  end: string | null; // null 表示仍在进行
}

/**
 * 计算每个步骤的起止时间。编码和检查可能反复多次，因此开始取第一次进入，结束取最后一次离开；
 * 退回到前面的步骤后，后面步骤的时间作废。
 */
export function stepTimes(events: StatusEvent[]): (StepTime | undefined)[] {
  const times: (StepTime | undefined)[] = [];
  let previous: number | undefined;
  for (const e of events) {
    const step = stepOf[e.status];
    if (previous !== undefined) times[previous]!.end = e.created_at;
    if (step === undefined) return times; // 已取消
    if (step < 2) times.length = Math.min(times.length, step + 1);
    times[step] = { start: times[step]?.start ?? e.created_at, end: null };
    previous = step;
  }
  return times;
}

export function formatTime(iso: string): string {
  return new Date(iso).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false });
}

export function formatDuration(start: string, end: string): string {
  const seconds = Math.max(0, Math.round((Date.parse(end) - Date.parse(start)) / 1000));
  if (seconds < 60) return `${seconds} 秒`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes} 分钟`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return minutes % 60 ? `${hours} 小时 ${minutes % 60} 分钟` : `${hours} 小时`;
  return hours % 24 ? `${Math.floor(hours / 24)} 天 ${hours % 24} 小时` : `${hours / 24} 天`;
}
