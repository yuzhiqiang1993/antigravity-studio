#!/usr/bin/env bash
# 本地混淆打包、生成更新清单，并可选上传到发布仓库草稿。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET_REPO="yuzhiqiang1993/antigravity-studio"
PLATFORM="darwin/arm64"
SKIP_BUILD=false
SKIP_SIGN=false
UPLOAD=false
DRY_RUN=false

fail() { printf '[ERROR] %s\n' "$*" >&2; exit 1; }
usage() {
    cat <<EOF
用法: $0 [平台架构] [选项]

平台架构 (默认 darwin/arm64):
  darwin/all        分别构建 macOS Apple Silicon 和 Intel 安装包
  darwin/arm64      macOS Apple Silicon
  darwin/amd64      macOS Intel
  darwin/universal  MyGo universal 安装包
  windows/amd64     Windows x64 Setup (需 makensis，不接受裸 EXE)
  windows/arm64     Windows arm64 Setup (需 makensis)
  linux/all         分别构建 Linux x64 和 ARM64 安装包（.deb + .tar.gz）
  linux/amd64       Linux x86_64
  linux/arm64       Linux aarch64

选项:
  --upload          上传到草稿 release，拒绝覆盖已发布 release
  --dry-run         仅打印计划；不安装、构建、写清单、签名或访问远端
  --skip-build      使用 build/ 中已有的最终命名产物；缺失或空文件即失败
  --skip-sign       生成未签 manifest，交由 CI 补签
  --repo owner/repo 覆盖目标发布仓库 ($TARGET_REPO)
  -h, --help        显示帮助

示例:
  $0 darwin/all --upload --dry-run
  $0 darwin/all --upload
  $0 windows/amd64 --skip-build --upload

未配置 UPDATE_SIGNING_PRIVATE_KEY 时也允许上传未签 manifest，由 CI 补签。
EOF
}
while [[ $# -gt 0 ]]; do
    case "$1" in
        darwin/*|windows/*|linux/*) PLATFORM="$1"; shift ;;
        --upload) UPLOAD=true; shift ;;
        --dry-run) DRY_RUN=true; shift ;;
        --skip-build) SKIP_BUILD=true; shift ;;
        --skip-sign) SKIP_SIGN=true; shift ;;
        --repo)
            [[ $# -ge 2 && -n "$2" && "$2" != -* ]] || fail '--repo 需要 owner/repo'
            TARGET_REPO="$2"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) fail "未知参数: $1" ;;
    esac
done
case "$PLATFORM" in
    darwin/all) PLATFORMS=(darwin/arm64 darwin/amd64) ;;
    linux/all) PLATFORMS=(linux/amd64 linux/arm64) ;;
    darwin/arm64|darwin/amd64|darwin/universal|windows/amd64|windows/arm64|linux/amd64|linux/arm64)
        PLATFORMS=("$PLATFORM") ;;
    *) fail "不支持的发布目标: $PLATFORM" ;;
esac

cd "$ROOT_DIR"
command -v bun >/dev/null 2>&1 || fail '未检测到 bun，读取 mygo.config.ts 需要 Bun'
VERSION=$(bun -e 'import c from "./mygo.config.ts"; if (c.name !== "Antigravity Studio" || !/^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/.test(c.version)) throw new Error("update asset naming contract changed"); console.log(c.version)')
TAG="v${VERSION}"
printf '[INFO] 本地发版: %s / %s\n' "$TAG" "$PLATFORM"

# dry-run 不依赖产物、Go、gh 或私钥，也不执行任何有副作用的命令。
run() {
    if [[ "$DRY_RUN" == true ]]; then
        printf '[dry-run]'; LC_ALL=C printf ' %q' "$@"; printf '\n'
    else
        "$@"
    fi
}
require_file() { [[ -s "$1" ]] || fail "缺失或空的发布文件: $1"; }

if [[ "$SKIP_BUILD" == false ]]; then
    if [[ ! -x "$ROOT_DIR/.mygo/tools/bin/garble" ]]; then
        # garble 必须与发布用 Go 同版本；优先用仓库内 SDK 安装。
        if [[ -x "$ROOT_DIR/.mygo/tools/goroot/bin/go" ]]; then
            run env GOBIN="$ROOT_DIR/.mygo/tools/bin" GOROOT="$ROOT_DIR/.mygo/tools/goroot" GOTOOLCHAIN=local \
                PATH="$ROOT_DIR/.mygo/tools/goroot/bin:$PATH" go install mvdan.cc/garble@v0.18.0
        else
            run env GOBIN="$ROOT_DIR/.mygo/tools/bin" go install mvdan.cc/garble@v0.18.0
        fi
    fi
    for target in "${PLATFORMS[@]}"; do
        run sh "$ROOT_DIR/scripts/release-build.sh" "$target"
    done
fi

FILES_TO_PROCESS=()
for target in "${PLATFORMS[@]}"; do
    out="$ROOT_DIR/build/${target%/*}-${target#*/}"
    arch="${target#*/}"
    case "$target" in
        darwin/arm64) FILES_TO_PROCESS+=("$out/Antigravity-Studio-$VERSION-macos-arm64.dmg") ;;
        darwin/amd64) FILES_TO_PROCESS+=("$out/Antigravity-Studio-$VERSION-macos-x64.dmg") ;;
        windows/amd64) FILES_TO_PROCESS+=("$out/Antigravity-Studio-$VERSION-windows-x64.exe") ;;
        darwin/universal) FILES_TO_PROCESS+=("$out/antigravity-studio-$VERSION.dmg") ;;
        windows/arm64) FILES_TO_PROCESS+=("$out/antigravity-studio-setup-$VERSION-$arch.exe") ;;
        linux/amd64)
            FILES_TO_PROCESS+=(
                "$out/Antigravity-Studio-$VERSION-linux-x64.tar.gz"
                "$out/Antigravity-Studio-$VERSION-linux-x64.deb"
            ) ;;
        linux/arm64)
            FILES_TO_PROCESS+=(
                "$out/Antigravity-Studio-$VERSION-linux-arm64.tar.gz"
                "$out/Antigravity-Studio-$VERSION-linux-arm64.deb"
            ) ;;
    esac
done

# 先检查所有目标，避免缺一个架构仍然上传部分产物。
if [[ "$DRY_RUN" == false ]]; then
    for file in "${FILES_TO_PROCESS[@]}"; do require_file "$file"; done
fi
UPLOAD_FILES=()
for file in "${FILES_TO_PROCESS[@]}"; do
    run go run "$ROOT_DIR/scripts/sign-manifest.go" manifest -version "$VERSION" -file "$file"
    UPLOAD_FILES+=("$file" "${file}.manifest.json" "${file}.sha256")
    if [[ "$SKIP_SIGN" == false && -n "${UPDATE_SIGNING_PRIVATE_KEY:-}" ]]; then
        run go run "$ROOT_DIR/scripts/sign-manifest.go" sign -manifest "${file}.manifest.json" -key-env UPDATE_SIGNING_PRIVATE_KEY
        run go run "$ROOT_DIR/scripts/sign-manifest.go" verify -version "$VERSION" -file "$file"
        UPLOAD_FILES+=("${file}.manifest.json.sig")
    else
        printf '[INFO] 未签 manifest: %s（由 CI 补签；不上传旧签名）\n' "$file"
    fi
done
if [[ "$DRY_RUN" == false ]]; then
    for file in "${UPLOAD_FILES[@]}"; do require_file "$file"; done
fi

if [[ "$UPLOAD" == true ]]; then
    if [[ "$DRY_RUN" == true ]]; then
        printf '[dry-run] 查询 release；仅在不存在时创建草稿，查询/创建失败则停止\n'
        run gh api --paginate "repos/$TARGET_REPO/releases" --jq ".[] | select(.tag_name == \"$TAG\") | .draft"
        run gh release create "$TAG" --repo "$TARGET_REPO" --draft --title "Antigravity Studio $TAG" --notes "Antigravity Studio $TAG draft release"
        printf '[dry-run] 上传前再次查询 isDraft；必须为 true，否则停止\n'
        run gh release view "$TAG" --repo "$TARGET_REPO" --json isDraft --jq .isDraft
    else
        command -v gh >/dev/null 2>&1 || fail '未检测到 gh (GitHub CLI)'
        # 分页查询成功后才能判定标签不存在；认证/网络错误不得触发创建。
        draft=$(gh api --paginate "repos/$TARGET_REPO/releases" --jq ".[] | select(.tag_name == \"$TAG\") | .draft") || fail '无法查询 release，停止上传'
        if [[ -z "$draft" ]]; then
            gh release create "$TAG" --repo "$TARGET_REPO" --draft \
                --title "Antigravity Studio $TAG" --notes "Antigravity Studio $TAG draft release"
        else
            [[ "$draft" == true ]] || fail "拒绝覆盖非草稿 release: $TAG"
        fi
        draft=$(gh release view "$TAG" --repo "$TARGET_REPO" --json isDraft --jq .isDraft) || fail '上传前无法确认 release 状态'
        [[ "$draft" == true ]] || fail "拒绝覆盖非草稿 release: $TAG"
    fi
    run gh release upload "$TAG" "${UPLOAD_FILES[@]}" --repo "$TARGET_REPO" --clobber
else
    printf '\n发布产物（dry-run 时仅为计划）:\n'
    printf '  %s\n' "${UPLOAD_FILES[@]}"
fi
