import { useState } from 'react';
import type { Todo } from '../types';

interface MobileFocusViewProps {
  todos: Todo[];
  nowMs: number;
  sprint: { todoId: number; title: string; remainingSec: number } | null;
  onStartSprint: (todo: Todo) => void;
  onStopSprint: () => void;
  onDone: (id: number) => Promise<void>;
  onNextRound: (todo: Todo) => void;
  onSnooze: (id: number) => Promise<void>;
  onBomb: (id: number) => Promise<void>;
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
  sprint,
  onStartSprint,
  onStopSprint,
  onDone,
  onNextRound,
  onSnooze,
  onBomb,
  onGoTodos,
  onGoMemos,
}: MobileFocusViewProps) {
  const [cursor, setCursor] = useState(0);
  const [showMore, setShowMore] = useState(false);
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
            去加一件事
          </button>
          <button type="button" onClick={onGoMemos} className="nb-btn flex-1 py-3 text-xs">
            写随手记
          </button>
        </div>
      </section>
    );
  }

  const safeIdx = ((cursor % openTodos.length) + openTodos.length) % openTodos.length;
  const current = openTodos[safeIdx];
  const cd = formatFocusCountdown(current.next_remind_at, nowMs);
  const isSprintingThis = sprint?.todoId === current.id;
  const remainSec = isSprintingThis ? sprint.remainingSec : 60;
  const pct = isSprintingThis ? Math.round(((60 - remainSec) / 60) * 100) : 0;

  return (
    <section className="nb-panel p-4 flex flex-col gap-4">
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
        {(current.round ?? 1) > 1 && (
          <span className="px-2 py-1 text-xs font-bold border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black">
            第 {current.round} 回合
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

      <h2 className="nb-heading text-2xl leading-snug break-words m-0 py-1">
        {current.title}
      </h2>

      {current.stage_note && (
        <div className="text-xs font-bold p-2.5 border-l-4 border-[var(--color-ink)] bg-[var(--color-slab)]">
          ↪ 上回合记录：{current.stage_note}
        </div>
      )}

      {isSprintingThis && (
        <div className="border-[3px] border-[var(--color-ink)] bg-[var(--color-acid-lime)] text-black p-4 flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <span className="font-bold text-xs uppercase tracking-wider">🚀 屏幕常亮冲刺中</span>
            <span className="nb-heading text-3xl tabular-nums">
              00:{String(remainSec).padStart(2, '0')}
            </span>
          </div>
          <div className="w-full h-3 bg-white border-2 border-black overflow-hidden">
            <div className="h-full bg-black transition-all duration-300" style={{ width: `${pct}%` }} />
          </div>
          <button
            type="button"
            onClick={onStopSprint}
            className="nb-btn w-full py-2.5 text-xs"
          >
            暂停冲刺
          </button>
        </div>
      )}

      <button
        type="button"
        onClick={async () => {
          if (isSprintingThis) onStopSprint();
          await onDone(current.id);
        }}
        className="nb-btn nb-btn-primary w-full py-3.5 text-base"
      >
        ✓ 搞定了
      </button>

      <div className={`grid gap-2.5 ${isSprintingThis ? 'grid-cols-1' : 'grid-cols-2'}`}>
        <button
          type="button"
          onClick={() => onNextRound(current)}
          className="nb-btn py-3 text-xs"
        >
          ⏭ 下回合跟进
        </button>
        {!isSprintingThis && (
          <button
            type="button"
            onClick={() => onStartSprint(current)}
            className="nb-btn !bg-[var(--color-electric-cyan)] !text-black py-3 text-xs"
          >
            🚀 先干 60 秒
          </button>
        )}
      </div>

      <button
        type="button"
        aria-expanded={showMore}
        onClick={() => setShowMore((v) => !v)}
        className="nb-btn w-full py-2 text-xs"
      >
        {showMore ? '收起更多 ▴' : '更多操作（延后 / 轰炸）▾'}
      </button>

      {showMore && (
        <div className="grid grid-cols-2 gap-2.5">
          <button
            type="button"
            onClick={() => {
              setShowMore(false);
              onSnooze(current.id);
            }}
            className="nb-btn py-3 text-xs"
          >
            +15m 延后
          </button>
          <button
            type="button"
            onClick={() => {
              setShowMore(false);
              onBomb(current.id);
            }}
            className="nb-btn py-3 text-xs !bg-[var(--color-tangerine)] !text-black"
          >
            🔥 立即轰炸我
          </button>
        </div>
      )}
    </section>
  );
}
