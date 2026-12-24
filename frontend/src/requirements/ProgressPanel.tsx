import { Card, Flex, Progress, Spin, Steps, Typography } from 'antd';
import { checkNames } from './ChecksPanel';
import type { CheckRun, Estimate, Job, JobEvent } from './api';
import { countActions, describeEstimate, failedKinds, formatElapsed, jobSteps, toActivities, useNow } from './progress';
import { formatTime } from './timeline';

const nextSteps: Record<string, string> = {
  generate_prd: '完成后需要你确认 PRD。',
  generate_td: '完成后需要你确认技术方案。',
  code: '全部检查通过后，会自动开始 AI 复审。',
  review: '发现严重问题会自动修改并重新复审，最多 2 轮；没有严重问题时等你评审。',
  pr: '完成后会显示 PR 链接。',
  merge: '合并成功后，需求完成。',
};

interface Props {
  job: Job;
  events: JobEvent[];
  checkRuns: CheckRun[];
  estimate?: Estimate | null;
}

/** 任务执行时显示：现在做什么、进行到哪一步、是否还在活动、接下来要用户做什么。 */
export function ProgressPanel({ job, events, checkRuns, estimate }: Props) {
  const now = useNow();
  if (job.status === 'queued') {
    return (
      <Card size="small">
        <Spin size="small" /> 正在排队，前面的任务完成后自动开始
      </Card>
    );
  }
  const steps = jobSteps(job);
  const started = job.started_at || events[0]?.created_at;
  const expected = estimate && started ? describeEstimate(estimate, now - Date.parse(started)) : null;
  const failed = job.type === 'code' && (!steps || job.phases?.at(-1) === 'write') ? failedKinds(checkRuns) : [];
  return (
    <Card size="small">
      <Flex vertical gap={12}>
        <Flex justify="space-between" gap={12} wrap>
          <Flex gap={8} align="center">
            <Spin size="small" />
            <Typography.Text strong>{steps?.headline ?? 'AI 正在工作'}</Typography.Text>
          </Flex>
          {started && <Typography.Text type="secondary">已运行 {formatElapsed(now - Date.parse(started))}</Typography.Text>}
        </Flex>
        {expected && (
          <div>
            {expected.percent !== null && <Progress percent={expected.percent} showInfo={false} size="small" status="active" />}
            <Typography.Text type={expected.late ? 'warning' : undefined}>{expected.text}</Typography.Text>
          </div>
        )}
        {steps && steps.titles.length > 0 && <Steps size="small" current={steps.current} items={steps.titles.map((title) => ({ title }))} />}
        <Typography.Text type="secondary">
          {failed.length > 0 && `上次没有通过：${failed.map((k) => checkNames[k]).join('、')}。`}
          {job.type === 'review' ? '你可以同时在“自测用例”中验证手工用例，但代码自动修改后需要重新验证。' : '现在不需要你操作。'}
          {nextSteps[job.type]}
        </Typography.Text>
      </Flex>
    </Card>
  );
}

/** 对话中的实时动态：AI 最近在做什么。 */
export function LiveActivity({ job, events }: { job: Job | null; events: JobEvent[] }) {
  const now = useNow();
  const recent = toActivities(events).slice(-6);
  const { read, edited, searches } = countActions(events);
  const last = events.at(-1);
  const idle = last ? now - Date.parse(last.created_at) : 0;
  return (
    <div style={{ padding: 12, borderRadius: 8, background: '#f6ffed' }}>
      <Flex justify="space-between" gap={8}>
        <span>
          <Spin size="small" /> <Typography.Text type="secondary">AI 正在工作</Typography.Text>
        </span>
        {last && (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {formatElapsed(idle)}前有动作
          </Typography.Text>
        )}
      </Flex>
      {recent.length === 0 && <div>{job?.progress || '等待执行'}</div>}
      {recent.map((a) => (
        <Flex key={a.id} gap={8} style={{ marginTop: 6, fontSize: 13 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
            {formatTime(a.time).split(' ').at(-1)}
          </Typography.Text>
          <span style={{ overflowWrap: 'anywhere', fontWeight: a.narration ? 600 : 400 }}>{a.text}</span>
        </Flex>
      ))}
      {read + edited + searches > 0 && (
        <Typography.Text type="secondary" style={{ display: 'block', marginTop: 8, fontSize: 12 }}>
          本次共阅读 {read} 个文件，修改 {edited} 个文件，搜索 {searches} 次
        </Typography.Text>
      )}
      {idle > 60_000 && (
        <Typography.Text type="warning" style={{ fontSize: 12 }}>
          一段时间没有新动作：可能在思考、编写较长内容或等待命令结束。超时会自动停止，不会一直卡住。
        </Typography.Text>
      )}
    </div>
  );
}
