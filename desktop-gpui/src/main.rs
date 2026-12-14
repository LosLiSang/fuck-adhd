mod api;
mod win_topmost;

use std::time::{Duration, SystemTime, UNIX_EPOCH};

use gpui_kit::component::input::{Input, InputEvent, InputState, Textarea, TextareaState};
use gpui_kit::component::scroll::ScrollableElement;
use gpui_kit::component::{StyledExt as _, Theme, ThemeMode};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use api::{Memo, Todo};

#[derive(Clone, Copy)]
struct Palette {
    ink: Hsla,
    paper: Hsla,
    slab: Hsla,
    on_ink: Hsla,
    hot_pink: Hsla,
    acid_lime: Hsla,
    electric_cyan: Hsla,
    tangerine: Hsla,
}

fn palette(dark: bool) -> Palette {
    if dark {
        Palette {
            ink: rgb(0xffffff).into(),
            paper: rgb(0x121212).into(),
            slab: rgb(0x0a0a0a).into(),
            on_ink: rgb(0x000000).into(),
            hot_pink: rgb(0xff006e).into(),
            acid_lime: rgb(0xccff00).into(),
            electric_cyan: rgb(0x00d9ff).into(),
            tangerine: rgb(0xff9500).into(),
        }
    } else {
        Palette {
            ink: rgb(0x000000).into(),
            paper: rgb(0xffffff).into(),
            slab: rgb(0xf4f4f4).into(),
            on_ink: rgb(0xffffff).into(),
            hot_pink: rgb(0xff006e).into(),
            acid_lime: rgb(0xccff00).into(),
            electric_cyan: rgb(0x00d9ff).into(),
            tangerine: rgb(0xff9500).into(),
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

fn now_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as i64)
        .unwrap_or(0)
}

fn format_countdown(next_remind_at: Option<i64>, interval_min: i64, now: i64) -> (String, bool) {
    let Some(next_at) = next_remind_at else {
        return ("不定时提醒".to_string(), false);
    };
    let diff = next_at - now;
    if diff <= 0 {
        return ("已到期 · 马上提醒".to_string(), true);
    }
    let mins = (diff + 59_999) / 60_000;
    if mins <= 1 {
        return ("即将提醒 (<1M)".to_string(), true);
    }
    let suffix = if interval_min > 0 {
        format!(" · 每{interval_min}M")
    } else {
        String::new()
    };
    (format!("{mins}M 后提醒{suffix}"), mins <= 3)
}

fn nb_btn(
    id: impl Into<ElementId>,
    label: impl Into<SharedString>,
    bg: Hsla,
    fg: Hsla,
    p: Palette,
) -> Stateful<Div> {
    let ink = p.ink;
    let acid = p.acid_lime;
    div()
        .id(id)
        .cursor_pointer()
        .px_2p5()
        .py_1()
        .bg(bg)
        .text_color(fg)
        .border_2()
        .border_color(ink)
        .shadow(vec![hard_shadow(ink, 3.)])
        .text_xs()
        .font_weight(FontWeight::BOLD)
        .hover(move |s| {
            s.bg(acid)
                .text_color(rgb(0x000000))
                .shadow(vec![hard_shadow(ink, 5.)])
        })
        .active(|s| s.shadow(vec![]))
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
    selected_interval: i64,
    todo_input: Entity<InputState>,
    memo_input: Entity<TextareaState>,
    _subs: Vec<Subscription>,
}

impl FocusNoteApp {
    fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        Theme::change(ThemeMode::Light, Some(window), cx);

        let todo_input = cx.new(|cx| InputState::new(window, cx).placeholder("眼下只盯 1~3 件… 回车钉住"));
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
            selected_interval: 15,
            todo_input,
            memo_input,
            _subs: vec![s1, s2],
        };

        app.refresh_all(cx);

        // Background 5s sync loop so browser PWA & GPUI stay in sync
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor().timer(Duration::from_secs(5)).await;
                let ok = this
                    .update(cx, |app, cx| {
                        app.refresh_all(cx);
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
}

impl Render for FocusNoteApp {
    fn render(&mut self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let p = palette(self.dark_mode);
        let now = now_ms();
        let open_count = self.todos.iter().filter(|t| t.status == "open").count();
        let overdue_todo = self
            .todos
            .iter()
            .find(|t| t.status == "open" && t.next_remind_at.is_some_and(|ts| ts <= now))
            .cloned();

        div()
            .v_flex()
            .size_full()
            .bg(p.slab)
            .text_color(p.ink)
            .p_3()
            .gap_3()
            // 1. Top Black Brutal Status Strip
            .child(
                div()
                    .h_flex()
                    .items_center()
                    .justify_between()
                    .gap_2()
                    .bg(p.ink)
                    .text_color(p.on_ink)
                    .border_2()
                    .border_color(p.ink)
                    .px_2p5()
                    .py_1p5()
                    .child(
                        div()
                            .h_flex()
                            .items_center()
                            .gap_2()
                            .text_xs()
                            .font_weight(FontWeight::BOLD)
                            .child(
                                div()
                                    .w(px(10.))
                                    .h(px(10.))
                                    .border_1()
                                    .border_color(p.on_ink)
                                    .bg(if self.api_online { p.acid_lime } else { p.hot_pink }),
                            )
                            .child(if self.api_online {
                                format!("LIVE · T:{} · M:{}", open_count, self.memos.len())
                            } else {
                                "API // OFFLINE".to_string()
                            }),
                    )
                    .child(
                        div()
                            .h_flex()
                            .items_center()
                            .gap_1p5()
                            .child(
                                nb_btn(
                                    "btn-pin",
                                    if self.pinned_top { "📌 已置顶" } else { "📌 置顶" },
                                    if self.pinned_top { p.acid_lime } else { p.paper },
                                    if self.pinned_top { rgb(0x000000).into() } else { p.ink },
                                    p,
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
                                nb_btn("btn-refresh", "↻", p.paper, p.ink, p).on_click(
                                    cx.listener(|this, _, _, cx| {
                                        this.status_msg = "刷新中…".to_string();
                                        this.refresh_all(cx);
                                    }),
                                ),
                            )
                            .child(
                                nb_btn(
                                    "btn-theme",
                                    if self.dark_mode { "白纸" } else { "暗黑" },
                                    p.paper,
                                    p.ink,
                                    p,
                                )
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.dark_mode = !this.dark_mode;
                                    Theme::change(
                                        if this.dark_mode {
                                            ThemeMode::Dark
                                        } else {
                                            ThemeMode::Light
                                        },
                                        Some(window),
                                        cx,
                                    );
                                    cx.notify();
                                })),
                            ),
                    ),
            )
            // 2. Optional Overdue Alert Banner (Tangerine)
            .when_some(overdue_todo, |this, due| {
                let due_id = due.id;
                this.child(
                    div()
                        .v_flex()
                        .gap_2()
                        .bg(p.tangerine)
                        .text_color(rgb(0x000000))
                        .border_2()
                        .border_color(p.ink)
                        .shadow(vec![hard_shadow(p.ink, 5.)])
                        .p_2p5()
                        .child(
                            div()
                                .h_flex()
                                .items_center()
                                .gap_2()
                                .child(
                                    div()
                                        .bg(rgb(0x000000))
                                        .text_color(rgb(0xffffff))
                                        .px_1p5()
                                        .py_0p5()
                                        .text_xs()
                                        .font_weight(FontWeight::BOLD)
                                        .child("ALERT"),
                                )
                                .child(
                                    div()
                                        .text_sm()
                                        .font_weight(FontWeight::BOLD)
                                        .child(due.title),
                                ),
                        )
                        .child(
                            div()
                                .h_flex()
                                .gap_2()
                                .child(
                                    nb_btn("alert-done", "搞定了", p.acid_lime, rgb(0x000000).into(), p)
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            this.run_action(cx, "已完成", move |base| {
                                                api::complete_todo(&base, due_id)
                                            });
                                        })),
                                )
                                .child(
                                    nb_btn("alert-snooze", "+15M", p.paper, p.ink, p).on_click(
                                        cx.listener(move |this, _, _, cx| {
                                            this.run_action(cx, "已延后 15 分钟", move |base| {
                                                api::snooze_todo(&base, due_id, 15)
                                            });
                                        }),
                                    ),
                                ),
                        ),
                )
            })
            // 3. Scrollable Workspace Body
            .child(
                div()
                    .v_flex()
                    .flex_1()
                    .min_h_0()
                    .gap_3()
                    .overflow_y_scrollbar()
                    // Section 01 / NOW — TODOs
                    .child(
                        div()
                            .v_flex()
                            .gap_2p5()
                            .bg(p.paper)
                            .border_2()
                            .border_color(p.ink)
                            .shadow(vec![hard_shadow(p.ink, 6.)])
                            .p_3()
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .pb_2()
                                    .border_b_2()
                                    .border_color(p.ink)
                                    .child(
                                        div()
                                            .h_flex()
                                            .items_center()
                                            .gap_2()
                                            .child(
                                                div()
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
                                                    .font_weight(FontWeight::BLACK)
                                                    .child("眼前的事"),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .bg(p.electric_cyan)
                                            .text_color(rgb(0x000000))
                                            .border_2()
                                            .border_color(p.ink)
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
                                            .bg(p.paper)
                                            .border_2()
                                            .border_color(p.ink)
                                            .child(Input::new(&self.todo_input).appearance(false)),
                                    )
                                    .child(
                                        nb_btn(
                                            "btn-add-todo",
                                            "添加",
                                            p.acid_lime,
                                            rgb(0x000000).into(),
                                            p,
                                        )
                                        .on_click(cx.listener(|this, _, window, cx| {
                                            this.submit_todo(window, cx);
                                        })),
                                    ),
                            )
                            // Reminder Interval Chips
                            .child(
                                div()
                                    .h_flex()
                                    .flex_wrap()
                                    .gap_1p5()
                                    .items_center()
                                    .children([(0, "不提醒"), (15, "15M"), (30, "30M"), (60, "60M")].into_iter().map(
                                        |(mins, label)| {
                                            let active = self.selected_interval == mins;
                                            nb_btn(
                                                ("chip", mins as u64),
                                                label,
                                                if active { p.ink } else { p.paper },
                                                if active { p.acid_lime } else { p.ink },
                                                p,
                                            )
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.selected_interval = mins;
                                                cx.notify();
                                            }))
                                        },
                                    )),
                            )
                            // TODO Cards
                            .child(
                                div()
                                    .v_flex()
                                    .gap_2()
                                    .when(self.todos.is_empty(), |d| {
                                        d.child(
                                            div()
                                                .bg(p.slab)
                                                .border_2()
                                                .border_color(p.ink)
                                                .p_2p5()
                                                .text_xs()
                                                .child("暂无待办，只放眼下最要紧的 1~3 件就好。"),
                                        )
                                    })
                                    .children(self.todos.iter().map(|t| {
                                        let id = t.id;
                                        let (cd_text, urgent) =
                                            format_countdown(t.next_remind_at, t.remind_interval_min, now);
                                        div()
                                            .v_flex()
                                            .gap_1p5()
                                            .bg(p.paper)
                                            .border_2()
                                            .border_color(p.ink)
                                            .shadow(vec![hard_shadow(
                                                if urgent { p.hot_pink } else { p.ink },
                                                if urgent { 5. } else { 3. },
                                            )])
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
                                                            .border_1()
                                                            .border_color(p.ink)
                                                            .px_1p5()
                                                            .py_0p5()
                                                            .text_xs()
                                                            .font_weight(FontWeight::BOLD)
                                                            .bg(if urgent { p.hot_pink } else { p.slab })
                                                            .text_color(if urgent {
                                                                rgb(0xffffff).into()
                                                            } else {
                                                                p.ink
                                                            })
                                                            .child(cd_text),
                                                    )
                                                    .child(
                                                        div()
                                                            .h_flex()
                                                            .gap_1()
                                                            .child(
                                                                nb_btn(
                                                                    ("todo-done", id as u64),
                                                                    "完成",
                                                                    p.acid_lime,
                                                                    rgb(0x000000).into(),
                                                                    p,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已完成", move |base| {
                                                                        api::complete_todo(&base, id)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                nb_btn(
                                                                    ("todo-snooze", id as u64),
                                                                    "+15M",
                                                                    p.paper,
                                                                    p.ink,
                                                                    p,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已延后 15M", move |base| {
                                                                        api::snooze_todo(&base, id, 15)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                nb_btn(
                                                                    ("todo-poke", id as u64),
                                                                    "戳",
                                                                    p.paper,
                                                                    p.ink,
                                                                    p,
                                                                )
                                                                .on_click(cx.listener(move |this, _, _, cx| {
                                                                    this.run_action(cx, "已触发提醒", move |base| {
                                                                        api::remind_now(&base, id)
                                                                    });
                                                                })),
                                                            )
                                                            .child(
                                                                nb_btn(
                                                                    ("todo-del", id as u64),
                                                                    "删",
                                                                    p.paper,
                                                                    p.ink,
                                                                    p,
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
                            .bg(p.paper)
                            .border_2()
                            .border_color(p.ink)
                            .shadow(vec![hard_shadow(p.ink, 6.)])
                            .p_3()
                            .child(
                                div()
                                    .h_flex()
                                    .items_center()
                                    .justify_between()
                                    .pb_2()
                                    .border_b_2()
                                    .border_color(p.ink)
                                    .child(
                                        div()
                                            .h_flex()
                                            .items_center()
                                            .gap_2()
                                            .child(
                                                div()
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
                                                    .font_weight(FontWeight::BLACK)
                                                    .child("随手记"),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .bg(p.electric_cyan)
                                            .text_color(rgb(0x000000))
                                            .border_2()
                                            .border_color(p.ink)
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
                                    .border_2()
                                    .border_color(p.ink)
                                    .p_2p5()
                                    .child(
                                        div()
                                            .bg(p.paper)
                                            .border_2()
                                            .border_color(p.ink)
                                            .child(
                                                Textarea::new(&self.memo_input)
                                                    .appearance(false)
                                                    .h(px(86.)),
                                            ),
                                    )
                                    .child(
                                        div()
                                            .h_flex()
                                            .items_center()
                                            .justify_between()
                                            .child(
                                                div()
                                                    .text_xs()
                                                    .font_weight(FontWeight::BOLD)
                                                    .child("CTRL+ENTER 秒存"),
                                            )
                                            .child(
                                                nb_btn("btn-save-memo", "存下这条 ↗", p.ink, p.on_ink, p)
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
                                            .bg(p.paper)
                                            .border_2()
                                            .border_color(p.ink)
                                            .shadow(vec![hard_shadow(p.ink, 3.)])
                                            .p_2p5()
                                            .child(
                                                div()
                                                    .text_sm()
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
                                                                .border_1()
                                                                .border_color(p.ink)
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
                                                                    rgb(0x000000)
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
                                                        nb_btn(
                                                            ("memo-syn", id as u64),
                                                            "分发 ↗",
                                                            p.acid_lime,
                                                            rgb(0x000000).into(),
                                                            p,
                                                        )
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
                                                        nb_btn(
                                                            ("memo-del", id as u64),
                                                            "删",
                                                            p.paper,
                                                            p.ink,
                                                            p,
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
                    .px_2p5()
                    .py_1()
                    .text_xs()
                    .font_weight(FontWeight::BOLD)
                    .child(self.status_msg.clone())
                    .child(self.base_url.clone()),
            )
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
                    size(px(460.), px(780.)),
                    cx,
                )),
                titlebar: Some(TitlebarOptions {
                    title: Some("FocusNote · GPUI".into()),
                    ..Default::default()
                }),
                ..Default::default()
            };
            gpui_kit::open_window(opts, cx, |window, cx| {
                cx.new(|cx| FocusNoteApp::new(window, cx))
            })
            .detach_and_log_err(cx);
        });
}
