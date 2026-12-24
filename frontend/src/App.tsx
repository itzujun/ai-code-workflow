import { DownOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Dropdown, Flex, Layout, Menu, Spin, Typography } from 'antd';
import { useState, useSyncExternalStore } from 'react';
import { getAuthStatus, logout } from './auth/api';
import { ChangePasswordModal } from './auth/ChangePasswordModal';
import { LoginPage } from './auth/LoginPage';
import { CasesPage } from './cases/CasesPage';
import { KnowledgePage } from './knowledge/KnowledgePage';
import { ReposPage } from './repos/ReposPage';
import { RequirementPage } from './requirements/RequirementPage';
import { RequirementsPage } from './requirements/RequirementsPage';
import type { User } from './users/api';
import { UsersPage } from './users/UsersPage';

export function App() {
  const auth = useQuery({ queryKey: ['auth'], queryFn: getAuthStatus });
  if (auth.data?.user) return <Shell user={auth.data.user} />;
  if (auth.data) return <LoginPage initialized={auth.data.initialized} />;
  return (
    <Flex vertical justify="center" align="center" gap={16} style={{ minHeight: '100vh' }}>
      {auth.error ? (
        <>
          <Alert type="error" showIcon title={auth.error.message} />
          <Button onClick={() => auth.refetch()}>重试</Button>
        </>
      ) : (
        <Spin />
      )}
    </Flex>
  );
}

function subscribeHash(onChange: () => void) {
  window.addEventListener('hashchange', onChange);
  return () => window.removeEventListener('hashchange', onChange);
}

function Shell({ user }: { user: User }) {
  const [changingPassword, setChangingPassword] = useState(false);
  const hash = useSyncExternalStore(subscribeHash, () => window.location.hash);
  const client = useQueryClient();
  const isAdmin = user.role === 'admin';
  const requirementId = Number(/^#requirements\/(\d+)$/.exec(hash)?.[1]);
  const knowledge = /^#knowledge(?:\/(\d+))?$/.exec(hash);
  const cases = /^#cases(?:\/(\d+))?$/.exec(hash);
  const page =
    isAdmin && hash === '#users' ? 'users' : hash === '#repos' ? 'repos' : knowledge ? 'knowledge' : cases ? 'cases' : 'requirements';
  const signOut = useMutation({
    mutationFn: logout,
    onSuccess: async () => {
      // 清除上一个用户的数据，避免换账号后短暂显示。
      client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'auth' });
      await client.invalidateQueries({ queryKey: ['auth'] });
    },
  });

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Layout.Header style={{ display: 'flex', alignItems: 'center', gap: 24 }}>
        <Typography.Text strong style={{ color: '#fff', fontSize: 18, whiteSpace: 'nowrap' }}>
          AI 开发工作流
        </Typography.Text>
        <Menu
          theme="dark"
          mode="horizontal"
          style={{ flex: 1, minWidth: 0 }}
          selectedKeys={[page]}
          onClick={({ key }) => {
            window.location.hash = key;
          }}
          items={[{ key: 'requirements', label: '需求' }, { key: 'cases', label: '测试用例' }, { key: 'knowledge', label: '知识库' }, { key: 'repos', label: '仓库管理' }, ...(isAdmin ? [{ key: 'users', label: '用户管理' }] : [])]}
        />
        <Dropdown
          trigger={['click']}
          menu={{
            items: [
              { key: 'password', label: '修改密码', onClick: () => setChangingPassword(true) },
              { key: 'logout', label: '退出登录', onClick: () => signOut.mutate() },
            ],
          }}
        >
          <Button type="text" style={{ color: '#fff' }}>
            {user.display_name} <DownOutlined />
          </Button>
        </Dropdown>
      </Layout.Header>
      <Layout.Content style={{ padding: 24 }}>
        {signOut.error && <Alert type="error" showIcon title={signOut.error.message} style={{ marginBottom: 16 }} />}
        {page === 'users' && <UsersPage />}
        {page === 'knowledge' && <KnowledgePage repoId={knowledge?.[1] ? Number(knowledge[1]) : undefined} />}
        {page === 'cases' && <CasesPage repoId={cases?.[1] ? Number(cases[1]) : undefined} />}
        {page === 'repos' && <ReposPage canManage={isAdmin} />}
        {page === 'requirements' &&
          (requirementId ? <RequirementPage key={requirementId} id={requirementId} /> : <RequirementsPage />)}
      </Layout.Content>
      {changingPassword && <ChangePasswordModal onClose={() => setChangingPassword(false)} />}
    </Layout>
  );
}
