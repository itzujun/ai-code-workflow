import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, App, Form, Input, Modal, Radio, Select, Tag, Typography } from 'antd';
import { listBranches, switchBranch, type Repo } from './api';

interface Fields {
  mode: 'existing' | 'new';
  from: string;
  target?: string;
  name?: string;
}

export function SwitchBranchModal({ repo, onClose }: { repo: Repo; onClose: () => void }) {
  const [form] = Form.useForm<Fields>();
  const mode = Form.useWatch('mode', form) ?? 'existing';
  const from = Form.useWatch('from', form) ?? repo.current_branch;
  const target = Form.useWatch('target', form);
  const name = Form.useWatch('name', form)?.trim();
  const client = useQueryClient();
  const { message } = App.useApp();

  const branches = useQuery({ queryKey: ['branches', repo.id], queryFn: () => listBranches(repo.id), gcTime: 0, retry: false });
  const save = useMutation({
    mutationFn: (v: Fields) =>
      v.mode === 'new' ? switchBranch(repo.id, v.name!.trim(), v.from) : switchBranch(repo.id, v.target!),
    onSuccess: async (updated) => {
      await client.invalidateQueries({ queryKey: ['repos'] });
      void message.success(`已从 ${repo.current_branch} 切换到 ${updated.current_branch}`);
      onClose();
    },
  });

  const items = branches.data?.items ?? [];
  const options = items.map((b) => ({ value: b, label: b === repo.default_branch ? `${b}（默认）` : b }));
  const error = save.error ?? branches.error;

  return (
    <Modal
      title={`切换分支：${repo.canonical_url.replace('github.com/', '')}`}
      open
      onCancel={onClose}
      onOk={form.submit}
      okText={mode === 'new' ? '新建、推送并切换' : '切换'}
      cancelText="取消"
      okButtonProps={{ disabled: !branches.data }}
      confirmLoading={save.isPending}
    >
      <Form<Fields>
        form={form}
        layout="vertical"
        initialValues={{ mode: 'existing', from: repo.current_branch }}
        onFinish={(v) => save.mutate(v)}
      >
        <Form.Item name="mode">
          <Radio.Group
            options={[
              { value: 'existing', label: '切换到已有分支' },
              { value: 'new', label: '新建分支' },
            ]}
          />
        </Form.Item>
        {mode === 'existing' ? (
          <Form.Item name="target" label="切换到" rules={[{ required: true, message: '请选择目标分支' }]}>
            <Select
              showSearch
              placeholder="选择目标分支"
              loading={branches.isFetching}
              options={options.filter((o) => o.value !== repo.current_branch)}
              notFoundContent={branches.isFetching ? '正在读取分支…' : '没有其他分支，可以新建一个'}
            />
          </Form.Item>
        ) : (
          <>
            <Form.Item name="from" label="从哪个分支新建" rules={[{ required: true, message: '请选择来源分支' }]}>
              <Select showSearch loading={branches.isFetching} options={options} />
            </Form.Item>
            <Form.Item
              name="name"
              label="新分支名"
              extra="会推送到 GitHub，以便作为 PR 的目标分支。"
              rules={[
                { required: true, whitespace: true, message: '请填写新分支名' },
                {
                  validator: async (_, v?: string) => {
                    if (v && items.includes(v.trim())) throw new Error('分支已经存在，请改用“切换到已有分支”');
                  },
                },
              ]}
            >
              <Input placeholder="feat/v1.1" />
            </Form.Item>
          </>
        )}
        <Typography.Paragraph>
          {mode === 'new' ? '来源' : '当前'} <Tag>{mode === 'new' ? from : repo.current_branch}</Tag>→ 切换后{' '}
          <Tag color="blue">{(mode === 'new' ? name : target) || '未指定'}</Tag>
        </Typography.Paragraph>
        {error && <Alert type="error" showIcon title={error.message} />}
      </Form>
    </Modal>
  );
}
