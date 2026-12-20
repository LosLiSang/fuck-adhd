<div align="center">

<img src="./web/public/icon-192.png" width="96" height="96" alt="fuck-adhd icon" />

# fuck-adhd

给自己写的 ADHD 自救工具：打开就能记、悬浮关不掉、到点连环催、做完当前一步还能约下一回合。

<p>
  <a href="https://github.com/LosLiSang/fuck-adhd/releases">
    <img src="https://img.shields.io/github/v/release/LosLiSang/fuck-adhd?style=flat-square&color=CCFF00&labelColor=111111&logo=github" alt="Release" />
  </a>
  <a href="https://github.com/LosLiSang/fuck-adhd/actions/workflows/ci.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/LosLiSang/fuck-adhd/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&labelColor=111111" alt="CI" />
  </a>
  <a href="./LICENSE">
    <img src="https://img.shields.io/github/license/LosLiSang/fuck-adhd?style=flat-square&color=00F0FF&labelColor=111111" alt="License" />
  </a>
  <a href="https://github.com/LosLiSang/fuck-adhd/stargazers">
    <img src="https://img.shields.io/github/stars/LosLiSang/fuck-adhd?style=flat-square&logo=github&color=FF2A85&labelColor=111111" alt="Stars" />
  </a>
</p>

<p>
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?style=flat-square&logo=go&logoColor=white&labelColor=111111" alt="Go 1.24" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react&logoColor=61DAFB&labelColor=111111" alt="React 19" />
  <img src="https://img.shields.io/badge/Rust-GPUI-DEA584?style=flat-square&logo=rust&logoColor=white&labelColor=111111" alt="Rust GPUI" />
  <img src="https://img.shields.io/badge/Android-Kotlin-7F52FF?style=flat-square&logo=kotlin&logoColor=white&labelColor=111111" alt="Kotlin Compose" />
  <img src="https://img.shields.io/badge/SQLite-Embedded-003B57?style=flat-square&logo=sqlite&logoColor=white&labelColor=111111" alt="SQLite" />
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white&labelColor=111111" alt="Docker" />
</p>

<p>
  <img src="https://skillicons.dev/icons?i=go,ts,react,tailwind,rust,kotlin,sqlite,docker" alt="Tech Stack" />
</p>

</div>

## 为什么写这个

普通待办工具和日记软件用着挺憋屈的：
- **静悄悄躺着没用**：关了窗口或者一按 `Win+D`，马上忘了自己在干嘛，回头又去折腾别的工具了。
- **记东西太麻烦**：静态博客要打开编辑器、写 Markdown、push 部署，等弄完早就没那股劲了，需要打开就能打字、按 `Ctrl+Enter` 就存下来。
- **有些事不是勾选一次就完了**：比如找同事帮忙办件事，自己这边发完消息算告一段落，但过两小时不回头问一句，多半就石沉大海了。

所以干脆自己凑了一套工具：服务端用单个 Go 二进制跑着，Windows 上放一个关不掉的悬浮小窗，手机上装个 PWA 或原生安卓端，到点就弹窗加群消息/邮件一起催。

---

## 现在有的功能

### 🪟 Windows 原生悬浮端（GPUI）
- **像桌面歌词一样挂在屏幕上**：置顶显示、悬浮态隐藏关闭按钮、不进任务栏、`Win+D` 最小化所有窗口也不会把它缩掉。
- **常用顺手快捷键与托盘**：记忆悬浮窗上次拖放位置，全局热键 `Ctrl+Alt+Space` 呼出或收起；右键系统托盘可切换模式、发测试提醒或彻底退出。
- **60 秒防拖延冲刺**：不想动手时点一下 `▶ 60s`，先逼自己干一分钟再说。

### 🔔 多级轰炸与自定义周期
- **周期顺手选**：自带 `15m / 1H / 6H / 1D / 3D` 预设，也支持直接输入 `90m`、`3h`、`2d` 这类自定义时间。
- **逐级加码提醒**：到点先通过 SSE 和桌面右下角常驻弹窗（不自动消失）提醒；一直不理会会按 `Lv.1 → Lv.2 → Lv.3` 升级，连发 **钉钉机器人（支持加签与 `@手机号` 连轰）/ SMTP 邮件提醒（带常用邮箱预设）/ 个人微信通道 / ntfy / Gotify / 飞书 / 企业微信 / Webhook**。

### ⏭ 下一回合（阶段跟进）
- 推进当前这一步（比如「已经发消息让同事处理」），顺手记一句当前进度，选定 `1H / 2H / 6H / 12H / 1D / 3D` 或自定义几小时后再提醒。
- 下回合到点时，弹窗和外部推送里会自动带上「第 N 回合跟进」和上回合留的备注，不至于回头忘了前因后果。

### 📝 随手记与 POSSE 分发
- 打开页面光标直接落在输入框里，`Ctrl+Enter` 秒存；支持 `#标签` 筛选和导出 `.md`。
- 每条随手记支持直接发到 **X / 哔哩哔哩动态 / 网易云音乐动态**（带 DryRun 测试开关和 `/admin` 后台管理页面）。

### 📱 手机端双方案
- **React PWA**（[`web/`](./web)）：手机浏览器打开「添加到主屏幕」即可用，底部单手切换，带 60 秒屏幕常亮冲刺页，支持系统分享（Share Target）直接把网页/文字丢进随手记。
- **原生 Android 客户端源码**（[`android/`](./android)）：Kotlin + Jetpack Compose 编写，支持 WorkManager 通知栏快捷操作（「✓ 搞定了」「+15m 延后」）以及桌面 TODO 小组件，目前仓库提供完整工程源码，可用 Android Studio 或 Gradle 自行编译打包。

---

## 目录结构

| 目录 | 技术栈 | 状态 | 说明 |
| :--- | :--- | :--- | :--- |
| [`backend/`](./backend) | Go 1.24 + SQLite | ✅ 可运行 | REST API、SSE 实时推送、定时调度与升级轰炸网关、POSSE 分发与 `/admin` 后台；静态嵌入前端打包为单二进制 |
| [`web/`](./web) | React 19 + TS + Tailwind v4 | ✅ 可运行 | Neo-Brutalist 风格 Web 界面与移动端 PWA |
| [`desktop-gpui/`](./desktop-gpui) | Rust + GPUI (`gpui-kit`) | ✅ 可运行 | Windows 原生桌面端、悬浮 HUD、系统托盘与常驻通知弹窗 |
| [`android/`](./android) | Kotlin + Jetpack Compose | 📦 提供源码 | 原生手机端、通知栏快捷处理与桌面小组件（仓库内提供源码自行编译） |
| [`deploy/`](./deploy) | Docker + Compose | ✅ 可部署 | 面向服务器（如 `cm1` / `cm2`）的容器化部署配置 |

---

## 快速开始

### 1. 本地源码运行

先构建前端（产物会自动输出并嵌入到 `backend/webdist/dist/`）：

```bash
cd web
pnpm install
pnpm build
```

启动 Go 后端（默认监听 `http://localhost:3456`）：

```bash
cd backend
go test ./...
go run ./cmd/server
```

启动 Windows 原生 GPUI 桌面端：

```bash
cd desktop-gpui
cargo run
```

> Windows 用户也可以直接在 [Releases](https://github.com/LosLiSang/fuck-adhd/releases) 下载编好的 `fuck-adhd-server-windows-amd64.exe` 和 `fuck-adhd-desktop-windows-amd64.exe` 双击或命令行运行。

### 2. Docker Compose 部署

```bash
cd deploy
docker compose up -d --build
```

常用环境变量：
- `DB_PATH`：SQLite 数据库文件路径（容器内默认 `/app/data/fuck-adhd.db`）
- `AUTH_TOKEN`：设置后访问页面和接口需要验证口令
- `ENABLE_SCHEDULER`：多节点共用同一份数据库时，从节点设成 `false` 避免重复推消息
- `FUCK_ADHD_URL`：GPUI 桌面端连接的后端地址，默认 `http://localhost:3456`

如果配合 Caddy / Nginx 反代，建议开启 HTTPS（PWA 安装和通知需要），并对 `/api/events` 关闭代理缓冲以保证 SSE 不断。

---

## Star History

<a href="https://www.star-history.com/#LosLiSang/fuck-adhd&Date">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=LosLiSang/fuck-adhd&type=Date&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=LosLiSang/fuck-adhd&type=Date" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=LosLiSang/fuck-adhd&type=Date" />
 </picture>
</a>

---

## License

基于 [MIT License](./LICENSE) 开源。
