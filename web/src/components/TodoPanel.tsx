import React, { useState } from 'react';
import type { Todo } from '../types';

interface TodoPanelProps {
  todos: Todo[];
  nowMs: number;
  includeDone: boolean;
  onToggleDone: () => void;
  onAdd: (title: string, intervalMin: number) => Promise<void>;
  onDone: (id: number) => Promise<void>;
  onReopen: (id: number) => Promise<void>;
  onSnooze: (id: number) => Promise<void>;
  onPoke: (id: number) => Promise<void>;
  onDelete: (id: number) => Promise<void>;
}

const INTERVAL_OPTIONS = [
  { label: '不提醒', value: 0 },
  { label: '15M', value: 15 },
  { label: '30M', value: 30 },
  { label: '60M', value: 60 },
];

function formatCountdown(nextRemindAt: number | null, intervalMin: number, status: string, nowMs: number) {
  if (status === 'done') return { text: '已完成', urgent: false };
  if (!nextRemindAt) return { text: '不定时提醒', urgent: false };
  const diffMs = nextRemindAt - nowMs;
  if (diffMs <= 0) return { text: '已到期，马上提醒', urgent: true };
  const mins = Math.ceil(diffMs / 60000);
  if (mins <= 1) return { text: '即将提醒 (<1M)', urgent: true };
  const suffix = intervalMin > 0 ? ` · 每${intervalMin}M` : '';
  return { text: `${mins}M 后提醒${suffix}`, urgent: mins <= 3 };
}

export function TodoPanel({
  todos,
  nowMs,
  includeDone,
  onToggleDone,
  onAdd,
  onDone,
  onReopen,
  onSnooze,
  onPoke,
  onDelete,
}: TodoPanelProps) {
  const [title, setTitle] = useState('');
  const [intervalMin, setIntervalMin] = useState<number>(15);
  const [customInput, setCustomInput] = useState('');

  const openCount = todos.filter((t) => t.status === 'open').length;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = title.trim();
    if (!clean) return;
    await onAdd(clean, intervalMin);
    setTitle('');
  };

  return (
    <section className="nb-panel p-4 md:p-5 min-[860px]:sticky min-[860px]:top-4 min-w-0" aria-labelledby="todoHeading">
      <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
        <span className="nb-label">01 / NOW</span>
        <button
          type="button"
          onClick={onToggleDone}
          aria-pressed={includeDone}
          className={`nb-btn px-2.5 py-1 text-xs ${includeDone ? 'nb-btn-ink' : ''}`}
        >
          {includeDone ? '隐藏已完成' : '显示已完成'}
        </button>
      </div>

      <div className="flex items-center gap-2.5 pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
        <h2 id="todoHeading" className="nb-heading text-2xl md:text-[28px] leading-none m-0">
          眼前的事
        </h2>
        <span className="inline-flex items-center justify-center min-w-[30px] px-2 py-0.5 bg-[var(--color-electric-cyan)] text-black border-2 border-[var(--color-ink)] text-xs font-bold">
          {openCount}
        </span>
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

        <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="提醒间隔">
          <span className="text-xs font-bold tracking-widest mr-1">REMIND:</span>
          {INTERVAL_OPTIONS.map((opt) => {
            const active = customInput === '' && intervalMin === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setIntervalMin(opt.value);
                  setCustomInput('');
                }}
                className={`nb-btn px-2.5 py-1 text-xs ${
                  active ? '!bg-[var(--color-ink)] !text-[var(--color-acid-lime)]' : ''
                }`}
              >
                {opt.label}
              </button>
            );
          })}
          <label className="inline-flex items-center gap-1 text-xs font-bold">
            <input
              type="number"
              min={0}
              max={1440}
              placeholder="自定义"
              value={customInput}
              onChange={(e) => {
                const raw = e.target.value;
                setCustomInput(raw);
                if (raw !== '') {
                  const n = Number(raw);
                  if (!Number.isNaN(n)) setIntervalMin(Math.max(0, Math.round(n)));
                }
              }}
              className="nb-input w-[70px] px-2 py-1 text-xs"
            />
            <span>分</span>
          </label>
        </div>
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
                  <span
                    className={`nb-heading text-[17px] leading-snug break-words ${
                      isDone ? 'line-through decoration-2' : ''
                    }`}
                  >
                    {t.title}
                  </span>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span
                    className={`inline-block text-xs font-bold tracking-wider px-1.5 py-0.5 border-2 border-[var(--color-ink)] ${
                      cd.urgent
                        ? 'bg-[var(--color-hot-pink)] text-white'
                        : 'bg-[var(--color-slab)] text-[var(--color-ink)]'
                    }`}
                  >
                    {cd.text}
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {isDone ? (
                      <button
                        type="button"
                        onClick={() => onReopen(t.id)}
                        className="nb-btn px-2 py-1 text-[11px]"
                      >
                        恢复
                      </button>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={() => onDone(t.id)}
                          className="nb-btn nb-btn-primary px-2 py-1 text-[11px]"
                        >
                          完成
                        </button>
                        <button
                          type="button"
                          onClick={() => onSnooze(t.id)}
                          className="nb-btn px-2 py-1 text-[11px]"
                        >
                          +15m
                        </button>
                        <button
                          type="button"
                          onClick={() => onPoke(t.id)}
                          className="nb-btn px-2 py-1 text-[11px]"
                        >
                          戳一下
                        </button>
                      </>
                    )}
                    <button
                      type="button"
                      onClick={() => onDelete(t.id)}
                      className="nb-btn px-2 py-1 text-[11px] hover:!bg-[var(--color-hot-pink)] hover:!text-white"
                    >
                      删
                    </button>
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
