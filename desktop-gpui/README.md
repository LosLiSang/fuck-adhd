# fuck-adhd Desktop (Rust + GPUI)

Windows 原生 GPU 渲染桌面端，基于 `gpui-kit` (`gpui` + `gpui-component`)，直连 Go 后端（默认 `http://localhost:3456`，可用 `FUCK_ADHD_URL` 覆盖）。

## 核心特性
- **Windows 系统托盘常驻**：启动后在右下角托盘区驻留图标；点右上角 `✕` 隐藏到托盘（SSE 常驻提醒弹窗继续在后台生效），左键托盘图标呼出窗口，右键菜单可切换悬浮 TODO / 发测试通知 / 彻底退出。
- **原生字体与图标**：UI 正文采用 `Noto Sans SC`，倒计时与等宽徽标采用 `Maple Mono Normal NF CN`；`.exe`、任务栏、托盘均已嵌入自定义图标。
- **「悬浮 TODO」迷你 HUD 模式**：一键缩小为 `368×268` 置顶小窗（Win32 `HWND_TOPMOST`），只保留眼下 1~4 条 TODO 的实时 `MM:SS` 倒计时、`✓` / `+15m` 快捷操作和底部快速钉住输入框；点 `⤢ 展开` 回到完整视图。
- **常驻通知弹窗**：监听 `/api/events` SSE，到点在屏幕右下角弹出不自动消失的橘色提醒卡（`✓ 搞定了` / `+15m 再戳我` / `先收起`）。
- **随手记 + POSSE 分发**：`Ctrl+Enter` 秒存，一键分发至 `X / B站` 并显示状态徽标。

## 本地运行
```bash
# 先确保 Go 后端已在 http://localhost:3456 运行
cd desktop-gpui
cargo run
```
