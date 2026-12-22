import { useCallback, useEffect, useRef, useState } from 'react';
import { api, UnauthorizedError } from './api';
import { AuthModal } from './components/AuthModal';
import { EditMemoModal } from './components/EditMemoModal';
import { EditTodoModal } from './components/EditTodoModal';
import { MemoPanel } from './components/MemoPanel';
import { MobileFocusView } from './components/MobileFocusView';
import { NextRoundModal } from './components/NextRoundModal';
import { SyndicateModal } from './components/SyndicateModal';
import { TodoPanel } from './components/TodoPanel';
import type { Memo, ReminderEvent, Todo } from './types';

type MobileTab = 'todo' | 'focus' | 'memo';

function parseInitialMobileIntent(): { tab: MobileTab; sharedDraft: string } {
  const params = new URLSearchParams(window.location.search);
  const rawTab = params.get('tab');
  const shareParts = [params.get('share_title'), params.get('share_text'), params.get('share_url')]
    .map((s) => (s || '').trim())
    .filter(Boolean);
  const sharedDraft = shareParts.join('\n');
  let tab: MobileTab = rawTab === 'focus' || rawTab === 'memo' ? rawTab : 'todo';
  if (sharedDraft) {
    tab = 'memo';
  }
  if (rawTab || sharedDraft) {
    window.history.replaceState({}, '', '/');
  }
  return { tab, sharedDraft };
}

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

export default function App() {
  const [initialIntent] = useState(() => parseInitialMobileIntent());
  const [mobileTab, setMobileTab] = useState<MobileTab>(initialIntent.tab);
  const [sharedDraft, setSharedDraft] = useState<string>(initialIntent.sharedDraft);
  const [isMobileViewport, setIsMobileViewport] = useState(
    () => window.matchMedia('(max-width: 859px)').matches
  );
  const [todos, setTodos] = useState<Todo[]>([]);
  const [memos, setMemos] = useState<Memo[]>([]);
  const [includeDone, setIncludeDone] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [sseOnline, setSseOnline] = useState(false);
  const [authRequired, setAuthRequired] = useState(false);
  const [syndicateTarget, setSyndicateTarget] = useState<Memo | null>(null);
  const [nextRoundTarget, setNextRoundTarget] = useState<Todo | null>(null);
  const [editTarget, setEditTarget] = useState<Todo | null>(null);
  const [editMemoTarget, setEditMemoTarget] = useState<Memo | null>(null);
  const [editMemoFocusImage, setEditMemoFocusImage] = useState<string | null>(null);
  const [activeAlert, setActiveAlert] = useState<ReminderEvent | null>(null);
  const [toast, setToast] = useState('');
  const [soundEnabled, setSoundEnabled] = useState(
    () => localStorage.getItem('fn_sound') !== '0'
  );
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    localStorage.getItem('fn_theme_nb') === 'dark' ? 'dark' : 'light'
  );
  const [notifyPerm, setNotifyPerm] = useState<NotificationPermission>(() =>
    'Notification' in window ? Notification.permission : 'denied'
  );
  const [installPrompt, setInstallPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [showMenu, setShowMenu] = useState(false);

  const interactedRef = useRef(false);
  const toastTimerRef = useRef<number | undefined>(undefined);
  const soundEnabledRef = useRef(soundEnabled);
  soundEnabledRef.current = soundEnabled;

  const vibrate = useCallback((pattern: number | number[]) => {
    try {
      if ('vibrate' in navigator) navigator.vibrate(pattern);
    } catch {
      // ignore unsupported vibration API
    }
  }, []);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => setToast(''), 2200);
  }, []);

  useEffect(() => {
    const mq = window.matchMedia('(max-width: 859px)');
    const onChange = () => setIsMobileViewport(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem('fn_theme_nb', theme);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', theme === 'dark' ? '#0a0a0a' : '#ffffff');
  }, [theme]);

  useEffect(() => {
    const mark = () => {
      interactedRef.current = true;
    };
    window.addEventListener('click', mark, { once: true, passive: true });
    window.addEventListener('keydown', mark, { once: true, passive: true });
    const onBeforeInstall = (e: Event) => {
      e.preventDefault();
      setInstallPrompt(e as BeforeInstallPromptEvent);
    };
    window.addEventListener('beforeinstallprompt', onBeforeInstall);
    return () => {
      window.removeEventListener('beforeinstallprompt', onBeforeInstall);
    };
  }, []);

  useEffect(() => {
    const id = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  const loadTodos = useCallback(async (done = includeDone) => {
    try {
      const res = await api.listTodos(done);
      setTodos(res.todos || []);
    } catch (err) {
      if (err instanceof UnauthorizedError) setAuthRequired(true);
    }
  }, [includeDone]);

  const loadMemos = useCallback(async (q = searchQuery) => {
    try {
      const res = await api.listMemos(q);
      setMemos(res.memos || []);
    } catch (err) {
      if (err instanceof UnauthorizedError) setAuthRequired(true);
    }
  }, [searchQuery]);

  const playChime = useCallback(() => {
    if (!soundEnabledRef.current || !interactedRef.current) return;
    try {
      const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
      if (!AudioCtx) return;
      const ctx = new AudioCtx();
      [587.33, 880].forEach((freq, idx) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = 'sine';
        osc.frequency.value = freq;
        const start = ctx.currentTime + idx * 0.14;
        gain.gain.setValueAtTime(0.001, start);
        gain.gain.exponentialRampToValueAtTime(0.08, start + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.001, start + 0.25);
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start(start);
        osc.stop(start + 0.26);
      });
    } catch {
      // ignore audio restriction
    }
  }, []);

  const triggerBrowserNotification = useCallback((title: string, body: string, todoId?: number | null) => {
    if (!('Notification' in window) || Notification.permission !== 'granted') return;
    const tag = todoId ? `fuck-adhd-todo-${todoId}` : 'fuck-adhd-test';
    const showFallback = () => {
      try {
        const n = new Notification(title, {
          body,
          icon: '/icon-192.png',
          tag,
          requireInteraction: true,
        });
        n.onclick = () => {
          window.focus();
          n.close();
        };
      } catch {
        // ignore unsupported direct Notification constructor
      }
    };

    if (navigator.serviceWorker) {
      navigator.serviceWorker.ready
        .then((reg) => {
          const opts: NotificationOptions & {
            actions?: Array<{ action: string; title: string }>;
            renotify?: boolean;
          } = {
            body,
            icon: '/icon-192.png',
            tag,
            requireInteraction: true,
            renotify: true,
            data: { todoId: todoId ?? null },
          };
          if (todoId) {
            opts.actions = [
              { action: 'done', title: '✓ 搞定了' },
              { action: 'snooze', title: '+15分钟' },
            ];
          }
          return reg.showNotification(title, opts);
        })
        .catch(() => showFallback());
    } else {
      showFallback();
    }
  }, []);

  const connectSSE = useCallback(() => {
    const es = new EventSource('/api/events');
    es.onopen = () => setSseOnline(true);
    es.onerror = () => setSseOnline(false);
    es.onmessage = (msg) => {
      try {
        const evt = JSON.parse(msg.data) as ReminderEvent;
        if (evt.type === 'reminder') {
          setActiveAlert(evt);
          triggerBrowserNotification(evt.title || '提醒', evt.body || '', evt.todoId);
          playChime();
          loadTodos().catch(() => {});
        }
      } catch {
        // ignore malformed event
      }
    };
    return es;
  }, [loadTodos, playChime, triggerBrowserNotification]);

  const initSession = useCallback(async () => {
    await Promise.all([loadTodos(), loadMemos()]);
  }, [loadMemos, loadTodos]);

  useEffect(() => {
    let es: EventSource | null = null;
    api
      .health()
      .then(async (h) => {
        if (h.authRequired && !h.authorized) {
          setAuthRequired(true);
          return;
        }
        await initSession();
        es = connectSSE();
      })
      .catch((err) => {
        showToast(err instanceof Error ? err.message : '初始化失败');
      });
    return () => {
      es?.close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const t = window.setTimeout(() => {
      if (!authRequired) loadMemos(searchQuery);
    }, 180);
    return () => window.clearTimeout(t);
  }, [searchQuery, authRequired, loadMemos]);

  const openTodoCount = todos.filter((t) => t.status === 'open').length;

  return (
    <div className="max-w-[1280px] mx-auto px-2.5 sm:px-4 pt-3 pb-24 min-[860px]:pb-16">
      {/* Compact Header */}
      <header className="nb-panel px-3.5 sm:px-4 py-2.5 sm:py-3 mb-4 sm:mb-5 flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2.5 min-w-0">
          <span className="inline-flex items-center justify-center w-8 h-8 sm:w-9 sm:h-9 bg-[var(--color-ink)] text-[var(--color-acid-lime)] border-2 border-[var(--color-ink)] nb-heading text-sm sm:text-base shrink-0">
            FA
          </span>
          <div className="flex items-center gap-2 min-w-0">
            <span className="nb-heading text-xl sm:text-2xl leading-none">FUCK-ADHD</span>
            <span
              title={sseOnline ? 'SSE 实时提醒在线' : 'SSE 连接断开'}
              className={`w-2.5 h-2.5 inline-block border-2 border-[var(--color-ink)] shrink-0 ${
                sseOnline ? 'bg-[var(--color-acid-lime)]' : 'bg-[var(--color-hot-pink)]'
              }`}
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5 sm:gap-2">
          {'Notification' in window && notifyPerm !== 'granted' && (
            <button
              type="button"
              onClick={async () => {
                const perm = await Notification.requestPermission();
                setNotifyPerm(perm);
                if (perm === 'granted') {
                  triggerBrowserNotification('fuck-adhd 通知已就绪', '到期提醒会直接弹在这里。');
                }
              }}
              className="nb-btn nb-btn-primary px-2.5 py-1.5 text-xs"
            >
              {notifyPerm === 'denied' ? '通知被拒' : '开启通知'}
            </button>
          )}

          {installPrompt && (
            <button
              type="button"
              onClick={async () => {
                await installPrompt.prompt();
                await installPrompt.userChoice;
                setInstallPrompt(null);
              }}
              className="nb-btn nb-btn-primary px-2.5 py-1.5 text-xs"
            >
              安装应用
            </button>
          )}

          <button
            type="button"
            aria-expanded={showMenu}
            title="更多设置与管理后台"
            onClick={() => setShowMenu((v) => !v)}
            className={`nb-btn px-2.5 py-1.5 text-xs ${showMenu ? 'nb-btn-ink' : ''}`}
          >
            {showMenu ? '⚙ 收起' : '⚙ 菜单'}
          </button>
        </div>
      </header>

      {showMenu && (
        <div className="nb-panel px-3.5 py-2.5 mb-4 sm:mb-5 flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs font-bold opacity-80">偏好与系统工具</span>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={async () => {
                await initSession();
                setShowMenu(false);
                showToast('已同步最新状态');
              }}
              className="nb-btn px-2.5 py-1.5 text-xs"
            >
              ↻ 立即同步
            </button>
            <button
              type="button"
              aria-pressed={soundEnabled}
              onClick={() => {
                const next = !soundEnabled;
                setSoundEnabled(next);
                localStorage.setItem('fn_sound', next ? '1' : '0');
              }}
              className={`nb-btn px-2.5 py-1.5 text-xs ${
                soundEnabled ? '!bg-[var(--color-electric-cyan)] !text-black' : ''
              }`}
            >
              {soundEnabled ? '提示音：开' : '提示音：关'}
            </button>
            <button
              type="button"
              onClick={() => setTheme(theme === 'light' ? 'dark' : 'light')}
              className="nb-btn px-2.5 py-1.5 text-xs"
            >
              主题：{theme === 'light' ? '白纸' : '暗黑'}
            </button>
            <a
              href="/admin"
              className="nb-btn px-2.5 py-1.5 text-xs no-underline inline-flex items-center"
            >
              管理后台 ↗
            </a>
          </div>
        </div>
      )}

      {/* Active Reminder Banner */}
      {activeAlert && (
        <section
          aria-live="assertive"
          className="bg-[var(--color-tangerine)] text-black border-[3px] border-[var(--color-ink)] shadow-[var(--shadow-lg)] p-4 mb-6 flex flex-wrap items-center justify-between gap-3.5"
        >
          <div className="flex items-start gap-3 flex-1 min-w-[240px]">
            <span className="bg-[var(--color-ink)] text-[var(--color-on-ink)] border-2 border-[var(--color-ink)] px-2 py-1 text-xs font-bold tracking-widest shrink-0">
              ALERT
            </span>
            <div>
              <div className="nb-heading text-xl leading-tight">{activeAlert.title || '提醒'}</div>
              <div className="text-xs font-bold mt-1">{activeAlert.body}</div>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            {activeAlert.todoId && (
              <>
                <button
                  type="button"
                  onClick={async () => {
                    await api.completeTodo(activeAlert.todoId!);
                    setActiveAlert(null);
                    showToast('已标记完成');
                    await loadTodos();
                  }}
                  className="nb-btn nb-btn-primary px-3 py-1.5 text-xs"
                >
                  搞定了
                </button>
                <button
                  type="button"
                  onClick={() => {
                    const matched = todos.find((x) => x.id === activeAlert.todoId);
                    setActiveAlert(null);
                    setNextRoundTarget(
                      matched || {
                        id: activeAlert.todoId!,
                        title: activeAlert.title || '当前任务',
                        status: 'open',
                        remind_interval_min: 60,
                        next_remind_at: null,
                        last_reminded_at: null,
                        created_at: Date.now(),
                        completed_at: null,
                      }
                    );
                  }}
                  className="nb-btn px-3 py-1.5 text-xs"
                >
                  ⏭ 下一步
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    await api.snoozeTodo(activeAlert.todoId!, 15);
                    setActiveAlert(null);
                    showToast('已延后 15 分钟');
                    await loadTodos();
                  }}
                  className="nb-btn px-3 py-1.5 text-xs"
                >
                  15分钟后再戳我
                </button>
              </>
            )}
            <button
              type="button"
              onClick={() => setActiveAlert(null)}
              className="nb-btn px-3 py-1.5 text-xs"
            >
              关闭
            </button>
          </div>
        </section>
      )}

      {/* Main Responsive Grid / Thumb-First Mobile Views */}
      <main className="grid grid-cols-1 min-[860px]:grid-cols-[390px_minmax(0,1fr)] gap-6 items-start">
        {(!isMobileViewport || mobileTab === 'todo') && (
          <TodoPanel
            todos={todos}
            nowMs={nowMs}
            includeDone={includeDone}
            onToggleDone={async () => {
              const next = !includeDone;
              setIncludeDone(next);
              await loadTodos(next);
            }}
            onAdd={async (title, isImportant, isUrgent, dueAt) => {
              await api.createTodo(title, { isImportant, isUrgent, dueAt });
              await loadTodos();
              vibrate(40);
              showToast('已添加待办');
            }}
            onDone={async (id) => {
              await api.completeTodo(id);
              vibrate([50, 30, 50]);
              await loadTodos();
            }}
            onReopen={async (id) => {
              await api.reopenTodo(id);
              await loadTodos();
            }}
            onNextRound={(t) => setNextRoundTarget(t)}
            onEdit={(t) => setEditTarget(t)}
            onDelete={async (id) => {
              await api.deleteTodo(id);
              await loadTodos();
            }}
          />
        )}

        {isMobileViewport && mobileTab === 'focus' && (
          <MobileFocusView
            todos={todos}
            nowMs={nowMs}
            onDone={async (id) => {
              await api.completeTodo(id);
              vibrate([60, 40, 80]);
              await loadTodos();
              showToast('✓ 已完成');
            }}
            onNextRound={(t) => setNextRoundTarget(t)}
            onEdit={(t) => setEditTarget(t)}
            onGoTodos={() => setMobileTab('todo')}
            onGoMemos={() => setMobileTab('memo')}
          />
        )}

        {(!isMobileViewport || mobileTab === 'memo') && (
          <MemoPanel
            memos={memos}
            searchQuery={searchQuery}
            initialDraft={sharedDraft}
            onConsumeInitialDraft={() => setSharedDraft('')}
            onSearchChange={setSearchQuery}
            onCreate={async (content) => {
              await api.createMemo(content);
              vibrate(40);
              await loadMemos();
              showToast('已发布');
            }}
            onEdit={(m, focusImg) => {
              setEditMemoFocusImage(focusImg ?? null);
              setEditMemoTarget(m);
            }}
            onOpenSyndicate={(m) => setSyndicateTarget(m)}
          />
        )}
      </main>

      {/* Mobile Fixed Thumb-Zone Bottom Tab Bar */}
      <nav
        aria-label="手机端底部导航"
        className="min-[860px]:hidden fixed bottom-0 inset-x-0 z-40 bg-[var(--color-paper)] border-t-[3px] border-[var(--color-ink)] px-2.5 pt-2 pb-safe grid grid-cols-3 gap-2"
      >
        <button
          type="button"
          onClick={() => setMobileTab('todo')}
          className={`nb-btn py-2.5 px-2 text-xs flex items-center justify-center gap-1.5 ${
            mobileTab === 'todo' ? 'nb-btn-primary' : ''
          }`}
        >
          <span>☑ 眼前</span>
          <span className="px-1.5 py-0 bg-[var(--color-ink)] text-[var(--color-on-ink)] text-[10px]">
            {openTodoCount}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setMobileTab('focus')}
          className={`nb-btn py-2.5 px-2 text-xs flex items-center justify-center gap-1 ${
            mobileTab === 'focus' ? '!bg-[var(--color-electric-cyan)] !text-black' : ''
          }`}
        >
          <span>🎯 专注</span>
        </button>

        <button
          type="button"
          onClick={() => setMobileTab('memo')}
          className={`nb-btn py-2.5 px-2 text-xs flex items-center justify-center gap-1.5 ${
            mobileTab === 'memo' ? 'nb-btn-primary' : ''
          }`}
        >
          <span>✎ 动态</span>
          <span className="px-1.5 py-0 bg-[var(--color-ink)] text-[var(--color-on-ink)] text-[10px]">
            {memos.length}
          </span>
        </button>
      </nav>

      <SyndicateModal
        memo={syndicateTarget}
        onClose={() => setSyndicateTarget(null)}
        onSyndicate={async (memoId, platforms) => {
          const res = await api.syndicateMemo(memoId, platforms);
          await loadMemos();
          const hasManual = (res.syndications || []).some((s) => s.status === 'manual_intent');
          showToast(hasManual ? '已生成 X 官方预填链接，点击打开即可发布' : '已提交社交分发');
          return res.syndications || [];
        }}
      />

      <NextRoundModal
        todo={nextRoundTarget}
        onClose={() => setNextRoundTarget(null)}
        onConfirm={async (id, note, afterMinutes) => {
          const res = await api.nextRoundTodo(id, note, afterMinutes);
          vibrate([50, 30, 50]);
          await loadTodos();
          showToast(`⏭ 已进入第 ${res.todo.round ?? 2} 步，到点提醒你跟进`);
        }}
      />

      <EditMemoModal
        memo={editMemoTarget}
        focusImageUrl={editMemoFocusImage}
        onClose={() => {
          setEditMemoTarget(null);
          setEditMemoFocusImage(null);
        }}
        onSave={async (id, content) => {
          await api.updateMemo(id, content);
          await loadMemos();
          showToast('已更新动态');
        }}
        onDelete={async (id) => {
          await api.deleteMemo(id);
          await loadMemos();
          showToast('已删除动态');
        }}
        onOpenSyndicate={(m) => setSyndicateTarget(m)}
      />

      <EditTodoModal
        todo={editTarget}
        onClose={() => setEditTarget(null)}
        onSave={async (id, patch) => {
          await api.updateTodo(id, patch);
          vibrate(40);
          await loadTodos();
          showToast('已保存修改');
        }}
        onDelete={async (id) => {
          await api.deleteTodo(id);
          vibrate(40);
          await loadTodos();
          showToast('已删除');
        }}
      />

      <AuthModal
        open={authRequired}
        onUnlocked={async () => {
          setAuthRequired(false);
          await initSession();
          connectSSE();
        }}
      />

      {toast && (
        <div
          role="status"
          aria-live="polite"
          className="fixed bottom-20 min-[860px]:bottom-5 left-1/2 -translate-x-1/2 bg-[var(--color-acid-lime)] text-black border-[3px] border-[var(--color-ink)] shadow-[var(--shadow-sm)] px-4 py-2 text-xs font-bold tracking-wider uppercase z-50 whitespace-nowrap"
        >
          {toast}
        </div>
      )}
    </div>
  );
}
