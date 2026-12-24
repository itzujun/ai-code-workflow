import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import type { CaseResult, RepoCase } from '../requirements/api';
import { CasesPage } from './CasesPage';

const item = (id: number, code: string, title: string, result: CaseResult, extra: Partial<RepoCase> = {}): RepoCase => ({
  requirement_id: id, requirement_title: `需求${id}`, requirement_status: 'done', runs: [], ...extra,
  case: { code, ac_codes: ['AC-1'], title, priority: 'P0', kind: 'auto', preconditions: '', steps: ['打开页面'], expected: '正常', test_ref: '', result, note: '' },
});

test('只显示所选需求的用例，默认最新的需求，可以筛选并查看执行记录', async () => {
  const items = [
    item(3, 'TC-1', '正在测试', '', { requirement_status: 'checking' }),
    item(2, 'TC-1', '登录失败', 'failed', {
      runs: [
        { result: 'failed', note: '测试没有通过', commit_sha: 'abcdef123456', author: '', created_at: '2026-01-02T00:00:00Z' },
        { result: 'passed', note: '', commit_sha: '999999999999', author: '小王', created_at: '2026-01-01T00:00:00Z' },
      ],
    }),
    item(2, 'TC-2', '登录成功', 'passed'),
    item(1, 'TC-1', '新增待办', 'passed'),
  ];
  vi.stubGlobal('fetch', async (url: string) =>
    new Response(JSON.stringify({ items: url === '/api/repos' ? [{ id: 3, canonical_url: 'github.com/a/b', clone_status: 'ready' }] : url === '/api/repos/3/test-cases' ? items : [] })));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <CasesPage />
    </QueryClientProvider>,
  );
  expect(await screen.findByText('正在测试')).toBeInTheDocument();
  expect(screen.getByText('全部 1')).toBeInTheDocument();
  expect(screen.getByText('执行中')).toBeInTheDocument();
  expect(screen.queryByText('新增待办')).not.toBeInTheDocument();

  await userEvent.click(screen.getByLabelText('选择需求'));
  await userEvent.click(await screen.findByText('#2 需求2'));
  expect(await screen.findByText('登录成功')).toBeInTheDocument();
  expect(screen.queryByText('正在测试')).not.toBeInTheDocument();
  await userEvent.click(screen.getByText('失败 1'));
  expect(screen.queryByText('登录成功')).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: /expand|展开/i }));
  expect(screen.getByText(/平台自动执行 · abcdef12 · 测试没有通过/)).toBeInTheDocument();
  expect(screen.getByText(/小王 · 99999999/)).toBeInTheDocument();
});
