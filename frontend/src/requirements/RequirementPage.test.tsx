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
    repo_id: 3, repo: 'a/b', base_branch: 'main', work_branch: 'ai/req-1', head_sha: '', created_by: '甲', created_at: '', updated_at: '',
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
  job: { type: 'generate_prd', status: 'succeeded', error: '', progress: '' },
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
  show(<RequirementPage id={1} />, () => ({ ...base, documents: [], job: { ...base.job, status: 'failed', error: '没有设置 KEY' } }));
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
  job: { type: 'code', status: 'succeeded', error: '', progress: '' },
};
const diff = {
  files: [{ path: 'a.go', additions: 1, deletions: 1 }, { path: 'b.go', additions: 1, deletions: 0 }],
  patch: 'diff --git a/a.go b/a.go\n-old\n+new\ndiff --git a/b.go b/b.go\n+second\n',
  truncated: false,
};
const getCoded = (url: string) => (url.endsWith('/diff') ? diff : coded);

test('评审时按文件显示改动', async () => {
  show(<RequirementPage id={1} />, getCoded);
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
    ...base, requirement: { ...base.requirement, status: 'coding' }, job: { ...base.job, type: 'generate_td' },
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
