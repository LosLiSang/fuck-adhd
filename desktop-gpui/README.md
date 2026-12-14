# FocusNote Desktop (Rust + GPUI)

Windows 原生 GPU 渲染桌面端，基于 `gpui-kit` (`gpui` + `gpui-component`) 与 **StyleKit 新野兽派** 视觉风格，直接对接 Go 后端（默认 `http://localhost:3456`，可用 `FOCUS_NOTE_URL` 覆盖）。

## 已实现功能
- **原生 Win32 置顶切换（`📌 置顶`）**：一键设为 `HWND_TOPMOST` 挂在屏幕角落，不依赖 PowerToys。
- **实时联动**：每 5 秒与后端同步，并可与浏览器 React PWA 互补。
- **眼前的事（TODO）**：单行输入 + 回车添加、提醒间隔（不提醒 / 15M / 30M / 60M）、倒计时红标警示、完成 / +15M / 戳一下 / 删除。
- **随手记 + POSSE 分发**：多行输入（`Ctrl+Enter` 秒存）、时间流卡片、一键分发至 `X / B站` 并展示分发状态徽标。
- **白纸 / 暗黑反色切换**。

## 本地运行
```bash
# 先确保 Go 后端已在 http://localhost:3456 运行
cd desktop-gpui
cargo run
```
