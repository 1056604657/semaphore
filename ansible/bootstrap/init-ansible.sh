#!/bin/bash
# Rocky Linux 9 | 在百度云控制台以 root 执行。只替换下面的一行公钥。
bash <<'INIT_ANSIBLE'
set -euo pipefail
PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
public_key=$(cat <<'PUBLIC_KEY'
REPLACE_WITH_ANSIBLE_PUBLIC_KEY
PUBLIC_KEY
)

fail() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail '请以 root 执行。'
for cmd in ssh-keygen useradd runuser getent stat awk flock id tail; do
    command -v "$cmd" >/dev/null || fail "缺少命令 $cmd，请先检查系统环境。"
done
[[ $public_key != *$'\n'* && $public_key != *$'\r'* ]] || fail '只能填写一行 OpenSSH 公钥。'
read -r algorithm blob comment <<< "$public_key"
case "$algorithm" in
    ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521) ;;
    *) fail '请替换占位符，使用 OpenSSH 公钥，切勿填写私钥。' ;;
esac
printf '%s %s\n' "$algorithm" "$blob" | ssh-keygen -lf - || fail '公钥格式错误。'

exec 9>/run/init-ansible.lock
flock -n 9 || fail '已有初始化脚本在运行。'
home=/home/ansible
if ! getent passwd ansible >/dev/null; then
    [[ ! -e $home && ! -L $home ]] || fail '已有同名家目录，请先人工检查。'
    useradd --create-home --user-group --home-dir "$home" --shell /bin/bash ansible
fi
entry=$(getent passwd ansible)
[[ $entry == "$(getent -s files passwd ansible)" ]] || fail '请检查非本地账号。'
IFS=: read -r name _ uid gid _ dir shell <<< "$entry"
[[ $name == ansible && $uid -ge 1000 && $gid -ne 0 && $dir == "$home" && $shell == /bin/bash ]] ||
    fail '已有账号的 UID、组、家目录或登录 shell 不符合预期，请人工检查。'
[[ $(id -G ansible) == "$gid" && $(id -gn ansible) == ansible ]] ||
    fail '账号组权限与默认配置不同，请人工检查。'
[[ -d $home && ! -L $home && $(stat -c %u "$home") == "$uid" ]] ||
    fail '家目录或属主异常，请人工检查。'

# 以普通用户写入家目录，保留已有密钥及其访问限制。
runuser -u ansible -- /bin/bash --noprofile --norc -s -- "$algorithm" "$blob" <<'INSTALL_KEY'
set -euo pipefail
umask 077
cd /home/ansible
[[ ! -L .ssh ]] || { echo '拒绝写入 .ssh 符号链接。' >&2; exit 1; }
mkdir -p .ssh
chmod 700 .ssh
cd .ssh
file=authorized_keys
if [[ -L $file || ( -e $file && ! -f $file ) ]] ||
   [[ -f $file && $(stat -c %h "$file") != 1 ]]; then
    echo 'authorized_keys 不是独立普通文件，请人工检查。' >&2
    exit 1
fi
touch "$file"
chmod 600 "$file"
if awk -v alg="$1" -v key="$2" '
    /^[[:space:]]*#/ { next }
    { for (i=1; i<NF; i++) if ($i == alg && $(i+1) == key) found=1 }
    END { exit !found }
' "$file"; then
    echo '已存在该公钥，保留原有配置。'
else
    if [[ -s $file && -n $(tail -c 1 "$file") ]]; then printf '\n' >> "$file"; fi
    printf '%s %s semaphore\n' "$1" "$2" >> "$file"
    echo '已添加 ansible 登录公钥。'
fi
INSTALL_KEY
if command -v restorecon >/dev/null; then
    restorecon "$home" "$home/.ssh" "$home/.ssh/authorized_keys"
fi
if ! python3 -c 'import sys; sys.exit(sys.version_info < (3,9))' 2>/dev/null; then
    echo '提示：执行 Playbook 前请检查 Python 3.9 或更高版本。' >&2
fi
printf '主机名：%s\n' "$(cat /proc/sys/kernel/hostname)"
addresses=$(hostname -I 2>/dev/null | awk '{for(i=1;i<=NF;i++) if ($i ~ /^[0-9.]+$/) print $i}' || true)
echo 'known_hosts：仅复制与 BCC 内网 IP 一致的行。若出现 BCC_PRIVATE_IP，请手动替换。'
found=0
for pub in /etc/ssh/ssh_host_{ed25519,ecdsa,rsa}_key.pub; do
    [[ -s $pub ]] || continue
    read -r type key _ < "$pub"
    for addr in ${addresses:-BCC_PRIVATE_IP}; do
        printf '%s %s %s\n' "$addr" "$type" "$key"
    done
    found=1
done
[[ $found == 1 ]] || fail '登录公钥已配置，但未找到 SSH 主机公钥，请检查 sshd。'
INIT_ANSIBLE
