export interface Syndication {
  id: number;
  memo_id: number;
  platform: 'x' | 'bilibili' | 'netease' | string;
  status: 'published' | 'mock_published' | 'manual_intent' | 'failed' | 'not_configured' | string;
  remote_url: string;
  error: string;
  created_at: number;
  updated_at: number;
}

export interface Memo {
  id: number;
  content: string;
  created_at: number;
  updated_at: number;
  syndications: Syndication[];
}

export interface Todo {
  id: number;
  title: string;
  status: 'open' | 'done';
  remind_interval_min: number;
  backoff_enabled?: boolean;
  is_important?: boolean;
  is_urgent?: boolean;
  due_at?: number | null;
  remind_count?: number;
  round?: number;
  stage_note?: string;
  next_remind_at: number | null;
  last_reminded_at: number | null;
  created_at: number;
  completed_at: number | null;
}

export interface ChannelsConfig {
  ntfy: { enabled: boolean; url: string; token: string };
  gotify: { enabled: boolean; url: string; token: string };
  feishu: { enabled: boolean; webhookUrl: string };
  wecom: { enabled: boolean; webhookUrl: string; mentionedMobiles?: string };
  dingtalk: { enabled: boolean; webhookUrl: string; secret?: string; atMobiles?: string; atAll?: boolean };
  wechat?: { enabled: boolean; provider: string; token: string; uid?: string };
  email?: {
    enabled: boolean;
    smtpHost: string;
    smtpPort: number;
    username: string;
    password: string;
    from: string;
    to: string;
    useTls: boolean;
    bombBurst: number;
  };
  escalation?: {
    enabled: boolean;
    emailBombStartLevel: number;
    emailBombBurst: number;
    accelerateOnIgnore: boolean;
    quietBypassQ1?: boolean;
    quietStart: string;
    quietEnd: string;
  };
  webhook: { enabled: boolean; url: string; headersJson: string };
}

export interface PlatformSyndicationConfig {
  enabled: boolean;
  bridgeUrl: string;
  token: string;
  dryRun: boolean;
}

export interface XSyndicationConfig extends PlatformSyndicationConfig {
  apiKey?: string;
  apiSecret?: string;
  accessToken?: string;
  accessSecret?: string;
  proxyUrl?: string;
}

export interface BilibiliSyndicationConfig extends PlatformSyndicationConfig {
  cookie?: string;
  sessdata?: string;
  biliJct?: string;
}

export interface NeteaseSyndicationConfig extends PlatformSyndicationConfig {
  cookie?: string;
  musicU?: string;
  csrf?: string;
}

export interface SyndicationConfig {
  x: XSyndicationConfig;
  bilibili: BilibiliSyndicationConfig;
  netease: NeteaseSyndicationConfig;
}

export interface PushLog {
  id: number;
  todo_id: number | null;
  channel: string;
  ok: number;
  detail: string;
  created_at: number;
}

export interface ReminderEvent {
  type: 'connected' | 'reminder';
  todoId?: number | null;
  title?: string;
  body?: string;
  timestamp: number;
}
