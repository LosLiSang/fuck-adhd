import React, { useEffect, useRef, useState } from 'react';
import { api } from '../api';
import type { Memo, Syndication } from '../types';
import { MemoMarkdown } from './MemoMarkdown';

interface MemoPanelProps {
  memos: Memo[];
  searchQuery: string;
  initialDraft?: string;
  onConsumeInitialDraft?: () => void;
  onSearchChange: (q: string) => void;
  onCreate: (content: string) => Promise<void>;
  onUpdate: (id: number, content: string) => Promise<void>;
  onDelete: (id: number) => Promise<void>;
  onOpenSyndicate: (memo: Memo) => void;
}

const PLATFORM_LABEL: Record<string, string> = {
  x: 'X',
  bilibili: 'B站',
  netease: '网易云',
};

function formatTimestamp(ms: number) {
  const d = new Date(ms);
  const now = new Date();
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  if (
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate()
  ) {
    return `今天 ${hh}:${mm}`;
  }
  const y = new Date(now);
  y.setDate(now.getDate() - 1);
  if (
    d.getFullYear() === y.getFullYear() &&
    d.getMonth() === y.getMonth() &&
    d.getDate() === y.getDate()
  ) {
    return `昨天 ${hh}:${mm}`;
  }
  return `${d.getMonth() + 1}/${d.getDate()} ${hh}:${mm}`;
}

function renderSyndicationBadge(syn: Syndication) {
  const name = PLATFORM_LABEL[syn.platform] || syn.platform.toUpperCase();
  const isManual = syn.status === 'manual_intent';
  const isOk = syn.status === 'published' || syn.status === 'mock_published' || isManual;
  const badgeText =
    syn.status === 'published'
      ? `${name} ✓`
      : syn.status === 'mock_published'
        ? `${name} 模拟✓`
        : isManual
          ? `${name} 去发布`
          : syn.status === 'not_configured'
            ? `${name} 未配置`
            : `${name} ✗`;
  const cls =
    syn.status === 'published'
      ? 'bg-[var(--color-acid-lime)] text-black'
      : syn.status === 'mock_published' || isManual
        ? 'bg-[var(--color-electric-cyan)] text-black'
        : syn.status === 'failed'
          ? 'bg-[var(--color-hot-pink)] text-white'
          : 'bg-[var(--color-slab)] text-[var(--color-ink)]';

  if (isOk && syn.remote_url && !syn.remote_url.includes('example.invalid')) {
    return (
      <a
        key={syn.id}
        href={syn.remote_url}
        target="_blank"
        rel="noreferrer"
        title={syn.error || syn.remote_url}
        className={`inline-block border-2 border-[var(--color-ink)] px-1.5 py-0.5 text-[11px] font-bold no-underline ${cls}`}
      >
        {badgeText} ↗
      </a>
    );
  }
  return (
    <span
      key={syn.id}
      title={syn.error || syn.remote_url || ''}
      className={`inline-block border-2 border-[var(--color-ink)] px-1.5 py-0.5 text-[11px] font-bold ${cls}`}
    >
      {badgeText}
    </span>
  );
}

export function MemoPanel({
  memos,
  searchQuery,
  initialDraft,
  onConsumeInitialDraft,
  onSearchChange,
  onCreate,
  onUpdate,
  onDelete,
  onOpenSyndicate,
}: MemoPanelProps) {
  const [draft, setDraft] = useState(() => localStorage.getItem('fn_memo_draft') || '');
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editText, setEditText] = useState('');
  const [expandedMemoId, setExpandedMemoId] = useState<number | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState('');
  const [previewMode, setPreviewMode] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    localStorage.setItem('fn_memo_draft', draft);
  }, [draft]);

  useEffect(() => {
    if (initialDraft && initialDraft.trim()) {
      setDraft((prev) => (prev.trim() ? `${prev.trim()}\n${initialDraft.trim()}` : initialDraft.trim()));
      onConsumeInitialDraft?.();
    }
  }, [initialDraft, onConsumeInitialDraft]);

  useEffect(() => {
    if (window.matchMedia('(pointer: fine)').matches) {
      composerRef.current?.focus({ preventScroll: true });
    }
  }, []);

  const autoResize = (el: HTMLTextAreaElement | null) => {
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(340, Math.max(92, el.scrollHeight))}px`;
  };

  const handleSaveNew = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = draft.trim();
    if (!clean || uploading) return;
    await onCreate(clean);
    setDraft('');
    setPreviewMode(false);
    setUploadError('');
    localStorage.removeItem('fn_memo_draft');
    if (composerRef.current) {
      composerRef.current.style.height = '92px';
    }
  };

  const insertSnippet = (snippet: string, isEdit = false) => {
    if (isEdit) {
      setEditText((prev) => (prev.trim() ? `${prev.replace(/\s+$/, '')}\n${snippet}` : snippet));
      return;
    }
    const el = composerRef.current;
    if (el && !previewMode) {
      const start = el.selectionStart ?? draft.length;
      const end = el.selectionEnd ?? draft.length;
      const before = draft.slice(0, start);
      const after = draft.slice(end);
      const needLeadingNl = before.length > 0 && !before.endsWith('\n') ? '\n' : '';
      const needTrailingNl = after.length > 0 && !after.startsWith('\n') ? '\n' : '';
      const next = `${before}${needLeadingNl}${snippet}${needTrailingNl}${after}`;
      setDraft(next);
      requestAnimationFrame(() => autoResize(composerRef.current));
    } else {
      setDraft((prev) => (prev.trim() ? `${prev.replace(/\s+$/, '')}\n${snippet}` : snippet));
    }
  };

  const uploadImageFiles = async (files: File[], isEdit = false) => {
    const imgs = files.filter((f) => f.type.startsWith('image/'));
    if (imgs.length === 0) return;
    setUploading(true);
    setUploadError('');
    try {
      for (const file of imgs) {
        const res = await api.uploadImage(file);
        insertSnippet(`![图片](${res.url})`, isEdit);
      }
    } catch (err) {
      setUploadError(err instanceof Error ? err.message : '图片上传失败');
    } finally {
      setUploading(false);
    }
  };

  return (
    <section className="nb-panel p-4 md:p-5 min-w-0" aria-labelledby="memoHeading">
      <div className="flex flex-wrap items-center justify-between gap-2 pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
        <div className="flex items-center gap-2.5">
          <h2 id="memoHeading" className="nb-heading text-2xl md:text-[28px] leading-none m-0">
            随手记
          </h2>
          <span className="inline-flex items-center justify-center min-w-[30px] px-2 py-0.5 bg-[var(--color-electric-cyan)] text-black border-2 border-[var(--color-ink)] text-xs font-bold">
            {memos.length}
          </span>
        </div>
        <div className="relative flex items-center w-full sm:w-auto">
          <input
            type="search"
            aria-label="搜索随手记"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="搜正文或 #标签…"
            className="nb-input w-full sm:w-[220px] px-2.5 py-1 pr-7 text-xs"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => onSearchChange('')}
              aria-label="清除筛选"
              className="absolute right-1.5 bg-[var(--color-ink)] text-[var(--color-on-ink)] w-4 h-4 text-[10px] font-bold border-0 cursor-pointer"
            >
              ✕
            </button>
          )}
        </div>
      </div>

      <form
        onSubmit={handleSaveNew}
        onDragOver={(e) => {
          if (Array.from(e.dataTransfer.types).includes('Files')) {
            e.preventDefault();
            setIsDragging(true);
          }
        }}
        onDragLeave={() => setIsDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setIsDragging(false);
          const files = Array.from(e.dataTransfer.files || []);
          if (files.length > 0) void uploadImageFiles(files);
        }}
        className={`flex flex-col gap-2.5 mb-5 p-3.5 bg-[var(--color-slab)] border-2 border-[var(--color-ink)] ${
          isDragging ? 'outline-3 outline-dashed outline-[var(--color-hot-pink)]' : ''
        }`}
      >
        <input
          ref={fileInputRef}
          type="file"
          accept="image/png,image/jpeg,image/webp,image/gif"
          multiple
          className="hidden"
          onChange={(e) => {
            const files = Array.from(e.target.files || []);
            e.target.value = '';
            if (files.length > 0) void uploadImageFiles(files);
          }}
        />
        {previewMode ? (
          <div className="min-h-[92px] p-3 border-2 border-[var(--color-ink)] bg-[var(--color-paper)]">
            {draft.trim() ? (
              <MemoMarkdown content={draft} onSelectTag={onSearchChange} />
            ) : (
              <div className="text-xs font-bold opacity-60">
                还没有内容，切回「继续写」打字或 Ctrl+V 粘贴截图。
              </div>
            )}
          </div>
        ) : (
          <textarea
            ref={composerRef}
            aria-label="随手记内容"
            rows={3}
            value={draft}
            onChange={(e) => {
              setDraft(e.target.value);
              autoResize(e.target);
            }}
            onPaste={(e) => {
              const items = Array.from(e.clipboardData?.items || []);
              const imgFiles = items
                .filter((it) => it.kind === 'file' && it.type.startsWith('image/'))
                .map((it) => it.getAsFile())
                .filter((f): f is File => Boolean(f));
              if (imgFiles.length > 0) {
                e.preventDefault();
                void uploadImageFiles(imgFiles);
              }
            }}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                handleSaveNew(e);
              }
            }}
            placeholder="想到什么写什么，支持 Markdown、#标签，可直接 Ctrl+V 贴图，Ctrl+Enter 秒存。"
            className="nb-input w-full p-3 text-sm resize-none min-h-[92px] overflow-hidden"
          />
        )}
        {uploadError && (
          <div className="text-xs font-bold px-2 py-1 border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white">
            {uploadError}
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              disabled={uploading}
              onClick={() => fileInputRef.current?.click()}
              className="nb-btn px-2.5 py-1.5 text-xs"
            >
              {uploading ? '上传中…' : '🖼 插图'}
            </button>
            <button
              type="button"
              aria-pressed={previewMode}
              onClick={() => setPreviewMode((v) => !v)}
              className={`nb-btn px-2.5 py-1.5 text-xs ${
                previewMode ? '!bg-[var(--color-electric-cyan)] !text-black' : ''
              }`}
            >
              {previewMode ? '继续写' : '预览'}
            </button>
          </div>
          <button
            type="submit"
            disabled={uploading}
            className="nb-btn nb-btn-ink px-4 py-2 text-xs"
          >
            存下这条 ↗
          </button>
        </div>
      </form>

      <div className="flex flex-col gap-3.5">
        {memos.length === 0 ? (
          <div className="border-2 border-dashed border-[var(--color-ink)] bg-[var(--color-slab)] p-4 text-xs font-bold">
            {searchQuery ? '没有匹配的随手记。' : '写下第一句碎碎念，Ctrl+Enter 直接落库。'}
          </div>
        ) : (
          memos.map((m) => (
            <article key={m.id} className="nb-card nb-memo-card p-3.5">
              <div className="flex flex-wrap items-center justify-between gap-2 pb-2 mb-2.5 border-b-2 border-[var(--color-ink)]">
                <span className="bg-[var(--color-ink)] text-[var(--color-on-ink)] px-2 py-0.5 text-[11px] font-bold tracking-wider">
                  {formatTimestamp(m.created_at)}
                </span>
                <button
                  type="button"
                  aria-expanded={expandedMemoId === m.id}
                  onClick={() => setExpandedMemoId((prev) => (prev === m.id ? null : m.id))}
                  className={`nb-btn px-2 py-1 text-[11px] ${
                    expandedMemoId === m.id ? 'nb-btn-ink' : ''
                  }`}
                >
                  ⋯
                </button>
              </div>
              {expandedMemoId === m.id && (
                <div className="flex flex-wrap gap-1.5 mb-2.5 pb-2 border-b-2 border-dashed border-[var(--color-ink)]">
                  <button
                    type="button"
                    onClick={() => {
                      setExpandedMemoId(null);
                      onOpenSyndicate(m);
                    }}
                    className="nb-btn px-2 py-1 text-[11px] !bg-[var(--color-acid-lime)] !text-black hover:!bg-[var(--color-electric-cyan)]"
                  >
                    分发 ↗
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setExpandedMemoId(null);
                      setEditingId(m.id);
                      setEditText(m.content);
                    }}
                    className="nb-btn px-2 py-1 text-[11px]"
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setExpandedMemoId(null);
                      onDelete(m.id);
                    }}
                    className="nb-btn px-2 py-1 text-[11px] hover:!bg-[var(--color-hot-pink)] hover:!text-white"
                  >
                    删除
                  </button>
                </div>
              )}

              {editingId === m.id ? (
                <div className="flex flex-col gap-2">
                  <textarea
                    aria-label="编辑随手记"
                    value={editText}
                    onChange={(e) => setEditText(e.target.value)}
                    onPaste={(e) => {
                      const items = Array.from(e.clipboardData?.items || []);
                      const imgFiles = items
                        .filter((it) => it.kind === 'file' && it.type.startsWith('image/'))
                        .map((it) => it.getAsFile())
                        .filter((f): f is File => Boolean(f));
                      if (imgFiles.length > 0) {
                        e.preventDefault();
                        void uploadImageFiles(imgFiles, true);
                      }
                    }}
                    onKeyDown={async (e) => {
                      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                        e.preventDefault();
                        if (editText.trim()) {
                          await onUpdate(m.id, editText.trim());
                          setEditingId(null);
                        }
                      }
                    }}
                    className="nb-input w-full p-2.5 text-sm min-h-[82px]"
                    autoFocus
                  />
                  <div className="flex justify-end gap-2">
                    <button
                      type="button"
                      onClick={() => setEditingId(null)}
                      className="nb-btn px-3 py-1 text-xs"
                    >
                      取消
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        if (!editText.trim()) return;
                        await onUpdate(m.id, editText.trim());
                        setEditingId(null);
                      }}
                      className="nb-btn nb-btn-primary px-3 py-1 text-xs"
                    >
                      保存
                    </button>
                  </div>
                </div>
              ) : (
                <MemoMarkdown content={m.content} onSelectTag={onSearchChange} />
              )}

              {m.syndications && m.syndications.length > 0 && (
                <div className="flex flex-wrap gap-1.5 mt-3 pt-2.5 border-t-2 border-[var(--color-ink)]">
                  {m.syndications.map(renderSyndicationBadge)}
                </div>
              )}
            </article>
          ))
        )}
      </div>
    </section>
  );
}
