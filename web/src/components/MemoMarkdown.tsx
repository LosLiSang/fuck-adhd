import React from 'react';
import { splitMemoImages } from '../utils/image';

interface MemoMarkdownProps {
  content: string;
  onSelectTag?: (tag: string) => void;
  onImageClick?: (url: string) => void;
}

function isSafeMediaUrl(url: string): boolean {
  return /^(\/api\/uploads\/[a-zA-Z0-9._-]+|https?:\/\/[^\s)]+)$/i.test(url.trim());
}

function isSafeLinkUrl(url: string): boolean {
  return /^(\/[^\s)]*|https?:\/\/[^\s)]+)$/i.test(url.trim());
}

function renderInline(
  text: string,
  onSelectTag?: (tag: string) => void,
  keyPrefix = 'in',
  onImageClick?: (url: string) => void
): React.ReactNode[] {
  const tokenRe =
    /(!\[([^\]]*)\]\(([^)\s]+)\)|`([^`\n]+)`|\*\*([^*\n]+)\*\*|\*([^*\n]+)\*|\[([^\]]+)\]\(([^)\s]+)\)|#[\p{L}\p{N}_-]+)/gu;

  const out: React.ReactNode[] = [];
  let lastIdx = 0;
  let match: RegExpExecArray | null;
  let n = 0;

  while ((match = tokenRe.exec(text)) !== null) {
    if (match.index > lastIdx) {
      out.push(text.slice(lastIdx, match.index));
    }
    const full = match[0];
    const key = `${keyPrefix}-${n++}`;

    if (match[1] && match[3] !== undefined && full.startsWith('![')) {
      const alt = match[2] || '图片';
      const src = match[3];
      if (isSafeMediaUrl(src)) {
        if (onImageClick) {
          out.push(
            <button
              key={key}
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onImageClick(src);
              }}
              title="点击编辑或删除图片"
              className="block my-2 max-w-full p-0 border-0 bg-transparent cursor-pointer text-left"
            >
              <img
                src={src}
                alt={alt}
                loading="lazy"
                className="max-h-[320px] max-w-full object-contain border-2 border-[var(--color-ink)] bg-[var(--color-paper)] shadow-[3px_3px_0_0_var(--color-ink)] hover:opacity-90"
              />
            </button>
          );
        } else {
          out.push(
            <a
              key={key}
              href={src}
              target="_blank"
              rel="noreferrer"
              className="block my-2 max-w-full"
            >
              <img
                src={src}
                alt={alt}
                loading="lazy"
                className="max-h-[320px] max-w-full object-contain border-2 border-[var(--color-ink)] bg-[var(--color-paper)] shadow-[3px_3px_0_0_var(--color-ink)]"
              />
            </a>
          );
        }
      } else {
        out.push(full);
      }
    } else if (match[4] !== undefined) {
      out.push(
        <code
          key={key}
          className="px-1 py-0.5 mx-0.5 text-[12px] border border-[var(--color-ink)] bg-[var(--color-slab)] font-mono"
        >
          {match[4]}
        </code>
      );
    } else if (match[5] !== undefined) {
      out.push(
        <strong key={key} className="font-extrabold">
          {match[5]}
        </strong>
      );
    } else if (match[6] !== undefined) {
      out.push(
        <em key={key} className="italic">
          {match[6]}
        </em>
      );
    } else if (match[7] !== undefined && match[8] !== undefined) {
      const label = match[7];
      const href = match[8];
      if (isSafeLinkUrl(href)) {
        out.push(
          <a
            key={key}
            href={href}
            target="_blank"
            rel="noreferrer"
            onClick={(e) => e.stopPropagation()}
            className="underline decoration-2 underline-offset-2 font-bold hover:bg-[var(--color-acid-lime)] hover:text-black px-0.5"
          >
            {label}
          </a>
        );
      } else {
        out.push(full);
      }
    } else if (full.startsWith('#')) {
      out.push(
        <button
          key={key}
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onSelectTag?.(full);
          }}
          className="inline-block bg-[var(--color-electric-cyan)] text-black border-2 border-[var(--color-ink)] px-1.5 py-0 mx-0.5 text-xs font-bold cursor-pointer hover:bg-[var(--color-acid-lime)]"
        >
          {full}
        </button>
      );
    } else {
      out.push(full);
    }

    lastIdx = match.index + full.length;
  }

  if (lastIdx < text.length) {
    out.push(text.slice(lastIdx));
  }
  return out;
}

export function MemoMarkdown({ content, onSelectTag, onImageClick }: MemoMarkdownProps) {
  const { text: bodyText, images: allImages } = splitMemoImages(content);
  const safeImages = allImages.filter((img) => isSafeMediaUrl(img.url));
  const lines = bodyText.replace(/\r\n/g, '\n').split('\n');
  const blocks: React.ReactNode[] = [];
  let i = 0;
  let bIdx = 0;

  while (i < lines.length) {
    const line = lines[i];

    if (line.trim().startsWith('```')) {
      const lang = line.trim().slice(3).trim();
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      blocks.push(
        <pre
          key={`code-${bIdx++}`}
          data-lang={lang || undefined}
          className="my-2 p-2.5 overflow-x-auto text-xs font-mono border-2 border-[var(--color-ink)] bg-[var(--color-paper)]"
        >
          <code>{codeLines.join('\n')}</code>
        </pre>
      );
      continue;
    }

    if (line.trim() === '') {
      i++;
      continue;
    }

    const hMatch = /^(#{1,3})\s+(.*)$/.exec(line);
    if (hMatch) {
      const lvl = hMatch[1].length;
      const cls =
        lvl === 1
          ? 'nb-heading text-lg mt-2 mb-1'
          : lvl === 2
            ? 'nb-heading text-base mt-2 mb-1'
            : 'nb-heading text-sm mt-1.5 mb-0.5';
      blocks.push(
        <div key={`h-${bIdx++}`} className={cls}>
          {renderInline(hMatch[2], onSelectTag, `h-${bIdx}`, onImageClick)}
        </div>
      );
      i++;
      continue;
    }

    if (line.startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].startsWith('>')) {
        quoteLines.push(lines[i].replace(/^>\s?/, ''));
        i++;
      }
      blocks.push(
        <blockquote
          key={`q-${bIdx++}`}
          className="my-1.5 pl-2.5 py-1 border-l-4 border-[var(--color-ink)] bg-[var(--color-paper)] text-xs opacity-90"
        >
          {quoteLines.map((ql, qi) => (
            <div key={qi}>{renderInline(ql, onSelectTag, `q-${bIdx}-${qi}`, onImageClick)}</div>
          ))}
        </blockquote>
      );
      continue;
    }

    if (/^[-*]\s+/.test(line)) {
      const items: { checked: boolean | null; text: string }[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i])) {
        const body = lines[i].replace(/^[-*]\s+/, '');
        const taskMatch = /^\[( |x|X)\]\s+(.*)$/.exec(body);
        if (taskMatch) {
          items.push({ checked: taskMatch[1].toLowerCase() === 'x', text: taskMatch[2] });
        } else {
          items.push({ checked: null, text: body });
        }
        i++;
      }
      blocks.push(
        <ul key={`ul-${bIdx++}`} className="my-1.5 pl-4 list-disc space-y-1">
          {items.map((it, idx) => (
            <li
              key={idx}
              className={it.checked !== null ? 'list-none -ml-4 flex items-start gap-1.5' : ''}
            >
              {it.checked !== null && (
                <span className="inline-block px-1 text-[11px] font-mono font-bold border border-[var(--color-ink)] bg-[var(--color-paper)]">
                  {it.checked ? '✓' : ' '}
                </span>
              )}
              <span className={it.checked ? 'line-through opacity-70' : ''}>
                {renderInline(it.text, onSelectTag, `li-${bIdx}-${idx}`, onImageClick)}
              </span>
            </li>
          ))}
        </ul>
      );
      continue;
    }

    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].trim().startsWith('```') &&
      !/^(#{1,3})\s+/.test(lines[i]) &&
      !lines[i].startsWith('>') &&
      !/^[-*]\s+/.test(lines[i])
    ) {
      paraLines.push(lines[i]);
      i++;
    }
    blocks.push(
      <div key={`p-${bIdx++}`} className="whitespace-pre-wrap break-words">
        {paraLines.map((pl, pi) => (
          <React.Fragment key={pi}>
            {pi > 0 && '\n'}
            {renderInline(pl, onSelectTag, `p-${bIdx}-${pi}`, onImageClick)}
          </React.Fragment>
        ))}
      </div>
    );
  }

  const renderImageGrid = () => {
    const count = safeImages.length;
    if (count === 0) return null;

    if (count === 1) {
      const img = safeImages[0];
      const node = (
        <img
          src={img.url}
          alt={img.alt}
          loading="lazy"
          className="max-h-[280px] max-w-full object-contain border-2 border-[var(--color-ink)] bg-[var(--color-paper)] shadow-[3px_3px_0_0_var(--color-ink)] hover:opacity-90"
        />
      );
      return (
        <div className="pt-1">
          {onImageClick ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onImageClick(img.url);
              }}
              title="点击编辑或删除图片"
              className="block max-w-full p-0 border-0 bg-transparent cursor-pointer text-left"
            >
              {node}
            </button>
          ) : (
            <a href={img.url} target="_blank" rel="noreferrer" className="block max-w-full">
              {node}
            </a>
          )}
        </div>
      );
    }

    // 2 images -> 2 cols; 3 images -> 3 cols (single row); 4 images -> 2x2 grid; 5+ -> 3-col 9-grid
    const gridCls =
      count === 2
        ? 'grid-cols-2 max-w-[360px]'
        : count === 4
          ? 'grid-cols-2 max-w-[300px]'
          : 'grid-cols-3 max-w-[420px]';

    return (
      <div className={`grid gap-1.5 pt-1 ${gridCls}`}>
        {safeImages.map((img, idx) => {
          const thumb = (
            <img
              src={img.url}
              alt={img.alt}
              loading="lazy"
              className="w-full h-full object-cover block"
            />
          );
          const cellCls =
            'aspect-square w-full overflow-hidden border-2 border-[var(--color-ink)] bg-[var(--color-slab)] p-0 hover:opacity-90 transition-opacity';
          return onImageClick ? (
            <button
              key={`${img.url}-${idx}`}
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onImageClick(img.url);
              }}
              title="点击编辑或删除图片"
              className={`${cellCls} cursor-pointer block`}
            >
              {thumb}
            </button>
          ) : (
            <a
              key={`${img.url}-${idx}`}
              href={img.url}
              target="_blank"
              rel="noreferrer"
              className={`${cellCls} block`}
            >
              {thumb}
            </a>
          );
        })}
      </div>
    );
  };

  return (
    <div className="text-sm leading-relaxed space-y-1.5 break-words">
      {blocks}
      {renderImageGrid()}
    </div>
  );
}
