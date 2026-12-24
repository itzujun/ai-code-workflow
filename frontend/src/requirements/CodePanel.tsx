import { useMutation } from '@tanstack/react-query';
import { Alert, Button, Flex, Typography } from 'antd';
import { act, type Detail } from './api';

/** 提交并推送当前代码，让用户在本地拉取查看。 */
export function CodePanel({ detail, onChanged }: { detail: Detail; onChanged: () => Promise<unknown> }) {
  const { requirement: r, uncommitted = 0, has_code } = detail;
  const push = useMutation({ mutationFn: () => act(r.id, 'push'), onSettled: onChanged });
  if (!has_code && uncommitted === 0) return null;

  const pushed = uncommitted === 0 && r.pushed_sha === r.head_sha;
  const unfinished = r.status === 'coding' || r.status === 'checking';
  const title =
    uncommitted > 0
      ? `有 ${uncommitted} 个文件还没有提交`
      : pushed
        ? `当前代码已推送到 ${r.work_branch}（${r.head_sha.slice(0, 8)}）`
        : `当前代码（${r.head_sha.slice(0, 8)}）还没有推送到 GitHub`;
  return (
    <Alert
      type={pushed ? 'success' : 'info'}
      title={title}
      description={
        <Flex vertical gap={4}>
          {pushed ? (
            <>
              <span>在你本地的 {r.repo} 目录中执行下面的命令查看：</span>
              <Typography.Text code copyable>
                {`git fetch origin && git switch ${r.work_branch} && git pull --ff-only`}
              </Typography.Text>
              <span>请不要直接在这个分支上提交，否则平台后续无法推送。需要修改时在对话中说明。</span>
            </>
          ) : (
            <span>推送后可以在本地拉取查看，不会创建 PR，也不会合并。{unfinished && '这个版本还没有写完或没有通过检查。'}</span>
          )}
          {push.error && <Typography.Text type="danger">{push.error.message}</Typography.Text>}
        </Flex>
      }
      action={
        !pushed && (
          <Button loading={push.isPending} onClick={() => push.mutate()}>
            {uncommitted > 0 ? '提交并推送' : '推送代码'}
          </Button>
        )
      }
    />
  );
}
