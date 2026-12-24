import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfigProvider } from 'antd';
import { beforeEach, expect, test, vi } from 'vitest';
import type { Repo } from './api';
import { ReposPage } from './ReposPage';

const base: Repo = {
  id: 1,
  git_url: 'https://github.com/acme/web.git',
  canonical_url: 'github.com/acme/web',
  kind: 'backend',
  default_branch: 'main',
  local_path: '/x',
  clone_status: 'ready',
  clone_error: '',
  build_cmd: '',
  lint_cmd: 'custom lint',
  test_cmd: '',
  scan_cmd: '',
  risk_rules: ['auth'],
  commit_docs: true,
  suggested: { build_cmd: 'go build ./...', lint_cmd: 'go vet ./...', test_cmd: 'go test ./...', scan_cmd: '' },
  created_at: '',
  updated_at: '',
};

const fetchMock = vi.fn<typeof fetch>();
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const callsOf = (method: string) => fetchMock.mock.calls.filter(([, init]) => init?.method === method);

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});

function renderPage(repos: Repo[], onWrite: () => Response = () => json(base)) {
  fetchMock.mockImplementation(async (_, init) => (init?.method === 'GET' ? json({ items: repos }) : onWrite()));
  render(
    <ConfigProvider button={{ autoInsertSpace: false }}>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <ReposPage />
      </QueryClientProvider>
    </ConfigProvider>,
  );
}

test('显示失败原因并可以重试', async () => {
  renderPage([{ ...base, clone_status: 'failed', clone_error: '没有访问权限' }]);
  expect(await screen.findByText('没有访问权限')).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: '重试' }));
  await waitFor(() => expect(callsOf('POST')[0]?.[0]).toBe('/api/repos/1/clone'));
});

test('添加失败时在弹窗中显示后端错误', async () => {
  renderPage([], () => json({ code: 'repo_exists', message: '该仓库已经添加过' }, 409));
  await userEvent.click(screen.getByRole('button', { name: /添加仓库/ }));
  await userEvent.type(await screen.findByLabelText('仓库地址'), 'https://github.com/acme/web');
  await userEvent.click(screen.getByRole('button', { name: '添加并克隆' }));
  expect(await screen.findByText('该仓库已经添加过')).toBeInTheDocument();
  expect(JSON.parse(String(callsOf('POST')[0][1]?.body))).toEqual({
    git_url: 'https://github.com/acme/web',
    kind: 'backend',
  });
});

test('建议值只填充空白命令', async () => {
  renderPage([base]);
  await userEvent.click(await screen.findByRole('button', { name: '配置' }));
  await userEvent.click(await screen.findByRole('button', { name: '用建议值填充空白命令' }));
  await userEvent.click(screen.getByRole('button', { name: '保存' }));
  await waitFor(() => expect(callsOf('PUT')).toHaveLength(1));
  expect(JSON.parse(String(callsOf('PUT')[0][1]?.body))).toEqual({
    kind: 'backend',
    build_cmd: 'go build ./...',
    lint_cmd: 'custom lint',
    test_cmd: 'go test ./...',
    scan_cmd: '',
    risk_rules: ['auth'],
    commit_docs: true,
  });
});
