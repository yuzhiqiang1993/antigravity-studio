#!/usr/bin/env bash
# ==============================================================================
# scripts/release-local.sh
# Antigravity Studio 本地构建、调试与跨仓发版助手
#
# 核心价值：
# 1. 在本地 Apple Silicon / POSIX 机器上执行前端与 Go 混淆构建；
# 2. 避免在 GitHub Actions 运行昂贵的 macOS Runner（节省 10x CI 额度）；
# 3. 自动生成 .manifest.json 与 Ed25519 .sig 签名侧车；
# 4. 一键直传目标发布仓库 (yuzhiqiang1993/antigravity-studio)。
# ==============================================================================

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET_REPO="yuzhiqiang1993/antigravity-studio"
PLATFORM="darwin/arm64"
SKIP_BUILD=false
SKIP_SIGN=false
UPLOAD=false
DRY_RUN=false

# 终端着色
BOLD=$(printf '\033[1m')
GREEN=$(printf '\033[0;32m')
BLUE=$(printf '\033[0;34m')
YELLOW=$(printf '\033[1;33m')
CYAN=$(printf '\033[0;36m')
RED=$(printf '\033[0;31m')
NC=$(printf '\033[0m')

log_info() { printf "%b[INFO]%b %s\n" "$BLUE" "$NC" "$1"; }
log_success() { printf "%b[SUCCESS]%b %s\n" "$GREEN" "$NC" "$1"; }
log_warn() { printf "%b[WARN]%b %s\n" "$YELLOW" "$NC" "$1"; }
log_error() { printf "%b[ERROR]%b %s\n" "$RED" "$NC" "$1"; }
log_title() { printf "\n%b=== %s ===%b\n\n" "$CYAN$BOLD" "$1" "$NC"; }

usage() {
    cat <<EOF
${BOLD}Antigravity Studio 本地发版与调试助手${NC}

用法:
  $0 [平台架构] [选项]

平台架构 (默认: darwin/arm64):
  darwin/arm64      macOS Apple Silicon (M1/M2/M3/M4)
  darwin/amd64      macOS Intel
  windows/amd64     Windows 64位 (需安装 makensis)
  linux/amd64       Linux x86_64
  linux/arm64       Linux aarch64

常用选项:
  --upload          构建并签名后，直接通过 gh CLI 上传到目标仓库 ($TARGET_REPO)
  --dry-run         调试演练模式，仅打印构建与上传命令，不执行实际上传
  --skip-build      跳过构建步骤，仅对当前 build/ 目录下已有产物生成 manifest/签名/上传
  --skip-sign       跳过 Ed25519 签名步骤 (未配置私钥时本地调试)
  --repo <owner/repo> 覆盖目标发布仓库 (默认: $TARGET_REPO)
  -h, --help        显示本帮助信息

示例:
  $0 --dry-run                           # 本地构建 darwin/arm64 并演练生成清单
  $0 --upload                            # 本地构建 macOS arm64 包并一键上传至目标仓库
  $0 linux/amd64 --upload                # 本地交叉编译 Linux 包并上传
  $0 --skip-build --upload               # 跳过构建，仅将已有产物重新生成清单后上传
EOF
    exit 0
}

# 参数解析
while [[ $# -gt 0 ]]; do
    case "$1" in
        darwin/*|windows/*|linux/*)
            PLATFORM="$1"
            shift
            ;;
        --upload)
            UPLOAD=true
            shift
            ;;
        --dry-run)
            DRY_RUN=true
            shift
            ;;
        --skip-build)
            SKIP_BUILD=true
            shift
            ;;
        --skip-sign)
            SKIP_SIGN=true
            shift
            ;;
        --repo)
            TARGET_REPO="$2"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        *)
            log_error "未知参数: $1"
            usage
            ;;
    esac
done

cd "$ROOT_DIR"

# 1. 读取版本号
VERSION=$(bun -e 'import c from "./mygo.config.ts"; console.log(c.version)')
TAG="v${VERSION}"
log_title "Antigravity Studio 本地发版流程 ($TAG / $PLATFORM)"

# 2. 检查构建依赖
if [[ "$SKIP_BUILD" == false ]]; then
    log_info "检查依赖与构建环境..."
    if ! command -v bun &>/dev/null; then
        log_error "未检测到 bun，请先安装 Bun"
        exit 1
    fi
    if ! command -v go &>/dev/null; then
        log_error "未检测到 go，请先安装 Go"
        exit 1
    fi
    if [[ ! -x "$ROOT_DIR/.mygo/tools/bin/garble" ]]; then
        log_info "正在安装固定版本 garble 混淆工具 (task tools:garble)..."
        bunx task tools:garble
    fi
fi

# 3. 执行混淆构建
TARGET_SUBDIR="${PLATFORM%/*}-${PLATFORM#*/}"
BUILD_OUT_DIR="$ROOT_DIR/build/$TARGET_SUBDIR"

if [[ "$SKIP_BUILD" == false ]]; then
    log_info "开始执行混淆打包构建: scripts/release-build.sh $PLATFORM"
    bash "$ROOT_DIR/scripts/release-build.sh" "$PLATFORM"
    log_success "混淆构建与产物校验通过！产物目录: $BUILD_OUT_DIR"
else
    log_warn "跳过混淆构建 (--skip-build)，使用现有产物: $BUILD_OUT_DIR"
fi

if [[ ! -d "$BUILD_OUT_DIR" ]]; then
    log_error "产物目录不存在: $BUILD_OUT_DIR"
    exit 1
fi

# 4. 搜寻最终分发安装包文件
ARCH="${PLATFORM#*/}"
FILES_TO_PROCESS=()

case "$PLATFORM" in
    darwin/*)
        if [[ "$ARCH" == "universal" ]]; then
            FILES_TO_PROCESS+=("$BUILD_OUT_DIR/Antigravity Studio $VERSION.dmg")
        else
            FILES_TO_PROCESS+=("$BUILD_OUT_DIR/Antigravity Studio $VERSION $ARCH.dmg")
        fi
        ;;
    windows/*)
        SETUP_EXE="$BUILD_OUT_DIR/Antigravity Studio Setup $VERSION $ARCH.exe"
        BARE_EXE="$BUILD_OUT_DIR/Antigravity Studio.exe"
        if [[ -f "$SETUP_EXE" ]]; then
            FILES_TO_PROCESS+=("$SETUP_EXE")
        elif [[ -f "$BARE_EXE" ]]; then
            FILES_TO_PROCESS+=("$BARE_EXE")
        fi
        ;;
    linux/*)
        DEB_VER=$(printf '%s' "$VERSION" | sed 's/-/~/; s/-/./g; s/+/~/g')
        FILES_TO_PROCESS+=(
            "$BUILD_OUT_DIR/antigravity-studio-${VERSION}-linux-${ARCH}.tar.gz"
            "$BUILD_OUT_DIR/antigravity-studio_${DEB_VER}_${ARCH}.deb"
        )
        ;;
esac

UPLOAD_FILES=()

# 5. 生成清单与签名
log_title "生成发布清单与签名侧车"

for file in "${FILES_TO_PROCESS[@]}"; do
    if [[ ! -f "$file" ]]; then
        log_warn "目标文件未就绪，跳过: $file"
        continue
    fi

    log_info "处理安装包: $(basename "$file")"
    go run "$ROOT_DIR/scripts/sign-manifest.go" manifest -version "$VERSION" -file "$file"

    UPLOAD_FILES+=("$file" "${file}.manifest.json" "${file}.sha256")

    # 签名环节
    if [[ "$SKIP_SIGN" == false ]]; then
        if [[ -n "${UPDATE_SIGNING_PRIVATE_KEY:-}" ]]; then
            log_info "检测到私钥环境变量 UPDATE_SIGNING_PRIVATE_KEY，生成 Ed25519 签名侧车..."
            go run "$ROOT_DIR/scripts/sign-manifest.go" sign -manifest "${file}.manifest.json" -key-env "UPDATE_SIGNING_PRIVATE_KEY"
            go run "$ROOT_DIR/scripts/sign-manifest.go" verify -file "$file"
            UPLOAD_FILES+=("${file}.manifest.json.sig")
        else
            log_warn "未配置环境变量 UPDATE_SIGNING_PRIVATE_KEY，已生成未签名的 manifest。"
            log_info "（提示：可将产物上传至 Draft Release，由 GitHub Actions 使用仓库 Secret 自动补签）"
        fi
    fi
done

# 6. 上传到发布仓库
if [[ "$UPLOAD" == true ]]; then
    log_title "上传产物至目标发布仓库 ($TARGET_REPO)"

    if ! command -v gh &>/dev/null; then
        log_error "未检测到 gh (GitHub CLI)，无法自动上传，请先安装 gh"
        exit 1
    fi

    if [[ "$DRY_RUN" == true ]]; then
        log_info "【演练模式】将上传以下文件到 ${TARGET_REPO} 的 $TAG Release:"
        for f in "${UPLOAD_FILES[@]}"; do
            echo "  - $(basename "$f") ($(du -sh "$f" | cut -f1))"
        done
        log_info "将执行的命令: gh release upload \"$TAG\" ... --repo \"$TARGET_REPO\" --clobber"
        exit 0
    fi

    # 确保远端存在该 Release (若不存在则创建 Draft)
    if ! gh release view "$TAG" --repo "$TARGET_REPO" &>/dev/null; then
        log_info "目标仓库暂无 $TAG，正在创建 Draft Release..."
        gh release create "$TAG" \
            --repo "$TARGET_REPO" \
            --draft \
            --title "Antigravity Studio $TAG" \
            --notes "Antigravity Studio $TAG 发布草稿"
        log_success "已在 ${TARGET_REPO} 创建 Draft Release: $TAG"
    fi

    log_info "正在上传 ${#UPLOAD_FILES[@]} 个产物文件至 ${TARGET_REPO} ($TAG)..."
    gh release upload "$TAG" "${UPLOAD_FILES[@]}" --repo "$TARGET_REPO" --clobber

    log_success "所有产物已成功上传到目标发布仓！"
    printf "访问链接: %bhttps://github.com/%s/releases/tag/%s%b\n" "$CYAN" "$TARGET_REPO" "$TAG" "$NC"
else
    log_title "发布就绪摘要"
    printf "本次生成的发布产物列表:\n"
    for f in "${UPLOAD_FILES[@]}"; do
        printf "  - %b%s%b (%s)\n" "$GREEN" "$(basename "$f")" "$NC" "$(du -sh "$f" 2>/dev/null | cut -f1)"
    done
    printf "\n"
    log_info "提示: 如需一键上传到目标仓库 ${TARGET_REPO}，追加 ${BOLD}--upload${NC} 参数即可:"
    printf "  %b%s %s --skip-build --upload%b\n\n" "$CYAN" "$0" "$PLATFORM" "$NC"
fi
