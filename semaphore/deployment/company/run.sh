#!/bin/sh
# Single application container, external PostgreSQL. No Compose dependency.
set -eu
umask 077
cd "$(dirname "$0")"

fail() { echo "错误：$*" >&2; exit 1; }

if [ "${1:-}" = init ]; then
    command -v openssl >/dev/null || fail "请先安装 OpenSSL"
    [ -e semaphore.env ] || cp semaphore.env.example semaphore.env
    if [ ! -d secrets ]; then
        mkdir -m 700 secrets
        openssl rand -hex 18 >secrets/admin_password
        openssl rand -base64 32 >secrets/access_key_encryption
        : >secrets/db_password
    fi
    [ -e known_hosts ] || touch known_hosts
    echo "请编辑 semaphore.env、secrets/db_password 和 known_hosts。已有配置和密钥保持不变。"
    exit 0
fi
[ "${1:-}" = start ] || fail "用法：sh run.sh init 或 sh run.sh start"
[ -f semaphore.env ] && [ -f known_hosts ] && [ -d secrets ] || fail "请先运行 sh run.sh init"
# Read individual settings as data. Never source an env file or parse secrets in the shell.
setting() {
    awk -v key="$1" 'index($0,key "=")==1 { value=substr($0,length(key)+2); n++ }
        END { if(n!=1 || value=="") exit 1; print value }' semaphore.env
}
host=$(setting SEMAPHORE_DB_HOST) || fail "请填写数据库内网域名"
port=$(setting SEMAPHORE_DB_PORT) || fail "请填写 PostgreSQL 端口"
database=$(setting SEMAPHORE_DB) || fail "请填写数据库名"
setting SEMAPHORE_DB_USER >/dev/null || fail "请填写数据库用户"
setting SEMAPHORE_DB_OPTIONS >/dev/null || fail "请配置 PostgreSQL TLS 选项"
case "$host" in *[!a-zA-Z0-9.-]*) fail "数据库地址不应含协议、端口或空格" ;; esac
case "$port" in *[!0-9]*) fail "端口必须是数字" ;; esac
[ "$port" -gt 0 ] && [ "$port" -le 65535 ] || fail "无效端口"
case "$database" in *[!a-zA-Z0-9_]*) fail "请使用由字母、数字或下划线组成的库名" ;; esac
if grep -Eq '^(SEMAPHORE_DB_PASS|SEMAPHORE_ADMIN_PASSWORD|SEMAPHORE_ACCESS_KEY_ENCRYPTION)=' semaphore.env; then
    fail "请将密码和加密密钥单独放在 secrets 目录"
fi

# The host directory is private. Only the three files are bind-mounted,
# individually and read-only, for UID 1001 inside the official image.
chmod 700 secrets
chmod 600 semaphore.env
chmod 644 ssh.conf known_hosts
set --
for key in db_password admin_password access_key_encryption; do
    path="secrets/$key"
    [ -f "$path" ] && [ ! -L "$path" ] && [ -s "$path" ] || fail "请填写或恢复 $path"
    awk 'NR!=1 || !length || /\r/ {exit 1}' "$path" || fail "$path 必须为非空单行文本"
    chmod 644 "$path"
    set -- "$@" -v "$PWD/$path:/run/secrets/$key:ro,Z"
done
[ "$(openssl base64 -d -A <secrets/access_key_encryption | wc -c)" -eq 32 ] || fail "加密密钥必须为 32 字节的 Base64 编码"
if [ -f pg-ca.crt ]; then
    chmod 644 pg-ca.crt
    set -- "$@" -v "$PWD/pg-ca.crt:/etc/semaphore-pg-ca.crt:ro,Z" -e PGSSLROOTCERT=/etc/semaphore-pg-ca.crt
fi
image=${SEMAPHORE_IMAGE:-semaphore-ops:$(cat VERSION)}
name=${SEMAPHORE_CONTAINER:-semaphore-ops}
docker image inspect "$image" >/dev/null 2>&1 || fail "未找到本地镜像 $image，请按 README 执行 docker build 或导入对应镜像"
if docker container inspect "$name" >/dev/null 2>&1; then
    fail "已存在 $name。重启请用 docker restart，升级请按 README 保留数据卷并重建容器"
fi
docker run -d --pull=never --name "$name" --restart unless-stopped \
    --network "${SEMAPHORE_NETWORK:-bridge}" \
    -p "127.0.0.1:${SEMAPHORE_PORT:-3000}:3000" \
    --env-file semaphore.env \
    -e SEMAPHORE_DB_DIALECT=postgres -e "SEMAPHORE_DB_NAME=$database" \
    -e SEMAPHORE_DB_PASS_FILE=/run/secrets/db_password \
    -e SEMAPHORE_ADMIN_PASSWORD_FILE=/run/secrets/admin_password \
    -e SEMAPHORE_ACCESS_KEY_ENCRYPTION_FILE=/run/secrets/access_key_encryption \
    -v "$name-config:/etc/semaphore" -v "$name-data:/var/lib/semaphore" \
    -v "$PWD/ssh.conf:/etc/ssh/ssh_config.d/semaphore.conf:ro,Z" \
    -v "$PWD/known_hosts:/etc/ssh/company_known_hosts:ro,Z" \
    --health-cmd='curl --noproxy 127.0.0.1 -fsS http://127.0.0.1:3000/api/ping' \
    --health-interval=10s --health-timeout=4s --health-retries=12 \
    "$@" "$image"
echo "正在等待 $name 就绪…"
for attempt in $(seq 1 75); do
    state=$(docker inspect -f '{{.State.Status}} {{.State.Health.Status}}' "$name")
    case "$state" in
        'running healthy') echo "Semaphore 已就绪，访问 http://127.0.0.1:${SEMAPHORE_PORT:-3000}"; exit 0 ;;
        'running starting') sleep 2 ;;
        *) break ;;
    esac
done
fail "应用未就绪（$state）。检查 docker logs --tail 80 $name，核对数据库地址、白名单、证书及账号权限。"
