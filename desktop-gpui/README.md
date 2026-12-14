# FocusNote Desktop (Rust + GPUI)

Windows 原生 GPU 渲染桌面端，基于 `gpui-kit` (`gpui` + `gpui-component`)，直连 Go 后端（默认 `http://localhost:3456`，可用 `FOCUS_NOTE_URL` 覆盖）。

## 核心特性
- **原生字体**：UI 正文采用 `Noto Sans SC`，倒计时与等宽徽标采用 `Maple Mono Normal NF CN`。
- **无边框一体化标题栏**：支持直接拖拽移动、最小化、关闭。
- **「悬浮 TODO」迷你 HUD 模式**：一键缩小为 `368×268` 置顶小窗（Win32 `HWND_TOPMOST`），只保留眼下 1~4 条 TODO 的实时 `MM:SS` 倒计时、`✓` / `+15m` 快捷操作和底部快速钉住输入框；点 `⤢ 展开` 回到完整视图。
- **随手记 + POSSE 分发**：`Ctrl+Enter` 秒存，一键分发至 `X / B站` 并显示状态徽标。
- **白纸 / 暗黑反色切换**。

## 本地运行
```bash
# 先确保 Go 后端已在 http://localhost:3456 运行
cd desktop-gpui
cargo run
```
