import React, { useState } from 'react';
import type { Todo } from '../types';

interface TodoPanelProps {
  todos: Todo[];
  nowMs: number;
  includeDone: boolean;
  onToggleDone: () => void;
  onAdd: (title: string, intervalMin: number, backoffEnabled: boolean) => Promise<void>;
  onUpdateSchedule: (
    id: number,
    patch: { remindIntervalMin?: number; backoffEnabled?: boolean }
  ) => Promise<void>;
  onDone: (id: number) => Promise<void>;
  onReopen: (id: number) => Promise<void>;
  onSnooze: (id: number) => Promise<void>;
  onNextRound: (todo: Todo) => void;
  onPoke: (id: number) => Promise<void>;
  onStartSprint: (todo: Todo) => void;
  onDelete: (id: number) => Promise<void>;
}

const INTERVAL_OPTIONS = [
  { label: '15M', value: 15 },
  { label: '1H', value: 60 },
  { label: '6H', value: 360 },
  { label: '1D', value: 1440 },
  { label: '3D', value: 4320 },
  { label: '不提醒', value: 0 },
];

const UNIT_MULT = { m: 1, h: 60, d: 1440 } as const;

function formatIntervalLabel(mins: number): string {
  if (mins <= 0) return '不提醒';
  if (mins >= 1440 && mins % 1440 === 0) return `${mins / 1440}D`;
  if (mins >= 1440) {
    const d = Math.floor(mins / 1440);
    const h = Math.floor((mins % 1440) / 60);
    return h > 0 ? `${d}D${h}H` : `${d}D`;
  }
  if (mins >= 60 && mins % 60 === 0) return `${mins / 60}H`;
  if (mins >= 60) return `${Math.floor(mins / 60)}H${mins % 60}M`;
  return `${mins}M`;
}

function formatCountdown(nextRemindAt: number | null, intervalMin: number, status: string, nowMs: number) {
  if (status === 'done') return { text: '已完成', urgent: false };
  if (!nextRemindAt) return { text: '常驻不定时', urgent: false };
  const diffMs = nextRemindAt - nowMs;
  if (diffMs <= 0) return { text: '已到期，马上提醒', urgent: true };
  const totalMins = Math.ceil(diffMs / 60000);
  const suffix = intervalMin > 0 ? ` · 每${formatIntervalLabel(intervalMin)}` : '';
  if (totalMins <= 1) return { text: `即将提醒 (<1M)${suffix}`, urgent: true };
  if (totalMins < 60) return { text: `${totalMins}M 后${suffix}`, urgent: totalMins <= 3 };
  if (totalMins < 1440) {
    const h = Math.floor(totalMins / 60);
    const m = totalMins % 60;
    return { text: `${h}H ${m}M 后${suffix}`, urgent: false };
  }
  const d = Math.floor(totalMins / 1440);
  const h = Math.floor((totalMins % 1440) / 60);
  return { text: h > 0 ? `${d}D ${h}H 后${suffix}` : `${d}D 后${suffix}`, urgent: false };
}

export function TodoPanel({
  todos,
  nowMs,
  includeDone,
  onToggleDone,
  onAdd,
  onUpdateSchedule,
  onDone,
  onReopen,
  onSnooze,
  onNextRound,
  onPoke,
  onStartSprint,
  onDelete,
}: TodoPanelProps) {
  const [title, setTitle] = useState('');
  const [intervalMin, setIntervalMin] = useState<number>(15);
  const [customVal, setCustomVal] = useState('');
  const [customUnit, setCustomUnit] = useState<'m' | 'h' | 'd'>('h');
  const [showIntervalPicker, setShowIntervalPicker] = useState(false);
  const [backoffEnabled, setBackoffEnabled] = useState(false);
  const [expandedTodoId, setExpandedTodoId] = useState<number | null>(null);

  const updateCustom = (rawVal: string, unit: 'm' | 'h' | 'd') => {
    setCustomVal(rawVal);
    setCustomUnit(unit);
    if (rawVal.trim() === '') return;
    const n = Number(rawVal);
    if (!Number.isNaN(n) && n > 0) {
      setIntervalMin(Math.min(525600, Math.max(1, Math.round(n * UNIT_MULT[unit]))));
    }
  };

  const openCount = todos.filter((t) => t.status === 'open').length;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = title.trim();
    if (!clean) return;
    await onAdd(clean, intervalMin, backoffEnabled);
    setTitle('');
  };

  return (
    <section className="nb-panel p-4 md:p-5 min-[860px]:sticky min-[860px]:top-4 min-w-0" aria-labelledby="todoHeading">
      <div className="flex items-center justify-between gap-2 pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
        <div className="flex items-center gap-2.5">
          <h2 id="todoHeading" className="nb-heading text-2xl md:text-[28px] leading-none m-0">
            眼前的事
          </h2>
          <span className="inline-flex items-center justify-center min-w-[30px] px-2 py-0.5 bg-[var(--color-electric-cyan)] text-black border-2 border-[var(--color-ink)] text-xs font-bold">
            {openCount}
          </span>
        </div>
        <button
          type="button"
          onClick={onToggleDone}
          aria-pressed={includeDone}
          className={`nb-btn px-2.5 py-1 text-xs ${includeDone ? 'nb-btn-ink' : ''}`}
        >
          {includeDone ? '隐藏已完成' : '已完成'}
        </button>
      </div>

      <form onSubmit={handleSubmit} className="flex flex-col gap-2.5 mb-4">
        <div className="flex gap-2">
          <input
            type="text"
            aria-label="添加眼前的事"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="眼下只盯 1~3 件… 回车钉住"
            maxLength={140}
            required
            className="nb-input flex-1 min-w-0 px-3 py-2 text-sm"
          />
          <button type="submit" className="nb-btn nb-btn-primary px-4 py-2 text-xs shrink-0">
            添加
          </button>
        </div>

        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            aria-expanded={showIntervalPicker}
            onClick={() => setShowIntervalPicker((v) => !v)}
            className="nb-btn px-2.5 py-1 text-xs"
          >
            {intervalMin <= 0
              ? '提醒：不提醒'
              : `提醒：每 ${formatIntervalLabel(intervalMin)}${backoffEnabled ? ' · 退避' : ''}`}{' '}
            {showIntervalPicker ? '▴' : '▾'}
          </button>
          <span className="text-[11px] font-bold opacity-70">敲回车直接钉住</span>
        </div>

        {showIntervalPicker && (
          <div className="flex flex-wrap items-center gap-1.5 p-2 bg-[var(--color-slab)] border-2 border-[var(--color-ink)]" role="group" aria-label="提醒间隔">
            {INTERVAL_OPTIONS.map((opt) => {
              const active = customVal === '' && intervalMin === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  aria-pressed={active}
                  onClick={() => {
                    setIntervalMin(opt.value);
                    setCustomVal('');
                    setShowIntervalPicker(false);
                  }}
                  className={`nb-btn px-2 py-1 text-xs ${
                    active ? '!bg-[var(--color-ink)] !text-[var(--color-acid-lime)]' : ''
                  }`}
                >
                  {opt.label}
                </button>
              );
            })}
            <div className="inline-flex items-center gap-1">
              <input
                type="number"
                min={0.5}
                step="any"
                placeholder="自定义"
                aria-label="自定义提醒数值"
                value={customVal}
                onChange={(e) => updateCustom(e.target.value, customUnit)}
                className="nb-input w-[64px] px-1.5 py-1 text-xs"
              />
              <select
                aria-label="自定义提醒单位"
                value={customUnit}
                onChange={(e) => updateCustom(customVal, e.target.value as 'm' | 'h' | 'd')}
                className="nb-input px-1.5 py-1 text-xs font-bold"
              >
                <option value="m">分</option>
                <option value="h">时</option>
                <option value="d">天</option>
              </select>
            </div>
            <button
              type="button"
              aria-pressed={backoffEnabled}
              title="不重要的任务可开启：每次提醒后间隔翻倍（最高 7 天），且不升级轰炸"
              onClick={() => setBackoffEnabled((v) => !v)}
              className={`nb-btn px-2 py-1 text-xs ${
                backoffEnabled ? '!bg-[var(--color-electric-cyan)] !text-black' : ''
              }`}
            >
              指数退避：{backoffEnabled ? '开' : '关'}
            </button>
          </div>
        )}
      </form>

      <ul className="list-none m-0 p-0 flex flex-col gap-3">
        {todos.length === 0 ? (
          <li className="border-2 border-dashed border-[var(--color-ink)] bg-[var(--color-slab)] p-4 text-xs font-bold">
            现在没有挂着的 TODO，只放眼下最要紧的 1~3 件就好。
          </li>
        ) : (
          todos.map((t) => {
            const cd = formatCountdown(t.next_remind_at, t.remind_interval_min, t.status, nowMs);
            const isDone = t.status === 'done';
            return (
              <li
                key={t.id}
                className={`nb-card p-3 flex flex-col gap-2.5 ${
                  cd.urgent ? 'nb-todo-due' : ''
                } ${isDone ? '!bg-[var(--color-slab)] !shadow-none hover:!transform-none' : ''}`}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-start gap-1.5 flex-wrap min-w-0">
                    {(t.round ?? 1) > 1 && (
                      <span className="inline-block shrink-0 text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black">
                        R{t.round}
                      </span>
                    )}
                    <span
                      className={`nb-heading text-[17px] leading-snug break-words ${
                        isDone ? 'line-through decoration-2' : ''
                      }`}
                    >
                      {t.title}
                    </span>
                  </div>
                </div>
                {!isDone && t.stage_note && (
                  <div className="text-xs font-bold px-2 py-1 border-l-[3px] border-[var(--color-ink)] bg-[var(--color-slab)] break-words">
                    ↪ 上回合：{t.stage_note}
                  </div>
                )}
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span
                      className={`inline-block text-xs font-bold tracking-wider px-1.5 py-0.5 border-2 border-[var(--color-ink)] ${
                        cd.urgent
                          ? 'bg-[var(--color-hot-pink)] text-white'
                          : 'bg-[var(--color-slab)] text-[var(--color-ink)]'
                      }`}
                    >
                      {cd.text}
                    </span>
                    {!isDone && t.backoff_enabled && (
                      <span
                        title="指数退避已开启：每次提醒后间隔翻倍（最高 7 天），不升级轰炸"
                        className="inline-block text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black"
                      >
                        退避
                      </span>
                    )}
                    {!isDone && (t.remind_count ?? 0) > 0 && (
                      <span className="inline-block text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white">
                        🔥×{t.remind_count}
                      </span>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {isDone ? (
                      <>
                        <button
                          type="button"
                          onClick={() => onReopen(t.id)}
                          className="nb-btn px-2 py-1 text-[11px]"
                        >
                          恢复
                        </button>
                        <button
                          type="button"
                          onClick={() => onDelete(t.id)}
                          className="nb-btn px-2 py-1 text-[11px] hover:!bg-[var(--color-hot-pink)] hover:!text-white"
                        >
                          删
                        </button>
                      </>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={() => onDone(t.id)}
                          className="nb-btn nb-btn-primary px-2.5 py-1 text-[11px]"
                        >
                          完成
                        </button>
                        <button
                          type="button"
                          onClick={() => onNextRound(t)}
                          title="本阶段已交办/推进，设置几小时后再提醒跟进"
                          className="nb-btn px-2 py-1 text-[11px]"
                        >
                          下回合
                        </button>
                        <button
                          type="button"
                          aria-expanded={expandedTodoId === t.id}
                          title="更多操作（60s 冲刺 / 延后 / 轰炸 / 删除）"
                          onClick={() => setExpandedTodoId((prev) => (prev === t.id ? null : t.id))}
                          className={`nb-btn px-2 py-1 text-[11px] ${
                            expandedTodoId === t.id ? 'nb-btn-ink' : ''
                          }`}
                        >
                          ⋯
                        </button>
                      </>
                    )}
                  </div>
                </div>
                {!isDone && expandedTodoId === t.id && (
                  <div className="flex flex-col gap-2 pt-2 border-t-2 border-dashed border-[var(--color-ink)]">
                    <div className="flex flex-wrap gap-1.5">
                      <button
                        type="button"
                        onClick={() => {
                          setExpandedTodoId(null);
                          onStartSprint(t);
                        }}
                        className="nb-btn !bg-[var(--color-electric-cyan)] !text-black px-2 py-1 text-[11px]"
                      >
                        先干 60 秒
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setExpandedTodoId(null);
                          onSnooze(t.id);
                        }}
                        className="nb-btn px-2 py-1 text-[11px]"
                      >
                        延后 15 分钟
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setExpandedTodoId(null);
                          onPoke(t.id);
                        }}
                        className="nb-btn px-2 py-1 text-[11px] hover:!bg-[var(--color-tangerine)]"
                      >
                        立即轰炸
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setExpandedTodoId(null);
                          onDelete(t.id);
                        }}
                        className="nb-btn px-2 py-1 text-[11px] hover:!bg-[var(--color-hot-pink)] hover:!text-white"
                      >
                        删除
                      </button>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5 pt-1.5 border-t border-[var(--color-ink)]/20">
                      <span className="text-[11px] font-bold opacity-70 mr-0.5">调周期:</span>
                      {INTERVAL_OPTIONS.map((opt) => {
                        const active = t.remind_interval_min === opt.value;
                        return (
                          <button
                            key={opt.value}
                            type="button"
                            aria-pressed={active}
                            onClick={() => onUpdateSchedule(t.id, { remindIntervalMin: opt.value })}
                            className={`nb-btn px-1.5 py-0.5 text-[11px] ${
                              active ? '!bg-[var(--color-ink)] !text-[var(--color-acid-lime)]' : ''
                            }`}
                          >
                            {opt.label}
                          </button>
                        );
                      })}
                      <button
                        type="button"
                        aria-pressed={Boolean(t.backoff_enabled)}
                        title="不重要的任务可开启：每次提醒后间隔翻倍（最高 7 天），且不升级轰炸"
                        onClick={() => onUpdateSchedule(t.id, { backoffEnabled: !t.backoff_enabled })}
                        className={`nb-btn px-2 py-0.5 text-[11px] ${
                          t.backoff_enabled ? '!bg-[var(--color-electric-cyan)] !text-black' : ''
                        }`}
                      >
                        指数退避：{t.backoff_enabled ? '开' : '关'}
                      </button>
                    </div>
                  </div>
                )}
              </li>
            );
          })
        )}
      </ul>
    </section>
  );
}
