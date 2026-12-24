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
    id: 1, title: '截止日期', description: '支持截止日期', task_type: 'feature', risk_level: 'L2', status: 'clarifying',
    repo_id: 3, repo: 'a/b', base_branch: 'main', work_branch: 'ai/req-1', created_by: '甲', created_at: '', updated_at: '',
  },
  messages: [{ id: 1, stage: 'prd', role: 'assistant', author: 'AI', content: '已生成初稿', created_at: '' }],
  documents: [doc, { ...doc, id: 4, version: 1, content: '旧内容' }],
  test_cases: [],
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
