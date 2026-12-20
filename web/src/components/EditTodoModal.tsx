import { useEffect, useState } from 'react';
import type { Todo } from '../types';

interface EditTodoModalProps {
  todo: Todo | null;
  onClose: () => void;
  onSave: (
    id: number,
    patch: {
      title: string;
      isImportant: boolean;
      isUrgent: boolean;
      dueAt?: number | null;
      clearDueAt?: boolean;
    }
  ) => Promise<void>;
  onDelete: (id: number) => Promise<void>;
}

function formatMsToDateInput(ms: number | null | undefined): string {
  if (!ms || ms <= 0) return '';
  const d = new Date(ms);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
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

function getQuadrantLabel(isImportant: boolean, isUrgent: boolean): string {
  if (isImportant && isUrgent) return '🔥 立刻干 (Q1)';
  if (isImportant && !isUrgent) return '🎯 稳步推 (Q2)';
  if (!isImportant && isUrgent) return '⚡ 速清 (Q3)';
  return '🧊 佛系 (Q4 · 自动退避)';
}

export function EditTodoModal({ todo, onClose, onSave, onDelete }: EditTodoModalProps) {
  const [title, setTitle] = useState('');
  const [isImportant, setIsImportant] = useState(false);
  const [isUrgent, setIsUrgent] = useState(true);
  const [dueDateStr, setDueDateStr] = useState('');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!todo) return;
    setTitle(todo.title);
    setIsImportant(Boolean(todo.is_important));
    setIsUrgent(todo.is_urgent !== false);
    setDueDateStr(formatMsToDateInput(todo.due_at));
    setSubmitting(false);
  }, [todo]);

  if (!todo) return null;

  const hasDueDate = dueDateStr.trim() !== '';
  const effectiveUrgent = hasDueDate ? true : isUrgent;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = title.trim();
    if (!clean || submitting) return;
    setSubmitting(true);
    try {
      const dueAt = parseDateInputToEndOfDayMs(dueDateStr);
      await onSave(todo.id, {
        title: clean,
        isImportant,
        isUrgent: effectiveUrgent,
        ...(dueAt ? { dueAt } : { clearDueAt: true }),
      });
      onClose();
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async () => {
    if (submitting) return;
    setSubmitting(true);
    try {
      await onDelete(todo.id);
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
      aria-labelledby="editTodoTitle"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form onSubmit={handleSubmit} className="nb-panel w-full max-w-[460px] p-5 flex flex-col gap-3.5">
        <div className="flex items-start justify-between gap-2 pb-2.5 border-b-[3px] border-[var(--color-ink)]">
          <div>
            <span className="nb-label mb-1">✎ 编辑待办</span>
            <h3 id="editTodoTitle" className="nb-heading text-lg m-0 break-words">
              {getQuadrantLabel(isImportant, effectiveUrgent)}
            </h3>
          </div>
          <button type="button" onClick={onClose} className="nb-btn px-2.5 py-1 text-xs shrink-0">
            ✕
          </button>
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="text-xs font-bold" htmlFor="editTodoTitleInput">
            待办标题
          </label>
          <input
            id="editTodoTitleInput"
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            maxLength={140}
            required
            className="nb-input px-3 py-2 text-sm"
            autoFocus
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-pressed={isImportant}
            onClick={() => setIsImportant((v) => !v)}
            className={`nb-btn px-2.5 py-1.5 text-xs ${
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
            className={`nb-btn px-2.5 py-1.5 text-xs ${
              effectiveUrgent ? '!bg-[var(--color-hot-pink)] !text-white' : ''
            }`}
          >
            {hasDueDate ? '紧急(截止)' : '紧急标记'}
          </button>
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="text-xs font-bold" htmlFor="editTodoDueInput">
            截止日期（可选，设置了会自动标为紧急）
          </label>
          <div className="flex items-center gap-2">
            <input
              id="editTodoDueInput"
              type="date"
              value={dueDateStr}
              onChange={(e) => {
                const next = e.target.value;
                setDueDateStr(next);
                if (next) setIsUrgent(true);
              }}
              className="nb-input flex-1 px-2.5 py-1.5 text-xs font-bold"
            />
            {hasDueDate && (
              <button
                type="button"
                aria-label="清除截止日期"
                onClick={() => setDueDateStr('')}
                className="nb-btn px-2.5 py-1.5 text-xs"
              >
                清除
              </button>
            )}
          </div>
        </div>

        <div className="flex items-center justify-between gap-2 pt-2 border-t-2 border-dashed border-[var(--color-ink)]">
          <button
            type="button"
            disabled={submitting}
            onClick={handleDelete}
            className="nb-btn px-3 py-2 text-xs hover:!bg-[var(--color-hot-pink)] hover:!text-white"
          >
            删除
          </button>
          <div className="flex items-center gap-2">
            <button type="button" onClick={onClose} className="nb-btn px-3 py-2 text-xs">
              取消
            </button>
            <button
              type="submit"
              disabled={submitting || !title.trim()}
              className="nb-btn nb-btn-primary px-4 py-2 text-xs"
            >
              {submitting ? '保存中…' : '保存修改'}
            </button>
          </div>
        </div>
      </form>
    </div>
  );
}
