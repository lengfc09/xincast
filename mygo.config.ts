import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "馨Cast",
  identifier: "com.ben.xincast",
  version: "0.2.3",
  updates: {
    // 密钥轮换过渡期（见 AGENTS.md「密钥」）：构建期强校验钥对匹配，故这里
    // 仍写旧公钥、旧钥签发；二进制内嵌的新公钥由 MYGO_LDFLAGS -X 覆盖
    // （packageUpdateKey）。过渡期结束后本字段换新公钥、新钥签发。
    publicKey: "fB+vAfKQpqgFAK43VytOUQTpXdyzkzk3atd9nuGvkoQ=",
    github: "lengfc09/xincast",
  },
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // Phones: `mygo dev -platform ios` and `-platform android` run the app on a
  // simulator, an emulator or a device (`mygo devices` lists them, and
  // `mygo doctor` tells what is missing). What devices and stores need:
  // ios: { team: "ABCDE12345", infoPlist: { NSCameraUsageDescription: "Scan receipts." } },
  // android: { keystore: "upload.jks", keyAlias: "upload", permissions: ["CAMERA"] },
});
