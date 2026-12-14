import type { ChannelsConfig, Memo, PushLog, Syndication, SyndicationConfig, Todo } from './types';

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

  createTodo: (title: string, remindIntervalMin: number) =>
    request<{ todo: Todo }>('/api/todos', {
      method: 'POST',
      body: JSON.stringify({ title, remindIntervalMin }),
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

  remindNow: (id: number) =>
    request<{ ok: boolean }>(`/api/todos/${id}/remind-now`, { method: 'POST' }),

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

  getChannels: () => request<{ channels: ChannelsConfig }>('/api/settings/channels'),

  saveChannels: (channels: ChannelsConfig) =>
    request<{ channels: ChannelsConfig }>('/api/settings/channels', {
      method: 'PUT',
      body: JSON.stringify({ channels }),
    }),

  testChannels: (channels: ChannelsConfig) =>
    request<{ ok: boolean; results: Array<{ channel: string; ok: boolean; detail: string }> }>(
      '/api/settings/channels/test',
      {
        method: 'POST',
        body: JSON.stringify({ channels }),
      }
    ),

  listPushLogs: (limit = 20) =>
    request<{ logs: PushLog[] }>(`/api/push-logs?limit=${limit}`),

  getSyndication: () => request<{ syndication: SyndicationConfig }>('/api/settings/syndication'),

  saveSyndication: (syndication: SyndicationConfig) =>
    request<{ syndication: SyndicationConfig }>('/api/settings/syndication', {
      method: 'PUT',
      body: JSON.stringify({ syndication }),
    }),
};
