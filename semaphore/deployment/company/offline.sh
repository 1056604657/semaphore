#!/bin/sh
# Run from any directory. Keep transfer packages outside the source tree.
set -eu
umask 077

fail() {
    echo "错误：$*" >&2
    exit 1
}

case "${1:-}" in
    prepare) [ "$#" -eq 2 ] || fail "用法：sh offline.sh prepare 依赖包目录" ;;
    build) [ "$#" -eq 3 ] || fail "用法：sh offline.sh build 依赖包目录 部署包目录" ;;
    *) fail "用法：sh offline.sh prepare 依赖包目录 或 sh offline.sh build 依赖包目录 部署包目录" ;;
esac

kit=$(realpath -m -- "$2")
if [ "$1" = build ]; then
    release=$(realpath -m -- "$3")
fi
cd "$(dirname "$0")/../.."
company=deployment/company
file=$company/Dockerfile
version=$(cat "$company/VERSION")
app="semaphore-ops:$version"
grep -Fq "SEMAPHORE_IMAGE:-$app}" "$company/compose.yaml" || fail "VERSION 和 Compose 镜像标签不一致"
platform=$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')
case "$platform" in linux/amd64|linux/arm64) ;; *) fail "需要 Linux amd64 或 arm64 Docker 主机" ;; esac
# Use the Engine's built-in BuildKit, which sees locally loaded images.
export DOCKER_BUILDKIT=1
BUILDX_BUILDER=$(docker context show)
export BUILDX_BUILDER
unset DOCKER_DEFAULT_PLATFORM

lock_digest() {
    sha256sum web/package.json web/package-lock.json go.mod go.sum pro/go.mod pro/go.sum
}

new_dir() {
    case "$1/" in "$(pwd -P)/"*) fail "输出目录必须位于源码树外" ;; esac
    [ ! -e "$1" ] || fail "输出目录已存在，请换一个新目录：$1"
    mkdir -p -- "$1"
}

check_arch() {
    actual=$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$1")
    [ "$actual" = "$platform" ] || fail "$1 架构为 $actual，当前 Docker 主机为 $platform"
}

if [ "$1" = prepare ]; then
    # Archive committed, allow-listed build inputs, never local credentials.
    git diff --quiet HEAD -- . || fail "先提交本目录的源码修改，以便从同一提交导出"
    git ls-files --error-unmatch "$company/run.sh" "$company/VERSION" >/dev/null || fail "请先提交部署文件"
    new_dir "$kit"
    git archive --format=tar.gz -o "$kit/source.tar.gz" HEAD -- \
        LICENSE api-docs.yml web api cli db db_lib go.mod go.sum pkg pro pro_interfaces services util "$company"
    git rev-parse HEAD > "$kit/commit"
    printf '%s\n' "$platform" > "$kit/platform"
    lock_digest > "$kit/dependencies.sha256"
else
    (cd "$kit" && sha256sum -c SHA256SUMS) || fail "依赖包不完整或校验失败"
    [ "$(cat "$kit/platform")" = "$platform" ] || fail "请在与打包机相同架构的机器重新备料"
    sha256sum -c "$kit/dependencies.sha256" || fail "依赖清单有变化，请重新备料"
    new_dir "$release"
fi

digest=$(sha256sum "$kit/dependencies.sha256" | cut -c1-16)
tag="${platform#linux/}-$digest"
web="semaphore-ops-build-web:$tag"
go="semaphore-ops-build-go:$tag"
runtime="semaphore-ops-runtime:$tag"

if [ "$1" = prepare ]; then
    base=${RUNTIME_IMAGE:-$(sed -n 's/^ARG RUNTIME_IMAGE=//p' "$file")}
    docker image inspect "$base" >/dev/null 2>&1 || docker pull "$base"
    check_arch "$base"
    docker tag "$(docker image inspect -f '{{.Id}}' "$base")" "$runtime"
    docker build -f "$file" --target web-deps -t "$web" \
        --build-arg "NODE_IMAGE=${NODE_IMAGE:-$(sed -n 's/^ARG NODE_IMAGE=//p' "$file")}" \
        --build-arg "NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}" .
    docker build -f "$file" --target go-deps -t "$go" \
        --build-arg "GO_IMAGE=${GO_IMAGE:-$(sed -n 's/^ARG GO_IMAGE=//p' "$file")}" \
        --build-arg "GOPROXY=${GOPROXY:-https://goproxy.cn}" .
    check_arch "$web"
    check_arch "$go"
    docker save -o "$kit/dependencies.tar" "$web" "$go" "$runtime"
    (cd "$kit" && sha256sum commit platform dependencies.sha256 source.tar.gz dependencies.tar > SHA256SUMS)
    echo "备料完成。请将整个 $kit 目录带到内网打包机。"
    exit 0
fi

docker load -i "$kit/dependencies.tar"
for image in "$web" "$go" "$runtime"; do
    check_arch "$image"
done
docker build --network=none --pull=false -f "$file" -t "$app" \
    --build-arg OFFLINE=1 --build-arg "NODE_IMAGE=$web" \
    --build-arg "GO_IMAGE=$go" --build-arg "RUNTIME_IMAGE=$runtime" \
    --build-arg GOPROXY=off \
    --build-arg "PIP_INDEX_URL=${OPS_PIP_INDEX_URL:-https://pypi.tuna.tsinghua.edu.cn/simple}" .
check_arch "$app"
docker run --rm --network=none --entrypoint /bin/sh "$app" -ec \
    'semaphore version | grep -F "$1" && ansible-playbook --version && command -v bash && command -v curl' sh "$version"
docker save -o "$release/semaphore.tar" "$app"
for item in run.sh semaphore.env.example ssh.conf VERSION README.md; do
    cp "$company/$item" "$release/"
done
# Bind-mounted SSH config must also be readable by the non-root application.
chmod 644 "$release/ssh.conf"
(cd "$release" && sha256sum semaphore.tar run.sh semaphore.env.example ssh.conf VERSION README.md > SHA256SUMS)
echo "离线构建完成。请将整个 $release 目录带到部署机，仅包含应用镜像。"
