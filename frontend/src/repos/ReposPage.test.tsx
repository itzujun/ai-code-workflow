import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { App as AntdApp, ConfigProvider } from 'antd';
import { beforeEach, expect, test, vi } from 'vitest';
import type { Repo } from './api';
import { ReposPage } from './ReposPage';

const base: Repo = {
  id: 1,
  git_url: 'https://github.com/acme/web.git',
  canonical_url: 'github.com/acme/web',
  kind: 'backend',
  default_branch: 'main',
  current_branch: 'main',
  local_path: '/x',
  clone_status: 'ready',
  clone_error: '',
  format_cmd: '',
  build_cmd: '',
  lint_cmd: 'custom lint',
  test_cmd: '',
  scan_cmd: '',
  risk_rules: ['auth'],
  commit_docs: true,
  suggested: { format_cmd: 'gofmt -w .', build_cmd: 'go build ./...', lint_cmd: 'go vet ./...', test_cmd: 'go test ./...', scan_cmd: '' },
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

function renderPage(repos: Repo[], onWrite: () => Response = () => json(base), canManage = true) {
  fetchMock.mockImplementation(async (url, init) => {
    if (init?.method !== 'GET') return onWrite();
    return String(url).endsWith('/branches')
      ? json({ current: 'main', default: 'main', items: ['feat/v1.0', 'main'] })
      : json({ items: repos });
  });
  render(
    <ConfigProvider button={{ autoInsertSpace: false }}>
      <AntdApp><QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <ReposPage canManage={canManage} />
      </QueryClientProvider></AntdApp>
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
    format_cmd: 'gofmt -w .',
    build_cmd: 'go build ./...',
    lint_cmd: 'custom lint',
    test_cmd: 'go test ./...',
    scan_cmd: '',
    risk_rules: ['auth'],
    commit_docs: true,
  });
});

test('切换到已有分支', async () => {
  renderPage([base]);
  await userEvent.click(await screen.findByRole('button', { name: '切换分支' }));
  await userEvent.click(await screen.findByRole('combobox', { name: '切换到' }));
  await userEvent.click(await screen.findByTitle('feat/v1.0'));
  await userEvent.click(screen.getByRole('button', { name: '切换' }));
  await waitFor(() => expect(callsOf('PUT')).toHaveLength(1));
  expect(callsOf('PUT')[0][0]).toBe('/api/repos/1/branch');
  expect(JSON.parse(String(callsOf('PUT')[0][1]?.body))).toEqual({ branch: 'feat/v1.0' });
});

test('从指定分支新建并切换', async () => {
  renderPage([base]);
  await userEvent.click(await screen.findByRole('button', { name: '切换分支' }));
  await userEvent.click(await screen.findByRole('radio', { name: '新建分支' }));
  await userEvent.click(await screen.findByRole('combobox', { name: '从哪个分支新建' }));
  await userEvent.click(await screen.findByTitle('feat/v1.0'));
  await userEvent.type(screen.getByLabelText('新分支名'), 'main');
  await userEvent.click(screen.getByRole('button', { name: '新建、推送并切换' }));
  expect(await screen.findByText(/分支已经存在/)).toBeInTheDocument();
  await userEvent.clear(screen.getByLabelText('新分支名'));
  await userEvent.type(screen.getByLabelText('新分支名'), 'feat/x');
  await userEvent.click(screen.getByRole('button', { name: '新建、推送并切换' }));
  await waitFor(() => expect(callsOf('PUT')).toHaveLength(1));
  expect(JSON.parse(String(callsOf('PUT')[0][1]?.body))).toEqual({ branch: 'feat/x', from: 'feat/v1.0' });
});

test('成员只能查看仓库', async () => {
  renderPage([base], undefined, false);
  expect(await screen.findByText('acme/web')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /添加仓库|配置|切换分支/ })).not.toBeInTheDocument();
});
