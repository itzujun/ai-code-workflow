import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Flex, Form, Input, Typography } from 'antd';
import { passwordRules } from '../users/api';
import { login, setup } from './api';

interface Fields {
  username: string;
  display_name: string;
  password: string;
  confirm: string;
}

/** 已有用户时为登录页；首次使用时为创建管理员页。 */
export function LoginPage({ initialized }: { initialized: boolean }) {
  const client = useQueryClient();
  const submit = useMutation({
    mutationFn: ({ username, display_name, password }: Fields) =>
      initialized ? login({ username, password }) : setup({ username, display_name, password }),
    onSuccess: () => client.invalidateQueries({ queryKey: ['auth'] }),
  });

  return (
    <Flex justify="center" align="center" style={{ minHeight: '100vh', background: '#f5f5f5', padding: 16 }}>
      <Card style={{ width: 380 }}>
        <Typography.Title level={3}>{initialized ? '登录 AI 开发工作流' : '创建管理员'}</Typography.Title>
        {!initialized && (
          <Typography.Paragraph type="secondary">首次使用，请先创建一个管理员账号。</Typography.Paragraph>
        )}
        <Form<Fields> layout="vertical" requiredMark={false} onFinish={(v) => submit.mutate(v)}>
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请填写用户名' }]}>
            <Input autoComplete="username" autoFocus />
          </Form.Item>
          {!initialized && (
            <Form.Item name="display_name" label="姓名" rules={[{ required: true, whitespace: true, message: '请填写姓名' }]}>
              <Input autoComplete="name" />
            </Form.Item>
          )}
          <Form.Item
            name="password"
            label="密码"
            rules={initialized ? [{ required: true, message: '请填写密码' }] : passwordRules}
          >
            <Input.Password autoComplete={initialized ? 'current-password' : 'new-password'} />
          </Form.Item>
          {!initialized && <ConfirmPassword field="password" />}
          {submit.error && <Alert type="error" showIcon title={submit.error.message} style={{ marginBottom: 16 }} />}
          <Button type="primary" htmlType="submit" block loading={submit.isPending}>
            {initialized ? '登录' : '创建并登录'}
          </Button>
        </Form>
      </Card>
    </Flex>
  );
}

export function ConfirmPassword({ field }: { field: string }) {
  return (
    <Form.Item
      name="confirm"
      label="再次输入密码"
      dependencies={[field]}
      rules={[
        { required: true, message: '请再次输入密码' },
        ({ getFieldValue }) => ({
          validator: async (_, value) => {
            if (value && value !== getFieldValue(field)) throw new Error('两次输入的密码不一致');
          },
        }),
      ]}
    >
      <Input.Password autoComplete="new-password" />
    </Form.Item>
  );
}
