import { useMutation } from '@tanstack/react-query';
import { Alert, Button, Empty, Flex, Input, Select, Space, Tag, Typography } from 'antd';
import { useState } from 'react';
import { saveDocument, type Doc } from './api';
import { Markdown } from '../Markdown';

interface Props {
  requirementId: number;
  docs: Doc[]; // 同一类型的所有版本，新版本在前
  editable: boolean;
  onChanged: () => Promise<unknown>;
}

export function DocumentPanel({ requirementId, docs, editable, onChanged }: Props) {
  const [selected, setSelected] = useState<number | null>(null); // null 表示始终显示最新版本
  const [draft, setDraft] = useState<{ baseId: number; text: string } | null>(null);
  const save = useMutation({
    mutationFn: (d: { baseId: number; text: string }) => saveDocument(requirementId, d.baseId, d.text),
    onSuccess: async () => {
      await onChanged();
      setDraft(null);
      setSelected(null);
    },
  });
  const latest = docs[0];
  const doc = docs.find((d) => d.id === selected) ?? latest;
  if (!doc) return <Empty description="还没有生成" />;

  if (draft) {
    return (
      <Flex vertical gap={12}>
        {save.error && <Alert type="error" showIcon title={save.error.message} />}
        <Input.TextArea
          aria-label="编辑文档"
          autoSize={{ minRows: 16, maxRows: 32 }}
          style={{ fontFamily: 'monospace' }}
          value={draft.text}
          onChange={(e) => setDraft({ ...draft, text: e.target.value })}
        />
        <Space>
          <Button type="primary" loading={save.isPending} onClick={() => save.mutate(draft)}>
            保存为新版本
          </Button>
          <Button
            onClick={() => {
              setDraft(null);
              save.reset();
            }}
          >
            放弃修改
          </Button>
        </Space>
      </Flex>
    );
  }

  function download() {
    const url = URL.createObjectURL(new Blob([doc.content], { type: 'text/markdown' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `req-${requirementId}-${doc.type.toUpperCase()}-v${doc.version}.md`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <Flex vertical gap={12}>
      <Flex justify="space-between" gap={8} wrap>
        <Space>
          <Select
            aria-label="文档版本"
            size="small"
            style={{ minWidth: 170 }}
            value={doc.id}
            onChange={(id: number) => setSelected(id === latest.id ? null : id)}
            options={docs.map((d) => ({ value: d.id, label: `v${d.version} · ${d.source === 'ai' ? 'AI 生成' : '人工编辑'}` }))}
          />
          {doc.confirmed && <Tag color="success">已确认</Tag>}
          {doc !== latest && <Tag>历史版本</Tag>}
        </Space>
        <Space>
          {editable && doc === latest && (
            <Button size="small" onClick={() => setDraft({ baseId: doc.id, text: doc.content })}>
              编辑
            </Button>
          )}
          <Button size="small" onClick={download}>
            下载
          </Button>
        </Space>
      </Flex>
      {doc.questions.length > 0 && (
        <Alert
          type="warning"
          showIcon
          title="待确认问题，请在对话中回答"
          description={
            <ol style={{ margin: 0, paddingInlineStart: 20 }}>
              {doc.questions.map((q) => (
                <li key={q}>
                  <Typography.Text>{q}</Typography.Text>
                </li>
              ))}
            </ol>
          }
        />
      )}
      <Markdown>{doc.content}</Markdown>
    </Flex>
  );
}
