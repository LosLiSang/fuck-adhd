# fuck-adhd

专为 ADHD 脑设计的 **零摩擦随手记 + 常驻 TODO 强提醒 + 悬浮 HUD + POSSE 社交一键分发** 系统。

## 架构路线

| 目录 | 技术栈 | 状态 | 职责 |
| :--- | :--- | :--- | :--- |
| [`backend/`](./backend) | **Go 1.24 + SQLite (`modernc.org/sqlite`)** | ✅ 可运行 | 核心 API、SSE 实时推送、原子定时调度、多通道通知网关（ntfy/Gotify/飞书/企微/钉钉/Webhook）、POSSE 分发引擎，内嵌 `web/` 静态资源单二进制运行 |
| [`web/`](./web) | **React 19 + TypeScript + Tailwind v4 PWA** | ✅ 可运行 | StyleKit 新野兽派（Neo-Brutalist）极简前端，兼作桌面 Web 端与 Android 过渡期 PWA |
| [`desktop-gpui/`](./desktop-gpui) | **Rust + GPUI (`gpui-component`)** | ✅ 可运行 | Windows 原生 GPU 渲染悬浮 TODO 浮窗、系统托盘常驻、右下角常驻提醒弹窗 |
| [`android/`](./android) | **Kotlin + Jetpack Compose** | 📋 Milestone 4 规划 | Android 原生桌面小组件（Glance）与闹钟级本地提醒 |
| [`deploy/`](./deploy) | **Docker Multi-Stage + Compose** | ✅ 可部署 | 面向 `cm1` / `cm2` 生产环境的容器化部署配置 |

## 本地运行

### 1. 构建前端（输出自动嵌入 `backend/webdist/dist/`）
```bash
cd web
pnpm install
pnpm build
```

### 2. 测试并启动 Go 后端
```bash
cd backend
go test -v ./...
go run ./cmd/server
```

### 3. 启动 Windows 原生 GPUI 桌面端
```bash
cd desktop-gpui
cargo run
```

浏览器打开 `http://localhost:3456`：
- **眼前的事（TODO）**：默认固定在左侧，支持自定义分钟数循环提醒；到点通过 SSE 常驻弹窗 + 提示音 + 外部通道同步戳你。
- **随手记（Memo）**：打开即聚焦输入，`Ctrl+Enter` 秒存，支持 `#标签` 筛选与 Markdown 导出。
- **POSSE 分发 ↗**：每条随手记支持一键分发至 **X (Twitter) / 哔哩哔哩动态 / 网易云音乐动态**（在「推送设置 → POSSE 社交分发」填入各平台 Bridge 适配器地址，未填时默认开启本地模拟模式方便测试）。

## `cm1` / `cm2` 部署提示

1. 使用 [`deploy/Dockerfile`](./deploy/Dockerfile) 与 [`deploy/docker-compose.yml`](./deploy/docker-compose.yml) 构建单镜像。
2. 前置 Caddy / Nginx 开启 **HTTPS**（PWA 安装与浏览器通知必需），SSE 路径 `/api/events` 建议关闭代理缓冲。
3. 设置 `AUTH_TOKEN` 开启登录口令保护；双机共享数据库时，副节点设 `ENABLE_SCHEDULER=false` 防止重复推送。
