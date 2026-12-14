# FocusNote Desktop (Rust + GPUI) — Milestone 3

Windows 原生 GPU 渲染客户端骨架，基于 Zed 的 `gpui` 与 `gpui-component` (`1.0.0`)。

## 设计定位
只承载最高频的桌面动作，减少维护成本：
- 全局热键一键呼出 / 隐藏（例如 `Alt + Space`）
- Win32 原生窗口置顶（无需 PowerToys）+ 系统托盘常驻 + 原生 Toast 通知
- 眼前的 1~3 条 TODO（完成 / +15m）+ 随手记极速输入框（回车存、可选同步分发 X / B站 / 网易云）
- 复用 `backend/` 提供的 REST + SSE 接口；低频设置与推送日志留在 `web/` 端管理

## 本地环境要求（Windows）
- Rust toolchain (`rustc` / `cargo` >= 1.85, Edition 2024)
- Visual Studio C++ Build Tools (MSVC)
