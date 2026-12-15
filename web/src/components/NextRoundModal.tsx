import { useEffect, useState } from 'react';
import type { Todo } from '../types';

interface NextRoundModalProps {
  todo: Todo | null;
  onClose: () => void;
  onConfirm: (id: number, note: string, afterMinutes: number) => Promise<void>;
}

const WAIT_PRESETS = [
  { label: '1H 后', minutes: 60 },
  { label: '2H 后', minutes: 120 },
  { label: '6H 后', minutes: 360 },
  { label: '12H 后', minutes: 720 },
  { label: '1D 后', minutes: 1440 },
  { label: '3D 后', minutes: 4320 },
];

function fmtWaitLabel(mins: number): string {
  if (mins >= 1440 && mins % 1440 === 0) return `${mins / 1440} 天`;
  if (mins >= 60 && mins % 60 === 0) return `${mins / 60} 小时`;
  if (mins >= 60) return `${(mins / 60).toFixed(1)} 小时`;
  return `${mins} 分钟`;
}

export function NextRoundModal({ todo, onClose, onConfirm }: NextRoundModalProps) {
  const [note, setNote] = useState('');
  const [afterMinutes, setAfterMinutes] = useState(120);
  const [customHours, setCustomHours] = useState('');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!todo) return;
    setNote('');
    setAfterMinutes(120);
    setCustomHours('');
    setSubmitting(false);
  }, [todo]);

  if (!todo) return null;

  const curRound = todo.round && todo.round > 0 ? todo.round : 1;
  const nextRound = curRound + 1;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    try {
      await onConfirm(todo.id, note.trim(), afterMinutes);
      onClose();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 bg-black/75 flex items-center justify-center p-3 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="nextRoundTitle"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form onSubmit={handleSubmit} className="nb-panel w-full max-w-[460px] p-5 flex flex-col gap-3.5">
        <div className="flex items-start justify-between gap-2 pb-2.5 border-b-[3px] border-[var(--color-ink)]">
          <div>
            <span className="nb-label mb-1">
              第 {curRound} 回合 → 第 {nextRound} 回合
            </span>
            <h3 id="nextRoundTitle" className="nb-heading text-lg m-0 break-words">
              {todo.title}
            </h3>
          </div>
          <button type="button" onClick={onClose} className="nb-btn px-2.5 py-1 text-xs shrink-0">
            ✕
          </button>
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="text-xs font-bold" htmlFor="nrNoteInput">
            这回合推进到哪了？（可选，方便下回合一眼看懂）
          </label>
          <input
            id="nrNoteInput"
            type="text"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="例如：已找同事帮忙处理，等对方回复"
            maxLength={140}
            className="nb-input px-3 py-2 text-sm"
            autoFocus
          />
        </div>

        <div className="flex flex-col gap-2">
          <span className="text-xs font-bold">多少小时后再提醒你跟进下一回合？</span>
          <div className="flex flex-wrap gap-1.5">
            {WAIT_PRESETS.map((opt) => {
              const active = customHours === '' && afterMinutes === opt.minutes;
              return (
                <button
                  key={opt.minutes}
                  type="button"
                  onClick={() => {
                    setAfterMinutes(opt.minutes);
                    setCustomHours('');
                  }}
                  className={`nb-btn px-2.5 py-1.5 text-xs ${
                    active ? '!bg-[var(--color-ink)] !text-[var(--color-acid-lime)]' : ''
                  }`}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>
          <label className="flex items-center gap-2 text-xs font-bold mt-1">
            <span>自定义</span>
            <input
              type="number"
              min={0.1}
              step="any"
              placeholder="如 4 / 24"
              value={customHours}
              onChange={(e) => {
                const raw = e.target.value;
                setCustomHours(raw);
                const h = Number(raw);
                if (raw.trim() !== '' && !Number.isNaN(h) && h > 0) {
                  setAfterMinutes(Math.min(525600, Math.max(1, Math.round(h * 60))));
                }
              }}
              className="nb-input w-[92px] px-2 py-1.5 text-xs"
            />
            <span>小时后提醒（支持小数，如 0.5 = 30分）</span>
          </label>
        </div>

        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="nb-btn px-3 py-2 text-xs">
            取消
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="nb-btn nb-btn-primary px-4 py-2 text-xs"
          >
            {submitting ? '提交中…' : `⏭ 进入第 ${nextRound} 回合（${fmtWaitLabel(afterMinutes)}后提醒）`}
          </button>
        </div>
      </form>
    </div>
  );
}
