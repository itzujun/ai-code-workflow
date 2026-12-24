import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { App as AntdApp, ConfigProvider } from 'antd';
import { beforeEach, expect, test, vi } from 'vitest';
import { App } from './App';
import type { AuthStatus } from './auth/api';
import type { User } from './users/api';

const admin: User = { id: 1, username: 'admin', display_name: '管理员甲', role: 'admin', disabled: false, created_at: '2026-01-01T00:00:00Z' };
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
let status: AuthStatus;
let posted: [string, unknown][];

beforeEach(() => {
  window.location.hash = '';
  posted = [];
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
    if (init.method === 'POST') {
      const body = init.body ? JSON.parse(String(init.body)) : null;
      posted.push([url, body]);
      if (body?.password === 'wrong-password') return json({ code: 'invalid_credentials', message: '用户名或密码错误' }, 400);
      status = { initialized: true, user: url.endsWith('/logout') ? null : admin };
      return json(admin);
    }
    if (url === '/api/auth/status') return json(status);
    return json({ items: url === '/api/users' ? [admin] : [] });
  });
});

function renderApp(s: AuthStatus) {
  status = s;
  render(
    <ConfigProvider button={{ autoInsertSpace: false }}>
      <AntdApp>
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
          <App />
        </QueryClientProvider>
      </AntdApp>
    </ConfigProvider>,
  );
}

test('首次使用时创建管理员，两次密码须一致', async () => {
  renderApp({ initialized: false, user: null });
  await userEvent.type(await screen.findByLabelText('用户名'), 'admin');
  await userEvent.type(screen.getByLabelText('姓名'), '管理员甲');
  await userEvent.type(screen.getByLabelText('密码'), 'password-1');
  await userEvent.type(screen.getByLabelText('再次输入密码'), 'password-2');
  await userEvent.click(screen.getByRole('button', { name: '创建并登录' }));
  expect(await screen.findByText('两次输入的密码不一致')).toBeInTheDocument();
  expect(posted).toHaveLength(0);
  await userEvent.clear(screen.getByLabelText('再次输入密码'));
  await userEvent.type(screen.getByLabelText('再次输入密码'), 'password-1');
  await userEvent.click(screen.getByRole('button', { name: '创建并登录' }));
  expect(await screen.findByText('管理员甲')).toBeInTheDocument();
  expect(posted).toEqual([['/api/auth/setup', { username: 'admin', display_name: '管理员甲', password: 'password-1' }]]);
});

test('登录失败显示原因，成功后可以退出', async () => {
  renderApp({ initialized: true, user: null });
  await userEvent.type(await screen.findByLabelText('用户名'), 'admin');
  await userEvent.type(screen.getByLabelText('密码'), 'wrong-password');
  await userEvent.click(screen.getByRole('button', { name: '登录' }));
  expect(await screen.findByText('用户名或密码错误')).toBeInTheDocument();
  await userEvent.clear(screen.getByLabelText('密码'));
  await userEvent.type(screen.getByLabelText('密码'), 'password-1');
  await userEvent.click(screen.getByRole('button', { name: '登录' }));
  await userEvent.click(await screen.findByRole('button', { name: /管理员甲/ }));
  await userEvent.click(await screen.findByText('退出登录'));
  expect(await screen.findByRole('button', { name: '登录' })).toBeInTheDocument();
});

test('管理员可以进入用户管理并添加用户', async () => {
  renderApp({ initialized: true, user: admin });
  await userEvent.click(await screen.findByRole('menuitem', { name: '用户管理' }));
  await userEvent.click(await screen.findByRole('button', { name: /添加用户/ }));
  await userEvent.type(await screen.findByLabelText('用户名'), 'dev');
  await userEvent.type(screen.getByLabelText('姓名'), '开发');
  await userEvent.type(screen.getByLabelText('初始密码'), 'password-1');
  await userEvent.click(screen.getByRole('button', { name: '保存' }));
  await vi.waitFor(() =>
    expect(posted).toEqual([['/api/users', { username: 'dev', display_name: '开发', password: 'password-1', role: 'member' }]]),
  );
});

test('成员看不到用户管理', async () => {
  window.location.hash = '#users';
  renderApp({ initialized: true, user: { ...admin, role: 'member' } });
  expect(await screen.findByRole('heading', { name: '仓库管理' })).toBeInTheDocument();
  expect(screen.queryByText('用户管理')).not.toBeInTheDocument();
});
