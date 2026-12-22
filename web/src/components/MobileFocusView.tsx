import { useState } from 'react';
import type { Todo } from '../types';

interface MobileFocusViewProps {
  todos: Todo[];
  nowMs: number;
  onDone: (id: number) => Promise<void>;
  onNextRound: (todo: Todo) => void;
  onEdit: (todo: Todo) => void;
  onGoTodos: () => void;
  onGoMemos: () => void;
}

function formatFocusCountdown(nextRemindAt: number | null, nowMs: number) {
  if (!nextRemindAt) return { text: '常驻专注', urgent: false };
  const diff = nextRemindAt - nowMs;
  if (diff <= 0) return { text: '已到期 · 立刻动起来', urgent: true };
  const totalSec = Math.ceil(diff / 1000);
  const mins = Math.floor(totalSec / 60);
  if (mins < 60) {
    const secs = totalSec % 60;
    return {
      text: `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`,
      urgent: mins < 3,
    };
  }
  if (mins < 1440) {
    return { text: `${Math.floor(mins / 60)}H ${mins % 60}M`, urgent: false };
  }
  const d = Math.floor(mins / 1440);
  const h = Math.floor((mins % 1440) / 60);
  return { text: h > 0 ? `${d}D ${h}H` : `${d}D`, urgent: false };
}

export function MobileFocusView({
  todos,
  nowMs,
  onDone,
  onNextRound,
  onEdit,
  onGoTodos,
  onGoMemos,
}: MobileFocusViewProps) {
  const [cursor, setCursor] = useState(0);
  const openTodos = todos.filter((t) => t.status === 'open');

  if (openTodos.length === 0) {
    return (
      <section className="nb-panel p-5 flex flex-col gap-4 items-start">
        <span className="nb-label">单核专注</span>
        <h2 className="nb-heading text-2xl m-0">眼下任务已清空 🎉</h2>
        <p className="text-xs font-bold m-0 opacity-80">
          没有被未完成的事情追着跑。趁脑子清爽，去记一条灵感，或者只加最重要的一件事。
        </p>
        <div className="flex gap-2.5 w-full">
          <button type="button" onClick={onGoTodos} className="nb-btn nb-btn-primary flex-1 py-3 text-xs">
            去添加待办
          </button>
          <button type="button" onClick={onGoMemos} className="nb-btn flex-1 py-3 text-xs">
            发动态
          </button>
        </div>
      </section>
    );
  }

  const safeIdx = ((cursor % openTodos.length) + openTodos.length) % openTodos.length;
  const current = openTodos[safeIdx];
  const cd = formatFocusCountdown(current.next_remind_at, nowMs);
  const dueBadge =
    current.due_at && current.due_at > 0
      ? {
          label: `截止 ${new Date(current.due_at).getMonth() + 1}/${new Date(current.due_at).getDate()}`,
          overdue: current.due_at < nowMs,
        }
      : null;

  const imp = Boolean(current.is_important);
  const urg = current.is_urgent !== false;
  const focusBg =
    imp && urg
      ? 'nb-todo-q1'
      : imp && !urg
        ? 'nb-todo-q2'
        : !imp && urg
          ? 'nb-todo-q3'
          : 'nb-todo-q4';

  return (
    <section className={`nb-panel p-4 flex flex-col gap-4 ${focusBg}`}>
      <div className="flex items-center justify-between gap-2 pb-2.5 border-b-[3px] border-[var(--color-ink)]">
        <span className="nb-label">只看这一件</span>
        {openTodos.length > 1 && (
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => setCursor((c) => c - 1)}
              className="nb-btn px-3 py-1 text-xs"
              aria-label="上一件"
            >
              ←
            </button>
            <span className="text-xs font-bold px-1 tabular-nums">
              {safeIdx + 1}/{openTodos.length}
            </span>
            <button
              type="button"
              onClick={() => setCursor((c) => c + 1)}
              className="nb-btn px-3 py-1 text-xs"
              aria-label="下一件"
            >
              →
            </button>
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {(() => {
          const imp = Boolean(current.is_important);
          const urg = current.is_urgent !== false;
          const q =
            imp && urg
              ? { label: '🔥 立刻干', cls: 'bg-[var(--color-hot-pink)] text-white' }
              : imp && !urg
                ? { label: '🎯 稳步推', cls: 'bg-[var(--color-acid-lime)] text-black' }
                : !imp && urg
                  ? { label: '⚡ 速清', cls: 'bg-[var(--color-electric-cyan)] text-black' }
                  : { label: '🧊 佛系', cls: 'bg-[var(--color-slab)] text-[var(--color-ink)]' };
          return (
            <span className={`px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] ${q.cls}`}>
              {q.label}
            </span>
          );
        })()}
        {dueBadge && (
          <span
            className={`px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] ${
              dueBadge.overdue
                ? 'bg-[var(--color-hot-pink)] text-white'
                : 'bg-[var(--color-tangerine)] text-black'
            }`}
          >
            ⏰ {dueBadge.label}
          </span>
        )}
        {(current.round ?? 1) > 1 && (
          <span className="px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black">
            第 {current.round} 步
          </span>
        )}
        <span
          className={`px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] ${
            cd.urgent
              ? 'bg-[var(--color-hot-pink)] text-white'
              : 'bg-[var(--color-slab)] text-[var(--color-ink)]'
          }`}
        >
          {cd.text}
        </span>
        {(current.remind_count ?? 0) > 0 && (
          <span className="px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white">
            🔥 已忽略 {current.remind_count} 次
          </span>
        )}
      </div>

      <h2
        className="nb-heading text-2xl leading-snug break-words m-0 py-1 cursor-pointer hover:underline"
        role="button"
        tabIndex={0}
        title="点击编辑待办"
        onClick={() => onEdit(current)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onEdit(current);
          }
        }}
      >
        {current.title}
      </h2>

      {current.stage_note && (
        <div className="text-xs font-bold p-2.5 border-l-4 border-[var(--color-ink)] bg-[var(--q-note-bg)]">
          ↪ 上一步记录：{current.stage_note}
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5">
        <button
          type="button"
          onClick={async () => {
            await onDone(current.id);
          }}
          className="nb-btn nb-btn-primary py-3.5 text-base"
        >
          ✓ 完成
        </button>
        <button
          type="button"
          onClick={() => onNextRound(current)}
          className="nb-btn py-3.5 text-sm"
        >
          ⏭ 下一步
        </button>
      </div>
    </section>
  );
}
