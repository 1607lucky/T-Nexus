.PHONY: dev build dmg clean install-deps frontend-deps test fmt lint check docs-check webstatic-check version frontend-lint frontend-size

# 开发模式（不写回版本文件）
dev:
	@echo "启动开发模式..."
	@./dev.sh

# 构建应用（会 --apply 同步版本）
build:
	@echo "构建应用..."
	@./build.sh

# 打包 macOS DMG 安装包 → dist/T-Nexus-{version}-MacOS-{arch}.dmg
dmg:
	@chmod +x ./scripts/package-dmg.sh
	@./scripts/package-dmg.sh

# 清理构建与本地产物（不删 node_modules，避免每次重装）
clean:
	@echo "清理构建产物..."
	@rm -rf build/bin/
	@rm -rf frontend/dist/
	@rm -rf frontend/node_modules/.vite
	@rm -rf dist/
	@rm -rf .gocache/
	@echo "完成（保留 frontend/node_modules；需要全清可 make clean-all）"

# 更彻底的清理（含前端依赖）
clean-all: clean
	@rm -rf frontend/node_modules/

# 安装所有依赖
install-deps: frontend-deps
	@echo "安装 Go 依赖..."
	@go mod tidy

# 安装前端依赖
frontend-deps:
	@echo "安装前端依赖..."
	@cd frontend && npm install

# 查看当前版本号（APP_VERSION > 最近的 git tag > wails.json）
version:
	@sh scripts/version.sh

# 运行测试（与 CI go-check 同范围，不含 app GUI）
test:
	@echo "运行测试..."
	@go test -race -count=1 ./mcp/... ./data/... ./crypto/... ./netproxy/... ./connector/... ./app/vaultguard/...

# 格式化代码
fmt:
	@echo "格式化代码..."
	@gofmt -w $$(gofmt -l . | grep -v '^\.gocache/' || true)

# 检查代码（vet，与 CI 子集一致）
lint:
	@echo "检查代码..."
	@go vet ./mcp/... ./data/... ./crypto/... ./netproxy/... ./connector/...

# 对齐 CI go-check：gofmt 干净 + vet + build + race 单测 + 工具契约
check:
	@echo "== gofmt =="
	@unformatted=$$(gofmt -l . | grep -v '^\.gocache/' || true); \
	if [ -n "$$unformatted" ]; then echo "未格式化:"; echo "$$unformatted"; exit 1; fi
	@echo "== go vet =="
	@go vet ./mcp/... ./data/... ./crypto/... ./netproxy/... ./connector/...
	@echo "== go build =="
	@go build ./mcp/... ./data/... ./crypto/... ./netproxy/... ./connector/...
	@echo "== go test -race =="
	@go test -race -count=1 ./mcp/... ./data/... ./crypto/... ./netproxy/... ./connector/... ./app/vaultguard/...
	@echo "== docs tools =="
	@sh scripts/check-mcp-tools.sh
	@echo "== webstatic embed =="
	@sh scripts/check-webstatic.sh
	@echo "check OK"
	@test -f app/prevent_sleep_darwin.go
	@test -f app/prevent_sleep_windows.go
	@test -f app/prevent_sleep_stub.go

docs-check:
	@sh scripts/check-mcp-tools.sh

webstatic-check:
	@sh scripts/check-webstatic.sh

frontend-lint:
	@cd frontend && npm run lint

# 前端单文件体积护栏（> 800 行失败，历史遗留见 scripts/file-size-baseline.txt）
frontend-size:
	@sh scripts/check-file-size.sh
