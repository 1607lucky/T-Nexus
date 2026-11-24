# 远程审核 Web 静态页

本目录由桌面进程 `go:embed dist/*` 嵌入，**产物必须入库**（见根目录 `.gitignore` 白名单）。

## 现状

当前以 `dist/` 为权威交付物（单页 + SW + 图标），没有独立源码构建链。修改时：

1. 直接改 `dist/` 下对应文件（`index.html` / `app.js` / `app.css` / `sw.js` 等）
2. 本地用桌面「远程审核」或浏览器打开控制台端口验收
3. 提交前跑：`make webstatic-check`（或 `make check`）

## 约定

- 不要删 `embed.go`
- 图标与 PWA 资源与桌面品牌色保持一致时可复用 `build/icons/`
- 后续若拆出源码工程，在此目录增加 `package.json` + `npm run build`，并把 CI 接到 `make check`

## 自检

```sh
sh scripts/check-webstatic.sh
```
