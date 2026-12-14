# FocusNote Android (Kotlin + Jetpack Compose) — Milestone 4

在 Phase 1–2 期间，Android 端先使用 `web/` 构建出的 **React PWA**（添加到主屏幕）+ Go 后端的 **ntfy / 飞书 / 企业微信 / 钉钉** 推送兜底锁屏提醒。

后续升级为纯血 Kotlin 原生客户端时，重点解锁 PWA 做不到的能力：
1. **Glance 桌面小组件（Widget）**：直接在手机桌面展示「眼前的事」1~3 条 TODO 与快捷完成按钮。
2. **闹钟级本地强提醒**：`AlarmManager` / `WorkManager` + 前台通知渠道，彻底绕开国产 ROM 杀后台。
3. **系统分享菜单接收器（Share Sheet）**：在其他 App 看到链接/文字时，直接分享进 FocusNote 随手记。
4. **复用 `backend/` API**：共用同一套 `/api/todos`、`/api/memos`、`/api/memos/{id}/syndicate`、`/api/events`。
