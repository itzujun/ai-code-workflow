import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Col, Flex, Input, Popconfirm, Row, Space, Spin, Steps, Tabs, Tag, Typography } from 'antd';
import { useEffect, useRef, useState } from 'react';
import {
  act, approve, getRequirement, sendMessage, statusView, taskTypes, type Detail, type Stage, type Status,
} from './api';
import { checkNames, ChecksPanel } from './ChecksPanel';
import { EventsPanel } from './EventsPanel';
import { CodePanel } from './CodePanel';
import { DiffPanel } from './DiffPanel';
import { DocumentPanel } from './DocumentPanel';
import { Markdown } from '../Markdown';
import { LiveActivity, ProgressPanel } from './ProgressPanel';
import { failedKinds } from './progress';
import { formatTokens, totalTokens, UsagePanel, type Usage } from '../usage';
import { formatDuration, formatTime, stepOf, stepTimes } from './timeline';
import { ReviewActions, ReviewPanel } from './ReviewPanel';
import { TestCasesPanel } from './TestCasesPanel';

const steps = ['需求', '技术方案', '编码', '检查', '评审', '合并'];
// 每个步骤包含的用量；检查不使用 AI，自动修复计入编码
const usageOf: Usage['stage'][][] = [['prd'], ['td'], ['code', 'fix'], [], ['review']];
const stageOf: Partial<Record<Status, Stage>> = {
  clarifying: 'prd', planning: 'td', coding: 'code', checking: 'code', reviewing: 'code', merging: 'code',
};
const failedTitles: Record<string, string> = {
  code: '编码没有完成', review: 'AI 复审没有完成', pr: 'PR 没有提交成功', merge: '没有合并',
};
const placeholders: Record<Stage, string> = {
  prd: '回答问题，或说明要修改的内容',
  td: '说明对技术方案或用例的修改意见',
  code: '说明代码要怎么改，发送后 AI 会修改并重新检查',
};
const isBusy = (d?: Detail) => d?.job?.status === 'queued' || d?.job?.status === 'running';

export function RequirementPage({ id }: { id: number }) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ['requirements', id],
    queryFn: () => getRequirement(id),
    refetchInterval: (q) => (isBusy(q.state.data) ? 1500 : false),
  });
  const refresh = () => client.invalidateQueries({ queryKey: ['requirements'] });
  const [pausing, setPausing] = useState(false); // 已请求暂停，等待 AI 停止
  const running = isBusy(query.data);
  useEffect(() => {
    if (!running) setPausing(false);
  }, [running]);
  const run = useMutation({ mutationFn: (fn: () => Promise<unknown>) => fn(), onSettled: refresh });

  if (!query.data) {
    return query.error ? <Alert type="error" showIcon title={query.error.message} /> : <Spin />;
  }
  const { requirement: r, documents, test_cases, timeline = [], usage = [], check_runs = [], events = [], job } = query.data;
  const stage = stageOf[r.status] ?? null;
  const busy = isBusy(query.data);
  const canPause = busy && job !== null && job.paused !== undefined && ['generate_prd', 'generate_td', 'code', 'review'].includes(job.type);
  const canStart = r.status === 'coding' && !busy && job?.status !== 'failed';
  const current = documents.find((d) => d.type === stage);
  const blocked = busy || job?.status === 'failed' || !current || current.questions.length > 0;
  const step = stepOf[r.status];
  const times = stepTimes(timeline);
  // 只显示已完成和进行中的步骤
  const stepContent = (i: number) => {
    const t = times[i];
    if (!t || step === undefined || i > step) return undefined;
    const tokens = totalTokens(usage.filter((u) => usageOf[i]?.includes(u.stage)));
    const used = tokens > 0 && (
      <>
        <br />
        {formatTokens(tokens)} token
      </>
    );
    if (i === step || !t.end) {
      return (
        <>
          {formatTime(t.start)} 开始{used}
        </>
      );
    }
    return (
      <>
        {formatTime(t.end)} 完成
        <br />
        用时 {formatDuration(t.start, t.end)}
        {used}
      </>
    );
  };

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="start" gap={16} wrap>
        <div>
          <a href="#requirements">← 返回需求列表</a>
          <Typography.Title level={3} style={{ margin: '4px 0' }}>
            #{r.id} {r.title} <Tag color={statusView[r.status].color}>{statusView[r.status].label}</Tag>
          </Typography.Title>
          <Typography.Text type="secondary">
            {taskTypes[r.task_type].label} · {r.risk_level} · {r.repo} · {r.base_branch} → {r.work_branch} · {r.created_by}
          </Typography.Text>
        </div>
        <Space wrap>
          {canPause && (
            <Button loading={run.isPending || pausing} onClick={() => run.mutate(() => act(id, 'pause'), { onSuccess: () => setPausing(true) })}>
              暂停
            </Button>
          )}
          {stage && (
            <Popconfirm title="取消后不能恢复，确定取消这个需求吗？" okText="取消需求" cancelText="返回" onConfirm={() => run.mutate(() => act(id, 'cancel'))}>
              <Button danger>取消需求</Button>
            </Popconfirm>
          )}
          {stage === 'td' && (
            <Button disabled={busy} onClick={() => run.mutate(() => act(id, 'reopen'))}>
              退回修改 PRD
            </Button>
          )}
          {canStart && (
            <Button type="primary" loading={run.isPending} onClick={() => run.mutate(() => act(id, 'retry'))}>
              开始编码
            </Button>
          )}
          {(stage === 'prd' || stage === 'td') && (
            <Button
              type="primary"
              disabled={blocked}
              loading={run.isPending}
              onClick={() => current && run.mutate(() => approve(id, current.id))}
            >
              {stage === 'prd' ? '确认需求，生成技术方案' : '确认技术方案，开始编码'}
            </Button>
          )}
        </Space>
      </Flex>
      {step !== undefined && <Steps size="small" current={step} items={steps.map((title, i) => ({ title, content: stepContent(i) }))} />}
      {run.error && <Alert type="error" showIcon title={run.error.message} />}
      {query.error && <Alert type="warning" showIcon title={`刷新失败：${query.error.message}`} />}
      {busy && job && <ProgressPanel job={job} events={events} checkRuns={check_runs} estimate={query.data.estimate} />}
      {!busy && job?.status !== 'failed' && (stage === 'prd' || stage === 'td') && current && (
        <Alert
          type="info"
          showIcon
          title={
            current.questions.length > 0
              ? `等你回答 ${current.questions.length} 个问题，请在对话中回复`
              : `等你确认${stage === 'prd' ? '需求' : '技术方案'}：请阅读右侧文档，没有问题就点击右上角的确认按钮，需要修改就在对话中说明`
          }
        />
      )}
      {r.risk_reason && <Alert type="warning" showIcon title={`风险等级已提高到 L3：${r.risk_reason}`} />}
      {!busy && (r.status === 'done' || (job?.status !== 'failed' && (r.status === 'reviewing' || r.status === 'merging'))) && (
        <ReviewActions detail={query.data} onChanged={refresh} />
      )}
      {job?.status === 'failed' && stage && (
        <Alert
          type={job.paused ? 'info' : 'error'}
          showIcon
          title={job.paused ? '已暂停' : (failedTitles[job.type] ?? 'AI 执行失败')}
          description={
            <span style={{ whiteSpace: 'pre-wrap' }}>
              {job.type === 'code' && !job.paused && failedKinds(check_runs, job.id).length > 0 &&
                `没有通过：${failedKinds(check_runs, job.id).map((k) => checkNames[k]).join('、')}，详情见“检查结果”。\n`}
              {job.paused ? '已写的内容会保留。点击继续，会接着上次的进度执行；也可以先在对话中补充说明，发送后 AI 会带着说明继续。' : job.error}
            </span>
          }
          action={<Button onClick={() => run.mutate(() => act(id, 'retry'))}>{stage === 'code' ? '继续' : '重试'}</Button>}
        />
      )}
      {!busy && stage === 'code' && <CodePanel detail={query.data} onChanged={refresh} />}
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={9}>
          <Card title="对话" size="small">
            <Chat detail={query.data} stage={stage} onSent={refresh} />
          </Card>
        </Col>
        <Col xs={24} lg={15}>
          <Card size="small">
            <Tabs
              key={`${r.status}-${busy}`}
              defaultActiveKey={r.status === 'done' || r.status === 'merging' ? 'diff' : r.status === 'reviewing' ? (busy ? 'events' : 'review') : stage === 'code' ? 'events' : (stage ?? 'td')}
              items={[
                ...(['prd', 'td'] as const).map((type) => ({
                  key: type,
                  label: type === 'prd' ? 'PRD 需求文档' : 'TD 技术方案',
                  children: (
                    <DocumentPanel
                      requirementId={id}
                      docs={documents.filter((d) => d.type === type)}
                      editable={stage === type && !busy}
                      onChanged={refresh}
                    />
                  ),
                })),
                {
                  key: 'cases',
                  label: `自测用例（${test_cases.length}）`,
                  children: (
                    <TestCasesPanel requirementId={id} items={test_cases} checking={busy && r.status === 'checking'} canMark={r.status === 'reviewing' && (!busy || job?.type === 'review')} onChanged={refresh} />
                  ),
                },
                { key: 'diff', label: '代码改动', children: <DiffPanel requirementId={id} headSha={r.head_sha ?? ''} /> },
                {
                  key: 'review',
                  label: 'AI 复审',
                  children: <ReviewPanel detail={query.data} canFix={r.status === 'reviewing' && !busy} onChanged={refresh} />,
                },
                { key: 'checks', label: '检查结果', children: <ChecksPanel items={check_runs} /> },
                { key: 'usage', label: 'Token 用量', children: <UsagePanel items={usage} running={busy} /> },
                { key: 'events', label: '执行日志', children: <EventsPanel requirementId={id} latest={events} jobKey={`${job?.started_at}-${job?.status}`} /> },
              ]}
            />
          </Card>
        </Col>
      </Row>
    </Flex>
  );
}

function Chat({ detail, stage, onSent }: { detail: Detail; stage: Stage | null; onSent: () => Promise<unknown> }) {
  const { requirement: r, messages, job } = detail;
  const [text, setText] = useState('');
  const end = useRef<HTMLDivElement>(null);
  const busy = isBusy(detail);
  const reviewStage = r.status === 'reviewing' || r.status === 'merging';
  const send = useMutation({
    mutationFn: () => sendMessage(r.id, text),
    onSuccess: async () => {
      setText('');
      await onSent();
    },
  });

  useEffect(() => {
    end.current?.scrollIntoView?.({ block: 'nearest' });
  }, [messages.length, busy]);

  return (
    <Flex vertical gap={12}>
      <Flex vertical gap={12} style={{ maxHeight: 520, overflowY: 'auto' }}>
        <Bubble author={r.created_by} time={r.created_at} content={r.description} mine />
        {messages.map((m) => (
          <Bubble key={m.id} author={m.author} time={m.created_at} content={m.content} mine={m.role === 'user'} />
        ))}
        {busy && (
          <LiveActivity job={job} events={detail.events ?? []} />
        )}
        <div ref={end} />
      </Flex>
      {send.error && <Alert type="error" showIcon title={send.error.message} />}
      {stage && (
        <>
          <Input.TextArea
            aria-label="消息"
            rows={3}
            maxLength={20000}
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={busy ? 'AI 正在工作。需要补充说明时，先点击右上角的“暂停”' : reviewStage ? '这里只用来提修改意见，发送后会退回编码。没有问题请点上方的按钮继续' : placeholders[stage]}
          />
          <Button type="primary" disabled={busy || !text.trim()} loading={send.isPending} onClick={() => send.mutate()}>
            {reviewStage ? '让 AI 修改代码' : '发送'}
          </Button>
        </>
      )}
    </Flex>
  );
}

function Bubble({ author, time, content, mine }: { author: string; time: string; content: string; mine: boolean }) {
  return (
    <div style={{ padding: 12, borderRadius: 8, background: mine ? '#e6f4ff' : '#f5f5f5' }}>
      <Flex justify="space-between" gap={8}>
        <Typography.Text type="secondary">{author}</Typography.Text>
        <Typography.Text type="secondary" title={new Date(time).toLocaleString('zh-CN')} style={{ fontSize: 12 }}>
          {formatTime(time)}
        </Typography.Text>
      </Flex>
      <Markdown>{content}</Markdown>
    </div>
  );
}
