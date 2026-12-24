import { useQuery } from '@tanstack/react-query';
import { Alert, Collapse, Empty, Flex, Spin, Typography } from 'antd';
import { getDiff } from './api';

/** 按文件拆分 git diff 输出。 */
export function splitPatch(patch: string): string[] {
  return patch.split(/^(?=diff --git )/m).filter(Boolean);
}

function lineColor(line: string): string | undefined {
  if (line.startsWith('+') && !line.startsWith('+++')) return '#e6ffec';
  if (line.startsWith('-') && !line.startsWith('---')) return '#ffebe9';
  if (line.startsWith('@@')) return '#ddf4ff';
  return undefined;
}

export function DiffPanel({ requirementId, headSha }: { requirementId: number; headSha: string }) {
  const diff = useQuery({
    queryKey: ['diff', requirementId, headSha],
    queryFn: () => getDiff(requirementId),
    enabled: headSha !== '',
  });
  if (!headSha) return <Empty description="还没有代码改动" />;
  if (diff.error) return <Alert type="error" showIcon title={diff.error.message} />;
  if (!diff.data) return <Spin />;
  if (diff.data.files.length === 0) return <Empty description="还没有代码改动" />;

  const patches = splitPatch(diff.data.patch);
  return (
    <Flex vertical gap={12}>
      <Typography.Text type="secondary">
        共 {diff.data.files.length} 个文件，当前提交 {headSha.slice(0, 8)}
      </Typography.Text>
      {diff.data.truncated && <Alert type="warning" showIcon title="改动过大，只显示前面的部分，请在代码目录中查看完整内容" />}
      <Collapse
        size="small"
        items={diff.data.files.map((f, i) => ({
          key: f.path,
          label: (
            <Flex justify="space-between" gap={12}>
              <span style={{ overflowWrap: 'anywhere' }}>{f.path}</span>
              <span style={{ whiteSpace: 'nowrap' }}>
                <Typography.Text type="success">+{f.additions}</Typography.Text>{' '}
                <Typography.Text type="danger">-{f.deletions}</Typography.Text>
              </span>
            </Flex>
          ),
          children: (
            <pre style={{ margin: 0, overflowX: 'auto', fontSize: 12, lineHeight: 1.6 }}>
              {(patches[i] ?? '没有内容').split('\n').map((line, n) => (
                <div key={n} style={{ background: lineColor(line), minWidth: 'max-content' }}>
                  {line || ' '}
                </div>
              ))}
            </pre>
          ),
        }))}
      />
    </Flex>
  );
}
