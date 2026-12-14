mod api;
mod win_topmost;

use std::time::{Duration, SystemTime, UNIX_EPOCH};

use gpui_kit::component::input::{Input, InputEvent, InputState, Textarea, TextareaState};
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::{StyledExt as _, Theme, ThemeMode, TitleBar};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use api::{Memo, Todo};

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

fn format_countdown_mmss(next_remind_at: Option<i64>, interval_min: i64, now: i64) -> (String, bool) {
    let Some(next_at) = next_remind_at else {
        return ("常驻".to_string(), false);
    };
    let diff_ms = next_at - now;
    if diff_ms <= 0 {
        return ("已到期".to_string(), true);
    }
    let total_sec = (diff_ms + 999) / 1000;
    let mins = total_sec / 60;
    let secs = total_sec % 60;
    let urgent = mins < 3;
    let label = if interval_min > 0 {
        format!("{mins:02}:{secs:02} · {interval_min}m")
    } else {
        format!("{mins:02}:{secs:02}")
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

struct FocusNoteApp {
    base_url: String,
    todos: Vec<Todo>,
    memos: Vec<Memo>,
    api_online: bool,
    status_msg: String,
    dark_mode: bool,
    pinned_top: bool,
    floating_hud: bool,
    selected_interval: i64,
    todo_input: Entity<InputState>,
    memo_input: Entity<TextareaState>,
    _subs: Vec<Subscription>,
}

impl FocusNoteApp {
    fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        apply_theme(false, window, cx);

        let todo_input = cx.new(|cx| {
            InputState::new(window, cx).placeholder("眼下只盯 1~3 件… 回车钉住")
        });
        let memo_input = cx.new(|cx| {
            TextareaState::new(window, cx).placeholder("想到什么写什么… 支持 #标签，Ctrl+Enter 秒存")
        });

        let s1 = cx.subscribe_in(&todo_input, window, |this, _, event: &InputEvent, window, cx| {
            if let InputEvent::PressEnter { shift: false, .. } = event {
                this.submit_todo(window, cx);
            }
        });

        let s2 = cx.subscribe_in(&memo_input, window, |this, _, event: &InputEvent, window, cx| {
            if let InputEvent::PressEnter {
                secondary: true, ..
            } = event
            {
                this.submit_memo(window, cx);
            }
        });

        let mut app = Self {
            base_url: api::default_base_url(),
            todos: Vec::new(),
            memos: Vec::new(),
            api_online: false,
            status_msg: "连接后端中…".to_string(),
            dark_mode: false,
            pinned_top: false,
            floating_hud: false,
            selected_interval: 15,
            todo_input,
            memo_input,
            _subs: vec![s1, s2],
        };

        app.refresh_all(cx);

        // 1-second local UI tick for smooth MM:SS countdowns; sync HTTP every 5 ticks
        cx.spawn(async move |this, cx| {
            let mut ticks: u64 = 0;
            loop {
                cx.background_executor().timer(Duration::from_secs(1)).await;
                ticks += 1;
                let ok = this
                    .update(cx, |app, cx| {
                        if ticks.is_multiple_of(5) {
                            app.refresh_all(cx);
                        } else {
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

    fn refresh_all(&mut self, cx: &mut Context<Self>) {
        let base_url = self.base_url.clone();
        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move {
                    let todos = api::fetch_todos(&base_url)?;
                    let memos = api::fetch_memos(&base_url)?;
                    Ok::<_, String>((todos, memos))
                })
                .await;

            let _ = this.update(cx, |app, cx| {
                match result {
                    Ok((todos, memos)) => {
                        app.todos = todos;
                        app.memos = memos;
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
        let interval = self.selected_interval;
        self.todo_input.update(cx, |s, cx| s.set_value("", window, cx));
        self.run_action(cx, "已钉住 TODO", move |base| {
            api::create_todo(&base, &text, interval)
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
        if self.floating_hud {
            self.pinned_top = win_topmost::set_active_window_topmost(true);
            window.resize(size(px(368.), px(268.)));
            self.status_msg = "悬浮 TODO 已开启".to_string();
        } else {
            window.resize(size(px(480.), px(760.)));
            self.status_msg = "已展开完整视图".to_string();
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
            // Draggable Brand / Status area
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
                            .child(if self.floating_hud { "悬浮 TODO" } else { "FocusNote" }),
                    )
                    .when(!self.floating_hud, |d| {
                        d.child(
                            div()
                                .font_family(MONO_FONT)
                                .text_xs()
                                .text_color(p.muted)
                                .child("DRAG"),
                        )
                    }),
            )
            // Controls
            .child(
                div()
                    .h_flex()
                    .items_center()
                    .gap_1()
                    .child(
                        flat_btn(
                            "btn-hud",
                            if self.floating_hud { "⤢ 展开" } else { "悬浮 TODO" },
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
                                "btn-pin",
                                if self.pinned_top { "📌 已顶" } else { "📌 置顶" },
                                if self.pinned_top { p.acid_lime } else { p.surface },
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
                                if self.dark_mode { "白纸" } else { "暗黑" },
                                p.surface,
                                p.ink,
                                p.hover_bg,
                                p.border,
                            )
                            .on_click(cx.listener(|this, _, window, cx| {
                                this.dark_mode = !this.dark_mode;
                                apply_theme(this.dark_mode, window, cx);
                                cx.notify();
                            })),
                        )
                    })
                    .child(
                        flat_btn("btn-min", "—", p.surface, p.ink, p.hover_bg, p.border)
                            .on_click(|_, window, _| window.minimize_window()),
                    )
                    .child(
                        flat_btn("btn-close", "✕", p.surface, p.ink, p.hot_pink, p.border)
                            .on_click(|_, window, _| window.remove_window()),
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
            // Top 1-3 Active TODOs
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
                        let (cd_text, urgent) =
                            format_countdown_mmss(t.next_remind_at, t.remind_interval_min, now);
                        div()
                            .h_flex()
                            .items_center()
                            .justify_between()
                            .gap_2()
                            .bg(p.surface)
                            .border_2()
                            .border_color(if urgent { p.hot_pink } else { p.border })
                            .px_2p5()
                            .py_1p5()
                            .child(
                                div()
                                    .v_flex()
                                    .flex_1()
                                    .min_w_0()
                                    .gap_0p5()
                                    .child(
                                        div()
                                            .text_sm()
                                            .font_weight(FontWeight::BOLD)
                                            .truncate()
                                            .child(t.title.clone()),
                                    )
                                    .child(
                                        div()
                                            .font_family(MONO_FONT)
                                            .text_xs()
                                            .font_weight(FontWeight::BOLD)
                                            .text_color(if urgent { p.hot_pink } else { p.muted })
                                            .child(cd_text),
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
                                            this.run_action(cx, "已完成", move |base| {
                                                api::complete_todo(&base, id)
                                            });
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
                                            this.run_action(cx, "+15M", move |base| {
                                                api::snooze_todo(&base, id, 15)
                                            });
                                        })),
                                    ),
                            )
                    })),
            )
            // Quick-add input row at bottom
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
                        cta_btn("hud-add", "钉住", p.acid_lime, rgb(0x161614).into(), p)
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
            // Overdue Alert Banner (Tangerine)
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
            // Scrollable Workspace Body
            .child(
                div()
                    .v_flex()
                    .flex_1()
                    .min_h_0()
                    .gap_3p5()
                    .overflow_y_scrollbar()
                    // Section 01 / NOW — TODOs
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
                                            .h_flex()
                                            .items_center()
                                            .gap_2()
                                            .child(
                                                div()
                                                    .font_family(MONO_FONT)
                                                    .bg(p.ink)
                                                    .text_color(p.on_ink)
                                                    .px_1p5()
                                                    .py_0p5()
                                                    .text_xs()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child("01 / NOW"),
                                            )
                                            .child(
                                                div()
                                                    .text_base()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child("眼前的事"),
                                            ),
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
                            // TODO Input Row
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
                            // Interval Chips
                            .child(
                                div()
                                    .h_flex()
                                    .flex_wrap()
                                    .gap_1p5()
                                    .items_center()
                                    .children(
                                        [(0, "不提醒"), (15, "15M"), (30, "30M"), (60, "60M")]
                                            .into_iter()
                                            .map(|(mins, label)| {
                                                let active = self.selected_interval == mins;
                                                flat_btn(
                                                    ("chip", mins as u64),
                                                    label,
                                                    if active { p.ink } else { p.slab },
                                                    if active { p.acid_lime } else { p.ink },
                                                    p.hover_bg,
                                                    p.border,
                                                )
                                                .font_family(MONO_FONT)
                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                    this.selected_interval = mins;
                                                    cx.notify();
                                                }))
                                            }),
                                    ),
                            )
                            // TODO Items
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
                                                    .text_sm()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child(t.title.clone()),
                                            )
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .flex_wrap()
                                                    .items_center()
                                                    .justify_between()
                                                    .gap_1p5()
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
                                                                    this.run_action(cx, "已完成", move |base| {
                                                                        api::complete_todo(&base, id)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-snz", id as u64),
                                                                    "+15m",
                                                                    p.surface,
                                                                    p.ink,
                                                                    p.hover_bg,
                                                                    p.border,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已延后 15M", move |base| {
                                                                        api::snooze_todo(&base, id, 15)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-poke", id as u64),
                                                                    "戳",
                                                                    p.surface,
                                                                    p.ink,
                                                                    p.hover_bg,
                                                                    p.border,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已触发提醒", move |base| {
                                                                        api::remind_now(&base, id)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                flat_btn(
                                                                    ("todo-del", id as u64),
                                                                    "删",
                                                                    p.surface,
                                                                    p.muted,
                                                                    p.hot_pink,
                                                                    p.border,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已删除", move |base| {
                                                                        api::delete_todo(&base, id)
                                                                    });
                                                                })),
                                                            ),
                                                    ),
                                            )
                                    })),
                            ),
                    )
                    // Section 02 / STREAM — Memos + POSSE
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
                                            .h_flex()
                                            .items_center()
                                            .gap_2()
                                            .child(
                                                div()
                                                    .font_family(MONO_FONT)
                                                    .bg(p.ink)
                                                    .text_color(p.on_ink)
                                                    .px_1p5()
                                                    .py_0p5()
                                                    .text_xs()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child("02 / STREAM"),
                                            )
                                            .child(
                                                div()
                                                    .text_base()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child("随手记"),
                                            ),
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
                            // Memo Composer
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
                            // Memo Stream Cards
                            .child(
                                div()
                                    .v_flex()
                                    .gap_2()
                                    .children(self.memos.iter().take(20).map(|m| {
                                        let id = m.id;
                                        div()
                                            .v_flex()
                                            .gap_1p5()
                                            .bg(p.slab)
                                            .border_1()
                                            .border_color(p.border)
                                            .p_2p5()
                                            .child(
                                                div()
                                                    .text_sm()
                                                    .line_height(relative(1.55))
                                                    .child(m.content.clone()),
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
                                            .child(
                                                div()
                                                    .h_flex()
                                                    .justify_end()
                                                    .gap_1p5()
                                                    .child(
                                                        flat_btn(
                                                            ("memo-syn", id as u64),
                                                            "分发 ↗",
                                                            p.acid_lime,
                                                            rgb(0x161614).into(),
                                                            p.electric_cyan,
                                                            p.border,
                                                        )
                                                        .font_weight(FontWeight::BOLD)
                                                        .on_click(cx.listener(move |this, _, _, cx| {
                                                            this.run_action(cx, "已触发 POSSE 分发", move |base| {
                                                                api::syndicate_memo(
                                                                    &base,
                                                                    id,
                                                                    &["x", "bilibili"],
                                                                )
                                                            });
                                                        })),
                                                    )
                                                    .child(
                                                        flat_btn(
                                                            ("memo-del", id as u64),
                                                            "删",
                                                            p.surface,
                                                            p.muted,
                                                            p.hot_pink,
                                                            p.border,
                                                        )
                                                        .on_click(cx.listener(move |this, _, _, cx| {
                                                            this.run_action(cx, "已删除", move |base| {
                                                                api::delete_memo(&base, id)
                                                            });
                                                        })),
                                                    ),
                                            )
                                    })),
                            ),
                    ),
            )
            // Bottom Status Line
            .child(
                div()
                    .h_flex()
                    .justify_between()
                    .bg(p.ink)
                    .text_color(p.on_ink)
                    .font_family(MONO_FONT)
                    .px_2p5()
                    .py_1()
                    .text_xs()
                    .child(self.status_msg.clone())
                    .child(self.base_url.clone()),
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
