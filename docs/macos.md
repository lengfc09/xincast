# macOS 构建与验证

Windows 之外的 macOS 版在 Mac 上构建（WKWebView + cgo，无法从 Windows 交叉编译）。
代码层面的移植已在 Windows 侧完成并验证编译，下面的步骤在 Mac 上执行。

## 前置

- Xcode Command Line Tools：`xcode-select --install`
- Go 1.27+（`brew install go`）、Bun（`npm i -g bun`）
- 同步代码：git clone 或直接拷贝整个目录（`node_modules` 不用拷，`bun install` 重建）

## 开发与构建

```sh
bun install
bun run dev    # mygo dev：开发构建，自动用钥匙串里的 Apple Development 身份签名
bun run build  # 产物在 build/darwin-arm64/：馨Cast.app + xin-cast-<版本>-arm64.dmg（默认 ad-hoc 签名）
```

## 平台差异（已在代码中处理）

- **系统代理**：api.go 的 systemProxy 先看 `HTTPS_PROXY`/`ALL_PROXY` 环境变量，
  再走 mygo netproxy 读 macOS 系统代理（含 PAC）。Windows 路径（注册表）不变。
- **媒体键 / 系统"正在播放"**：WKWebView 不集成 navigator.mediaSession，
  由 nowplaying_bridge.go 通过 mygo.NowPlaying 驱动 MPNowPlayingInfoCenter，
  媒体键命令经 `Media` 事件回到前端。Windows 侧整个桥是 no-op（SMTC 仍由
  WebView2 的 mediaSession 驱动），两边不冲突。
- **窗口与退出**：关闭按钮仍是隐藏到托盘（与 Windows 一致）；Dock 点击在无可见
  窗口时重新显示主窗口；Cmd+Q / 系统菜单退出是真正退出（OnBeforeQuit 置位）。
- **托盘**：macOS 上左键弹出菜单；Windows 上仍是左键双击切换窗口、右键菜单。

## 在 Mac 上重点验证

> ✅ 2026-11-28 Mac 侧五项已全部验证通过（登录流 / 媒体键与控制中心 / 音频 /
> 云同步 round-trip / 退出语义）。以下清单留作回归参考。

1. 登录流：Apple commerce iframe + media-user-token cookie 在 WKWebView 里
   是否完整走通（CookieNames() 只看 name@domain）
2. 媒体键（F8/耳机键）与控制中心"正在播放"卡片：播放/暂停/上一首/下一首/进度
3. HTML5 audio 正常出声、锁屏/切换 Space 不中断
4. 云同步 round-trip（play → pause → 杀进程 → 重开 → 续播位置一致）
5. Cmd+Q 真退出、关闭按钮进托盘、Dock 点击唤回

## 发布（有 Apple Developer 账号再做）

> 当前决策：暂不上签名/公证，ad-hoc 自用（右键打开绕过 Gatekeeper）。
> 以下配置留待对外发布时启用。

mygo.config.ts 加：

```ts
macos: {
  signingIdentity: "Developer ID Application: <名字> (<TEAMID>)",
  notarize: { keychainProfile: "<notarytool store-credentials 的 profile 名>" },
},
```

否则未签名的 .app/.dmg 会被 Gatekeeper 拦截（右键打开可绕过，仅适合自己用）。
`slug` 保持 `xin-cast` 不要改：Windows 自动更新的产物命名同样用它。
