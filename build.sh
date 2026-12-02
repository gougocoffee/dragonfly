#!/usr/bin/env bash
# 一键构建：服务器二进制 + plugins 目录下的全部插件
#
#   ./build.sh              服务器 -> run/dragonfly-mw，插件 -> run/plugins
#   ./build.sh /path/out    指定插件输出目录
#   SERVER_OUT=xxx ./build.sh   指定服务器输出路径
#
# 插件是 Go 原生 plugin（.so），必须和服务器二进制用同一份源码、同一个 Go 版本、
# 同样的编译参数构建，否则加载时会报 "different version of package"。所以插件
# 不要单独 go build，统一走这个脚本。

set -euo pipefail
cd "$(dirname "$0")"

SERVER_OUT="${SERVER_OUT:-run/dragonfly-mw}"
PLUGIN_OUT="${1:-run/plugins}"

# ---- macOS 链接器兼容处理 -------------------------------------------------
# Command Line Tools 的默认 SDK（比如 MacOSX27.0.sdk）比自带的 ld 新时，
# 链接会报 "tapi error: malformed file / unknown architecture"。手动挑一个
# 老一点、能被 ld 正确解析的 SDK，然后把参数导出给后面所有 go build，
# 保证服务器和插件用的是同一套链接参数。
probe_sdk_works() {
	local tmp
	tmp="$(mktemp -d)"
	cat >"$tmp/main.go" <<'EOF'
package main

/*
#include <stdlib.h>
*/
import "C"

func main() { _ = C.malloc(1) }
EOF
	( cd "$tmp" && go mod init probe >/dev/null 2>&1 && go build -o probe . >/dev/null 2>&1 )
	local rc=$?
	rm -rf "$tmp"
	return $rc
}

if [[ "$(uname -s)" == "Darwin" ]] && ! probe_sdk_works; then
	for sdk in /Library/Developer/CommandLineTools/SDKs/MacOSX1[0-9].*.sdk \
	           /Library/Developer/CommandLineTools/SDKs/MacOSX2[0-6].sdk; do
		[[ -d "$sdk" ]] || continue
		if SDKROOT="$sdk" CGO_CFLAGS="-isysroot $sdk" CGO_LDFLAGS="-isysroot $sdk" probe_sdk_works; then
			export SDKROOT="$sdk"
			export CGO_CFLAGS="-isysroot $sdk"
			export CGO_LDFLAGS="-isysroot $sdk"
			echo "==> macOS 链接器兼容：使用 SDK $(basename "$sdk")"
			break
		fi
	done
fi

mkdir -p "$(dirname "$SERVER_OUT")" "$PLUGIN_OUT"

if [[ "${ONLY_PLUGINS:-0}" != "1" ]]; then
	echo "==> 构建服务器 $SERVER_OUT"
	go build -o "$SERVER_OUT" .
fi

echo "==> 构建插件 -> $PLUGIN_OUT"
shopt -s nullglob
for dir in _plugin-src/*/; do
	name="$(basename "$dir")"
	[[ -f "$dir/plugin.go" || -f "$dir/main.go" ]] || continue
	echo "  - $name"
	go build -buildmode=plugin -o "$PLUGIN_OUT/$name.so" "./$dir"
done

echo "完成。启动：cd run && ./dragonfly-mw"
