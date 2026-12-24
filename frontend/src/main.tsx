import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ConfigProvider, Layout, Typography } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { ReposPage } from './repos/ReposPage';

const client = new QueryClient({ defaultOptions: { queries: { retry: 1 } } });

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ConfigProvider locale={zhCN} button={{ autoInsertSpace: false }}>
      <QueryClientProvider client={client}>
        <Layout style={{ minHeight: '100vh' }}>
          <Layout.Header style={{ display: 'flex', alignItems: 'center' }}>
            <Typography.Text strong style={{ color: '#fff', fontSize: 18 }}>
              AI 开发工作流
            </Typography.Text>
          </Layout.Header>
          <Layout.Content style={{ padding: 24 }}>
            <ReposPage />
          </Layout.Content>
        </Layout>
      </QueryClientProvider>
    </ConfigProvider>
  </StrictMode>,
);
