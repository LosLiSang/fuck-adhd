mod api;
mod win_topmost;
mod win_tray;

use std::sync::mpsc;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use gpui_kit::component::input::{Input, InputEvent, InputState, Textarea, TextareaState};
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::{StyledExt as _, Theme, ThemeMode, TitleBar};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use api::{Memo, SseReminder, Todo};
use win_tray::TrayCommand;

const UI_FONT: &str = "Noto Sans SC";
const MONO_FONT: &str = "Maple Mono Normal NF CN";

#[derive(Clone, Copy)]
struct Palette {
    canvas: Hsla,
    surface: Hsla,
    slab: Hsla,
    ink: Hsla,
    muted: Hsla,
    border: Hsla,
    on_ink: Hsla,
    hot_pink: Hsla,
    acid_lime: Hsla,
    electric_cyan: Hsla,
    tangerine: Hsla,
    hover_bg: Hsla,
}

fn palette(dark: bool) -> Palette {
    if dark {
        Palette {
            canvas: rgb(0x101013).into(),
            surface: rgb(0x18181d).into(),
            slab: rgb(0x222229).into(),
            ink: rgb(0xf4f3ee).into(),
            muted: rgb(0x9e9da8).into(),
            border: rgb(0x33333d).into(),
            on_ink: rgb(0x101013).into(),
            hot_pink: rgb(0xff2d6b).into(),
            acid_lime: rgb(0xc8ff00).into(),
            electric_cyan: rgb(0x00d4ff).into(),
            tangerine: rgb(0xff8a00).into(),
            hover_bg: rgb(0x2b2b34).into(),
        }
    } else {
        Palette {
            canvas: rgb(0xf5f4ef).into(),
            surface: rgb(0xffffff).into(),
            slab: rgb(0xeceae2).into(),
            ink: rgb(0x161614).into(),
            muted: rgb(0x6e6d66).into(),
            border: rgb(0x161614).into(),
            on_ink: rgb(0xffffff).into(),
            hot_pink: rgb(0xff2d6b).into(),
            acid_lime: rgb(0xc8ff00).into(),
            electric_cyan: rgb(0x00d4ff).into(),
            tangerine: rgb(0xff8a00).into(),
            hover_bg: rgb(0xebe9e0).into(),
        }
    }
}

fn hard_shadow(color: Hsla, offset_px: f32) -> BoxShadow {
    BoxShadow {
        color,
        offset: point(px(offset_px), px(offset_px)),
        blur_radius: px(0.),
        spread_radius: px(0.),
        inset: false,
    }
}

fn apply_theme(dark: bool, window: &mut Window, cx: &mut App) {
    Theme::change(
        if dark { ThemeMode::Dark } else { ThemeMode::Light },
        Some(window),
        cx,
    );
    let theme = Theme::global_mut(cx);
    theme.font_family = UI_FONT.into();
    theme.mono_font_family = MONO_FONT.into();
}

fn now_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as i64)
        .unwrap_or(0)
}

fn format_interval_short(mins: i64) -> String {
    if mins <= 0 {
        return "常驻".to_string();
    }
    if mins >= 1440 && mins % 1440 == 0 {
        return format!("{}D", mins / 1440);
    }
    if mins >= 1440 {
        let d = mins / 1440;
        let h = (mins % 1440) / 60;
        return if h > 0 {
            format!("{d}D{h}H")
        } else {
            format!("{d}D")
        };
    }
    if mins >= 60 && mins % 60 == 0 {
        return format!("{}H", mins / 60);
    }
    if mins >= 60 {
        return format!("{}H{}M", mins / 60, mins % 60);
    }
    format!("{mins}M")
}

fn parse_custom_interval_min(raw: &str) -> Option<i64> {
    let s = raw.trim().to_lowercase();
    if s.is_empty() {
        return None;
    }
    let (num_str, mult) = if let Some(v) = s
        .strip_suffix("分钟")
        .or_else(|| s.strip_suffix("min"))
        .or_else(|| s.strip_suffix('分'))
        .or_else(|| s.strip_suffix('m'))
    {
        (v.trim(), 1.0_f64)
    } else if let Some(v) = s
        .strip_suffix("小时")
        .or_else(|| s.strip_suffix("hr"))
        .or_else(|| s.strip_suffix('时'))
        .or_else(|| s.strip_suffix('h'))
    {
        (v.trim(), 60.0_f64)
    } else if let Some(v) = s
        .strip_suffix("day")
        .or_else(|| s.strip_suffix('天'))
        .or_else(|| s.strip_suffix('日'))
        .or_else(|| s.strip_suffix('d'))
    {
        (v.trim(), 1440.0_f64)
    } else {
        (s.as_str(), 1.0_f64)
    };
    let val: f64 = num_str.parse().ok()?;
    if !val.is_finite() || val <= 0.0 {
        return None;
    }
    let mins = (val * mult).round() as i64;
    Some(mins.clamp(1, 525_600))
}

fn format_countdown_mmss(next_remind_at: Option<i64>, interval_min: i64, now: i64) -> (String, bool) {
    let Some(next_at) = next_remind_at else {
        return ("常驻".to_string(), false);
    };
    let diff_ms = next_at - now;
    if diff_ms <= 0 {
        return ("已到期".to_string(), true);
    }
    let total_sec = (diff_ms + 999) / 1000;
    let total_mins = total_sec / 60;
    let secs = total_sec % 60;
    let urgent = total_mins < 3;
    let time_part = if total_mins < 60 {
        format!("{total_mins:02}:{secs:02}")
    } else if total_mins < 1440 {
        let h = total_mins / 60;
        let m = total_mins % 60;
        format!("{h}H {m:02}M")
    } else {
        let d = total_mins / 1440;
        let h = (total_mins % 1440) / 60;
        if h > 0 {
            format!("{d}D {h}H")
        } else {
            format!("{d}D")
        }
    };
    let label = if interval_min > 0 {
        format!("{time_part} · {}", format_interval_short(interval_min))
    } else {
        time_part
    };
    (label, urgent)
}

fn flat_btn(
    id: impl Into<ElementId>,
    label: impl Into<SharedString>,
    bg: Hsla,
    fg: Hsla,
    hover_bg: Hsla,
    border: Hsla,
) -> Stateful<Div> {
    div()
        .id(id)
        .cursor_pointer()
        .px_2()
        .py_1()
        .bg(bg)
        .text_color(fg)
        .border_1()
        .border_color(border)
        .text_xs()
        .font_weight(FontWeight::MEDIUM)
        .hover(move |s| s.bg(hover_bg))
        .child(label.into())
}

fn cta_btn(
    id: impl Into<ElementId>,
    label: impl Into<SharedString>,
    bg: Hsla,
    fg: Hsla,
    p: Palette,
) -> Stateful<Div> {
    let border = p.border;
    let lime = p.acid_lime;
    let pink = p.hot_pink;
    let is_lime = bg == lime;
    div()
        .id(id)
        .cursor_pointer()
        .px_3()
        .py_1p5()
        .bg(bg)
        .text_color(fg)
        .border_2()
        .border_color(border)
        .text_xs()
        .font_weight(FontWeight::BOLD)
        .hover(move |s| {
            if is_lime {
                s.bg(pink).text_color(rgb(0xffffff))
            } else {
                s.bg(lime).text_color(rgb(0x161614))
            }
        })
        .child(label.into())
}

/// Persistent Always-On-Top Notification Popup (never auto-closes until acted on or dismissed)
struct PersistentAlertPopup {
    base_url: String,
    reminder: SseReminder,
    dark_mode: bool,
    main_app: WeakEntity<FocusNoteApp>,
}

impl PersistentAlertPopup {
    fn act_and_close(
        &self,
        window: &mut Window,
        cx: &mut Context<Self>,
        op: impl FnOnce(String) -> Result<(), String> + Send + 'static,
    ) {
        let base_url = self.base_url.clone();
        let main_app = self.main_app.clone();
        cx.spawn(async move |_, cx| {
            let _ = cx
                .background_executor()
                .spawn(async move { op(base_url) })
                .await;
            let _ = main_app.update(cx, |app, cx| {
                app.refresh_all(cx);
            });
        })
        .detach();
        window.remove_window();
    }
}

impl Render for PersistentAlertPopup {
    fn render(&mut self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = palette(self.dark_mode);
        let todo_id = self.reminder.todo_id;

        div()
            .v_flex()
            .size_full()
            .font_family(UI_FONT)
            .bg(p.surface)
            .text_color(p.ink)
            .border_2()
            .border_color(p.border)
            // Draggable Tangerine Alert Header
            .child(
                div()
                    .id("popup-drag")
                    .window_control_area(WindowControlArea::Drag)
                    .h_flex()
                    .items_center()
                    .justify_between()
                    .bg(p.tangerine)
                    .text_color(rgb(0x161614))
                    .border_b_2()
                    .border_color(p.border)
                    .px_2p5()
                    .py_1p5()
                    .child(
                        div()
                            .h_flex()
                            .items_center()
                            .gap_1p5()
                            .child(
                                div()
                                    .bg(rgb(0x161614))
                                    .text_color(rgb(0xffffff))
                                    .font_family(MONO_FONT)
                                    .px_1p5()
                                    .py_0p5()
                                    .text_xs()
                                    .font_weight(FontWeight::BOLD)
                                    .child("常驻提醒"),
                            )
                            .child(
                                div()
                                    .font_family(MONO_FONT)
                                    .text_xs()
                                    .font_weight(FontWeight::BOLD)
                                    .child("PERSISTENT"),
                            ),
                    )
                    .child(
                        flat_btn(
                            "popup-close",
                            "✕",
                            p.surface,
                            p.ink,
                            p.hot_pink,
                            p.border,
                        )
                        .on_click(|_, window, _| window.remove_window()),
                    ),
            )
            // Alert Content + Action Buttons
            .child(
                div()
                    .v_flex()
                    .flex_1()
                    .justify_between()
                    .p_3()
                    .gap_2()
                    .child(
                        div()
                            .v_flex()
                            .gap_1()
                            .child(
                                div()
                                    .text_base()
                                    .font_weight(FontWeight::BOLD)
                                    .truncate()
                                    .child(self.reminder.title.clone()),
                            )
                            .when(!self.reminder.body.is_empty(), |d| {
                                d.child(
                                    div()
                                        .font_family(MONO_FONT)
                                        .text_xs()
                                        .text_color(p.muted)
                                        .truncate()
                                        .child(self.reminder.body.clone()),
                                )
                            }),
                    )
                    .child(
                        div()
                            .h_flex()
                            .items_center()
                            .justify_end()
                            .gap_1p5()
                            .when_some(todo_id, |row, id| {
                                row.child(
                                    cta_btn(
                                        "popup-done",
                                        "✓ 搞定了",
                                        p.acid_lime,
                                        rgb(0x161614).into(),
                                        p,
                                    )
                                    .on_click(cx.listener(move |this, _, window, cx| {
                                        this.act_and_close(window, cx, move |base| {
                                            api::complete_todo(&base, id)
                                        });
                                    })),
                                )
                                .child(
                                    flat_btn(
                                        "popup-snooze",
                                        "+15m 再戳我",
                                        p.slab,
                                        p.ink,
                                        p.hover_bg,
                                        p.border,
                                    )
                                    .font_weight(FontWeight::BOLD)
                                    .on_click(cx.listener(move |this, _, window, cx| {
                                        this.act_and_close(window, cx, move |base| {
                                            api::snooze_todo(&base, id, 15)
                                        });
                                    })),
                                )
                            })
                            .child(
                                flat_btn(
                                    "popup-hide",
                                    "先收起",
                                    p.surface,
                                    p.muted,
                                    p.hover_bg,
                                    p.border,
                                )
                                .on_click(|_, window, _| window.remove_window()),
                            ),
                    ),
            )
    }
}

fn open_admin_page(base_url: &str) {
    let url = format!("{base_url}/admin");
    #[cfg(target_os = "windows")]
    {
        let _ = std::process::Command::new("cmd")
            .args(["/C", "start", "", &url])
            .spawn();
    }
    #[cfg(not(target_os = "windows"))]
    {
        let _ = std::process::Command::new("xdg-open").arg(&url).spawn();
    }
}

struct FocusNoteApp {
    base_url: String,
    todos: Vec<Todo>,
    memos: Vec<Memo>,
    api_online: bool,
    dingtalk_armed: bool,
    email_armed: bool,
    status_msg: String,
    dark_mode: bool,
    pinned_top: bool,
    floating_hud: bool,
    mini_hud: bool,
    selected_interval: i64,
    selected_backoff: bool,
    sprint: Option<(i64, String, i64)>,
    next_round_target: Option<(i64, String, i64)>,
    next_round_after_min: i64,
    show_interval_picker: bool,
    show_top_menu: bool,
    expanded_todo_id: Option<i64>,
    expanded_memo_id: Option<i64>,
    todo_input: Entity<InputState>,
    custom_interval_input: Entity<InputState>,
    next_round_note_input: Entity<InputState>,
    next_round_custom_input: Entity<InputState>,
    memo_input: Entity<TextareaState>,
    sse_rx: mpsc::Receiver<SseReminder>,
    tray_rx: mpsc::Receiver<TrayCommand>,
    main_window: AnyWindowHandle,
    alert_popup: Option<AnyWindowHandle>,
    _subs: Vec<Subscription>,
}

impl FocusNoteApp {
    fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        apply_theme(false, window, cx);
        win_topmost::capture_main_window();

        let todo_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder("眼下只盯 1~3 件… 回车钉住")
        });
        let custom_interval_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder("自定义: 2h/2d/45m")
        });
        let next_round_note_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder("这回合做了啥 / 等谁回复？(可选)")
        });
        let next_round_custom_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder("自定义: 4h/2d")
        });
        let memo_input = cx.new(|cx| {
            TextareaState::new(window, cx).placeholder("想到什么写什么… 支持 #标签，Ctrl+Enter 秒存")
        });

        let s1 = cx.subscribe_in(&todo_input, window, |this, _, event: &InputEvent, window, cx| {
            if let InputEvent::PressEnter { shift: false, .. } = event {
                this.submit_todo(window, cx);
            }
        });

        let s3 = cx.subscribe_in(
            &custom_interval_input,
            window,
            |this, _, event: &InputEvent, _, cx| {
                if let InputEvent::PressEnter { .. } = event {
                    let raw = this.custom_interval_input.read(cx).value().to_string();
                    if let Some(mins) = parse_custom_interval_min(&raw) {
                        this.selected_interval = mins;
                        this.status_msg = format!("提醒间隔已设为 {}", format_interval_short(mins));
                    } else {
                        this.status_msg = "格式示例: 45m / 2h / 3d".to_string();
                    }
                    cx.notify();
                }
            },
        );

        let s2 = cx.subscribe_in(&memo_input, window, |this, _, event: &InputEvent, window, cx| {
            if let InputEvent::PressEnter {
                secondary: true, ..
            } = event
            {
                this.submit_memo(window, cx);
            }
        });

        let base_url = api::default_base_url();
        let sse_rx = api::spawn_sse_listener(base_url.clone());
        let tray_rx = win_tray::spawn_tray();

        let mut app = Self {
            base_url,
            todos: Vec::new(),
            memos: Vec::new(),
            api_online: false,
            dingtalk_armed: false,
            email_armed: false,
            status_msg: "连接后端中…".to_string(),
            dark_mode: false,
            pinned_top: false,
            floating_hud: false,
            mini_hud: false,
            selected_interval: 15,
            selected_backoff: false,
            sprint: None,
            next_round_target: None,
            next_round_after_min: 120,
            show_interval_picker: false,
            show_top_menu: false,
            expanded_todo_id: None,
            expanded_memo_id: None,
            todo_input,
            custom_interval_input,
            next_round_note_input,
            next_round_custom_input,
            memo_input,
            sse_rx,
            tray_rx,
            main_window: window.window_handle(),
            alert_popup: None,
            _subs: vec![s1, s2, s3],
        };

        app.refresh_all(cx);

        // 250ms loop: immediate SSE persistent popup dispatch + 1s MM:SS tick + 5s HTTP sync
        cx.spawn(async move |this, cx| {
            let mut ticks: u64 = 0;
            loop {
                cx.background_executor()
                    .timer(Duration::from_millis(250))
                    .await;
                ticks += 1;
                let ok = this
                    .update(cx, |app, cx| {
                        win_topmost::capture_main_window();
                        if app.floating_hud {
                            win_topmost::ensure_floating_visible();
                        }

                        let mut tray_cmds = Vec::new();
                        while let Ok(cmd) = app.tray_rx.try_recv() {
                            tray_cmds.push(cmd);
                        }
                        for cmd in tray_cmds {
                            match cmd {
                                TrayCommand::Show => {
                                    win_topmost::show_main_window();
                                }
                                TrayCommand::ToggleHud => {
                                    win_topmost::show_main_window();
                                    let win = app.main_window;
                                    let self_entity = cx.entity().clone();
                                    let _ = win.update(cx, |_, window, cx| {
                                        self_entity.update(cx, |app_mut, cx| {
                                            app_mut.toggle_floating_hud(window, cx);
                                        });
                                    });
                                }
                                TrayCommand::TestAlert => {
                                    app.trigger_test_alert(cx);
                                }
                                TrayCommand::OpenAdmin => {
                                    open_admin_page(&app.base_url);
                                }
                                TrayCommand::Quit => {
                                    if let Some(prev) = app.alert_popup.take() {
                                        let _ = prev.update(cx, |_, window, _| {
                                            window.remove_window();
                                        });
                                    }
                                    win_tray::remove_tray_icon();
                                    cx.quit();
                                    return;
                                }
                            }
                        }

                        let mut latest_reminder: Option<SseReminder> = None;
                        while let Ok(rem) = app.sse_rx.try_recv() {
                            latest_reminder = Some(rem);
                        }
                        if let Some(rem) = latest_reminder {
                            win_topmost::play_alert_beep();
                            app.spawn_persistent_alert_tracked(rem, cx);
                            app.refresh_all(cx);
                        }

                        if let Some((_, _, end_ms)) = app.sprint
                            && now_ms() >= end_ms
                        {
                            app.sprint = None;
                            win_topmost::play_alert_beep();
                            app.status_msg = "🎉 前 60 秒已突破！继续顺势干完".to_string();
                            cx.notify();
                        }

                        if ticks.is_multiple_of(20) {
                            app.refresh_all(cx);
                        } else if ticks.is_multiple_of(4) {
                            cx.notify();
                        }
                    })
                    .is_ok();
                if !ok {
                    break;
                }
            }
        })
        .detach();

        app
    }

    fn trigger_test_alert(&mut self, cx: &mut Context<Self>) {
        if self.api_online {
            let base_url = self.base_url.clone();
            cx.spawn(async move |_, cx| {
                let _ = cx
                    .background_executor()
                    .spawn(async move { api::test_channels(&base_url) })
                    .await;
            })
            .detach();
        } else {
            win_topmost::play_alert_beep();
            self.spawn_persistent_alert_tracked(
                SseReminder {
                    todo_id: None,
                    title: "fuck-adhd 常驻提醒测试".to_string(),
                    body: "在点击处理前不会自动消失".to_string(),
                },
                cx,
            );
        }
    }

    fn spawn_persistent_alert_tracked(&mut self, reminder: SseReminder, cx: &mut Context<Self>) {
        if let Some(prev) = self.alert_popup.take() {
            let _ = prev.update(cx, |_, window, _| {
                window.remove_window();
            });
        }

        let popup_size = size(px(356.), px(158.));
        let bounds = cx
            .primary_display()
            .map(|d| {
                let vb = d.visible_bounds();
                let x = (vb.origin.x + vb.size.width - popup_size.width - px(20.))
                    .max(vb.origin.x + px(8.));
                let y = (vb.origin.y + vb.size.height - popup_size.height - px(20.))
                    .max(vb.origin.y + px(8.));
                Bounds::new(point(x, y), popup_size)
            })
            .unwrap_or_else(|| Bounds::centered(None, popup_size, cx));

        let opts = WindowOptions {
            window_bounds: Some(WindowBounds::Windowed(bounds)),
            titlebar: Some(TitleBar::title_bar_options()),
            kind: WindowKind::PopUp,
            focus: false,
            show: true,
            is_movable: true,
            is_resizable: false,
            ..Default::default()
        };

        let base_url = self.base_url.clone();
        let dark_mode = self.dark_mode;
        let weak_self = cx.entity().downgrade();
        let task = gpui_kit::open_window(opts, cx, move |window, cx| {
            apply_theme(dark_mode, window, cx);
            cx.new(|_| PersistentAlertPopup {
                base_url,
                reminder,
                dark_mode,
                main_app: weak_self,
            })
        });

        cx.spawn(async move |this, cx| {
            if let Ok((handle, _)) = task.await {
                let _ = this.update(cx, |app, _| {
                    app.alert_popup = Some(handle);
                });
            }
        })
        .detach();

        self.status_msg = "收到常驻通知弹窗".to_string();
        cx.notify();
    }

    fn refresh_all(&mut self, cx: &mut Context<Self>) {
        let base_url = self.base_url.clone();
        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move {
                    let todos = api::fetch_todos(&base_url)?;
                    let memos = api::fetch_memos(&base_url)?;
                    let (ding, email) = api::fetch_bomb_armed(&base_url);
                    Ok::<_, String>((todos, memos, ding, email))
                })
                .await;

            let _ = this.update(cx, |app, cx| {
                match result {
                    Ok((todos, memos, ding, email)) => {
                        app.todos = todos;
                        app.memos = memos;
                        app.dingtalk_armed = ding;
                        app.email_armed = email;
                        app.api_online = true;
                        if app.status_msg == "连接后端中…" || app.status_msg.starts_with("离线") {
                            app.status_msg = "已同步".to_string();
                        }
                    }
                    Err(err) => {
                        app.api_online = false;
                        app.status_msg = format!("离线: {err}");
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn run_action(
        &mut self,
        cx: &mut Context<Self>,
        done_msg: &'static str,
        op: impl FnOnce(String) -> Result<(), String> + Send + 'static,
    ) {
        let base_url = self.base_url.clone();
        cx.spawn(async move |this, cx| {
            let res = cx
                .background_executor()
                .spawn(async move {
                    op(base_url.clone())?;
                    let todos = api::fetch_todos(&base_url)?;
                    let memos = api::fetch_memos(&base_url)?;
                    Ok::<_, String>((todos, memos))
                })
                .await;

            let _ = this.update(cx, |app, cx| {
                match res {
                    Ok((todos, memos)) => {
                        app.todos = todos;
                        app.memos = memos;
                        app.api_online = true;
                        app.status_msg = done_msg.to_string();
                    }
                    Err(err) => {
                        app.status_msg = format!("失败: {err}");
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn submit_todo(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let text = self.todo_input.read(cx).value().trim().to_string();
        if text.is_empty() {
            return;
        }
        let custom_raw = self.custom_interval_input.read(cx).value().to_string();
        if let Some(parsed) = parse_custom_interval_min(&custom_raw) {
            self.selected_interval = parsed;
        }
        let interval = self.selected_interval;
        let backoff = self.selected_backoff;
        self.todo_input.update(cx, |s, cx| s.set_value("", window, cx));
        self.run_action(cx, "已钉住 TODO", move |base| {
            api::create_todo(&base, &text, interval, backoff)
        });
    }

    fn submit_memo(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let text = self.memo_input.read(cx).value().trim().to_string();
        if text.is_empty() {
            return;
        }
        self.memo_input.update(cx, |s, cx| s.set_value("", window, cx));
        self.run_action(cx, "随手记已存", move |base| {
            api::create_memo(&base, &text)
        });
    }

    fn toggle_floating_hud(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        self.floating_hud = !self.floating_hud;
        self.mini_hud = false;
        if self.floating_hud {
            let applied = win_topmost::set_floating_widget_mode(true);
            self.pinned_top = applied || win_topmost::set_active_window_topmost(true);
            window.resize(size(px(368.), px(268.)));
            self.status_msg = "桌面悬浮 TODO 已开启（无任务栏图标 · 防 Win+D）".to_string();
        } else {
            win_topmost::set_floating_widget_mode(false);
            self.pinned_top = false;
            window.resize(size(px(480.), px(760.)));
            self.status_msg = "已展开完整视图".to_string();
        }
        cx.notify();
    }

    fn toggle_mini_hud(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if !self.floating_hud {
            let applied = win_topmost::set_floating_widget_mode(true);
            self.pinned_top = applied || win_topmost::set_active_window_topmost(true);
            self.floating_hud = true;
            self.mini_hud = true;
            self.expanded_todo_id = None;
            self.next_round_target = None;
            window.resize(size(px(368.), px(102.)));
            self.status_msg = "Mini 极简条已开启".to_string();
        } else {
            self.mini_hud = !self.mini_hud;
            if self.mini_hud {
                self.expanded_todo_id = None;
                self.next_round_target = None;
                window.resize(size(px(368.), px(102.)));
                self.status_msg = "Mini 极简条已开启".to_string();
            } else {
                window.resize(size(px(368.), px(268.)));
                self.status_msg = "已切回悬浮 TODO 列表".to_string();
            }
        }
        cx.notify();
    }

    fn render_titlebar(&self, p: Palette, cx: &mut Context<Self>) -> impl IntoElement {
        div()
            .h_flex()
            .items_center()
            .justify_between()
            .h(px(38.))
            .bg(p.surface)
            .border_b_2()
            .border_color(p.border)
            .px_2p5()
            .gap_2()
            .child(
                div()
                    .id("drag-region")
                    .window_control_area(WindowControlArea::Drag)
                    .h_flex()
                    .flex_1()
                    .h_full()
                    .items_center()
                    .gap_2()
                    .child(
                        div()
                            .w(px(9.))
                            .h(px(9.))
                            .bg(if self.api_online { p.acid_lime } else { p.hot_pink })
                            .border_1()
                            .border_color(p.border),
                    )
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::BLACK)
                            .child(if self.floating_hud { "悬浮 TODO" } else { "fuck-adhd" }),
                    ),
            )
            .child(
                div()
                    .h_flex()
                    .items_center()
                    .gap_1()
                    .child(
                        flat_btn(
                            "btn-mini",
                            if self.floating_hud && self.mini_hud { "列表" } else { "Mini" },
                            if self.floating_hud && self.mini_hud { p.acid_lime } else { p.surface },
                            if self.floating_hud && self.mini_hud { rgb(0x161614).into() } else { p.ink },
                            p.electric_cyan,
                            p.border,
                        )
                        .font_weight(FontWeight::BOLD)
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.toggle_mini_hud(window, cx);
                        })),
                    )
                    .child(
                        flat_btn(
                            "btn-hud",
                            if self.floating_hud { "⤢ 展开" } else { "悬浮窗" },
                            if self.floating_hud { p.electric_cyan } else { p.acid_lime },
                            rgb(0x161614).into(),
                            p.tangerine,
                            p.border,
                        )
                        .font_weight(FontWeight::BOLD)
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.toggle_floating_hud(window, cx);
                        })),
                    )
                    .when(!self.floating_hud, |d| {
                        d.child(
                            flat_btn(
                                "btn-top-menu",
                                if self.show_top_menu { "⚙ 收起" } else { "⚙" },
                                if self.show_top_menu { p.ink } else { p.surface },
                                if self.show_top_menu { p.acid_lime } else { p.ink },
                                p.hover_bg,
                                p.border,
                            )
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.show_top_menu = !this.show_top_menu;
                                cx.notify();
                            })),
                        )
                        .child(
                            flat_btn("btn-min", "—", p.surface, p.ink, p.hover_bg, p.border)
                                .on_click(|_, window, _| window.minimize_window()),
                        )
                        .child(
                            flat_btn("btn-close", "✕", p.surface, p.ink, p.hot_pink, p.border)
                                .on_click(cx.listener(|this, _, _, cx| {
                                    if win_topmost::hide_main_window() {
                                        this.status_msg = "已隐藏到系统托盘".to_string();
                                        cx.notify();
                                    }
                                })),
                        )
                    }),
            )
    }

    fn start_sprint(&mut self, id: i64, title: String, cx: &mut Context<Self>) {
        self.sprint = Some((id, title, now_ms() + 60_000));
        self.status_msg = "🚀 先干 60 秒已启动".to_string();
        cx.notify();
    }

    fn render_sprint_bar(&self, p: Palette, now: i64, cx: &mut Context<Self>) -> Option<Div> {
        let (todo_id, title, end_ms) = self.sprint.as_ref()?;
        let todo_id = *todo_id;
        let remain_sec = ((*end_ms - now + 999) / 1000).max(0);
        Some(
            div()
                .h_flex()
                .items_center()
                .justify_between()
                .gap_2()
                .bg(p.acid_lime)
                .text_color(rgb(0x161614))
                .border_2()
                .border_color(p.border)
                .px_2p5()
                .py_1p5()
                .child(
                    div()
                        .h_flex()
                        .items_center()
                        .gap_1p5()
                        .flex_1()
                        .min_w_0()
                        .child(
                            div()
                                .bg(rgb(0x161614))
                                .text_color(p.acid_lime)
                                .font_family(MONO_FONT)
                                .px_1p5()
                                .py_0p5()
                                .text_xs()
                                .font_weight(FontWeight::BLACK)
                                .child(format!("00:{remain_sec:02}")),
                        )
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::BOLD)
                                .truncate()
                                .child(format!("🚀 {title}")),
                        ),
                )
                .child(
                    div()
                        .h_flex()
                        .gap_1()
                        .flex_shrink_0()
                        .child(
                            flat_btn(
                                "sprint-done",
                                "✓ 搞定",
                                p.surface,
                                p.ink,
                                p.electric_cyan,
                                p.border,
                            )
                            .font_weight(FontWeight::BOLD)
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.sprint = None;
                                this.run_action(cx, "已完成", move |base| {
                                    api::complete_todo(&base, todo_id)
                                });
                            })),
                        )
                        .child(
                            flat_btn("sprint-stop", "✕", p.surface, p.muted, p.hot_pink, p.border)
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.sprint = None;
                                    cx.notify();
                                })),
                        ),
                ),
        )
    }

    fn open_next_round(&mut self, id: i64, title: String, round: i64, window: &mut Window, cx: &mut Context<Self>) {
        self.next_round_target = Some((id, title, round.max(1)));
        self.next_round_after_min = 120;
        self.next_round_note_input.update(cx, |s, cx| s.set_value("", window, cx));
        self.next_round_custom_input.update(cx, |s, cx| s.set_value("", window, cx));
        cx.notify();
    }

    fn submit_next_round(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let Some((todo_id, _, cur_round)) = self.next_round_target.take() else {
            return;
        };
        let note = self.next_round_note_input.read(cx).value().trim().to_string();
        let custom_raw = self.next_round_custom_input.read(cx).value().to_string();
        let after_min = parse_custom_interval_min(&custom_raw).unwrap_or(self.next_round_after_min);
        self.next_round_note_input.update(cx, |s, cx| s.set_value("", window, cx));
        self.next_round_custom_input.update(cx, |s, cx| s.set_value("", window, cx));
        let msg = if after_min >= 60 {
            format!("⏭ 已进入第 {} 回合（{}后提醒）", cur_round + 1, format_interval_short(after_min))
        } else {
            format!("⏭ 已进入第 {} 回合", cur_round + 1)
        };
        self.status_msg = msg;
        self.run_action(cx, "已安排下一回合跟进", move |base| {
            api::next_round_todo(&base, todo_id, &note, after_min)
        });
    }

    fn render_next_round_panel(&self, p: Palette, cx: &mut Context<Self>) -> Option<Div> {
        let (_, title, cur_round) = self.next_round_target.as_ref()?;
        let cur_round = *cur_round;
        let custom_raw = self.next_round_custom_input.read(cx).value().to_string();
        let effective_min = parse_custom_interval_min(&custom_raw).unwrap_or(self.next_round_after_min);

        Some(
            div()
                .v_flex()
                .gap_1p5()
                .bg(p.surface)
                .border_2()
                .border_color(p.border)
                .shadow(vec![hard_shadow(p.border, 4.)])
                .p_2p5()
                .child(
                    div()
                        .h_flex()
                        .items_center()
                        .justify_between()
                        .gap_1p5()
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::BLACK)
                                .truncate()
                                .child(format!("⏭ R{cur_round} → R{}：{title}", cur_round + 1)),
                        )
                        .child(
                            flat_btn("nr-cancel", "✕", p.surface, p.muted, p.hot_pink, p.border)
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.next_round_target = None;
                                    cx.notify();
                                })),
                        ),
                )
                .child(
                    div()
                        .bg(p.surface)
                        .border_1()
                        .border_color(p.border)
                        .child(Input::new(&self.next_round_note_input).appearance(false)),
                )
                .child(
                    div()
                        .h_flex()
                        .flex_wrap()
                        .gap_1()
                        .items_center()
                        .children(
                            [(60, "1H"), (120, "2H"), (360, "6H"), (1440, "1D"), (4320, "3D")]
                                .into_iter()
                                .map(|(mins, label)| {
                                    let active = custom_raw.trim().is_empty() && self.next_round_after_min == mins;
                                    flat_btn(
                                        ("nr-chip", mins as u64),
                                        label,
                                        if active { p.ink } else { p.slab },
                                        if active { p.acid_lime } else { p.ink },
                                        p.hover_bg,
                                        p.border,
                                    )
                                    .font_family(MONO_FONT)
                                    .on_click(cx.listener(move |this, _, window, cx| {
                                        this.next_round_after_min = mins;
                                        this.next_round_custom_input
                                            .update(cx, |s, cx| s.set_value("", window, cx));
                                        cx.notify();
                                    }))
                                }),
                        )
                        .child(
                            div()
                                .w(px(96.))
                                .bg(p.surface)
                                .border_1()
                                .border_color(p.border)
                                .child(Input::new(&self.next_round_custom_input).appearance(false)),
                        ),
                )
                .child(
                    div()
                        .h_flex()
                        .justify_end()
                        .child(
                            cta_btn(
                                "nr-confirm",
                                format!("⏭ 进入下回合（{}后提醒）", format_interval_short(effective_min)),
                                p.acid_lime,
                                rgb(0x161614).into(),
                                p,
                            )
                            .on_click(cx.listener(|this, _, window, cx| {
                                this.submit_next_round(window, cx);
                            })),
                        ),
                ),
        )
    }

    fn render_floating_hud(&self, p: Palette, now: i64, cx: &mut Context<Self>) -> impl IntoElement {
        div()
            .v_flex()
            .flex_1()
            .min_h_0()
            .p_2p5()
            .gap_2()
            .when(!self.mini_hud, |this| {
                this.when_some(self.render_sprint_bar(p, now, cx), |this, bar| this.child(bar))
                    .when_some(self.render_next_round_panel(p, cx), |this, nr| this.child(nr))
                    .child(
                        div()
                            .v_flex()
                            .flex_1()
                            .min_h_0()
                            .gap_1p5()
                            .overflow_y_scrollbar()
                    .when(self.todos.is_empty(), |d| {
                        d.child(
                            div()
                                .bg(p.surface)
                                .border_1()
                                .border_color(p.border)
                                .p_2p5()
                                .text_xs()
                                .text_color(p.muted)
                                .child("眼下清空了 · 在下方写条新 TODO 钉住"),
                        )
                    })
                    .children(self.todos.iter().take(4).map(|t| {
                        let id = t.id;
                        let is_expanded = self.expanded_todo_id == Some(id);
                        let (cd_text, urgent) =
                            format_countdown_mmss(t.next_remind_at, t.remind_interval_min, now);
                        div()
                            .v_flex()
                            .gap_1p5()
                            .bg(p.surface)
                            .border_2()
                            .border_color(if urgent { p.hot_pink } else { p.border })
                            .px_2p5()
                            .py_1p5()
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .gap_2()
                                    .child(
                                        div()
                                            .v_flex()
                                            .flex_1()
                                            .min_w_0()
                                            .gap_0p5()
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .items_center()
                                                    .gap_1()
                                                    .when(t.round > 1, |d| {
                                                        d.child(
                                                            div()
                                                                .font_family(MONO_FONT)
                                                                .bg(p.electric_cyan)
                                                                .text_color(rgb(0x161614))
                                                                .border_1()
                                                                .border_color(p.border)
                                                                .px_1()
                                                                .text_xs()
                                                                .font_weight(FontWeight::BOLD)
                                                                .child(format!("R{}", t.round)),
                                                        )
                                                    })
                                                    .child(
                                                        div()
                                                            .text_sm()
                                                            .font_weight(FontWeight::BOLD)
                                                            .truncate()
                                                            .flex_1()
                                                            .min_w_0()
                                                            .child(t.title.clone()),
                                                    ),
                                            )
                                            .when(!t.stage_note.is_empty(), |d| {
                                                d.child(
                                                    div()
                                                        .text_xs()
                                                        .text_color(p.muted)
                                                        .truncate()
                                                        .child(format!("↪ {}", t.stage_note)),
                                                )
                                            })
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .items_center()
                                                    .gap_1p5()
                                                    .child(
                                                        div()
                                                            .font_family(MONO_FONT)
                                                            .text_xs()
                                                            .font_weight(FontWeight::BOLD)
                                                            .text_color(if urgent { p.hot_pink } else { p.muted })
                                                            .child(cd_text),
                                                    )
                                                    .when(t.remind_count > 0, |d| {
                                                        d.child(
                                                            div()
                                                                .font_family(MONO_FONT)
                                                                .bg(p.hot_pink)
                                                                .text_color(rgb(0xffffff))
                                                                .border_1()
                                                                .border_color(p.border)
                                                                .px_1()
                                                                .text_xs()
                                                                .font_weight(FontWeight::BOLD)
                                                                .child(format!("🔥×{}", t.remind_count)),
                                                        )
                                                    }),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .h_flex()
                                            .gap_1()
                                            .flex_shrink_0()
                                            .child(
                                                flat_btn(
                                                    ("hud-done", id as u64),
                                                    "✓",
                                                    p.acid_lime,
                                                    rgb(0x161614).into(),
                                                    p.electric_cyan,
                                                    p.border,
                                                )
                                                .font_weight(FontWeight::BOLD)
                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                    this.expanded_todo_id = None;
                                                    this.run_action(cx, "已完成", move |base| {
                                                        api::complete_todo(&base, id)
                                                    });
                                                })),
                                            )
                                            .child(
                                                flat_btn(
                                                    ("hud-more", id as u64),
                                                    "⋯",
                                                    if is_expanded { p.ink } else { p.surface },
                                                    if is_expanded { p.acid_lime } else { p.ink },
                                                    p.hover_bg,
                                                    p.border,
                                                )
                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                    this.expanded_todo_id = if this.expanded_todo_id == Some(id) {
                                                        None
                                                    } else {
                                                        Some(id)
                                                    };
                                                    cx.notify();
                                                })),
                                            ),
                                    ),
                            )
                            .when(is_expanded, |d| {
                                d.child(
                                    div()
                                        .h_flex()
                                        .gap_1()
                                        .pt_1()
                                        .border_t_1()
                                        .border_color(p.border)
                                        .child(
                                            flat_btn(
                                                ("hud-nr", id as u64),
                                                "下回合",
                                                p.slab,
                                                p.ink,
                                                p.electric_cyan,
                                                p.border,
                                            )
                                            .on_click(cx.listener({
                                                let nr_title = t.title.clone();
                                                let nr_round = t.round;
                                                move |this, _, window, cx| {
                                                    this.expanded_todo_id = None;
                                                    this.open_next_round(id, nr_title.clone(), nr_round, window, cx);
                                                }
                                            })),
                                        )
                                        .child(
                                            flat_btn(
                                                ("hud-60s", id as u64),
                                                "先干 60s",
                                                p.electric_cyan,
                                                rgb(0x161614).into(),
                                                p.acid_lime,
                                                p.border,
                                            )
                                            .font_weight(FontWeight::BOLD)
                                            .on_click(cx.listener({
                                                let sprint_title = t.title.clone();
                                                move |this, _, _, cx| {
                                                    this.expanded_todo_id = None;
                                                    this.start_sprint(id, sprint_title.clone(), cx);
                                                }
                                            })),
                                        )
                                        .child(
                                            flat_btn(
                                                ("hud-snz", id as u64),
                                                "+15m",
                                                p.surface,
                                                p.ink,
                                                p.hover_bg,
                                                p.border,
                                            )
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.expanded_todo_id = None;
                                                this.run_action(cx, "+15M", move |base| {
                                                    api::snooze_todo(&base, id, 15)
                                                });
                                            })),
                                        ),
                                )
                            })
                    })),
                    )
            })
            .child(
                div()
                    .h_flex()
                    .gap_1p5()
                    .items_center()
                    .child(
                        div()
                            .flex_1()
                            .bg(p.surface)
                            .border_2()
                            .border_color(p.border)
                            .child(Input::new(&self.todo_input).appearance(false)),
                    )
                    .child(
                        cta_btn(
                            "hud-add",
                            "钉住",
                            p.acid_lime,
                            rgb(0x161614).into(),
                            p,
                        )
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.submit_todo(window, cx);
                        })),
                    ),
            )
    }

    fn render_full_workspace(&self, p: Palette, now: i64, cx: &mut Context<Self>) -> impl IntoElement {
        let open_count = self.todos.iter().filter(|t| t.status == "open").count();
        let overdue_todo = self
            .todos
            .iter()
            .find(|t| t.status == "open" && t.next_remind_at.is_some_and(|ts| ts <= now))
            .cloned();

        div()
            .v_flex()
            .flex_1()
            .min_h_0()
            .p_3()
            .gap_3()
            .when(self.show_top_menu, |this| {
                let any_armed = self.dingtalk_armed || self.email_armed;
                let bomb_label = if self.dingtalk_armed && self.email_armed {
                    "🔥 钉+邮已开（点去配置）"
                } else if self.dingtalk_armed {
                    "🔥 钉钉已开（点去配置）"
                } else if self.email_armed {
                    "🔥 邮箱已开（点去配置）"
                } else {
                    "🔥 配钉钉/邮箱轰炸 ↗"
                };
                this.child(
                    div()
                        .h_flex()
                        .flex_wrap()
                        .items_center()
                        .justify_between()
                        .gap_1p5()
                        .bg(p.surface)
                        .border_2()
                        .border_color(p.border)
                        .px_2p5()
                        .py_1p5()
                        .child(
                            flat_btn(
                                "btn-bomb-cfg",
                                bomb_label,
                                if any_armed { p.acid_lime } else { p.tangerine },
                                rgb(0x161614).into(),
                                p.electric_cyan,
                                p.border,
                            )
                            .font_weight(FontWeight::BOLD)
                            .on_click(cx.listener(|this, _, _, _| {
                                open_admin_page(&this.base_url);
                            })),
                        )
                        .child(
                            div()
                                .h_flex()
                                .gap_1p5()
                                .child(
                                    flat_btn(
                                        "btn-pin",
                                        if self.pinned_top { "置顶：开" } else { "置顶：关" },
                                        if self.pinned_top { p.acid_lime } else { p.slab },
                                        if self.pinned_top { rgb(0x161614).into() } else { p.ink },
                                        p.hover_bg,
                                        p.border,
                                    )
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        let target = !this.pinned_top;
                                        if win_topmost::set_active_window_topmost(target) {
                                            this.pinned_top = target;
                                            this.status_msg = if target {
                                                "窗口已置顶".to_string()
                                            } else {
                                                "已取消置顶".to_string()
                                            };
                                        } else {
                                            this.status_msg = "置顶失败".to_string();
                                        }
                                        cx.notify();
                                    })),
                                )
                                .child(
                                    flat_btn(
                                        "btn-theme",
                                        if self.dark_mode { "主题：暗黑" } else { "主题：白纸" },
                                        p.slab,
                                        p.ink,
                                        p.hover_bg,
                                        p.border,
                                    )
                                    .on_click(cx.listener(|this, _, window, cx| {
                                        this.dark_mode = !this.dark_mode;
                                        apply_theme(this.dark_mode, window, cx);
                                        cx.notify();
                                    })),
                                ),
                        ),
                )
            })
            .when_some(self.render_sprint_bar(p, now, cx), |this, bar| this.child(bar))
            .when_some(self.render_next_round_panel(p, cx), |this, nr| this.child(nr))
            .when_some(overdue_todo, |this, due| {
                let due_id = due.id;
                this.child(
                    div()
                        .h_flex()
                        .items_center()
                        .justify_between()
                        .gap_2()
                        .bg(p.tangerine)
                        .text_color(rgb(0x161614))
                        .border_2()
                        .border_color(p.border)
                        .shadow(vec![hard_shadow(p.border, 4.)])
                        .px_3()
                        .py_2()
                        .child(
                            div()
                                .h_flex()
                                .items_center()
                                .gap_2()
                                .flex_1()
                                .min_w_0()
                                .child(
                                    div()
                                        .bg(rgb(0x161614))
                                        .text_color(rgb(0xffffff))
                                        .font_family(MONO_FONT)
                                        .px_1p5()
                                        .py_0p5()
                                        .text_xs()
                                        .font_weight(FontWeight::BOLD)
                                        .child("DUE"),
                                )
                                .child(
                                    div()
                                        .text_sm()
                                        .font_weight(FontWeight::BOLD)
                                        .truncate()
                                        .child(due.title),
                                ),
                        )
                        .child(
                            div()
                                .h_flex()
                                .gap_1p5()
                                .flex_shrink_0()
                                .child(
                                    flat_btn(
                                        "alert-done",
                                        "搞定了",
                                        p.acid_lime,
                                        rgb(0x161614).into(),
                                        p.electric_cyan,
                                        p.border,
                                    )
                                    .font_weight(FontWeight::BOLD)
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.run_action(cx, "已完成", move |base| {
                                            api::complete_todo(&base, due_id)
                                        });
                                    })),
                                )
                                .child(
                                    flat_btn(
                                        "alert-snooze",
                                        "+15m",
                                        p.surface,
                                        p.ink,
                                        p.hover_bg,
                                        p.border,
                                    )
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.run_action(cx, "已延后 15 分钟", move |base| {
                                            api::snooze_todo(&base, due_id, 15)
                                        });
                                    })),
                                ),
                        ),
                )
            })
            .child(
                div()
                    .v_flex()
                    .flex_1()
                    .min_h_0()
                    .gap_3p5()
                    .overflow_y_scrollbar()
                    // Section TODOs
                    .child(
                        div()
                            .v_flex()
                            .gap_2p5()
                            .bg(p.surface)
                            .border_2()
                            .border_color(p.border)
                            .shadow(vec![hard_shadow(p.border, 4.)])
                            .p_3()
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .pb_2()
                                    .border_b_1()
                                    .border_color(p.border)
                                    .child(
                                        div()
                                            .text_base()
                                            .font_weight(FontWeight::BOLD)
                                            .child("眼前的事"),
                                    )
                                    .child(
                                        div()
                                            .font_family(MONO_FONT)
                                            .bg(p.electric_cyan)
                                            .text_color(rgb(0x161614))
                                            .border_1()
                                            .border_color(p.border)
                                            .px_2()
                                            .py_0p5()
                                            .text_xs()
                                            .font_weight(FontWeight::BOLD)
                                            .child(format!("{open_count}")),
                                    ),
                            )
                            .child(
                                div()
                                    .h_flex()
                                    .gap_2()
                                    .items_center()
                                    .child(
                                        div()
                                            .flex_1()
                                            .bg(p.surface)
                                            .border_2()
                                            .border_color(p.border)
                                            .child(Input::new(&self.todo_input).appearance(false)),
                                    )
                                    .child(
                                        cta_btn(
                                            "btn-add-todo",
                                            "添加",
                                            p.acid_lime,
                                            rgb(0x161614).into(),
                                            p,
                                        )
                                        .on_click(cx.listener(|this, _, window, cx| {
                                            this.submit_todo(window, cx);
                                        })),
                                    ),
                            )
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .child(
                                        flat_btn(
                                            "btn-toggle-interval",
                                            format!(
                                                "{} {}",
                                                if self.selected_interval <= 0 {
                                                    "提醒：不提醒".to_string()
                                                } else if self.selected_backoff {
                                                    format!(
                                                        "提醒：每 {} · 退避",
                                                        format_interval_short(self.selected_interval)
                                                    )
                                                } else {
                                                    format!(
                                                        "提醒：每 {}",
                                                        format_interval_short(self.selected_interval)
                                                    )
                                                },
                                                if self.show_interval_picker { "▴" } else { "▾" }
                                            ),
                                            p.slab,
                                            p.ink,
                                            p.hover_bg,
                                            p.border,
                                        )
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.show_interval_picker = !this.show_interval_picker;
                                            cx.notify();
                                        })),
                                    )
                                    .child(
                                        div()
                                            .font_family(MONO_FONT)
                                            .text_xs()
                                            .text_color(p.muted)
                                            .child("回车直接钉住"),
                                    ),
                            )
                            .when(self.show_interval_picker, |d| {
                                d.child(
                                    div()
                                        .h_flex()
                                        .flex_wrap()
                                        .gap_1p5()
                                        .items_center()
                                        .bg(p.slab)
                                        .border_1()
                                        .border_color(p.border)
                                        .p_2()
                                        .children(
                                            [
                                                (15, "15M"),
                                                (60, "1H"),
                                                (360, "6H"),
                                                (1440, "1D"),
                                                (4320, "3D"),
                                                (0, "不提醒"),
                                            ]
                                            .into_iter()
                                            .map(|(mins, label)| {
                                                let active = self.selected_interval == mins;
                                                flat_btn(
                                                    ("chip", mins as u64),
                                                    label,
                                                    if active { p.ink } else { p.surface },
                                                    if active { p.acid_lime } else { p.ink },
                                                    p.hover_bg,
                                                    p.border,
                                                )
                                                .font_family(MONO_FONT)
                                                .on_click(cx.listener(move |this, _, window, cx| {
                                                    this.selected_interval = mins;
                                                    this.show_interval_picker = false;
                                                    this.custom_interval_input
                                                        .update(cx, |s, cx| s.set_value("", window, cx));
                                                    cx.notify();
                                                }))
                                            }),
                                        )
                                        .child(
                                            div()
                                                .w(px(136.))
                                                .bg(p.surface)
                                                .border_1()
                                                .border_color(p.border)
                                                .child(Input::new(&self.custom_interval_input).appearance(false)),
                                        )
                                        .child(
                                            flat_btn(
                                                "btn-toggle-backoff",
                                                if self.selected_backoff { "指数退避：开" } else { "指数退避：关" },
                                                if self.selected_backoff { p.electric_cyan } else { p.surface },
                                                if self.selected_backoff { rgb(0x161614).into() } else { p.ink },
                                                p.acid_lime,
                                                p.border,
                                            )
                                            .font_weight(FontWeight::BOLD)
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                this.selected_backoff = !this.selected_backoff;
                                                cx.notify();
                                            })),
                                        ),
                                )
                            })
                            .child(
                                div()
                                    .v_flex()
                                    .gap_2()
                                    .when(self.todos.is_empty(), |d| {
                                        d.child(
                                            div()
                                                .bg(p.slab)
                                                .border_1()
                                                .border_color(p.border)
                                                .p_2p5()
                                                .text_xs()
                                                .text_color(p.muted)
                                                .child("暂无待办，只放眼下最要紧的 1~3 件就好。"),
                                        )
                                    })
                                    .children(self.todos.iter().map(|t| {
                                        let id = t.id;
                                        let is_expanded = self.expanded_todo_id == Some(id);
                                        let (cd_text, urgent) = format_countdown_mmss(
                                            t.next_remind_at,
                                            t.remind_interval_min,
                                            now,
                                        );
                                        div()
                                            .v_flex()
                                            .gap_1p5()
                                            .bg(p.slab)
                                            .border_1()
                                            .border_color(if urgent { p.hot_pink } else { p.border })
                                            .p_2p5()
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .items_center()
                                                    .gap_1p5()
                                                    .when(t.round > 1, |d| {
                                                        d.child(
                                                            div()
                                                                .font_family(MONO_FONT)
                                                                .bg(p.electric_cyan)
                                                                .text_color(rgb(0x161614))
                                                                .border_1()
                                                                .border_color(p.border)
                                                                .px_1p5()
                                                                .py_0p5()
                                                                .text_xs()
                                                                .font_weight(FontWeight::BOLD)
                                                                .child(format!("R{}", t.round)),
                                                        )
                                                    })
                                                    .child(
                                                        div()
                                                            .text_sm()
                                                            .font_weight(FontWeight::BOLD)
                                                            .child(t.title.clone()),
                                                    ),
                                            )
                                            .when(!t.stage_note.is_empty(), |d| {
                                                d.child(
                                                    div()
                                                        .text_xs()
                                                        .text_color(p.muted)
                                                        .child(format!("↪ 上回合：{}", t.stage_note)),
                                                )
                                            })
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .flex_wrap()
                                                    .items_center()
                                                    .justify_between()
                                                    .gap_1p5()
                                                    .child(
                                                        div()
                                                            .h_flex()
                                                            .items_center()
                                                            .gap_1()
                                                            .child(
                                                                div()
                                                                    .font_family(MONO_FONT)
                                                                    .px_1p5()
                                                                    .py_0p5()
                                                                    .text_xs()
                                                                    .font_weight(FontWeight::BOLD)
                                                                    .bg(if urgent { p.hot_pink } else { p.surface })
                                                                    .text_color(if urgent {
                                                                        rgb(0xffffff).into()
                                                                    } else {
                                                                        p.muted
                                                                    })
                                                                    .border_1()
                                                                    .border_color(p.border)
                                                                    .child(cd_text),
                                                            )
                                                            .when(t.backoff_enabled, |d| {
                                                                d.child(
                                                                    div()
                                                                        .font_family(MONO_FONT)
                                                                        .bg(p.electric_cyan)
                                                                        .text_color(rgb(0x161614))
                                                                        .border_1()
                                                                        .border_color(p.border)
                                                                        .px_1p5()
                                                                        .py_0p5()
                                                                        .text_xs()
                                                                        .font_weight(FontWeight::BOLD)
                                                                        .child("退避"),
                                                                )
                                                            })
                                                            .when(t.remind_count > 0, |d| {
                                                                d.child(
                                                                    div()
                                                                        .font_family(MONO_FONT)
                                                                        .bg(p.hot_pink)
                                                                        .text_color(rgb(0xffffff))
                                                                        .border_1()
                                                                        .border_color(p.border)
                                                                        .px_1p5()
                                                                        .py_0p5()
                                                                        .text_xs()
                                                                        .font_weight(FontWeight::BOLD)
                                                                        .child(format!("🔥×{}", t.remind_count)),
                                                                )
                                                            }),
                                                    )
                                                    .child(
                                                        div()
                                                            .h_flex()
                                                            .gap_1()
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-done", id as u64),
                                                                    "完成",
                                                                    p.acid_lime,
                                                                    rgb(0x161614).into(),
                                                                    p.electric_cyan,
                                                                    p.border,
                                                                )
                                                                .font_weight(FontWeight::BOLD)
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.expanded_todo_id = None;
                                                                    this.run_action(cx, "已完成", move |base| {
                                                                        api::complete_todo(&base, id)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-nr", id as u64),
                                                                    "下回合",
                                                                    p.surface,
                                                                    p.ink,
                                                                    p.electric_cyan,
                                                                    p.border,
                                                                )
                                                                .on_click(cx.listener({
                                                                    let nr_title = t.title.clone();
                                                                    let nr_round = t.round;
                                                                    move |this, _, window, cx| {
                                                                        this.expanded_todo_id = None;
                                                                        this.open_next_round(id, nr_title.clone(), nr_round, window, cx);
                                                                    }
                                                                })),
                                                            )
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-more", id as u64),
                                                                    "⋯",
                                                                    if is_expanded { p.ink } else { p.surface },
                                                                    if is_expanded { p.acid_lime } else { p.ink },
                                                                    p.hover_bg,
                                                                    p.border,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.expanded_todo_id = if this.expanded_todo_id == Some(id) {
                                                                        None
                                                                    } else {
                                                                        Some(id)
                                                                    };
                                                                    cx.notify();
                                                                })),
                                                            ),
                                                    ),
                                            )
                                            .when(is_expanded, |d| {
                                                let cur_interval = t.remind_interval_min;
                                                let cur_backoff = t.backoff_enabled;
                                                d.child(
                                                    div()
                                                        .v_flex()
                                                        .gap_1p5()
                                                        .pt_1p5()
                                                        .border_t_1()
                                                        .border_color(p.border)
                                                        .child(
                                                            div()
                                                                .h_flex()
                                                                .flex_wrap()
                                                                .gap_1()
                                                                .child(
                                                                    flat_btn(
                                                                        ("todo-60s", id as u64),
                                                                        "先干 60 秒",
                                                                        p.electric_cyan,
                                                                        rgb(0x161614).into(),
                                                                        p.acid_lime,
                                                                        p.border,
                                                                    )
                                                                    .font_weight(FontWeight::BOLD)
                                                                    .on_click(cx.listener({
                                                                        let sprint_title = t.title.clone();
                                                                        move |this, _, _, cx| {
                                                                            this.expanded_todo_id = None;
                                                                            this.start_sprint(id, sprint_title.clone(), cx);
                                                                        }
                                                                    })),
                                                                )
                                                                .child(
                                                                    flat_btn(
                                                                        ("todo-snz", id as u64),
                                                                        "延后 15m",
                                                                        p.surface,
                                                                        p.ink,
                                                                        p.hover_bg,
                                                                        p.border,
                                                                    )
                                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                                        this.expanded_todo_id = None;
                                                                        this.run_action(cx, "已延后 15M", move |base| {
                                                                            api::snooze_todo(&base, id, 15)
                                                                        });
                                                                    })),
                                                                )
                                                                .child(
                                                                    flat_btn(
                                                                        ("todo-poke", id as u64),
                                                                        "立即轰炸",
                                                                        p.surface,
                                                                        p.ink,
                                                                        p.tangerine,
                                                                        p.border,
                                                                    )
                                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                                        this.expanded_todo_id = None;
                                                                        this.run_action(cx, "🔥 已触发 Lv.3 立即轰炸", move |base| {
                                                                            api::bomb_todo(&base, id)
                                                                        });
                                                                    })),
                                                                )
                                                                .child(
                                                                    flat_btn(
                                                                        ("todo-del", id as u64),
                                                                        "删除",
                                                                        p.surface,
                                                                        p.muted,
                                                                        p.hot_pink,
                                                                        p.border,
                                                                    )
                                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                                        this.expanded_todo_id = None;
                                                                        this.run_action(cx, "已删除", move |base| {
                                                                            api::delete_todo(&base, id)
                                                                        });
                                                                    })),
                                                                ),
                                                        )
                                                        .child(
                                                            div()
                                                                .h_flex()
                                                                .flex_wrap()
                                                                .items_center()
                                                                .gap_1()
                                                                .child(
                                                                    div()
                                                                        .text_xs()
                                                                        .text_color(p.muted)
                                                                        .child("调周期:"),
                                                                )
                                                                .children(
                                                                    [
                                                                        (15, "15M"),
                                                                        (60, "1H"),
                                                                        (360, "6H"),
                                                                        (1440, "1D"),
                                                                        (4320, "3D"),
                                                                        (0, "不提醒"),
                                                                    ]
                                                                    .into_iter()
                                                                    .map(|(mins, label)| {
                                                                        let active = cur_interval == mins;
                                                                        flat_btn(
                                                                            ("todo-iv", (id as u64) * 10000 + (mins as u64)),
                                                                            label,
                                                                            if active { p.ink } else { p.surface },
                                                                            if active { p.acid_lime } else { p.ink },
                                                                            p.hover_bg,
                                                                            p.border,
                                                                        )
                                                                        .font_family(MONO_FONT)
                                                                        .on_click(cx.listener(move |this, _, _, cx| {
                                                                            this.run_action(cx, "已更新提醒周期", move |base| {
                                                                                api::update_todo_schedule(&base, id, Some(mins), None)
                                                                            });
                                                                        }))
                                                                    }),
                                                                )
                                                                .child(
                                                                    flat_btn(
                                                                        ("todo-bo", id as u64),
                                                                        if cur_backoff { "指数退避：开" } else { "指数退避：关" },
                                                                        if cur_backoff { p.electric_cyan } else { p.surface },
                                                                        if cur_backoff { rgb(0x161614).into() } else { p.ink },
                                                                        p.acid_lime,
                                                                        p.border,
                                                                    )
                                                                    .font_weight(FontWeight::BOLD)
                                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                                        let next_bo = !cur_backoff;
                                                                        this.run_action(cx, "已切换指数退避", move |base| {
                                                                            api::update_todo_schedule(&base, id, None, Some(next_bo))
                                                                        });
                                                                    })),
                                                                ),
                                                        ),
                                                )
                                            })
                                    })),
                            ),
                    )
                    // Section Memos + POSSE
                    .child(
                        div()
                            .v_flex()
                            .gap_2p5()
                            .bg(p.surface)
                            .border_2()
                            .border_color(p.border)
                            .shadow(vec![hard_shadow(p.border, 4.)])
                            .p_3()
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .pb_2()
                                    .border_b_1()
                                    .border_color(p.border)
                                    .child(
                                        div()
                                            .text_base()
                                            .font_weight(FontWeight::BOLD)
                                            .child("随手记"),
                                    )
                                    .child(
                                        div()
                                            .font_family(MONO_FONT)
                                            .bg(p.electric_cyan)
                                            .text_color(rgb(0x161614))
                                            .border_1()
                                            .border_color(p.border)
                                            .px_2()
                                            .py_0p5()
                                            .text_xs()
                                            .font_weight(FontWeight::BOLD)
                                            .child(format!("{}", self.memos.len())),
                                    ),
                            )
                            .child(
                                div()
                                    .v_flex()
                                    .gap_2()
                                    .bg(p.slab)
                                    .border_1()
                                    .border_color(p.border)
                                    .p_2p5()
                                    .child(
                                        div()
                                            .bg(p.surface)
                                            .border_2()
                                            .border_color(p.border)
                                            .child(
                                                Textarea::new(&self.memo_input)
                                                    .appearance(false)
                                                    .h(px(82.)),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .h_flex()
                                            .items_center()
                                            .justify_between()
                                            .child(
                                                div()
                                                    .font_family(MONO_FONT)
                                                    .text_xs()
                                                    .text_color(p.muted)
                                                    .child("CTRL+ENTER 秒存"),
                                            )
                                            .child(
                                                cta_btn("btn-save-memo", "存下这条 ↗", p.ink, p.on_ink, p)
                                                    .on_click(cx.listener(|this, _, window, cx| {
                                                        this.submit_memo(window, cx);
                                                    })),
                                            ),
                                    ),
                            )
                            .child(
                                div()
                                    .v_flex()
                                    .gap_2()
                                    .children(self.memos.iter().take(20).map(|m| {
                                        let id = m.id;
                                        let is_memo_expanded = self.expanded_memo_id == Some(id);
                                        div()
                                            .v_flex()
                                            .gap_1p5()
                                            .bg(p.slab)
                                            .border_1()
                                            .border_color(p.border)
                                            .p_2p5()
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .items_start()
                                                    .justify_between()
                                                    .gap_2()
                                                    .child(
                                                        div()
                                                            .flex_1()
                                                            .text_sm()
                                                            .line_height(relative(1.55))
                                                            .child(m.content.clone()),
                                                    )
                                                    .child(
                                                        flat_btn(
                                                            ("memo-more", id as u64),
                                                            "⋯",
                                                            if is_memo_expanded { p.ink } else { p.surface },
                                                            if is_memo_expanded { p.acid_lime } else { p.ink },
                                                            p.hover_bg,
                                                            p.border,
                                                        )
                                                        .on_click(cx.listener(move |this, _, _, cx| {
                                                            this.expanded_memo_id = if this.expanded_memo_id == Some(id) {
                                                                None
                                                            } else {
                                                                Some(id)
                                                            };
                                                            cx.notify();
                                                        })),
                                                    ),
                                            )
                                            .when(!m.syndications.is_empty(), |d| {
                                                d.child(
                                                    div()
                                                        .h_flex()
                                                        .flex_wrap()
                                                        .gap_1()
                                                        .children(m.syndications.iter().map(|s| {
                                                            let badge = match s.platform.as_str() {
                                                                "x" => "X",
                                                                "bilibili" => "B站",
                                                                "netease" => "网易云",
                                                                other => other,
                                                            };
                                                            let ok = s.status == "published"
                                                                || s.status == "mock_published";
                                                            div()
                                                                .font_family(MONO_FONT)
                                                                .border_1()
                                                                .border_color(p.border)
                                                                .px_1p5()
                                                                .py_0p5()
                                                                .text_xs()
                                                                .font_weight(FontWeight::BOLD)
                                                                .bg(if ok {
                                                                    p.electric_cyan
                                                                } else {
                                                                    p.hot_pink
                                                                })
                                                                .text_color(if ok {
                                                                    rgb(0x161614)
                                                                } else {
                                                                    rgb(0xffffff)
                                                                })
                                                                .child(format!("{badge}:{}", s.status))
                                                        })),
                                                )
                                            })
                                            .when(is_memo_expanded, |d| {
                                                d.child(
                                                    div()
                                                        .h_flex()
                                                        .flex_wrap()
                                                        .justify_end()
                                                        .gap_1p5()
                                                        .pt_1p5()
                                                        .border_t_1()
                                                        .border_color(p.border)
                                                        .child(
                                                            flat_btn(
                                                                ("memo-syn-x", id as u64),
                                                                "发到 X",
                                                                p.acid_lime,
                                                                rgb(0x161614).into(),
                                                                p.electric_cyan,
                                                                p.border,
                                                            )
                                                            .font_weight(FontWeight::BOLD)
                                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                                this.expanded_memo_id = None;
                                                                this.run_action(cx, "已分发到 X", move |base| {
                                                                    api::syndicate_memo(&base, id, &["x"])
                                                                });
                                                            })),
                                                        )
                                                        .child(
                                                            flat_btn(
                                                                ("memo-syn-bili", id as u64),
                                                                "发到 B站",
                                                                p.acid_lime,
                                                                rgb(0x161614).into(),
                                                                p.electric_cyan,
                                                                p.border,
                                                            )
                                                            .font_weight(FontWeight::BOLD)
                                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                                this.expanded_memo_id = None;
                                                                this.run_action(cx, "已分发到 B站", move |base| {
                                                                    api::syndicate_memo(&base, id, &["bilibili"])
                                                                });
                                                            })),
                                                        )
                                                        .child(
                                                            flat_btn(
                                                                ("memo-syn-ne", id as u64),
                                                                "发到 网易云",
                                                                p.acid_lime,
                                                                rgb(0x161614).into(),
                                                                p.electric_cyan,
                                                                p.border,
                                                            )
                                                            .font_weight(FontWeight::BOLD)
                                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                                this.expanded_memo_id = None;
                                                                this.run_action(cx, "已分发到 网易云", move |base| {
                                                                    api::syndicate_memo(&base, id, &["netease"])
                                                                });
                                                            })),
                                                        )
                                                        .child(
                                                            flat_btn(
                                                                ("memo-del", id as u64),
                                                                "删除",
                                                                p.surface,
                                                                p.muted,
                                                                p.hot_pink,
                                                                p.border,
                                                            )
                                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                                this.expanded_memo_id = None;
                                                                this.run_action(cx, "已删除", move |base| {
                                                                    api::delete_memo(&base, id)
                                                                });
                                                            })),
                                                        ),
                                                )
                                            })
                                    })),
                            ),
                    ),
            )
            .when(
                !self.api_online || (!self.status_msg.is_empty() && self.status_msg != "已同步"),
                |this| {
                    this.child(
                        div()
                            .h_flex()
                            .justify_between()
                            .bg(if self.api_online { p.ink } else { p.hot_pink })
                            .text_color(if self.api_online {
                                p.on_ink
                            } else {
                                rgb(0xffffff).into()
                            })
                            .font_family(MONO_FONT)
                            .px_2p5()
                            .py_1()
                            .text_xs()
                            .child(self.status_msg.clone()),
                    )
                },
            )
    }
}

impl Render for FocusNoteApp {
    fn render(&mut self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = palette(self.dark_mode);
        let now = now_ms();

        div()
            .v_flex()
            .size_full()
            .font_family(UI_FONT)
            .bg(p.canvas)
            .text_color(p.ink)
            .border_2()
            .border_color(p.border)
            .child(self.render_titlebar(p, cx))
            .when(self.floating_hud, |this| {
                this.child(self.render_floating_hud(p, now, cx))
            })
            .when(!self.floating_hud, |this| {
                this.child(self.render_full_workspace(p, now, cx))
            })
    }
}

fn main() {
    gpui_kit::application()
        .with_assets(gpui_kit::assets::Assets)
        .run(|cx| {
            gpui_kit::init(cx);
            let opts = WindowOptions {
                window_bounds: Some(WindowBounds::centered(
                    None,
                    size(px(480.), px(760.)),
                    cx,
                )),
                titlebar: Some(TitleBar::title_bar_options()),
                ..Default::default()
            };
            gpui_kit::open_window(opts, cx, |window, cx| {
                cx.new(|cx| FocusNoteApp::new(window, cx))
            })
            .detach_and_log_err(cx);
        });
}

#[cfg(test)]
mod tests {
    use super::{format_interval_short, parse_custom_interval_min};

    #[test]
    fn test_parse_custom_interval_min() {
        assert_eq!(parse_custom_interval_min("45m"), Some(45));
        assert_eq!(parse_custom_interval_min("1H"), Some(60));
        assert_eq!(parse_custom_interval_min("6h"), Some(360));
        assert_eq!(parse_custom_interval_min("1D"), Some(1440));
        assert_eq!(parse_custom_interval_min("3d"), Some(4320));
        assert_eq!(parse_custom_interval_min("1.5h"), Some(90));
        assert_eq!(parse_custom_interval_min("2天"), Some(2880));
        assert_eq!(parse_custom_interval_min("30"), Some(30));
        assert_eq!(parse_custom_interval_min(""), None);
    }

    #[test]
    fn test_format_interval_short() {
        assert_eq!(format_interval_short(0), "常驻");
        assert_eq!(format_interval_short(15), "15M");
        assert_eq!(format_interval_short(60), "1H");
        assert_eq!(format_interval_short(360), "6H");
        assert_eq!(format_interval_short(1440), "1D");
        assert_eq!(format_interval_short(4320), "3D");
        assert_eq!(format_interval_short(90), "1H30M");
        assert_eq!(format_interval_short(2160), "1D12H");
    }
}
