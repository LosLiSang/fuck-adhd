import React, { useEffect, useRef, useState } from 'react';
import { api } from '../api';
import type { Memo, Syndication } from '../types';
import {
  compressImageForUpload,
  composeMemoContent,
  formatBytes,
  splitMemoImages,
} from '../utils/image';
import { MemoMarkdown } from './MemoMarkdown';

interface MemoPanelProps {
  memos: Memo[];
  searchQuery: string;
  initialDraft?: string;
  onConsumeInitialDraft?: () => void;
  onSearchChange: (q: string) => void;
  onCreate: (content: string) => Promise<void>;
  onEdit: (memo: Memo, focusImageUrl?: string | null) => void;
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
        onClick={(e) => e.stopPropagation()}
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
  onEdit,
  onOpenSyndicate,
}: MemoPanelProps) {
  const [initialState] = useState(() =>
    splitMemoImages(localStorage.getItem('fn_memo_draft') || '')
  );
  const [draftText, setDraftText] = useState(initialState.text);
  const [draftImages, setDraftImages] = useState<Array<{ alt: string; url: string }>>(
    initialState.images.map((img) => ({ alt: img.alt, url: img.url }))
  );
  const [uploading, setUploading] = useState(false);
  const [uploadNote, setUploadNote] = useState('');
  const [uploadError, setUploadError] = useState('');
  const [previewMode, setPreviewMode] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const combinedDraft = composeMemoContent(draftText, draftImages);

  useEffect(() => {
    if (combinedDraft) {
      localStorage.setItem('fn_memo_draft', combinedDraft);
    } else {
      localStorage.removeItem('fn_memo_draft');
    }
  }, [combinedDraft]);

  useEffect(() => {
    if (initialDraft && initialDraft.trim()) {
      const parsed = splitMemoImages(initialDraft.trim());
      if (parsed.text) {
        setDraftText((prev) => (prev.trim() ? `${prev.trim()}\n${parsed.text}` : parsed.text));
      }
      if (parsed.images.length > 0) {
        setDraftImages((prev) => [
          ...prev,
          ...parsed.images.map((img) => ({ alt: img.alt, url: img.url })),
        ]);
      }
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
    if (!combinedDraft.trim() || uploading) return;
    await onCreate(combinedDraft);
    setDraftText('');
    setDraftImages([]);
    setPreviewMode(false);
    setUploadNote('');
    setUploadError('');
    localStorage.removeItem('fn_memo_draft');
    if (composerRef.current) {
      composerRef.current.style.height = '92px';
    }
  };

  const applyFormat = (kind: 'bold' | 'list' | 'quote' | 'code' | 'tag') => {
    const el = composerRef.current;
    if (previewMode) setPreviewMode(false);
    const start = el?.selectionStart ?? draftText.length;
    const end = el?.selectionEnd ?? draftText.length;
    const selected = draftText.slice(start, end);
    const before = draftText.slice(0, start);
    const after = draftText.slice(end);

    let insert = '';
    if (kind === 'bold') insert = `**${selected || '加粗文字'}**`;
    else if (kind === 'code') insert = selected.includes('\n') ? `\`\`\`\n${selected}\n\`\`\`` : `\`${selected || '代码'}\``;
    else if (kind === 'list') {
      const nl = before && !before.endsWith('\n') ? '\n' : '';
      insert = `${nl}- ${selected || '条目'}`;
    } else if (kind === 'quote') {
      const nl = before && !before.endsWith('\n') ? '\n' : '';
      insert = `${nl}> ${selected || '引用'}`;
    } else if (kind === 'tag') {
      const sp = before && !/\s$/.test(before) ? ' ' : '';
      insert = `${sp}#${selected || '标签'} `;
    }

    setDraftText(`${before}${insert}${after}`);
    requestAnimationFrame(() => {
      if (!composerRef.current) return;
      composerRef.current.focus();
      const pos = before.length + insert.length;
      composerRef.current.setSelectionRange(pos, pos);
      autoResize(composerRef.current);
    });
  };

  const uploadImageFiles = async (files: File[]) => {
    const imgs = files.filter((f) => f.type.startsWith('image/'));
    if (imgs.length === 0) return;
    setUploading(true);
    setUploadError('');
    setUploadNote('');
    try {
      let savedTotal = 0;
      const uploaded: Array<{ alt: string; url: string }> = [];
      for (const rawFile of imgs) {
        const compressed = await compressImageForUpload(rawFile);
        if (compressed.size < rawFile.size) {
          savedTotal += rawFile.size - compressed.size;
        }
        const res = await api.uploadImage(compressed);
        uploaded.push({ alt: '图片', url: res.url });
      }
      setDraftImages((prev) => [...prev, ...uploaded]);
      if (savedTotal > 0) {
        setUploadNote(`已自动压缩省下 ${formatBytes(savedTotal)}`);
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
            动态
          </h2>
          <span className="inline-flex items-center justify-center min-w-[30px] px-2 py-0.5 bg-[var(--color-electric-cyan)] text-black border-2 border-[var(--color-ink)] text-xs font-bold">
            {memos.length}
          </span>
        </div>
        <div className="relative flex items-center w-full sm:w-auto">
          <input
            type="search"
            aria-label="搜索动态"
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

        {/* Compact mobile-friendly formatting toolbar */}
        <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
          <button
            type="button"
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
            className="nb-btn px-2.5 py-1 text-xs shrink-0 !bg-[var(--color-electric-cyan)] !text-black"
          >
            {uploading ? '上传中…' : '🖼 图片'}
          </button>
          <button type="button" onClick={() => applyFormat('bold')} className="nb-btn px-2 py-1 text-xs shrink-0 font-extrabold">
            B
          </button>
          <button type="button" onClick={() => applyFormat('list')} className="nb-btn px-2 py-1 text-xs shrink-0">
            清单
          </button>
          <button type="button" onClick={() => applyFormat('quote')} className="nb-btn px-2 py-1 text-xs shrink-0">
            引用
          </button>
          <button type="button" onClick={() => applyFormat('code')} className="nb-btn px-2 py-1 text-xs shrink-0 font-mono">
            {'</>'}
          </button>
          <button type="button" onClick={() => applyFormat('tag')} className="nb-btn px-2 py-1 text-xs shrink-0">
            #标签
          </button>
          <button
            type="button"
            aria-pressed={previewMode}
            onClick={() => setPreviewMode((v) => !v)}
            className={`nb-btn px-2.5 py-1 text-xs shrink-0 ml-auto ${
              previewMode ? '!bg-[var(--color-ink)] !text-[var(--color-on-ink)]' : ''
            }`}
          >
            {previewMode ? '继续写' : '预览'}
          </button>
        </div>

        {previewMode ? (
          <div className="min-h-[92px] p-3 border-2 border-[var(--color-ink)] bg-[var(--color-paper)]">
            {combinedDraft ? (
              <MemoMarkdown content={combinedDraft} onSelectTag={onSearchChange} />
            ) : (
              <div className="text-xs font-bold opacity-60">
                还没有内容，切回「继续写」打字、选图或 Ctrl+V 粘贴截图。
              </div>
            )}
          </div>
        ) : (
          <textarea
            ref={composerRef}
            aria-label="动态内容"
            rows={3}
            value={draftText}
            onChange={(e) => {
              setDraftText(e.target.value);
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
            placeholder="发一条动态，支持 Markdown、#标签、手机选图自动压缩，Ctrl+V 直接贴图。"
            className="nb-input w-full p-3 text-sm resize-none min-h-[92px] overflow-hidden"
          />
        )}

        {!previewMode && draftImages.length > 0 && (
          <div className="flex flex-wrap gap-2">
            {draftImages.map((img, idx) => (
              <div
                key={`${img.url}-${idx}`}
                className="relative w-20 h-20 border-2 border-[var(--color-ink)] bg-[var(--color-paper)] p-0.5"
              >
                <img src={img.url} alt={img.alt} className="w-full h-full object-cover" />
                <button
                  type="button"
                  aria-label="删除这张图片"
                  onClick={() => setDraftImages((prev) => prev.filter((_, i) => i !== idx))}
                  className="absolute -top-2 -right-2 w-5 h-5 border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white text-[11px] font-bold leading-none flex items-center justify-center cursor-pointer"
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        )}

        {uploadNote && (
          <div className="text-[11px] font-bold px-2 py-1 border-2 border-[var(--color-ink)] bg-[var(--color-paper)]">
            {uploadNote}
          </div>
        )}

        {uploadError && (
          <div className="text-xs font-bold px-2 py-1 border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white">
            {uploadError}
          </div>
        )}

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={uploading || !combinedDraft.trim()}
            className="nb-btn nb-btn-ink px-4 py-2 text-xs"
          >
            发动态 ↗
          </button>
        </div>
      </form>

      <div className="flex flex-col gap-3.5">
        {memos.length === 0 ? (
          <div className="border-2 border-dashed border-[var(--color-ink)] bg-[var(--color-slab)] p-4 text-xs font-bold">
            {searchQuery ? '没有匹配的动态。' : '发第一条动态，点击正文或图片即可编辑/删除。'}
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
                  onClick={() => onOpenSyndicate(m)}
                  className="nb-btn px-2 py-1 text-[11px] !bg-[var(--color-acid-lime)] !text-black hover:!bg-[var(--color-electric-cyan)]"
                >
                  分发 ↗
                </button>
              </div>

              <div
                role="button"
                tabIndex={0}
                title="点击编辑文字或图片"
                onClick={() => onEdit(m, null)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    onEdit(m, null);
                  }
                }}
                className="cursor-pointer hover:bg-[var(--color-slab)]/50 transition-colors -mx-1 px-1 py-0.5"
              >
                <MemoMarkdown
                  content={m.content}
                  onSelectTag={onSearchChange}
                  onImageClick={(url) => onEdit(m, url)}
                />
              </div>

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
