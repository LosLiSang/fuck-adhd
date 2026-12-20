import type { Memo, Syndication, Todo } from './types';

export class UnauthorizedError extends Error {
  constructor() {
    super('Unauthorized');
  }
}

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const res = await fetch(url, {
    headers: {
      'Content-Type': 'application/json',
      ...(options.headers || {}),
    },
    ...options,
  });
  if (res.status === 401) {
    throw new UnauthorizedError();
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `请求失败 (${res.status})`);
  }
  return data as T;
}

export const api = {
  health: () =>
    request<{
      ok: boolean;
      authRequired: boolean;
      authorized: boolean;
      schedulerEnabled: boolean;
      sseClients: number;
    }>('/api/health'),

  login: (token: string) =>
    request<{ ok: boolean }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ token }),
    }),

  listTodos: (includeDone: boolean) =>
    request<{ todos: Todo[] }>(`/api/todos${includeDone ? '?includeDone=1' : ''}`),

  createTodo: (
    title: string,
    opts?: {
      isImportant?: boolean;
      isUrgent?: boolean;
      dueAt?: number | null;
    }
  ) => {
    const isImportant = opts?.isImportant ?? false;
    const isUrgent = opts?.dueAt ? true : (opts?.isUrgent ?? true);
    const payload: Record<string, unknown> = { title, isImportant, isUrgent };
    if (opts?.dueAt && opts.dueAt > 0) {
      payload.dueAt = opts.dueAt;
    }
    return request<{ todo: Todo }>('/api/todos', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  updateTodo: (
    id: number,
    patch: {
      title?: string;
      remindIntervalMin?: number;
      backoffEnabled?: boolean;
      isImportant?: boolean;
      isUrgent?: boolean;
      dueAt?: number | null;
      clearDueAt?: boolean;
    }
  ) =>
    request<{ todo: Todo }>(`/api/todos/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),

  completeTodo: (id: number) =>
    request<{ todo: Todo }>(`/api/todos/${id}/done`, { method: 'POST' }),

  reopenTodo: (id: number) =>
    request<{ todo: Todo }>(`/api/todos/${id}/reopen`, { method: 'POST' }),

  snoozeTodo: (id: number, minutes = 15) =>
    request<{ todo: Todo }>(`/api/todos/${id}/snooze`, {
      method: 'POST',
      body: JSON.stringify({ minutes }),
    }),

  nextRoundTodo: (id: number, note: string, afterMinutes: number) =>
    request<{ todo: Todo }>(`/api/todos/${id}/next-round`, {
      method: 'POST',
      body: JSON.stringify({ note, afterMinutes }),
    }),

  remindNow: (id: number, forceBomb = false) =>
    request<{ ok: boolean }>(`/api/todos/${id}/remind-now`, {
      method: 'POST',
      body: JSON.stringify({ forceBomb }),
    }),

  deleteTodo: (id: number) =>
    request<{ ok: boolean }>(`/api/todos/${id}`, { method: 'DELETE' }),

  listMemos: (q: string) =>
    request<{ memos: Memo[] }>(`/api/memos${q ? `?q=${encodeURIComponent(q)}` : ''}`),

  createMemo: (content: string) =>
    request<{ memo: Memo }>('/api/memos', {
      method: 'POST',
      body: JSON.stringify({ content }),
    }),

  updateMemo: (id: number, content: string) =>
    request<{ memo: Memo }>(`/api/memos/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ content }),
    }),

  deleteMemo: (id: number) =>
    request<{ ok: boolean }>(`/api/memos/${id}`, { method: 'DELETE' }),

  syndicateMemo: (id: number, platforms: string[]) =>
    request<{ ok: boolean; syndications: Syndication[]; memo: Memo }>(
      `/api/memos/${id}/syndicate`,
      {
        method: 'POST',
        body: JSON.stringify({ platforms }),
      }
    ),

  uploadImage: async (
    file: File
  ): Promise<{ url: string; filename: string; contentType: string; size: number }> => {
    const fd = new FormData();
    fd.append('file', file);
    const res = await fetch('/api/uploads', {
      method: 'POST',
      body: fd,
    });
    if (res.status === 401) {
      throw new UnauthorizedError();
    }
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error((data as { error?: string }).error || `图片上传失败 (${res.status})`);
    }
    return data as { url: string; filename: string; contentType: string; size: number };
  },
};
