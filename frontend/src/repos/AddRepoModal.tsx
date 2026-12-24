import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Alert, Form, Input, Modal, Radio } from 'antd';
import { createRepo, kindOptions, type RepoKind } from './api';

interface Props {
  open: boolean;
  onClose: () => void;
}

export function AddRepoModal({ open, onClose }: Props) {
  const [form] = Form.useForm<{ git_url: string; kind: RepoKind }>();
  const client = useQueryClient();
  const create = useMutation({
    mutationFn: createRepo,
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ['repos'] });
      close();
    },
  });

  function close() {
    form.resetFields();
    create.reset();
    onClose();
  }

  return (
    <Modal
      title="添加仓库"
      open={open}
      onCancel={close}
      onOk={form.submit}
      okText="添加并克隆"
      cancelText="取消"
      confirmLoading={create.isPending}
    >
      <Form form={form} layout="vertical" initialValues={{ kind: 'backend' }} onFinish={(v) => create.mutate(v)}>
        <Form.Item
          name="git_url"
          label="仓库地址"
          extra="支持 GitHub 的 HTTPS 和 SSH 地址，使用本机的 git 登录。请只添加可信仓库。"
          rules={[{ required: true, whitespace: true, message: '请填写仓库地址' }]}
        >
          <Input placeholder="https://github.com/用户/仓库" autoFocus />
        </Form.Item>
        <Form.Item name="kind" label="类型">
          <Radio.Group options={kindOptions} />
        </Form.Item>
        {create.error && <Alert type="error" showIcon title={create.error.message} />}
      </Form>
    </Modal>
  );
}
