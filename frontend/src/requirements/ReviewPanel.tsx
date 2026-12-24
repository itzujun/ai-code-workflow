import { useMutation, useQuery } from '@tanstack/react-query';
import { Alert, Button, Checkbox, Empty, Flex, Popconfirm, Select, Tag, Typography } from 'antd';
import { useState } from 'react';
import { listBranches } from '../repos/api';
import { act, approveMerge, approveReview, sendMessage, setTarget, type Detail, type Finding, type Requirement } from './api';

const severities: Record<Finding['severity'], { label: string; color: string }> = {
  blocker: { label: '严重', color: 'error' },
  suggestion: { label: '建议', color: 'default' },
};

/** 把选中的问题整理成给 AI 的修改意见。 */
export function fixMessage(items: Finding[]): string {
  const list = items.map((f, i) => {
    const place = f.file ? `（${f.file}${f.line > 0 ? `:${f.line}` : ''}）` : '';
    return `${i + 1}. ${f.title}${place}\n${f.detail}`.trim();
  });
  return `请修改复审发现的以下问题：\n\n${list.join('\n\n')}`;
}

/** 选择从哪个分支合并到哪个分支。来源固定为评审过的工作分支，避免合并没有评审的代码。 */
function MergeBranches({ r, value, onChange }: { r: Requirement; value: string; onChange: (v: string) => void }) {
  const branches = useQuery({ queryKey: ['branches', r.repo_id], queryFn: () => listBranches(r.repo_id), retry: false });
  const outdated = r.target_branch === undefined;
  return (
    <Flex vertical gap={4}>
      <Flex gap={8} align="center" wrap>
        <span>从</span>
        <Tag style={{ margin: 0 }}>{r.work_branch}</Tag>
        <span>合并到</span>
        <Select
          aria-label="合并到哪个分支"
          showSearch
          style={{ minWidth: 200 }}
          value={value}
          onChange={onChange}
          disabled={outdated}
          loading={branches.isFetching}
          options={(branches.data?.items ?? [value]).filter((b) => b !== r.work_branch).map((b) => ({ value: b, label: b }))}
        />
      </Flex>
      {outdated && <Typography.Text type="warning">重启后端后才能选择目标分支</Typography.Text>}
      {branches.error && <Typography.Text type="danger">{branches.error.message}</Typography.Text>}
      {value !== r.base_branch && (
        <Typography.Text type="warning">
          代码是基于 {r.base_branch} 开发的。合并到 {value} 时，{r.base_branch} 上还没有进入 {value} 的提交也会一起合并。
        </Typography.Text>
      )}
    </Flex>
  );
}

interface Props {
  detail: Detail;
  onChanged: () => Promise<unknown>;
}

/** 评审和合并阶段的下一步操作：说明还差什么，并提供唯一的主按钮。 */
export function ReviewActions({ detail, onChanged }: Props) {
  const { requirement: r, review, test_cases } = detail;
  const [accepted, setAccepted] = useState(false);
  const currentTarget = r.target_branch ?? r.base_branch;
  const [picked, setPicked] = useState<string | null>(null);
  const target = picked ?? currentTarget;
  const run = useMutation({ mutationFn: (fn: () => Promise<unknown>) => fn(), onSettled: onChanged });
  const error = run.error && <Alert type="error" showIcon title={run.error.message} />;

  if (r.status === 'done') {
    return (
      <Alert
        type="success"
        showIcon
        title={`已合并到 ${currentTarget}，需求完成`}
        description={<PrLink detail={detail} />}
      />
    );
  }
  if (r.status === 'merging') {
    return (
      <Flex vertical gap={8}>
        <Alert
          type="success"
          showIcon
          title="PR 已提交，等你确认合并"
          description={
            <>
              <PrLink detail={detail} />
              <MergeBranches r={r} value={target} onChange={setPicked} />
              <div>合并前会检查 CI 和冲突，不通过就不会合并。需要修改时在对话中说明，会更新同一个 PR。</div>
            </>
          }
          action={target !== currentTarget ? (
            <Button type="primary" loading={run.isPending} onClick={() => run.mutate(() => setTarget(r.id, target))}>
              把 PR 改为合并到 {target}
            </Button>
          ) : (
            <Popconfirm
              title={`从 ${r.work_branch} 合并到 ${target}？`}
              description="合并后不能在平台中撤销。"
              okText="合并"
              cancelText="返回"
              onConfirm={() => run.mutate(() => approveMerge(r.id, r.head_sha, target))}
            >
              <Button type="primary" loading={run.isPending}>
                合并到 {target}
              </Button>
            </Popconfirm>
          )
          }
        />
        {error}
      </Flex>
    );
  }

  const current = review?.commit_sha === r.head_sha ? review : null;
  if (!current) {
    return (
      <Flex vertical gap={8}>
        <Alert
          type="info"
          showIcon
          title="代码已通过全部检查，下一步：AI 复审"
          description="由另一个 AI 会话独立检查代码改动。发现严重问题时会自动修改并重新复审，最多 2 轮。"
          action={
            <Button type="primary" loading={run.isPending} onClick={() => run.mutate(() => act(r.id, 'retry'))}>
              开始 AI 复审
            </Button>
          }
        />
        {error}
      </Flex>
    );
  }

  const blockers = current.findings.filter((f) => f.severity === 'blocker').length;
  const pending = test_cases.filter((c) => c.result !== 'passed' && c.result !== 'skipped');
  const risky = r.risk_level === 'L3' || blockers > 0;
  return (
    <Flex vertical gap={8}>
      <Alert
        type={blockers > 0 ? 'warning' : 'success'}
        showIcon
        title="等你评审：确认没有问题后，提交 PR"
        description={
          <Flex vertical gap={4}>
            <span>✅ 编译、Lint、测试已通过</span>
            <span>
              {blockers > 0 ? '⚠️' : '✅'} AI 复审：{blockers} 个严重问题，{current.findings.length - blockers} 条建议
            </span>
            {blockers > 0 && !!current.auto_fixes && (
              <span>已自动处理 {current.auto_fixes} 轮，仍有严重问题，需要你决定。每轮的处理说明见对话</span>
            )}
            <span>
              {pending.length > 0 ? `⬜ 还有 ${pending.length} 个用例需要在“自测用例”中验证：${pending.map((c) => c.code).join('、')}` : '✅ 自测用例已全部验证'}
            </span>
            <MergeBranches r={r} value={target} onChange={setPicked} />
            {risky && (
              <Checkbox checked={accepted} onChange={(e) => setAccepted(e.target.checked)}>
                我已查看代码改动，了解风险{r.risk_reason && `（${r.risk_reason}）`}
              </Checkbox>
            )}
          </Flex>
        }
        action={
          <Button
            type="primary"
            disabled={pending.length > 0 || (risky && !accepted)}
            loading={run.isPending}
            onClick={() => run.mutate(() => approveReview(r.id, r.head_sha, accepted, target))}
          >
            评审通过，提交 PR
          </Button>
        }
      />
      {error}
    </Flex>
  );
}

function PrLink({ detail: { requirement: r } }: { detail: Detail }) {
  return (
    <a href={r.pr_url} target="_blank" rel="noreferrer">
      查看 PR #{r.pr_number}：{r.work_branch} → {r.target_branch ?? r.base_branch}
    </a>
  );
}

/** AI 复审结果，可以选择问题交给 AI 修改。 */
export function ReviewPanel({ detail, canFix, onChanged }: Props & { canFix: boolean }) {
  const { requirement: r, review } = detail;
  const [selected, setSelected] = useState<number[] | null>(null); // null 表示默认选中严重问题
  const fix = useMutation({ mutationFn: (items: Finding[]) => sendMessage(r.id, fixMessage(items)), onSuccess: onChanged });

  if (!review) return <Empty description="还没有复审。代码通过检查后自动开始" />;
  const { findings } = review;
  const chosen = selected ?? findings.flatMap((f, i) => (f.severity === 'blocker' ? [i] : []));
  return (
    <Flex vertical gap={12}>
      <Typography.Text type="secondary">
        {new Date(review.created_at).toLocaleString('zh-CN', { hour12: false })} · 版本 {review.commit_sha.slice(0, 8)}
      </Typography.Text>
      {review.commit_sha !== r.head_sha && <Alert type="warning" showIcon title="代码已有变化，这是之前版本的复审结果" />}
      <Typography.Paragraph style={{ margin: 0 }}>{review.summary}</Typography.Paragraph>
      {findings.length === 0 && <Alert type="success" showIcon title="没有发现问题" />}
      {findings.map((f, i) => (
        <Flex key={i} gap={8} align="start" style={{ padding: 12, border: '1px solid #f0f0f0', borderRadius: 8 }}>
          {canFix && (
            <Checkbox
              aria-label={`选择：${f.title}`}
              checked={chosen.includes(i)}
              onChange={(e) => setSelected(e.target.checked ? [...chosen, i].sort((a, b) => a - b) : chosen.filter((x) => x !== i))}
            />
          )}
          <div style={{ overflowWrap: 'anywhere' }}>
            <Tag color={severities[f.severity].color}>{severities[f.severity].label}</Tag>
            <strong>{f.title}</strong>
            {f.file && (
              <div>
                <Typography.Text code>
                  {f.file}
                  {f.line > 0 && `:${f.line}`}
                </Typography.Text>
              </div>
            )}
            <div style={{ whiteSpace: 'pre-wrap' }}>{f.detail}</div>
          </div>
        </Flex>
      ))}
      {fix.error && <Alert type="error" showIcon title={fix.error.message} />}
      {canFix && findings.length > 0 && (
        <Button disabled={chosen.length === 0} loading={fix.isPending} onClick={() => fix.mutate(chosen.map((i) => findings[i]!))}>
          让 AI 修改选中的 {chosen.length} 个问题
        </Button>
      )}
    </Flex>
  );
}
