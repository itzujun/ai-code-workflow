import { PlusOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Flex, Form, Input, Modal, Radio, Space, Switch, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import {
  createUser, listUsers, passwordRules, resetPassword, roleLabels, roleOptions, updateUser, type Role, type User,
} from './api';

type Dialog = { type: 'create' } | { type: 'edit' | 'password'; user: User };

interface Fields {
  username: string;
  display_name: string;
  password: string;
  role: Role;
  disabled: boolean;
}

export function UsersPage() {
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const users = useQuery({ queryKey: ['users'], queryFn: listUsers });

  return (
    <Flex vertical gap={16}>
      <Flex justify="space-between" align="center">
        <Typography.Title level={3} style={{ margin: 0 }}>
          用户管理
        </Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setDialog({ type: 'create' })}>
          添加用户
        </Button>
      </Flex>
      {users.error && <Alert type="error" showIcon title={users.error.message} />}
      <Table<User>
        rowKey="id"
        dataSource={users.data}
        loading={users.isPending}
        pagination={false}
        scroll={{ x: 700 }}
        columns={[
          { title: '用户名', dataIndex: 'username' },
          { title: '姓名', dataIndex: 'display_name' },
          { title: '角色', width: 120, render: (_, u) => roleLabels[u.role] },
          {
            title: '状态',
            width: 120,
            render: (_, u) => <Tag color={u.disabled ? 'default' : 'success'}>{u.disabled ? '已停用' : '正常'}</Tag>,
          },
          { title: '创建时间', width: 200, render: (_, u) => new Date(u.created_at).toLocaleString('zh-CN') },
          {
            title: '操作',
            width: 180,
            render: (_, user) => (
              <Space>
                <Button size="small" onClick={() => setDialog({ type: 'edit', user })}>
                  编辑
                </Button>
                <Button size="small" onClick={() => setDialog({ type: 'password', user })}>
                  重置密码
                </Button>
              </Space>
            ),
          },
        ]}
      />
      {dialog && <UserDialog dialog={dialog} onClose={() => setDialog(null)} />}
    </Flex>
  );
}

function UserDialog({ dialog, onClose }: { dialog: Dialog; onClose: () => void }) {
  const [form] = Form.useForm<Fields>();
  const client = useQueryClient();
  const save = useMutation<unknown, Error, Fields>({
    mutationFn: (v) => {
      switch (dialog.type) {
        case 'create':
          return createUser(v);
        case 'edit':
          return updateUser(dialog.user.id, v);
        case 'password':
          return resetPassword(dialog.user.id, v.password);
      }
    },
    onSuccess: async () => {
      // 可能修改了自己的角色或密码，因此同时刷新登录状态。
      await Promise.all([
        client.invalidateQueries({ queryKey: ['users'] }),
        client.invalidateQueries({ queryKey: ['auth'] }),
      ]);
      onClose();
    },
  });
  const title =
    dialog.type === 'create'
      ? '添加用户'
      : `${dialog.type === 'edit' ? '编辑' : '重置密码'}：${dialog.user.username}`;

  return (
    <Modal title={title} open onCancel={onClose} onOk={form.submit} okText="保存" cancelText="取消" confirmLoading={save.isPending}>
      <Form<Fields>
        form={form}
        layout="vertical"
        initialValues={dialog.type === 'edit' ? dialog.user : { role: 'member' }}
        onFinish={(v) => save.mutate(v)}
      >
        {dialog.type === 'create' && (
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请填写用户名' }]}>
            <Input autoComplete="off" />
          </Form.Item>
        )}
        {dialog.type !== 'password' && (
          <>
            <Form.Item name="display_name" label="姓名" rules={[{ required: true, whitespace: true, message: '请填写姓名' }]}>
              <Input />
            </Form.Item>
            <Form.Item name="role" label="角色" extra="管理员可以管理用户和仓库；成员只能查看仓库。">
              <Radio.Group options={roleOptions} />
            </Form.Item>
          </>
        )}
        {dialog.type === 'edit' && (
          <Form.Item name="disabled" label="停用账号" valuePropName="checked" extra="停用后立即退出登录，历史记录会保留。">
            <Switch />
          </Form.Item>
        )}
        {dialog.type !== 'edit' && (
          <Form.Item
            name="password"
            label={dialog.type === 'create' ? '初始密码' : '新密码'}
            rules={passwordRules}
            extra={dialog.type === 'password' ? '重置后，该用户需要重新登录。' : undefined}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
        )}
        {save.error && <Alert type="error" showIcon title={save.error.message} />}
      </Form>
    </Modal>
  );
}
