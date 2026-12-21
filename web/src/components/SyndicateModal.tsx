import { useEffect, useState } from 'react';
import type { Memo, Syndication } from '../types';

interface SyndicateModalProps {
  memo: Memo | null;
  onClose: () => void;
  onSyndicate: (memoId: number, platforms: string[]) => Promise<Syndication[]>;
}

const PLATFORMS = [
  { id: 'x', name: 'X (Twitter)', desc: '短推文 / 想法直发' },
  { id: 'bilibili', name: '哔哩哔哩动态', desc: 'B站个人动态同步' },
  { id: 'netease', name: '网易云音乐动态', desc: '云村心情 / 碎片同步' },
];

export function SyndicateModal({ memo, onClose, onSyndicate }: SyndicateModalProps) {
  const [selected, setSelected] = useState<string[]>(['x', 'bilibili']);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [manualLinks, setManualLinks] = useState<Syndication[]>([]);

  useEffect(() => {
    if (!memo) return;
    setError('');
    setManualLinks([]);
  }, [memo]);

  if (!memo) return null;

  const toggle = (id: string) => {
    setSelected((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const handleRun = async () => {
    if (selected.length === 0) {
      setError('至少勾选一个平台');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      const results = await onSyndicate(memo.id, selected);
      const pendingManual = (results || []).filter(
        (r) => r.status === 'manual_intent' && Boolean(r.remote_url)
      );
      if (pendingManual.length > 0) {
        setManualLinks(pendingManual);
        return;
      }
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '分发失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 bg-black/75 flex items-center justify-center p-3 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="syndicateTitle"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="nb-panel w-full max-w-[500px] p-5">
        <div className="flex items-start justify-between gap-3 pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
          <div>
            <span className="nb-label mb-1.5">POSSE // SYNDICATE</span>
            <h3 id="syndicateTitle" className="nb-heading text-xl m-0">
              一键分发到社交平台
            </h3>
          </div>
          <button type="button" onClick={onClose} className="nb-btn px-2.5 py-1 text-xs">
            ✕
          </button>
        </div>

        <div className="border-2 border-[var(--color-ink)] bg-[var(--color-slab)] p-3 mb-4 text-xs whitespace-pre-wrap break-words max-h-32 overflow-y-auto">
          {memo.content}
        </div>

        <div className="flex flex-col gap-2.5 mb-4">
          {PLATFORMS.map((p) => {
            const checked = selected.includes(p.id);
            return (
              <label
                key={p.id}
                className={`flex items-center justify-between gap-3 p-3 border-2 border-[var(--color-ink)] cursor-pointer ${
                  checked ? 'bg-[var(--color-acid-lime)] text-black' : 'bg-[var(--color-paper)]'
                }`}
              >
                <div className="flex items-center gap-2.5">
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => toggle(p.id)}
                    className="w-4 h-4 accent-black"
                  />
                  <div>
                    <div className="font-bold text-sm">{p.name}</div>
                    <div className="text-xs opacity-80">{p.desc}</div>
                  </div>
                </div>
                <span className="text-[11px] font-bold uppercase">{p.id}</span>
              </label>
            );
          })}
        </div>

        <p className="text-xs mb-3 opacity-80">
          X 若触发风控 (226)，会自动生成官方预填链接，点一下即可手动点 Post。
        </p>

        {manualLinks.length > 0 && (
          <div className="border-2 border-[var(--color-ink)] bg-[var(--color-electric-cyan)] text-black p-3 mb-3 flex flex-col gap-2">
            {manualLinks.map((syn) => (
              <div key={syn.id} className="flex items-center justify-between gap-2 flex-wrap">
                <span className="text-xs font-bold">
                  {syn.error || '已生成官方预填链接'}
                </span>
                <a
                  href={syn.remote_url}
                  target="_blank"
                  rel="noreferrer"
                  className="nb-btn bg-[var(--color-acid-lime)] text-black px-3 py-1.5 text-xs no-underline"
                >
                  打开 {syn.platform.toUpperCase()} 发布 ↗
                </a>
              </div>
            ))}
          </div>
        )}

        {error && (
          <div className="bg-[var(--color-hot-pink)] text-white border-2 border-[var(--color-ink)] px-2.5 py-1.5 text-xs font-bold mb-3">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2.5">
          <button type="button" onClick={onClose} className="nb-btn px-4 py-2 text-xs">
            取消
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={handleRun}
            className="nb-btn nb-btn-primary px-4 py-2 text-xs"
          >
            {submitting ? '发送中…' : '确认分发 ↗'}
          </button>
        </div>
      </div>
    </div>
  );
}
