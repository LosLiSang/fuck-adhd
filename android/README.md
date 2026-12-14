# fuck-adhd Android（原生 Kotlin + Jetpack Compose + PWA 双端方案）

## 方案 A：原生 Android 客户端（`android/`）

已实现完整原生 Kotlin + Jetpack Compose 客户端（StyleKit Neo-Brutalist 风格）：
- **眼前的事（TODO + `15M / 1H / 6H / 1D / 3D / 自定义` + `▶ 60s` 微冲刺）**：自带震动反馈与一键 `🔥 轰炸`。
- **随手记 + 系统分享接收（Share Sheet）**：在任何 App 点「分享」选择 `fuck-adhd`，自动填入草稿并支持草稿断电保护；支持一键分发 `→X / →B站 / →网易云`。
- **锁屏常驻强提醒（WorkManager + `NotificationCompat`）**：到期弹窗带 `✓ 搞定了`、`+15m 延后` 快捷按钮，无需打开 App 即可处理。
- **Android 桌面小组件（Widget）**：在手机桌面长按添加「眼前的事 (TODO)」小组件，直接看眼下 1~3 件事。

### 获取安装包（APK）或本地编译
1. 本地使用 Android Studio 打开 `android/` 目录直接 Run / Build APK，或安装 JDK 17 + Gradle 8.9 后执行：
   ```bash
   cd android
   gradle testDebugUnitTest assembleDebug
   ```
2. 如需开启 GitHub Actions 自动编译 APK，可运行 `gh auth refresh -h github.com -s workflow` 授权 `workflow` 权限后，在 `.github/workflows/ci.yml` 中追加以下 Job（即自动产出 `fuck-adhd-android-debug-apk`）：
   ```yaml
   android:
     runs-on: ubuntu-latest
     defaults:
       run:
         working-directory: android
     steps:
       - uses: actions/checkout@v4
       - uses: actions/setup-java@v4
         with:
           distribution: temurin
           java-version: '17'
       - uses: gradle/actions/setup-gradle@v4
         with:
           gradle-version: '8.9'
       - run: gradle testDebugUnitTest assembleDebug
       - uses: actions/upload-artifact@v4
         with:
           name: fuck-adhd-android-debug-apk
           path: android/app/build/outputs/apk/debug/app-debug.apk
   ```
3. 打开 App 进入右下角「⚙ 设置」，将后端地址设为你的服务器/局域网 IP（例如 `http://192.168.x.x:3456` 或部署后的域名）。

---

## 方案 B：免安装 React PWA（`web/`）
手机浏览器访问服务地址 → **添加到主屏幕**：
- 底部拇指优先三栏切换（`☑ 眼前` / `🎯 专注` 单任务 60 秒屏幕常亮冲刺 / `✎ 随手记`）。
- 支持 Android PWA Share Target（浏览器/其他 App 分享网页直接进随手记）与主屏幕图标长按快捷入口。
