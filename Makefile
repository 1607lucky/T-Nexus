.PHONY: dev build dmg clean install-deps frontend-deps test fmt lint version

# 开发模式
dev:
	@echo "启动开发模式..."
	@./dev.sh

# 构建应用
build:
	@echo "构建应用..."
	@./build.sh

# 打包 macOS DMG 安装包 → dist/T-Nexus-{version}-MacOS-{arch}.dmg
dmg:
	@chmod +x ./scripts/package-dmg.sh
	@./scripts/package-dmg.sh

# 清理构建文件
clean:
	@echo "清理构建文件..."
	@rm -rf build/bin/
	@rm -rf frontend/dist/
	@rm -rf frontend/node_modules/
	@rm -rf dist/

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

# 运行测试
test:
	@echo "运行测试..."
	@go test ./...

# 格式化代码
fmt:
	@echo "格式化代码..."
	@go fmt ./...

# 检查代码
lint:
	@echo "检查代码..."
	@go vet ./...
