import { Flex, Segmented, Tooltip, Typography } from 'antd';
import { useState } from 'react';
import { formatTokens, stageNames, type Usage } from './usage';

// 颜色固定对应用量类型，切换显示范围时不变；三色已验证色觉障碍下可区分
const series = [
  { key: 'cache', name: '输入（缓存命中）', color: '#f47230', value: (u: Usage) => u.cache_read_tokens },
  { key: 'input', name: '输入', color: '#257de0', value: (u: Usage) => u.input_tokens + u.cache_write_tokens },
  { key: 'output', name: '输出', color: '#00b894', value: (u: Usage) => u.output_tokens },
];
// 需求的处理节点，按流程顺序固定显示，没有用量的标为“无记录”
const nodes: Usage['stage'][] = ['prd', 'td', 'code', 'fix', 'review'];
const none = { calls: 0, input_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0, output_tokens: 0, duration_ms: 0, partial: false };
const HEIGHT = 180;

/** 从 0 开始的整数刻度，最多 5 个，最后一个不小于 max。 */
export function axisTicks(max: number): number[] {
  if (max <= 0) return [0, 1];
  const base = 10 ** Math.floor(Math.log10(max / 4));
  const step = Math.max(1, [1, 2, 5, 10].map((n) => n * base).find((s) => s * 4 >= max)!);
  return Array.from({ length: Math.ceil(max / step) + 1 }, (_, i) => i * step);
}

export function UsageChart({ items }: { items: Usage[] }) {
  const [range, setRange] = useState<'all' | 'fresh'>('all');
  const shown = series.filter((s) => range === 'all' || s.key !== 'cache');
  const total = (u: Usage) => shown.reduce((n, s) => n + s.value(u), 0);
  const data = nodes.map((stage) => items.find((u) => u.stage === stage) ?? { ...none, stage });
  const ticks = axisTicks(Math.max(...data.map(total)));
  const top = ticks.at(-1)!;

  return (
    <Flex vertical gap={12}>
      <Flex justify="space-between" align="center" gap={12} wrap>
        <Flex gap={16} wrap>
          {shown.map((s) => (
            <Flex key={s.key} gap={6} align="center">
              <span style={{ width: 10, height: 10, borderRadius: 2, background: s.color }} />
              <Typography.Text type="secondary">{s.name}</Typography.Text>
            </Flex>
          ))}
        </Flex>
        {items.some((u) => u.cache_read_tokens > 0) && (
          <Segmented
            size="small"
            value={range}
            onChange={setRange}
            options={[{ value: 'all', label: '全部' }, { value: 'fresh', label: '不含缓存' }]}
          />
        )}
      </Flex>
      <div role="group" aria-label="各处理节点 token 用量柱状图" style={{ position: 'relative', height: HEIGHT + 52, marginLeft: 64 }}>
        {ticks.map((t) => (
          <div
            key={t}
            style={{ position: 'absolute', left: 0, right: 0, top: 24 + HEIGHT * (1 - t / top), borderTop: '1px solid #ececec' }}
          >
            <Typography.Text type="secondary" style={{ position: 'absolute', right: '100%', top: -10, paddingRight: 8, fontSize: 12, whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>
              {formatTokens(t)}
            </Typography.Text>
          </div>
        ))}
        <Flex style={{ position: 'absolute', inset: '24px 0 auto 0', height: HEIGHT }}>
          {data.map((u) => (
            <Tooltip
              key={u.stage}
              trigger={['hover', 'focus']}
              title={
                <>
                  <div>{stageNames[u.stage]}</div>
                  {[...shown].reverse().map((s) => (
                    <Flex key={s.key} gap={6} align="center">
                      <span style={{ width: 10, height: 3, background: s.color }} />
                      <strong>{s.value(u).toLocaleString('zh-CN')}</strong> {s.name}
                    </Flex>
                  ))}
                </>
              }
            >
              <div
                tabIndex={0}
                role="img"
                aria-label={`${stageNames[u.stage]}：${shown.map((s) => `${s.name} ${s.value(u).toLocaleString('zh-CN')}`).join('，')}`}
                style={{ flex: 1, position: 'relative', height: HEIGHT }}
              >
                <Flex
                  vertical
                  align="center"
                  style={{ position: 'absolute', bottom: 0, left: 0, right: 0, height: `${(total(u) / top) * 100}%` }}
                >
                  <Typography.Text strong={u.calls > 0} type={u.calls > 0 ? undefined : 'secondary'} style={{ position: 'absolute', bottom: '100%', fontSize: 12, whiteSpace: 'nowrap' }}>
                    {u.calls > 0 ? formatTokens(total(u)) : '无记录'}
                  </Typography.Text>
                  <Flex vertical gap={2} style={{ width: 24, height: '100%', borderRadius: '4px 4px 0 0', overflow: 'hidden' }}>
                    {[...shown].reverse().map(
                      (s) => s.value(u) > 0 && <div key={s.key} style={{ flex: `${s.value(u)} 1 0`, minHeight: 1, background: s.color }} />,
                    )}
                  </Flex>
                </Flex>
                <Typography.Text type="secondary" style={{ position: 'absolute', top: '100%', left: 0, right: 0, paddingTop: 6, textAlign: 'center', fontSize: 12 }}>
                  {stageNames[u.stage]}
                </Typography.Text>
              </div>
            </Tooltip>
          ))}
        </Flex>
      </div>
    </Flex>
  );
}
