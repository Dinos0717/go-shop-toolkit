#!/usr/bin/env bash
# 构建发布版可执行文件
#
# 用法：
#   ./build.sh              # 只构建当前平台
#   ./build.sh all          # 构建所有平台
#   ./build.sh windows      # 只构建 Windows
#
# 产物输出到 dist/ 目录，每个平台一个 zip（内含可执行文件 + 配置样例 + 说明）
#
# 打包用 cmd/packager（Go 实现），不依赖系统 zip 命令，
# 保证 Windows / Linux / macOS 上行为一致。

set -euo pipefail

cd "$(dirname "$0")"

BINARY="spider"
VERSION="${VERSION:-1.0.0}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo none)}"
DATE="${DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

DIST="dist"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}"

mkdir -p "$DIST"

# 要打进发布包的配置文件
CONFIGS=(configs/example.yaml configs/shein.yaml)
# 发布包里的快速上手说明
QUICKSTART="dist/README-发布包.txt"

package() {
    local os="$1" arch="$2" ext="$3"
    local stage="$DIST/.stage/${BINARY}-${os}-${arch}"
    local zipname="$DIST/${BINARY}-${os}-${arch}.zip"

    echo "构建 ${os}/${arch} ..."
    mkdir -p "$stage/configs"

    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
        go build -trimpath -ldflags "$LDFLAGS" \
        -o "$stage/${BINARY}${ext}" ./cmd/spider

    for c in "${CONFIGS[@]}"; do
        cp "$c" "$stage/configs/"
    done
    cp README.md "$stage/README.md"
    [ -f "$QUICKSTART" ] && cp "$QUICKSTART" "$stage/使用说明.txt"

    # macOS：额外生成 .app bundle。
    # Finder 无法直接运行裸二进制（双击会当文本文件打开，报 UTF-8 编码错误），
    # .app 是 macOS 认可的应用结构，双击即可运行。
    if [ "$os" = "darwin" ]; then
        (cd "$stage" && go run "$OLDPWD/cmd/apppack" "服装爆款工具" \
            "$OLDPWD/$stage/${BINARY}" "$OLDPWD/$stage")
        # 让 .app 里的二进制可执行
        chmod -R +x "$stage/服装爆款工具.app" 2>/dev/null || true
        # 提供一个命令行启动脚本，方便在终端里跑
        cat > "$stage/启动.command" <<'CMDEOF'
#!/bin/bash
# 双击本文件即可在终端中启动（等价于 ./spider crawl）
cd "$(dirname "$0")"
if [ -x "./服装爆款工具.app/Contents/MacOS/服装爆款工具" ]; then
    exec "./服装爆款工具.app/Contents/MacOS/服装爆款工具" "$@"
fi
if [ -x "./spider" ]; then
    exec ./spider "$@"
fi
echo "找不到可执行文件"
read -r -p "按回车键退出..."
exit 1
CMDEOF
        chmod +x "$stage/启动.command"
    fi

    # 打包：把 stage 下的文件按相对路径写进 zip
    local files=("${BINARY}${ext}" "README.md")
    [ -f "$QUICKSTART" ] && files+=("使用说明.txt")
    for c in "${CONFIGS[@]}"; do
        files+=("$c")
    done
    if [ "$os" = "darwin" ]; then
        files+=("启动.command")
        files+=("服装爆款工具.app/Contents/MacOS/服装爆款工具")
        files+=("服装爆款工具.app/Contents/Info.plist")
        files+=("服装爆款工具.app/Contents/PkgInfo")
        [ -f "dist/README-macOS.txt" ] && {
            cp "dist/README-macOS.txt" "$stage/macOS使用说明.txt"
            files+=("macOS使用说明.txt")
        }
    fi

    (cd "$stage" && go run "$OLDPWD/cmd/packager" "$OLDPWD/$zipname" "." "${files[@]}")

    rm -rf "$stage"
    echo "  -> $zipname"
}

case "${1:-current}" in
    all)
        package windows amd64 ".exe"
        package windows arm64 ".exe"
        package linux amd64 ""
        package linux arm64 ""
        package darwin amd64 ""
        package darwin arm64 ""
        ;;
    windows)
        package windows amd64 ".exe"
        package windows arm64 ".exe"
        ;;
    linux)
        package linux amd64 ""
        package linux arm64 ""
        ;;
    darwin)
        package darwin amd64 ""
        package darwin arm64 ""
        ;;
    *)
        os="$(go env GOOS)"
        arch="$(go env GOARCH)"
        ext=""
        [ "$os" = "windows" ] && ext=".exe"
        package "$os" "$arch" "$ext"
        ;;
esac

rm -rf "$DIST/.stage"

echo
echo "完成。产物在 $DIST/ 目录："
ls -1 "$DIST"/*.zip 2>/dev/null || true
