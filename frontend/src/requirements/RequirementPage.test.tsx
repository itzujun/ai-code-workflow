import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfigProvider } from 'antd';
import { beforeEach, expect, test, vi } from 'vitest';
import type { Detail, Doc } from './api';
import { CreateRequirementModal } from './CreateRequirementModal';
import { RequirementPage } from './RequirementPage';

const doc: Doc = {
  id: 5, type: 'prd', version: 2, content: '## 背景\n<b>原文</b>', questions: [], source: 'ai', confirmed: false, created_at: '',
};
const base: Detail = {
  requirement: {
    id: 1, title: '截止日期', description: '支持截止日期', task_type: 'feature', risk_level: 'L2', risk_reason: '', status: 'clarifying',
    repo_id: 3, repo: 'a/b', base_branch: 'main', work_branch: 'ai/req-1', target_branch: 'main', head_sha: '', pr_number: 0, pr_url: '', merge_sha: '', created_by: '甲', created_at: '', updated_at: '',
  },
  messages: [{ id: 1, stage: 'prd', role: 'assistant', author: 'AI', content: '已生成初稿', created_at: '' }],
  documents: [doc, { ...doc, id: 4, version: 1, content: '旧内容' }],
  test_cases: [],
  timeline: [
    { status: 'clarifying', created_at: '2026-01-01T00:00:00Z' },
  ],
  usage: [],
  check_runs: [],
  events: [],
  job: { type: 'generate_prd', status: 'succeeded', error: '', progress: '', phases: [], round: 0, started_at: '', phase_started_at: '' },
};

const posted: [string, unknown][] = [];
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

function show(node: React.ReactNode, get: (url: string) => unknown, post = () => json(null)) {
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
    if (init.method === 'GET') return json(get(url));
    posted.push([url, init.body ? JSON.parse(String(init.body)) : null]);
    return post();
  });
  render(
    <ConfigProvider button={{ autoInsertSpace: false }}>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{node}</QueryClientProvider>
    </ConfigProvider>,
  );
}

beforeEach(() => {
  posted.length = 0;
});

test('确认时提交当前看到的文档版本，且不渲染文档中的 HTML', async () => {
  show(<RequirementPage id={1} />, () => base);
  await userEvent.click(await screen.findByRole('button', { name: '确认需求，生成技术方案' }));
  await waitFor(() => expect(posted).toEqual([['/api/requirements/1/approvals', { document_id: 5 }]]));
  expect(document.querySelector('.markdown b')).toBeNull();
});

test('有待确认问题时不能确认，可以在对话中回答', async () => {
  show(<RequirementPage id={1} />, () => ({ ...base, documents: [{ ...doc, questions: ['是否提醒？'] }] }));
  expect(await screen.findByText('是否提醒？')).toBeInTheDocument();
  expect(screen.getByRole('button', { name: '确认需求，生成技术方案' })).toBeDisabled();
  await userEvent.type(screen.getByLabelText('消息'), '不需要');
  await userEvent.click(screen.getByRole('button', { name: '发送' }));
  await waitFor(() => expect(posted).toEqual([['/api/requirements/1/messages', { content: '不需要' }]]));
});

test('失败时显示原因并可以重试', async () => {
  show(<RequirementPage id={1} />, () => ({ ...base, documents: [], job: { ...base.job!, status: 'failed', error: '没有设置 KEY' } }));
  expect(await screen.findByText('没有设置 KEY')).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: '重试' }));
  await waitFor(() => expect(posted[0][0]).toBe('/api/requirements/1/retry'));
});

test('编辑保存失败时保留用户的修改', async () => {
  show(<RequirementPage id={1} />, () => base, () => json({ code: 'stale_document', message: '文档已有新版本' }, 409));
  await userEvent.click(await screen.findByRole('button', { name: '编辑' }));
  await userEvent.type(screen.getByLabelText('编辑文档'), '补充');
  await userEvent.click(screen.getByRole('button', { name: '保存为新版本' }));
  expect(await screen.findByText('文档已有新版本')).toBeInTheDocument();
  expect(screen.getByLabelText('编辑文档')).toHaveValue(`${doc.content}补充`);
  expect(posted[0][1]).toEqual({ base_id: 5, content: `${doc.content}补充` });
});

test('新建需求时默认使用仓库的当前分支', async () => {
  const onClose = vi.fn();
  show(
    <CreateRequirementModal onClose={onClose} />,
    (url) =>
      url.endsWith('/branches')
        ? { current: 'dev', default: 'main', items: ['dev', 'main'] }
        : { items: [{ id: 3, canonical_url: 'github.com/a/b', clone_status: 'ready', current_branch: 'dev' }] },
    () => json({ ...base.requirement, id: 7 }),
  );
  await userEvent.type(await screen.findByLabelText('标题'), '修复空标题');
  await userEvent.type(screen.getByLabelText('需求描述'), '标题为空也能保存');
  await userEvent.click(screen.getByRole('combobox', { name: '任务类型' }));
  await userEvent.click(await screen.findByTitle('修复缺陷'));
  await userEvent.click(screen.getByRole('combobox', { name: '项目仓库' }));
  await userEvent.click(await screen.findByTitle('a/b'));
  await userEvent.click(screen.getByRole('button', { name: '提交并让 AI 分析' }));
  await waitFor(() => expect(onClose).toHaveBeenCalledWith(7));
  expect(posted[0][1]).toEqual({
    title: '修复空标题', description: '标题为空也能保存', task_type: 'bugfix', risk_level: 'L1', repo_id: 3, base_branch: 'dev',
  });
});

const coded: Detail = {
  ...base,
  requirement: { ...base.requirement, status: 'reviewing', head_sha: 'abcdef1234567890' },
  test_cases: [
    { code: 'TC-1', ac_codes: ['AC-1'], title: '自动', priority: 'P0', kind: 'auto', preconditions: '', steps: ['a'], expected: 'b', test_ref: 'a::b', result: 'passed', note: '' },
    { code: 'TC-2', ac_codes: ['AC-2'], title: '手工', priority: 'P1', kind: 'manual', preconditions: '', steps: ['a'], expected: 'b', test_ref: '', result: '', note: '' },
  ],
  job: { ...base.job!, type: 'code' },
};
const diff = {
  files: [{ path: 'a.go', additions: 1, deletions: 1 }, { path: 'b.go', additions: 1, deletions: 0 }],
  patch: 'diff --git a/a.go b/a.go\n-old\n+new\ndiff --git a/b.go b/b.go\n+second\n',
  truncated: false,
};
const getCoded = (url: string) => (url.endsWith('/diff') ? diff : coded);

test('评审时按文件显示改动', async () => {
  show(<RequirementPage id={1} />, getCoded);
  await userEvent.click(await screen.findByRole('tab', { name: '代码改动' }));
  await userEvent.click(await screen.findByText('b.go'));
  expect(await screen.findByText('+second')).toBeInTheDocument();
  expect(screen.queryByText('+new')).not.toBeInTheDocument();
});

test('手工用例失败时必须填写原因，自动用例不能标记', async () => {
  show(<RequirementPage id={1} />, getCoded);
  await userEvent.click(await screen.findByRole('tab', { name: /自测用例/ }));
  expect(await screen.findAllByRole('button', { name: '失败' })).toHaveLength(1);
  await userEvent.click(screen.getByRole('button', { name: '失败' }));
  await userEvent.click(await screen.findByRole('button', { name: '保存' }));
  expect(await screen.findByText('请填写原因')).toBeInTheDocument();
  expect(posted).toHaveLength(0);
  await userEvent.type(screen.getByLabelText('原因'), '颜色不对');
  await userEvent.click(screen.getByRole('button', { name: '保存' }));
  await waitFor(() => expect(posted).toEqual([['/api/requirements/1/test-cases/TC-2/runs', { result: 'failed', note: '颜色不对' }]]));
});

test('旧版本确认过的需求可以开始编码', async () => {
  show(<RequirementPage id={1} />, () => ({
    ...base, requirement: { ...base.requirement, status: 'coding' }, job: { ...base.job!, type: 'generate_td' },
  }));
  await userEvent.click(await screen.findByRole('button', { name: '开始编码' }));
  await waitFor(() => expect(posted[0][0]).toBe('/api/requirements/1/retry'));
});

test('步骤显示完成时间、用时和开始时间', async () => {
  show(<RequirementPage id={1} />, () => ({
    ...base,
    requirement: { ...base.requirement, status: 'planning' },
    timeline: [...base.timeline, { status: 'planning', created_at: '2026-01-01T00:10:00Z' }],
    usage: [{ stage: 'prd', calls: 1, input_tokens: 2000, cache_read_tokens: 10000, cache_write_tokens: 0, output_tokens: 345, duration_ms: 1, partial: false }],
  }));
  expect(await screen.findByText(/用时 10 分钟/)).toHaveTextContent('1.2 万 token');
  expect(screen.getAllByText(/\d{2}:\d{2} 开始/)).toHaveLength(1);
});

test('对话显示每条消息的时间', async () => {
  const time = '2026-01-02T03:04:00Z';
  show(<RequirementPage id={1} />, () => ({
    ...base,
    messages: [{ id: 99, stage: 'prd', role: 'user', author: '管理员', content: '补充说明', created_at: time }],
  }));
  await screen.findByText('补充说明');
  expect(screen.getByTitle(new Date(time).toLocaleString('zh-CN'))).toBeInTheDocument();
});

test('执行时显示当前步骤和 AI 的动作', async () => {
  const now = new Date().toISOString();
  show(<RequirementPage id={1} />, () => ({
    ...base,
    requirement: { ...base.requirement, status: 'coding' },
    events: [
      { id: 1, content: '说明：先看存储代码', created_at: now },
      { id: 2, content: '正在阅读 store.go', created_at: now },
    ],
    check_runs: [
      { id: 1, job_id: 1, kind: 'lint', round: 0, is_baseline: false, command: 'make lint', commit_sha: 'a', passed: false, output: '', duration_ms: 1, created_at: now },
    ],
    job: { ...base.job!, type: 'code', status: 'running', phases: ['prepare', 'precheck', 'write'], started_at: now },
  }));
  expect(await screen.findByText('AI 正在编写代码')).toBeInTheDocument();
  expect(screen.getByText(/上次没有通过：Lint/)).toBeInTheDocument();
  expect(screen.getByText('先看存储代码')).toBeInTheDocument();
  expect(screen.getByText('阅读 store.go')).toBeInTheDocument();
});

test('检查结果显示完成时间', async () => {
  const time = '2026-01-02T03:04:05Z';
  show(<RequirementPage id={1} />, (url) => (url.endsWith('/diff') ? diff : {
    ...coded,
    check_runs: [
      { id: 1, job_id: 1, kind: 'lint', round: 0, is_baseline: false, command: 'make lint', commit_sha: 'a', passed: true, output: '', duration_ms: 1500, created_at: time },
    ],
  }));
  await userEvent.click(await screen.findByRole('tab', { name: '检查结果' }));
  const local = new Date(time).toLocaleString('zh-CN', { hour12: false });
  expect(await screen.findByText(new RegExp(`${local} 完成 · 用时 1.5 秒`))).toBeInTheDocument();
});

test('可以查看以前的执行日志', async () => {
  const at = '2026-01-01T00:00:00Z';
  const run = { type: 'code', error: '', started_at: at, finished_at: at, event_count: 1 };
  show(<RequirementPage id={1} />, (url) => {
    if (url.endsWith('/jobs')) return { items: [{ ...run, id: 2, status: 'succeeded' }, { ...run, id: 1, status: 'failed', error: '检查没有通过' }] };
    if (url.endsWith('/jobs/1/events')) return { items: [{ id: 1, content: '以前的日志', created_at: at }] };
    return url.endsWith('/diff') ? diff : { ...coded, events: [{ id: 9, content: '最近的日志', created_at: at }] };
  });
  await userEvent.click(await screen.findByRole('tab', { name: '执行日志' }));
  expect(await screen.findByText('最近的日志')).toBeInTheDocument();
  await userEvent.click(await screen.findByRole('combobox', { name: '选择执行记录' }));
  await userEvent.click(await screen.findByText(/编码（未完成/));
  expect(await screen.findByText('以前的日志')).toBeInTheDocument();
  expect(screen.getByText('检查没有通过')).toBeInTheDocument();
  expect(screen.queryByText('最近的日志')).not.toBeInTheDocument();
});

const reviewed: Detail = {
  ...coded,
  requirement: { ...coded.requirement, risk_level: 'L3', risk_reason: '改动了迁移' },
  test_cases: coded.test_cases.map((c) => ({ ...c, result: 'passed' })),
  review: {
    commit_sha: coded.requirement.head_sha, summary: '整体可以', created_at: '2026-01-01T00:00:00Z',
    findings: [
      { severity: 'blocker', file: 'a.go', line: 3, title: '会丢数据', detail: '原因' },
      { severity: 'suggestion', file: '', line: 0, title: '可以更简单', detail: '' },
    ],
  },
};

test('用例未验证或未确认风险时不能提交 PR', async () => {
  show(<RequirementPage id={1} />, () => ({ ...reviewed, test_cases: coded.test_cases }));
  expect(await screen.findByText(/还有 1 个用例需要在“自测用例”中验证：TC-2/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: '评审通过，提交 PR' })).toBeDisabled();
});

test('确认风险后提交 PR，绑定看到的代码版本', async () => {
  show(<RequirementPage id={1} />, () => reviewed);
  const submit = await screen.findByRole('button', { name: '评审通过，提交 PR' });
  expect(submit).toBeDisabled();
  await userEvent.click(screen.getByRole('checkbox', { name: /了解风险/ }));
  await userEvent.click(submit);
  await waitFor(() =>
    expect(posted).toEqual([['/api/requirements/1/review-approval', { commit_sha: 'abcdef1234567890', accept_risk: true, target_branch: 'main' }]]),
  );
});

test('默认只把严重问题交给 AI 修改', async () => {
  show(<RequirementPage id={1} />, () => reviewed);
  await userEvent.click(await screen.findByRole('button', { name: '让 AI 修改选中的 1 个问题' }));
  await waitFor(() =>
    expect(posted).toEqual([['/api/requirements/1/messages', { content: '请修改复审发现的以下问题：\n\n1. 会丢数据（a.go:3）\n原因' }]]),
  );
});

test('合并需要二次确认，并显示 PR 链接', async () => {
  show(<RequirementPage id={1} />, (url) => (url.endsWith('/diff') ? diff : {
    ...reviewed, requirement: { ...reviewed.requirement, status: 'merging', pr_number: 7, pr_url: 'https://github.com/a/b/pull/7' },
  }));
  expect(await screen.findByRole('link', { name: /查看 PR #7/ })).toHaveAttribute('href', 'https://github.com/a/b/pull/7');
  await userEvent.click(screen.getByRole('button', { name: /^合并到/ }));
  expect(posted).toHaveLength(0);
  await userEvent.click(await screen.findByRole('button', { name: '合并' }));
  await waitFor(() => expect(posted[0]![0]).toBe('/api/requirements/1/merge'));
});

test('旧版本的需求可以补做复审', async () => {
  show(<RequirementPage id={1} />, () => ({ ...reviewed, review: null }));
  await userEvent.click(await screen.findByRole('button', { name: '开始 AI 复审' }));
  await waitFor(() => expect(posted[0]![0]).toBe('/api/requirements/1/retry'));
});

test('已通过的用例明确显示结果，不能重复点击', async () => {
  show(<RequirementPage id={1} />, () => reviewed);
  await userEvent.click(await screen.findByRole('tab', { name: /自测用例/ }));
  expect(await screen.findByRole('button', { name: '已通过' })).toBeDisabled();
  expect(screen.getByText('自测用例已全部验证，请用页面上方的按钮继续下一步。')).toBeInTheDocument();
});

const withBranches = (d: Detail) => (url: string) =>
  url.endsWith('/branches') ? { current: 'main', default: 'main', items: ['main', 'release', 'ai/req-1'] } : url.endsWith('/diff') ? diff : d;

async function pickTarget(name: string) {
  await userEvent.click(await screen.findByRole('combobox', { name: '合并到哪个分支' }));
  await userEvent.click(await screen.findByTitle(name));
}

test('提交 PR 时可以选择合并到哪个分支', async () => {
  show(<RequirementPage id={1} />, withBranches(reviewed));
  await pickTarget('release');
  expect(screen.queryByTitle('ai/req-1')).toBeNull();
  expect(screen.getByText(/main 上还没有进入 release 的提交也会一起合并/)).toBeInTheDocument();
  await userEvent.click(screen.getByRole('checkbox', { name: /了解风险/ }));
  await userEvent.click(screen.getByRole('button', { name: '评审通过，提交 PR' }));
  await waitFor(() => expect(posted[0]![1]).toMatchObject({ target_branch: 'release' }));
});

test('PR 提交后更换目标分支，要先更新 PR 才能合并', async () => {
  show(<RequirementPage id={1} />, withBranches({ ...reviewed, requirement: { ...reviewed.requirement, status: 'merging', pr_number: 7, pr_url: 'x' } }));
  await pickTarget('release');
  expect(screen.queryByRole('button', { name: /^合并到/ })).toBeNull();
  await userEvent.click(screen.getByRole('button', { name: '把 PR 改为合并到 release' }));
  await waitFor(() => expect(posted).toEqual([['/api/requirements/1/target', { target_branch: 'release' }]]));
});

test('有没提交的改动时可以提交并推送，推送后显示拉取命令', async () => {
  let detail: Detail = { ...coded, requirement: { ...coded.requirement, status: 'coding' }, job: { ...coded.job!, status: 'failed' }, uncommitted: 3, has_code: true };
  show(<RequirementPage id={1} />, (url) => (url.endsWith('/diff') ? diff : detail), () => {
    detail = { ...detail, uncommitted: 0, requirement: { ...detail.requirement, pushed_sha: detail.requirement.head_sha } };
    return json(null);
  });
  expect(await screen.findByText('有 3 个文件还没有提交')).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: '提交并推送' }));
  expect(await screen.findByText(/git switch ai\/req-1 && git pull --ff-only/)).toBeInTheDocument();
  expect(posted[0]![0]).toBe('/api/requirements/1/push');
  expect(screen.queryByRole('button', { name: '提交并推送' })).toBeNull();
});

test('编码时可以暂停，暂停后可以继续', async () => {
  const job = { ...coded.job!, type: 'code', status: 'running' as const, paused: false };
  let detail: Detail = { ...coded, requirement: { ...coded.requirement, status: 'coding' }, job };
  show(<RequirementPage id={1} />, (url) => (url.endsWith('/diff') ? diff : detail), () => {
    detail = { ...detail, job: { ...job, status: 'failed', paused: true, error: '已暂停' } };
    return json(null);
  });
  await userEvent.click(await screen.findByRole('button', { name: '暂停' }));
  expect(await screen.findByText('已暂停')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: '暂停' })).toBeNull();
  await userEvent.click(screen.getByRole('button', { name: '继续' }));
  await waitFor(() => expect(posted.map((p) => p[0])).toEqual(['/api/requirements/1/pause', '/api/requirements/1/retry']));
});
