.PHONY: build plugins run lint

# 构建服务器二进制 + plugins 目录下的全部插件
build:
	./build.sh

# 只构建插件（服务器没有改动时用）
plugins:
	ONLY_PLUGINS=1 ./build.sh

# 构建并启动（在 run/ 里）
run: build
	cd run && ./start.sh

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.11.4 run ./...
