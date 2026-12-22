import React, { useState } from 'react';
import type { Todo } from '../types';

interface TodoPanelProps {
  todos: Todo[];
  nowMs: number;
  includeDone: boolean;
  onToggleDone: () => void;
  onAdd: (
    title: string,
    isImportant: boolean,
    isUrgent: boolean,
    dueAt: number | null
  ) => Promise<void>;
  onDone: (id: number) => Promise<void>;
  onReopen: (id: number) => Promise<void>;
  onNextRound: (todo: Todo) => void;
  onEdit: (todo: Todo) => void;
  onDelete: (id: number) => Promise<void>;
}

function getQuadrantMeta(isImportant?: boolean, isUrgent?: boolean) {
  const imp = Boolean(isImportant);
  const urg = isUrgent !== false;
  if (imp && urg) {
    return {
      key: 'q1' as const,
      label: '🔥 立刻干',
      badgeCls: 'bg-[var(--color-hot-pink)] text-white',
      cardCls: 'nb-todo-q1',
    };
  }
  if (imp && !urg) {
    return {
      key: 'q2' as const,
      label: '🎯 稳步推',
      badgeCls: 'bg-[var(--color-acid-lime)] text-black',
      cardCls: 'nb-todo-q2',
    };
  }
  if (!imp && urg) {
    return {
      key: 'q3' as const,
      label: '⚡ 速清',
      badgeCls: 'bg-[var(--color-electric-cyan)] text-black',
      cardCls: 'nb-todo-q3',
    };
  }
  return {
    key: 'q4' as const,
    label: '🧊 佛系',
    badgeCls: 'bg-[var(--color-slab)] text-[var(--color-ink)]',
    cardCls: 'nb-todo-q4',
  };
}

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

function formatDueDateBadge(dueAt: number | null | undefined, nowMs: number) {
  if (!dueAt || dueAt <= 0) return null;
  const d = new Date(dueAt);
  const label = `截止 ${d.getMonth() + 1}/${d.getDate()}`;
  return { label, overdue: dueAt < nowMs };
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

function parseDateInputToEndOfDayMs(raw: string): number | null {
  const clean = raw.trim();
  if (!clean) return null;
  const parts = clean.split('-').map(Number);
  if (parts.length !== 3 || parts.some((n) => Number.isNaN(n))) return null;
  const [y, m, d] = parts;
  const dt = new Date(y, m - 1, d, 23, 59, 59, 0);
  return Number.isNaN(dt.getTime()) ? null : dt.getTime();
}

export function TodoPanel({
  todos,
  nowMs,
  includeDone,
  onToggleDone,
  onAdd,
  onDone,
  onReopen,
  onNextRound,
  onEdit,
  onDelete,
}: TodoPanelProps) {
  const [title, setTitle] = useState('');
  const [isImportant, setIsImportant] = useState(false);
  const [isUrgent, setIsUrgent] = useState(true);
  const [dueDateStr, setDueDateStr] = useState('');

  const hasDueDate = dueDateStr.trim() !== '';
  const effectiveUrgent = hasDueDate ? true : isUrgent;
  const openCount = todos.filter((t) => t.status === 'open').length;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = title.trim();
    if (!clean) return;
    const dueAt = parseDateInputToEndOfDayMs(dueDateStr);
    await onAdd(clean, isImportant, effectiveUrgent, dueAt);
    setTitle('');
    setDueDateStr('');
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
            aria-label="添加待办"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="添加待办… 回车直接挂上"
            maxLength={140}
            required
            className="nb-input flex-1 min-w-0 px-3 py-2 text-sm"
          />
          <button type="submit" className="nb-btn nb-btn-primary px-3.5 py-2 text-xs shrink-0">
            添加待办
          </button>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              aria-pressed={isImportant}
              onClick={() => setIsImportant((v) => !v)}
              className={`nb-btn px-2 py-1 text-xs ${
                isImportant ? '!bg-[var(--color-acid-lime)] !text-black' : ''
              }`}
            >
              重要标记
            </button>
            <button
              type="button"
              aria-pressed={effectiveUrgent}
              title={hasDueDate ? '带截止日期的待办自动视为紧急' : '切换紧急标记'}
              onClick={() => {
                if (hasDueDate) return;
                setIsUrgent((v) => !v);
              }}
              className={`nb-btn px-2 py-1 text-xs ${
                effectiveUrgent ? '!bg-[var(--color-hot-pink)] !text-white' : ''
              }`}
            >
              {hasDueDate ? '紧急(截止)' : '紧急标记'}
            </button>
            <div className="inline-flex items-center gap-1">
              <input
                type="date"
                aria-label="截止日期"
                title="设置截止日期（自动标记为紧急）"
                value={dueDateStr}
                onChange={(e) => {
                  const next = e.target.value;
                  setDueDateStr(next);
                  if (next) setIsUrgent(true);
                }}
                className="nb-input px-1.5 py-1 text-xs font-bold"
              />
              {hasDueDate && (
                <button
                  type="button"
                  aria-label="清除截止日期"
                  onClick={() => setDueDateStr('')}
                  className="nb-btn px-1.5 py-1 text-xs"
                >
                  ✕
                </button>
              )}
            </div>
          </div>
          <span className="text-[11px] font-bold opacity-70">
            {getQuadrantMeta(isImportant, effectiveUrgent).label}
          </span>
        </div>
      </form>

      <ul className="list-none m-0 p-0 flex flex-col gap-3">
        {todos.length === 0 ? (
          <li className="border-2 border-dashed border-[var(--color-ink)] bg-[var(--color-slab)] p-4 text-xs font-bold">
            现在没有挂着的待办，只放眼下最要紧的 1~3 件就好。
          </li>
        ) : (
          todos.map((t) => {
            const cd = formatCountdown(t.next_remind_at, t.remind_interval_min, t.status, nowMs);
            const isDone = t.status === 'done';
            const qMeta = getQuadrantMeta(t.is_important, t.is_urgent);
            const dueBadge = !isDone ? formatDueDateBadge(t.due_at, nowMs) : null;
            return (
              <li
                key={t.id}
                className={`nb-card p-3 flex flex-col gap-2.5 ${
                  isDone
                    ? '!bg-[var(--color-slab)] !shadow-none opacity-65 hover:!transform-none'
                    : `${qMeta.cardCls} ${cd.urgent ? 'nb-todo-due' : ''}`
                }`}
              >
                <div
                  className={`flex items-start justify-between gap-2 ${!isDone ? 'cursor-pointer group' : ''}`}
                  role={!isDone ? 'button' : undefined}
                  tabIndex={!isDone ? 0 : undefined}
                  title={!isDone ? '点击编辑待办' : undefined}
                  onClick={() => {
                    if (!isDone) onEdit(t);
                  }}
                  onKeyDown={(e) => {
                    if (!isDone && (e.key === 'Enter' || e.key === ' ')) {
                      e.preventDefault();
                      onEdit(t);
                    }
                  }}
                >
                  <div className="flex items-start gap-1.5 flex-wrap min-w-0">
                    {!isDone && (
                      <span
                        className={`inline-block shrink-0 text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] ${qMeta.badgeCls}`}
                      >
                        {qMeta.label}
                      </span>
                    )}
                    {dueBadge && (
                      <span
                        className={`inline-block shrink-0 text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] ${
                          dueBadge.overdue
                            ? 'bg-[var(--color-hot-pink)] text-white'
                            : 'bg-[var(--color-tangerine)] text-black'
                        }`}
                      >
                        ⏰ {dueBadge.label}
                      </span>
                    )}
                    {(t.round ?? 1) > 1 && (
                      <span className="inline-block shrink-0 text-[11px] font-bold px-1.5 py-0.5 border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black">
                        第{t.round}步
                      </span>
                    )}
                    <span
                      className={`nb-heading text-[17px] leading-snug break-words ${
                        isDone ? 'line-through decoration-2' : 'group-hover:underline'
                      }`}
                    >
                      {t.title}
                    </span>
                  </div>
                </div>
                {!isDone && t.stage_note && (
                  <div className="text-xs font-bold px-2 py-1 border-l-[3px] border-[var(--color-ink)] bg-[var(--q-note-bg)] break-words">
                    ↪ 上一步：{t.stage_note}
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
                        title="指数退避已由系统自动开启：每次提醒后间隔翻倍（最高 7 天），不升级打扰"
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
                          title="本步已推进/交办，设置几小时后再提醒跟进"
                          className="nb-btn px-2 py-1 text-[11px]"
                        >
                          下一步
                        </button>
                      </>
                    )}
                  </div>
                </div>
              </li>
            );
          })
        )}
      </ul>
    </section>
  );
}
