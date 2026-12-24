import { useMutation } from '@tanstack/react-query';
import { Alert, App, Form, Input, Modal } from 'antd';
import { passwordRules } from '../users/api';
import { changePassword } from './api';
import { ConfirmPassword } from './LoginPage';

export function ChangePasswordModal({ onClose }: { onClose: () => void }) {
  const [form] = Form.useForm<{ old_password: string; new_password: string; confirm: string }>();
  const { message } = App.useApp();
  const save = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      void message.success('密码已修改，其他设备需要重新登录');
      onClose();
    },
  });
  return (
    <Modal title="修改密码" open onCancel={onClose} onOk={form.submit} okText="保存" cancelText="取消" confirmLoading={save.isPending}>
      <Form
        form={form}
        layout="vertical"
        onFinish={({ old_password, new_password }) => save.mutate({ old_password, new_password })}
      >
        <Form.Item name="old_password" label="原密码" rules={[{ required: true, message: '请填写原密码' }]}>
          <Input.Password autoComplete="current-password" />
        </Form.Item>
        <Form.Item name="new_password" label="新密码" rules={passwordRules}>
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <ConfirmPassword field="new_password" />
        {save.error && <Alert type="error" showIcon title={save.error.message} />}
      </Form>
    </Modal>
  );
}
