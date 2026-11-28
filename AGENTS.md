# 馨Cast（Windows 版 Apple Podcasts 客户端）— agent handoff

MyGo (Go + WebView2) 桌面应用，Web 前端（Vite + TypeScript，无框架）。数据源为
Apple Podcasts 网页版同款 amp-api（未公开接口，可能随时变化）。

## 构建与运行

- Go 1.27+（`D:\hermes\tools\go` 便携版，未进系统 PATH），Bun（前端工具链）
- 国内网络：Go 依赖用 `GOPROXY=https://goproxy.cn,direct`；bun/curl 走系统代理
  `127.0.0.1:7890`（读注册表 `HKCU\...\Internet Settings`，程序内已自动读取）
- 开发：`bun run dev`（mygo dev 热重建 + Vite 热更新）。**注意：改 .go 文件触发的
  重建会让 mygo dev 误判为用户退出并结束会话**，改完 Go 代码重新跑 `bun run dev`
- 测试：`go test .`（fixture 单测）；`LIVE=1 go test . -run Live -v` 真实网络 smoke
- 打包：`bun run build` → `build/windows-amd64/windowspodcast.exe`（单文件绿色版）
  和 `windowspodcast-setup-*.exe`（NSIS 安装包）

## 结构

- `api.go`：Apple amp-api 客户端（移植自 Castflow Api.kt，MIT）。Bearer 运行时从
  官方网页 JS 资产中发现（ensureBearer），不硬编码；只允许请求
  amp-api.podcasts.apple.com / podcasts.apple.com 两个 host。系统代理：环境变量
  优先，Windows 读注册表，macOS 走 mygo netproxy
- `service.go`：`PodcastService` 绑定服务（前端唯一入口）+ 登录窗口流程
- `nowplaying_bridge.go`：系统媒体桥（macOS 用 mygo.NowPlaying/媒体键），
  Windows 上整体 no-op（SMTC 仍由 mediaSession 驱动）。macOS 构建见 docs/macos.md。
  macOS 侧五项验证已全部通过（2026-11-28：登录流/媒体键/音频/云同步/退出语义）
- 已定决策：窗口按钮保持右上角自定义样式，不换 macOS 红绿灯，两平台 UI 不分叉；
  发布暂用 ad-hoc 签名自用，不上 Apple 签名/公证（mygo.config.ts 不加 macos 配置）
- `progress.go`：本地进度（recordedAtTimestamp 取新合并）、队列持久化、设置
- `src/main.ts`：全部 UI（玻璃拟态、路由、播放器、队列面板）
- `src/mygo.ts`：`mygo generate` 生成，勿手改

## 改动纪律

- **凭据**：media-user-token 只从 `mygo.Cookies` 读取并只发往 Apple；不打印、
  不入库、不进日志。用户只能在 Apple 官方 HTTPS 页面登录（OnWillNavigate 已限制
  *.apple.com）
- 不要硬编码 bearer token 或把它写进任何文件
- `mygo generate` 后跑 `bunx tsc --noEmit` 确认类型；UI 改动用 CDP 验证
  （`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222`，
  脚本见 `D:\hermes\temp\cdp.mjs`）
- 播放控件状态以 audio 元素事件为准，不要轮询 currentTime 当状态机
- 用户数据在 `%APPDATA%\windowspodcast Dev\`（开发）/ `%APPDATA%\windowspodcast\`（成品）

## 未完成（roadmap）

- 系统媒体控制（SMTC）/ 媒体键、托盘最小化、全局快捷键
- 睡眠定时、下载离线、封面取色到窗口背景的更精细动效
- 长期 auth 续期、跨设备进度冲突（Apple 侧限制）
- 磨砂胶囊/列表行式的进一步 Apple 化打磨（当前为卡片式列表）
