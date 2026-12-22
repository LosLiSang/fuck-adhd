import { useEffect, useRef, useState } from 'react';
import { api } from '../api';
import type { Memo } from '../types';
import {
  compressImageForUpload,
  composeMemoContent,
  formatBytes,
  splitMemoImages,
} from '../utils/image';
import { MemoMarkdown } from './MemoMarkdown';

interface EditMemoModalProps {
  memo: Memo | null;
  focusImageUrl?: string | null;
  onClose: () => void;
  onSave: (id: number, content: string) => Promise<void>;
  onDelete: (id: number) => Promise<void>;
  onOpenSyndicate: (memo: Memo) => void;
}

export function EditMemoModal({
  memo,
  focusImageUrl,
  onClose,
  onSave,
  onDelete,
  onOpenSyndicate,
}: EditMemoModalProps) {
  const [text, setText] = useState('');
  const [images, setImages] = useState<Array<{ alt: string; url: string }>>([]);
  const [previewMode, setPreviewMode] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [uploadNote, setUploadNote] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!memo) return;
    const parsed = splitMemoImages(memo.content);
    setText(parsed.text);
    setImages(parsed.images.map((i) => ({ alt: i.alt, url: i.url })));
    setPreviewMode(false);
    setUploading(false);
    setUploadNote('');
    setError('');
    setSubmitting(false);
    setConfirmDelete(false);
    setIsDragging(false);

    if (!focusImageUrl) {
      requestAnimationFrame(() => {
        textareaRef.current?.focus({ preventScroll: true });
      });
    }
  }, [memo, focusImageUrl]);

  if (!memo) return null;

  const combinedContent = composeMemoContent(text, images);

  const applyWrapOrLine = (kind: 'bold' | 'list' | 'quote' | 'code' | 'tag') => {
    const el = textareaRef.current;
    if (previewMode) setPreviewMode(false);
    const start = el?.selectionStart ?? text.length;
    const end = el?.selectionEnd ?? text.length;
    const selected = text.slice(start, end);
    const before = text.slice(0, start);
    const after = text.slice(end);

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

    const next = `${before}${insert}${after}`;
    setText(next);
    requestAnimationFrame(() => {
      if (!textareaRef.current) return;
      textareaRef.current.focus();
      const pos = before.length + insert.length;
      textareaRef.current.setSelectionRange(pos, pos);
    });
  };

  const handleUploadFiles = async (files: File[]) => {
    const imgs = files.filter((f) => f.type.startsWith('image/'));
    if (imgs.length === 0) return;
    setUploading(true);
    setError('');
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
      setImages((prev) => [...prev, ...uploaded]);
      if (savedTotal > 0) {
        setUploadNote(`已自动压缩省下 ${formatBytes(savedTotal)}`);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '图片上传失败');
    } finally {
      setUploading(false);
    }
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!combinedContent.trim() || submitting || uploading) return;
    setSubmitting(true);
    setError('');
    try {
      await onSave(memo.id, combinedContent);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async () => {
    if (!confirmDelete) {
      setConfirmDelete(true);
      return;
    }
    if (submitting) return;
    setSubmitting(true);
    setError('');
    try {
      await onDelete(memo.id);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 bg-black/75 flex items-center justify-center p-3 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="editMemoTitle"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form
        onSubmit={handleSubmit}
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
          if (files.length > 0) void handleUploadFiles(files);
        }}
        className={`nb-panel w-full max-w-[540px] max-h-[90vh] overflow-y-auto p-4 md:p-5 flex flex-col gap-3 ${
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
            if (files.length > 0) void handleUploadFiles(files);
          }}
        />

        <div className="flex items-start justify-between gap-2 pb-2.5 border-b-[3px] border-[var(--color-ink)]">
          <div>
            <span className="nb-label mb-1">✎ 编辑动态</span>
            <h3 id="editMemoTitle" className="nb-heading text-base m-0">
              修改文字、增删图片
            </h3>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              onClick={() => {
                const current = { ...memo, content: combinedContent || memo.content };
                onClose();
                onOpenSyndicate(current);
              }}
              className="nb-btn px-2.5 py-1 text-xs !bg-[var(--color-acid-lime)] !text-black"
            >
              分发 ↗
            </button>
            <button type="button" onClick={onClose} className="nb-btn px-2.5 py-1 text-xs">
              ✕
            </button>
          </div>
        </div>

        {/* Mobile-friendly compact formatting toolbar */}
        <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
          <button
            type="button"
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
            className="nb-btn px-2.5 py-1 text-xs shrink-0 !bg-[var(--color-electric-cyan)] !text-black"
          >
            {uploading ? '上传中…' : '+ 图片'}
          </button>
          <button type="button" onClick={() => applyWrapOrLine('bold')} className="nb-btn px-2 py-1 text-xs shrink-0 font-extrabold">
            B
          </button>
          <button type="button" onClick={() => applyWrapOrLine('list')} className="nb-btn px-2 py-1 text-xs shrink-0">
            清单
          </button>
          <button type="button" onClick={() => applyWrapOrLine('quote')} className="nb-btn px-2 py-1 text-xs shrink-0">
            引用
          </button>
          <button type="button" onClick={() => applyWrapOrLine('code')} className="nb-btn px-2 py-1 text-xs shrink-0 font-mono">
            {'</>'}
          </button>
          <button type="button" onClick={() => applyWrapOrLine('tag')} className="nb-btn px-2 py-1 text-xs shrink-0">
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
            {previewMode ? '继续编辑' : '预览'}
          </button>
        </div>

        {previewMode ? (
          <div className="min-h-[120px] p-3 border-2 border-[var(--color-ink)] bg-[var(--color-paper)]">
            {combinedContent ? (
              <MemoMarkdown content={combinedContent} />
            ) : (
              <div className="text-xs font-bold opacity-60">内容为空</div>
            )}
          </div>
        ) : (
          <textarea
            ref={textareaRef}
            aria-label="编辑动态文字"
            rows={5}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onPaste={(e) => {
              const items = Array.from(e.clipboardData?.items || []);
              const imgFiles = items
                .filter((it) => it.kind === 'file' && it.type.startsWith('image/'))
                .map((it) => it.getAsFile())
                .filter((f): f is File => Boolean(f));
              if (imgFiles.length > 0) {
                e.preventDefault();
                void handleUploadFiles(imgFiles);
              }
            }}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                void handleSubmit();
              }
            }}
            placeholder="写下你的动态… 可直接粘贴图片或点击上方「+ 图片」。"
            className="nb-input w-full p-3 text-sm min-h-[120px] resize-y"
          />
        )}

        {/* Visual image manager */}
        {images.length > 0 && (
          <div className="flex flex-col gap-2">
            <div className="text-[11px] font-bold opacity-80">
              已附图片（{images.length} 张 · 点「×」直接移除）
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
              {images.map((img, idx) => {
                const isFocused = Boolean(focusImageUrl && focusImageUrl === img.url);
                return (
                  <div
                    key={`${img.url}-${idx}`}
                    className={`relative border-2 p-1 bg-[var(--color-paper)] flex flex-col gap-1 ${
                      isFocused
                        ? 'border-[var(--color-hot-pink)] shadow-[3px_3px_0_0_var(--color-hot-pink)]'
                        : 'border-[var(--color-ink)]'
                    }`}
                  >
                    <img
                      src={img.url}
                      alt={img.alt}
                      className="w-full h-24 object-cover bg-[var(--color-slab)]"
                    />
                    <div className="flex items-center justify-between gap-1">
                      <a
                        href={img.url}
                        target="_blank"
                        rel="noreferrer"
                        className="text-[11px] font-bold underline px-1"
                      >
                        原图 ↗
                      </a>
                      <button
                        type="button"
                        onClick={() => setImages((prev) => prev.filter((_, i) => i !== idx))}
                        className="nb-btn px-1.5 py-0.5 text-[11px] !bg-[var(--color-hot-pink)] !text-white"
                      >
                        × 删除
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {uploadNote && (
          <div className="text-[11px] font-bold px-2 py-1 border-2 border-[var(--color-ink)] bg-[var(--color-slab)]">
            {uploadNote}
          </div>
        )}

        {error && (
          <div className="text-xs font-bold px-2 py-1 border-2 border-[var(--color-ink)] bg-[var(--color-hot-pink)] text-white">
            {error}
          </div>
        )}

        <div className="flex items-center justify-between gap-2 pt-2 border-t-2 border-dashed border-[var(--color-ink)]">
          <button
            type="button"
            disabled={submitting}
            onClick={handleDelete}
            className={`nb-btn px-3 py-2 text-xs ${
              confirmDelete
                ? '!bg-[var(--color-hot-pink)] !text-white'
                : 'hover:!bg-[var(--color-hot-pink)] hover:!text-white'
            }`}
          >
            {confirmDelete ? '确认删除？' : '删除动态'}
          </button>
          <div className="flex items-center gap-2">
            <button type="button" onClick={onClose} className="nb-btn px-3 py-2 text-xs">
              取消
            </button>
            <button
              type="submit"
              disabled={submitting || uploading || !combinedContent.trim()}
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
