import { useState } from 'react';
import { api } from '../api';

interface AuthModalProps {
  open: boolean;
  onUnlocked: () => Promise<void>;
}

export function AuthModal({ open, onUnlocked }: AuthModalProps) {
  const [token, setToken] = useState('');
  const [error, setError] = useState('');

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    try {
      await api.login(token);
      setToken('');
      await onUnlocked();
    } catch (err) {
      setError(err instanceof Error ? err.message : '解锁失败');
    }
  };

  return (
    <div
      className="fixed inset-0 bg-black/80 flex items-center justify-center p-3 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="authTitle"
    >
      <div className="nb-panel w-full max-w-[400px] p-5">
        <div className="pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
          <span className="nb-label mb-1.5">LOCKED</span>
          <h3 id="authTitle" className="nb-heading text-xl m-0">
            输入访问口令
          </h3>
        </div>
        <p className="text-xs p-2.5 border-2 border-[var(--color-ink)] bg-[var(--color-slab)] mb-3">
          当前服务开启了 <code>AUTH_TOKEN</code> 保护，输入一次即可保持登录。
        </p>
        <form onSubmit={handleSubmit} className="flex flex-col sm:flex-row gap-2">
          <input
            type="password"
            aria-label="访问口令"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="输入 AUTH_TOKEN"
            required
            className="nb-input flex-1 px-3 py-2 text-sm"
            autoFocus
          />
          <button type="submit" className="nb-btn nb-btn-primary px-4 py-2 text-xs">
            解锁
          </button>
        </form>
        {error && (
          <div className="mt-3 bg-[var(--color-hot-pink)] text-white border-2 border-[var(--color-ink)] px-2.5 py-1.5 text-xs font-bold">
            {error}
          </div>
        )}
      </div>
    </div>
  );
}
