import { useQuery } from '@tanstack/react-query';
import { Alert, Empty, Flex, Select, Spin, Typography } from 'antd';
import { useState } from 'react';
import { getJobEvents, listJobs, type JobEvent, type JobRun } from './api';
import { formatDuration, formatTime } from './timeline';

const types: Record<string, string> = { generate_prd: '生成 PRD', generate_td: '生成技术方案', code: '编码', review: 'AI 复审', pr: '提交 PR', merge: '合并' };
const statuses: Record<JobRun['status'], string> = { queued: '排队中', running: '执行中', succeeded: '成功', failed: '未完成' };

function label(r: JobRun): string {
  const time = r.started_at ? formatTime(r.started_at) : '';
  const used = r.started_at && r.finished_at ? `，用时 ${formatDuration(r.started_at, r.finished_at)}` : '';
  return `${time} ${types[r.type] ?? r.type}（${statuses[r.status]}${used}）`;
}

interface Props {
  requirementId: number;
  latest: JobEvent[]; // 最近一次执行的日志，随详情刷新
  jobKey: string; // 任务状态变化时重新获取执行列表
}

/** 执行日志永久保存，可以选择查看任意一次执行。 */
export function EventsPanel({ requirementId, latest, jobKey }: Props) {
  const [selected, setSelected] = useState<number | null>(null); // null 表示始终显示最近一次
  const runs = useQuery({ queryKey: ['jobs', requirementId, jobKey], queryFn: () => listJobs(requirementId), placeholderData: (d) => d });
  const old = useQuery({
    queryKey: ['job-events', requirementId, selected],
    queryFn: () => getJobEvents(requirementId, selected!),
    enabled: selected !== null,
  });
  const run = runs.data?.find((r) => r.id === selected);
  const items = selected === null ? latest : old.data;

  return (
    <Flex vertical gap={12}>
      {runs.data && runs.data.length > 0 && (
        <Select
          aria-label="选择执行记录"
          value={selected ?? runs.data[0]!.id}
          onChange={(id: number) => setSelected(id === runs.data[0]!.id ? null : id)}
          options={runs.data.map((r) => ({ value: r.id, label: label(r) }))}
        />
      )}
      {run?.error && <Alert type="warning" title={<span style={{ whiteSpace: 'pre-wrap' }}>{run.error}</span>} />}
      {old.error && <Alert type="error" showIcon title={old.error.message} />}
      {!items && !old.error && <Spin />}
      {items?.length === 0 && <Empty description="这次执行没有日志" />}
      {items && items.length > 0 && (
        <div style={{ maxHeight: 500, overflow: 'auto', fontFamily: 'monospace', fontSize: 12, lineHeight: 1.8 }}>
          {items.map((e) => (
            <div key={e.id}>
              <Typography.Text type="secondary">{new Date(e.created_at).toLocaleTimeString('zh-CN', { hour12: false })}</Typography.Text>{' '}
              {e.content}
            </div>
          ))}
        </div>
      )}
    </Flex>
  );
}
