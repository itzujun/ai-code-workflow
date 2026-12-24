import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Flex, Form, Input, Modal, Radio, Select } from 'antd';
import { listBranches, listRepos } from '../repos/api';
import { createRequirement, taskTypes, type NewRequirement, type TaskType } from './api';

const riskOptions = [
  { value: 'L1', label: 'L1 低风险' },
  { value: 'L2', label: 'L2 人工把关' },
  { value: 'L3', label: 'L3 高风险' },
];

export function CreateRequirementModal({ onClose }: { onClose: (createdId?: number) => void }) {
  const [form] = Form.useForm<NewRequirement>();
  const repoId = Form.useWatch('repo_id', form);
  const client = useQueryClient();
  const repos = useQuery({ queryKey: ['repos'], queryFn: listRepos });
  const branches = useQuery({
    queryKey: ['branches', repoId],
    queryFn: () => listBranches(repoId!),
    enabled: repoId !== undefined,
    gcTime: 0,
    retry: false,
  });
  const create = useMutation({
    mutationFn: createRequirement,
    onSuccess: async (r) => {
      await client.invalidateQueries({ queryKey: ['requirements'] });
      onClose(r.id);
    },
  });
  const ready = repos.data?.filter((r) => r.clone_status === 'ready') ?? [];
  const error = create.error ?? branches.error ?? repos.error;

  return (
    <Modal
      title="新建需求"
      open
      width={680}
      onCancel={() => onClose()}
      onOk={form.submit}
      okText="提交并让 AI 分析"
      cancelText="取消"
      confirmLoading={create.isPending}
    >
      <Form<NewRequirement>
        form={form}
        layout="vertical"
        initialValues={{ task_type: 'feature', risk_level: 'L2' }}
        onFinish={(v) => create.mutate(v)}
      >
        <Form.Item name="title" label="标题" rules={[{ required: true, whitespace: true, message: '请填写标题' }, { max: 200 }]}>
          <Input placeholder="给待办增加截止日期" autoFocus />
        </Form.Item>
        <Form.Item
          name="description"
          label="需求描述"
          extra="不用写得很完整，AI 会继续问你。内容和相关代码会发送给 DeepSeek 处理。"
          rules={[{ required: true, whitespace: true, message: '请填写需求描述' }, { max: 20000 }]}
        >
          <Input.TextArea rows={5} placeholder="谁在什么情况下要做什么，希望得到什么结果" />
        </Form.Item>
        <Flex gap={16} wrap>
          <Form.Item name="task_type" label="任务类型" style={{ width: 180 }}>
            <Select
              options={Object.entries(taskTypes).map(([value, t]) => ({ value, label: t.label }))}
              onChange={(t: TaskType) => form.setFieldValue('risk_level', taskTypes[t].risk)}
            />
          </Form.Item>
          <Form.Item name="risk_level" label="风险等级" extra="涉及支付、权限、数据库迁移或部署时选 L3">
            <Radio.Group options={riskOptions} />
          </Form.Item>
        </Flex>
        <Form.Item name="repo_id" label="项目仓库" rules={[{ required: true, message: '请选择仓库' }]}>
          <Select
            placeholder="选择仓库"
            loading={repos.isPending}
            options={ready.map((r) => ({ value: r.id, label: r.canonical_url.replace('github.com/', '') }))}
            notFoundContent="没有可用的仓库，请先在仓库管理中添加"
            onChange={(id: number) => form.setFieldValue('base_branch', ready.find((r) => r.id === id)?.current_branch)}
          />
        </Form.Item>
        <Flex gap={16}>
          <Form.Item
            name="base_branch"
            label="从哪个分支开始"
            extra="完成后也合并回这个分支"
            style={{ flex: 1 }}
            rules={[{ required: true, message: '请选择基准分支' }]}
          >
            <Select
              showSearch
              disabled={repoId === undefined}
              loading={branches.isFetching}
              options={branches.data?.items.map((b) => ({ value: b, label: b }))}
            />
          </Form.Item>
          <Form.Item name="work_branch" label="在哪个分支开发" extra="留空时自动命名" style={{ flex: 1 }}>
            <Input placeholder="ai/req-编号" />
          </Form.Item>
        </Flex>
        {error && <Alert type="error" showIcon title={error.message} />}
      </Form>
    </Modal>
  );
}
