import { useEffect, useState } from 'react';
import { api } from '../api';
import type { ChannelsConfig, PushLog, SyndicationConfig } from '../types';

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
}

const EMPTY_CHANNELS: ChannelsConfig = {
  ntfy: { enabled: false, url: '', token: '' },
  gotify: { enabled: false, url: '', token: '' },
  feishu: { enabled: false, webhookUrl: '' },
  wecom: { enabled: false, webhookUrl: '', mentionedMobiles: '' },
  dingtalk: { enabled: false, webhookUrl: '', secret: '', atMobiles: '', atAll: false },
  wechat: { enabled: false, provider: 'serverchan', token: '', uid: '' },
  email: {
    enabled: false,
    smtpHost: '',
    smtpPort: 465,
    username: '',
    password: '',
    from: '',
    to: '',
    useTls: true,
    bombBurst: 1,
  },
  escalation: {
    enabled: true,
    emailBombStartLevel: 1,
    emailBombBurst: 1,
    accelerateOnIgnore: false,
    quietStart: '',
    quietEnd: '',
  },
  webhook: { enabled: false, url: '', headersJson: '' },
};

const EMPTY_SYNDICATION: SyndicationConfig = {
  x: { enabled: false, bridgeUrl: '', token: '', dryRun: true },
  bilibili: { enabled: false, bridgeUrl: '', token: '', dryRun: true },
  netease: { enabled: false, bridgeUrl: '', token: '', dryRun: true },
};

export function SettingsModal({ open, onClose }: SettingsModalProps) {
  const [tab, setTab] = useState<'push' | 'posse'>('push');
  const [channels, setChannels] = useState<ChannelsConfig>(EMPTY_CHANNELS);
  const [syndication, setSyndication] = useState<SyndicationConfig>(EMPTY_SYNDICATION);
  const [logs, setLogs] = useState<PushLog[]>([]);
  const [status, setStatus] = useState('');
  const [isError, setIsError] = useState(false);

  const loadAll = async () => {
    const [cRes, lRes, sRes] = await Promise.all([
      api.getChannels(),
      api.listPushLogs(20),
      api.getSyndication(),
    ]);
    setChannels(cRes.channels);
    setLogs(lRes.logs || []);
    setSyndication(sRes.syndication);
  };

  useEffect(() => {
    if (!open) return;
    setStatus('');
    setIsError(false);
    loadAll().catch((err) => {
      setIsError(true);
      setStatus(err instanceof Error ? err.message : '加载设置失败');
    });
  }, [open]);

  if (!open) return null;

  const savePush = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsError(false);
    setStatus('保存中…');
    try {
      await api.saveChannels(channels);
      setStatus('推送通道配置已保存');
    } catch (err) {
      setIsError(true);
      setStatus(err instanceof Error ? err.message : '保存失败');
    }
  };

  const testPush = async () => {
    setIsError(false);
    setStatus('发送测试推送中…');
    try {
      const res = await api.testChannels(channels);
      const summary = res.results.map((r) => `${r.channel}:${r.ok ? '✓' : '✗'}`).join(' ');
      setStatus(`测试完成：${summary}`);
      const lRes = await api.listPushLogs(20);
      setLogs(lRes.logs || []);
    } catch (err) {
      setIsError(true);
      setStatus(err instanceof Error ? err.message : '测试失败');
    }
  };

  const savePosse = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsError(false);
    setStatus('保存中…');
    try {
      await api.saveSyndication(syndication);
      setStatus('社交分发配置已保存');
    } catch (err) {
      setIsError(true);
      setStatus(err instanceof Error ? err.message : '保存失败');
    }
  };

  return (
    <div
      className="fixed inset-0 bg-black/75 flex items-center justify-center p-3 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="settingsTitle"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="nb-panel w-full max-w-[600px] max-h-[90vh] overflow-y-auto p-5">
        <div className="flex items-start justify-between gap-3 pb-3 mb-4 border-b-[3px] border-[var(--color-ink)]">
          <div>
            <span className="nb-label mb-1.5">SETTINGS</span>
            <h3 id="settingsTitle" className="nb-heading text-xl m-0">
              推送提醒与社交分发设置
            </h3>
          </div>
          <button type="button" onClick={onClose} className="nb-btn px-2.5 py-1 text-xs">
            ✕
          </button>
        </div>

        <div className="flex gap-2 mb-4">
          <button
            type="button"
            onClick={() => {
              setTab('push');
              setStatus('');
            }}
            className={`nb-btn px-3 py-1.5 text-xs ${tab === 'push' ? 'nb-btn-primary' : ''}`}
          >
            TODO 推送通道
          </button>
          <button
            type="button"
            onClick={() => {
              setTab('posse');
              setStatus('');
            }}
            className={`nb-btn px-3 py-1.5 text-xs ${tab === 'posse' ? 'nb-btn-primary' : ''}`}
          >
            POSSE 社交分发
          </button>
        </div>

        {tab === 'push' ? (
          <>
            <form onSubmit={savePush} className="flex flex-col gap-3">
              <div className="nb-card p-3 flex flex-col gap-2">
                <label className="flex items-center gap-2 font-bold text-xs cursor-pointer">
                  <input
                    type="checkbox"
                    checked={channels.ntfy.enabled}
                    onChange={(e) =>
                      setChannels({ ...channels, ntfy: { ...channels.ntfy, enabled: e.target.checked } })
                    }
                  />
                  <span>ntfy（推荐 Android 自托管 / 官方）</span>
                </label>
                <input
                  type="url"
                  value={channels.ntfy.url}
                  onChange={(e) =>
                    setChannels({ ...channels, ntfy: { ...channels.ntfy, url: e.target.value } })
                  }
                  placeholder="https://ntfy.sh/你的topic 或自建地址"
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
                <input
                  type="password"
                  value={channels.ntfy.token}
                  onChange={(e) =>
                    setChannels({ ...channels, ntfy: { ...channels.ntfy, token: e.target.value } })
                  }
                  placeholder="可选 Access Token (tk_...)"
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
              </div>

              <div className="nb-card p-3 flex flex-col gap-2">
                <label className="flex items-center gap-2 font-bold text-xs cursor-pointer">
                  <input
                    type="checkbox"
                    checked={channels.gotify.enabled}
                    onChange={(e) =>
                      setChannels({ ...channels, gotify: { ...channels.gotify, enabled: e.target.checked } })
                    }
                  />
                  <span>Gotify（Android 自建）</span>
                </label>
                <input
                  type="url"
                  value={channels.gotify.url}
                  onChange={(e) =>
                    setChannels({ ...channels, gotify: { ...channels.gotify, url: e.target.value } })
                  }
                  placeholder="https://gotify.example.com"
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
                <input
                  type="password"
                  value={channels.gotify.token}
                  onChange={(e) =>
                    setChannels({ ...channels, gotify: { ...channels.gotify, token: e.target.value } })
                  }
                  placeholder="App Token"
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
              </div>

              {(
                [
                  ['feishu', '飞书群机器人 Webhook', 'https://open.feishu.cn/open-apis/bot/v2/hook/...'],
                  ['wecom', '企业微信机器人 Webhook', 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...'],
                  ['dingtalk', '钉钉机器人 Webhook', 'https://oapi.dingtalk.com/robot/send?access_token=...'],
                ] as const
              ).map(([key, label, ph]) => (
                <div key={key} className="nb-card p-3 flex flex-col gap-2">
                  <label className="flex items-center gap-2 font-bold text-xs cursor-pointer">
                    <input
                      type="checkbox"
                      checked={channels[key].enabled}
                      onChange={(e) =>
                        setChannels({
                          ...channels,
                          [key]: { ...channels[key], enabled: e.target.checked },
                        })
                      }
                    />
                    <span>{label}</span>
                  </label>
                  <input
                    type="url"
                    value={channels[key].webhookUrl}
                    onChange={(e) =>
                      setChannels({
                        ...channels,
                        [key]: { ...channels[key], webhookUrl: e.target.value },
                      })
                    }
                    placeholder={ph}
                    className="nb-input px-2.5 py-1.5 text-xs"
                  />
                  {key === 'dingtalk' && (
                    <div className="grid grid-cols-2 gap-2">
                      <input
                        type="password"
                        value={channels.dingtalk.secret || ''}
                        onChange={(e) =>
                          setChannels({
                            ...channels,
                            dingtalk: { ...channels.dingtalk, secret: e.target.value },
                          })
                        }
                        placeholder="加签 Secret (SEC...)"
                        className="nb-input px-2.5 py-1.5 text-xs"
                      />
                      <input
                        type="text"
                        value={channels.dingtalk.atMobiles || ''}
                        onChange={(e) =>
                          setChannels({
                            ...channels,
                            dingtalk: { ...channels.dingtalk, atMobiles: e.target.value },
                          })
                        }
                        placeholder="@手机号（逗号分隔）"
                        className="nb-input px-2.5 py-1.5 text-xs"
                      />
                    </div>
                  )}
                  {key === 'wecom' && (
                    <input
                      type="text"
                      value={channels.wecom.mentionedMobiles || ''}
                      onChange={(e) =>
                        setChannels({
                          ...channels,
                          wecom: { ...channels.wecom, mentionedMobiles: e.target.value },
                        })
                      }
                      placeholder="企业微信 @手机号（逗号分隔）"
                      className="nb-input px-2.5 py-1.5 text-xs"
                    />
                  )}
                </div>
              ))}

              <div className="nb-card p-3 flex flex-col gap-2 bg-[var(--color-slab)]">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-bold text-xs">📧 邮件轰炸 + 💬 个人微信 + 🔥 痛感策略</span>
                  <a href="/admin" className="nb-btn nb-btn-primary px-2.5 py-1 text-[11px] no-underline">
                    去 /admin 完整配置与模拟轰炸 ↗
                  </a>
                </div>
                <div className="flex flex-wrap gap-3 text-xs font-bold">
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={Boolean(channels.email?.enabled)}
                      onChange={(e) =>
                        setChannels({
                          ...channels,
                          email: { ...(channels.email || EMPTY_CHANNELS.email!), enabled: e.target.checked },
                        })
                      }
                    />
                    <span>邮件轰炸</span>
                  </label>
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={Boolean(channels.wechat?.enabled)}
                      onChange={(e) =>
                        setChannels({
                          ...channels,
                          wechat: { ...(channels.wechat || EMPTY_CHANNELS.wechat!), enabled: e.target.checked },
                        })
                      }
                    />
                    <span>个人微信 ({channels.wechat?.provider || 'serverchan'})</span>
                  </label>
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={channels.escalation?.enabled !== false}
                      onChange={(e) =>
                        setChannels({
                          ...channels,
                          escalation: {
                            ...(channels.escalation || EMPTY_CHANNELS.escalation!),
                            enabled: e.target.checked,
                          },
                        })
                      }
                    />
                    <span>忽略递进轰炸</span>
                  </label>
                </div>
              </div>

              <div className="nb-card p-3 flex flex-col gap-2">
                <label className="flex items-center gap-2 font-bold text-xs cursor-pointer">
                  <input
                    type="checkbox"
                    checked={channels.webhook.enabled}
                    onChange={(e) =>
                      setChannels({
                        ...channels,
                        webhook: { ...channels.webhook, enabled: e.target.checked },
                      })
                    }
                  />
                  <span>通用 JSON Webhook</span>
                </label>
                <input
                  type="url"
                  value={channels.webhook.url}
                  onChange={(e) =>
                    setChannels({ ...channels, webhook: { ...channels.webhook, url: e.target.value } })
                  }
                  placeholder="https://example.com/hook"
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
                <input
                  type="text"
                  value={channels.webhook.headersJson}
                  onChange={(e) =>
                    setChannels({
                      ...channels,
                      webhook: { ...channels.webhook, headersJson: e.target.value },
                    })
                  }
                  placeholder='可选请求头 JSON，如 {"Authorization":"Bearer ..."}'
                  className="nb-input px-2.5 py-1.5 text-xs"
                />
              </div>

              <div className="flex flex-wrap justify-end gap-2 mt-1">
                <button type="button" onClick={testPush} className="nb-btn px-3.5 py-2 text-xs">
                  发送测试推送
                </button>
                <button type="submit" className="nb-btn nb-btn-primary px-4 py-2 text-xs">
                  保存推送配置
                </button>
              </div>
            </form>

            {status && (
              <div
                className={`mt-3 text-xs font-bold px-2.5 py-1.5 border-2 border-[var(--color-ink)] ${
                  isError ? 'bg-[var(--color-hot-pink)] text-white' : 'bg-[var(--color-acid-lime)] text-black'
                }`}
              >
                {status}
              </div>
            )}

            <div className="mt-4 pt-3 border-t-[3px] border-[var(--color-ink)]">
              <div className="flex items-center justify-between mb-2">
                <h4 className="m-0 text-xs font-bold tracking-widest">PUSH LOGS // 最近推送记录</h4>
                <button
                  type="button"
                  onClick={() => api.listPushLogs(20).then((d) => setLogs(d.logs || []))}
                  className="nb-btn px-2 py-0.5 text-[11px]"
                >
                  刷新
                </button>
              </div>
              <ul className="list-none m-0 p-0 flex flex-col gap-1.5 max-h-40 overflow-y-auto">
                {logs.length === 0 ? (
                  <li className="text-xs p-2 border-2 border-[var(--color-ink)] bg-[var(--color-slab)]">
                    暂无推送记录
                  </li>
                ) : (
                  logs.map((l) => (
                    <li
                      key={l.id}
                      className="flex justify-between gap-2 text-xs p-1.5 border-2 border-[var(--color-ink)] bg-[var(--color-slab)]"
                    >
                      <span>
                        <strong
                          className={`px-1 mr-1 ${
                            l.ok ? 'bg-[var(--color-acid-lime)] text-black' : 'bg-[var(--color-hot-pink)] text-white'
                          }`}
                        >
                          [{l.channel}]
                        </strong>
                        {l.detail || (l.ok ? 'ok' : 'failed')}
                      </span>
                      <span className="shrink-0 opacity-75">
                        {new Date(l.created_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}
                      </span>
                    </li>
                  ))
                )}
              </ul>
            </div>
          </>
        ) : (
          <form onSubmit={savePosse} className="flex flex-col gap-3">
            <div className="text-xs p-3 border-2 border-[var(--color-ink)] bg-[var(--color-slab)] flex flex-wrap items-center justify-between gap-2">
              <span>
                已支持 Go 原生直连（X OAuth 1.0a / B站 Cookie / 网易云 WEAPI）与可选 Bridge 转发。关闭「DryRun」并启用即走真实发送。
              </span>
              <a
                href="/admin"
                className="nb-btn nb-btn-primary px-2.5 py-1 text-[11px] no-underline shrink-0"
              >
                去 /admin 配置凭据与测试 ↗
              </a>
            </div>
            {(
              [
                ['x', 'X (Twitter)'],
                ['bilibili', '哔哩哔哩动态'],
                ['netease', '网易云音乐动态'],
              ] as const
            ).map(([key, label]) => {
              const item = syndication[key];
              const hasNativeCreds =
                key === 'x'
                  ? Boolean(syndication.x.apiKey && syndication.x.accessToken)
                  : key === 'bilibili'
                    ? Boolean(syndication.bilibili.cookie || (syndication.bilibili.sessdata && syndication.bilibili.biliJct))
                    : Boolean(syndication.netease.cookie || (syndication.netease.musicU && syndication.netease.csrf));
              return (
                <div key={key} className="nb-card p-3 flex flex-col gap-2">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <label className="flex items-center gap-2 font-bold text-xs cursor-pointer">
                        <input
                          type="checkbox"
                          checked={item.enabled}
                          onChange={(e) =>
                            setSyndication({
                              ...syndication,
                              [key]: { ...item, enabled: e.target.checked },
                            })
                          }
                        />
                        <span>{label}</span>
                      </label>
                      {hasNativeCreds && (
                        <span className="text-[10px] font-bold px-1.5 py-0.5 border border-[var(--color-ink)] bg-[var(--color-acid-lime)] text-black">
                          已配置原生凭据
                        </span>
                      )}
                    </div>
                    <label className="flex items-center gap-1.5 text-xs font-bold cursor-pointer">
                      <input
                        type="checkbox"
                        checked={item.dryRun}
                        onChange={(e) =>
                          setSyndication({
                            ...syndication,
                            [key]: { ...item, dryRun: e.target.checked },
                          })
                        }
                      />
                      <span>本地模拟 (DryRun)</span>
                    </label>
                  </div>
                  <input
                    type="url"
                    value={item.bridgeUrl}
                    onChange={(e) =>
                      setSyndication({
                        ...syndication,
                        [key]: { ...item, bridgeUrl: e.target.value },
                      })
                    }
                    placeholder={`可选 Bridge URL，如 http://127.0.0.1:4100/publish/${key}`}
                    className="nb-input px-2.5 py-1.5 text-xs"
                  />
                  <input
                    type="password"
                    value={item.token}
                    onChange={(e) =>
                      setSyndication({
                        ...syndication,
                        [key]: { ...item, token: e.target.value },
                      })
                    }
                    placeholder="可选 Bridge Bearer Token"
                    className="nb-input px-2.5 py-1.5 text-xs"
                  />
                </div>
              );
            })}
            <div className="flex justify-end mt-1">
              <button type="submit" className="nb-btn nb-btn-primary px-4 py-2 text-xs">
                保存分发配置
              </button>
            </div>
            {status && (
              <div
                className={`text-xs font-bold px-2.5 py-1.5 border-2 border-[var(--color-ink)] ${
                  isError ? 'bg-[var(--color-hot-pink)] text-white' : 'bg-[var(--color-acid-lime)] text-black'
                }`}
              >
                {status}
              </div>
            )}
          </form>
        )}
      </div>
    </div>
  );
}
