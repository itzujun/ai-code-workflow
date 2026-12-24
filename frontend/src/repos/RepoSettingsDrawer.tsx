import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Drawer, Form, Input, Radio, Select, Switch } from 'antd';
import { kindOptions, updateRepo, type Commands, type Repo, type RepoSettings } from './api';

const commandFields: { name: keyof Commands; label: string; extra?: string }[] = [
  { name: 'format_cmd', label: '整理命令', extra: 'AI 改完代码后、提交前执行，用于格式化和更新依赖锁文件' },
  { name: 'build_cmd', label: '编译命令' },
  { name: 'lint_cmd', label: 'Lint 命令' },
  { name: 'test_cmd', label: '测试命令', extra: '进入编码阶段前必须填写' },
  { name: 'scan_cmd', label: '安全扫描命令', extra: 'L3 任务必须填写' },
];

export function RepoSettingsDrawer({ repo, onClose }: { repo: Repo; onClose: () => void }) {
  const [form] = Form.useForm<RepoSettings>();
  const client = useQueryClient();
  const save = useMutation({
    mutationFn: (v: RepoSettings) => updateRepo(repo.id, v),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ['repos'] });
      onClose();
    },
  });
  const hasSuggestion = Object.values(repo.suggested).some(Boolean);

  // 只填空白项，不覆盖用户已填写的命令。
  function fillSuggested() {
    for (const { name } of commandFields) {
      if (!form.getFieldValue(name)?.trim()) form.setFieldValue(name, repo.suggested[name]);
    }
  }

  return (
    <Drawer
      title={`配置 ${repo.canonical_url}`}
      open
      size={560}
      onClose={onClose}
      extra={
        <Button type="primary" loading={save.isPending} onClick={form.submit}>
          保存
        </Button>
      }
    >
      <Form form={form} layout="vertical" initialValues={repo} onFinish={(v) => save.mutate(v)}>
        {save.error && <Alert type="error" showIcon title={save.error.message} style={{ marginBottom: 16 }} />}
        <Form.Item name="kind" label="类型">
          <Radio.Group options={kindOptions} />
        </Form.Item>
        {hasSuggestion && (
          <Button onClick={fillSuggested} style={{ marginBottom: 16 }}>
            用建议值填充空白命令
          </Button>
        )}
        {commandFields.map(({ name, label, extra }) => (
          <Form.Item key={name} name={name} label={label} extra={extra}>
            <Input placeholder={repo.suggested[name] || '未配置'} style={{ fontFamily: 'monospace' }} />
          </Form.Item>
        ))}
        <Form.Item name="risk_rules" label="风险路径规则" extra="改动路径包含这些内容时，需求自动升为 L3。按回车添加。">
          <Select mode="tags" open={false} suffixIcon={null} />
        </Form.Item>
        <Form.Item
          name="commit_docs"
          label="把 PRD、TD 和自测用例随 PR 提交到仓库"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
      </Form>
    </Drawer>
  );
}
