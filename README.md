# 馨Cast / XinCast

Windows 版 Apple Podcasts 客户端，界面采用玻璃拟态设计。Built with [MyGo](https://mygo.run) (Go + WebView2)。

A native Windows Apple Podcasts client with a glass-morphism UI, built with Go and the system WebView2 — no Electron, no developer backend.

## 功能 / Features

| English | 中文 |
|---|---|
| Browse featured content, charts, shows, and episodes. | 浏览精选内容、榜单、节目和单集。 |
| Search podcast shows and episodes. | 搜索播客节目和单集。 |
| Sign in through Apple's official web login; follows, saved episodes and playback progress sync with your Apple account. | 通过 Apple 官方网页登录；关注、收藏和播放进度与 Apple 账户同步。 |
| Background playback with speed control, queue management, sleep timers, and system media keys (SMTC). | 后台播放，支持倍速、待播队列、睡眠定时和系统媒体键。 |
| Two player layouts: a clean cover view and a spinning vinyl record with an engraved rose motif and falling petals (adjustable petal count). | 双播放器界面：简洁封面视图 / 旋转黑胶唱片（玫瑰纹 + 飘落花瓣，花瓣数量可调）。 |
| Seek by dragging the progress bars — the full player and the mini player bar are both fully interactive. | 进度条可点击拖动：全屏播放器与底部播放条均可直接拖拽定位。 |
| System tray with close-to-tray; double-click the tray icon to show or hide the window. | 托盘常驻，关窗入托盘；双击托盘图标显示/隐藏主窗口。 |
| Signed auto-updates: the app checks GitHub Releases on launch and installs new versions on request. | 签名自动更新：启动时检查 GitHub Releases，一键安装新版本（Ed25519 验签）。 |
| Follow the system theme, or choose light / dark manually. Glass UI with artwork-driven ambient glow. | 跟随系统主题或手动选择浅色/深色。玻璃界面 + 封面取色氛围光。 |
| Progress resumes across devices via Apple's cloud. | 播放进度通过 Apple 云端跨设备续播。 |

## 界面 / Screenshots

| 主页 / Home | 播放器·黑胶 / Vinyl player |
|---|---|
| ![Home](docs/screenshots/home.png) | ![Vinyl player](docs/screenshots/player_vinyl.png) |

| 播放器·封面 / Cover player | 播放队列 / Queue |
|---|---|
| ![Cover player](docs/screenshots/player_cover.png) | ![Queue](docs/screenshots/queue.png) |

## 下载 / Download

见 [Releases](../../releases/latest)：

- **便携版 / Portable**：`xin-cast-*-windows-portable.zip` — 解压后双击 `馨Cast.exe` 即用，无需安装。
- **安装包 / Installer**：`xin-cast-setup-*-amd64.exe` — 标准安装（开始菜单/桌面快捷方式）。
- 两种形态都支持应用内自动更新。

Requires the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)（Windows 11 自带；Windows 10 一般已预装）。

> **首次运行提示"Windows 已保护你的电脑"？** 这是 SmartScreen 对未购买商业代码签名证书应用的正常拦截。点"更多信息"→"仍要运行"即可，仅首次需要。
>
> First run shows a SmartScreen warning because the app has no commercial code-signing certificate. Click "More info" → "Run anyway" — only needed once.

## 构建 / Build

Requirements: Go 1.27+，Bun。

```bash
bun install
bun run dev     # 开发（热更新）
bun run build   # 打包：build/windows-amd64/馨Cast.exe + 安装包
```

发布（含签名自动更新产物）需要 `MYGO_UPDATER_PRIVATE_KEY`（Ed25519 私钥，不入库）：

```bash
MYGO_UPDATER_PRIVATE_KEY=*** bunx mygo-cli build -upload   # 上传 draft release
```

## 隐私 / Privacy

- 登录在 Apple 的官方 HTTPS 页面完成；密码不经过任何开发者服务器。
- `media-user-token` 只在本机 WebView2 会话与 Apple 之间使用，不会发送到别处。
- 播放进度写入你自己的 Apple 账户（Apple 的 playback-positions 接口）。
- 无遥测、无统计、无开发者后端。

## 限制 / Limitations

Apple Podcasts 使用的 API 未公开文档，可能随时变化。暂不支持付费/保护媒体、文字稿、章节、长期登录续期和跨设备进度冲突处理。

## 致谢 / Credits

- [Castflow](https://github.com/lljszzc/Castflow)（MIT）— 架构与 API 处理的参考来源
- [MyGo](https://mygo.run) — Go 桌面应用框架

## License

MIT © 2026 Ben
