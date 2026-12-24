import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfigProvider } from 'antd';
import { beforeEach, expect, test, vi } from 'vitest';
import type { Knowledge, KnowledgeDoc } from './api';
import { KnowledgePage } from './KnowledgePage';

const empty: KnowledgeDoc = {
  id: 0, topic: 'overview', title: '项目概览', version: 0, content: '', sources: [], branch: '', commit_sha: '', source: '', created_at: '',
};
const written: KnowledgeDoc = {
  ...empty, id: 9, version: 1, content: '待办清单项目', sources: ['main.go'], branch: 'main', commit_sha: 'old', source: 'ai', created_at: '2026-01-01T00:00:00Z',
};
const base: Knowledge = { items: [empty, { ...empty, topic: 'api', title: '接口说明' }], branch: 'main', current_sha: 'new', usage: [], job: null };
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
let sent: [string, string, unknown][];

beforeEach(() => {
  sent = [];
});

function show(k: Knowledge, write = () => json(null)) {
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
    if (init.method !== 'GET') {
      sent.push([init.method!, url, init.body ? JSON.parse(String(init.body)) : null]);
      return write();
    }
    return json(url === '/api/repos' ? { items: [{ id: 3, canonical_url: 'github.com/a/b', clone_status: 'ready' }] } : k);
  });
  render(
    <ConfigProvider button={{ autoInsertSpace: false }}>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <KnowledgePage />
      </QueryClientProvider>
    </ConfigProvider>,
  );
}

test('默认选中第一个可用仓库并生成', async () => {
  show(base);
  await userEvent.click(await screen.findByRole('button', { name: '生成知识库' }));
  await waitFor(() => expect(sent).toEqual([['POST', '/api/repos/3/knowledge/generate', null]]));
});

test('生成中显示进度并可以停止', async () => {
  show({ ...base, job: { status: 'running', error: '', progress: '（1/6）项目概览：正在阅读 main.go' } });
  expect(await screen.findByText(/正在阅读 main.go/)).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: '停止' }));
  await waitFor(() => expect(sent[0][1]).toBe('/api/repos/3/knowledge/cancel'));
});

test('代码更新后提示过时；保存冲突时保留修改', async () => {
  show({ ...base, items: [written] }, () => json({ code: 'stale_document', message: '内容已有新版本' }, 409));
  expect(await screen.findByText(/有 1 个主题可能过时/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: '更新知识库' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: '编辑' }));
  await userEvent.type(screen.getByLabelText('编辑知识库'), '补充');
  await userEvent.click(screen.getByRole('button', { name: '保存' }));
  expect(await screen.findByText('内容已有新版本')).toBeInTheDocument();
  expect(sent).toEqual([['PUT', '/api/repos/3/knowledge/overview', { base_id: 9, content: '待办清单项目补充' }]]);
  expect(screen.getByLabelText('编辑知识库')).toHaveValue('待办清单项目补充');
});
