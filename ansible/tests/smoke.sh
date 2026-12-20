#!/usr/bin/env bash
# 仅对脚本创建的本机 Rocky Linux 容器执行。需要 Docker、OpenSSH 和 ansible-playbook。
set -euo pipefail
cd "$(dirname "$0")/.."
export ANSIBLE_CONFIG="$PWD/ansible.cfg"
command -v ansible-playbook >/dev/null
lab=$(mktemp -d)
container=""
cleanup() {
    if [[ -n "$container" ]]; then
        docker rm -f "$container" >/dev/null
    fi
    rm -rf -- "$lab"
}
trap cleanup EXIT
export ANSIBLE_SSH_CONTROL_PATH_DIR="$lab/control"
ssh-keygen -q -t ed25519 -N '' -f "$lab/id"
container=$(docker run -d --rm -p 127.0.0.1::22 rockylinux/rockylinux:9 sleep 1800)
sed "s|^REPLACE_WITH_ANSIBLE_PUBLIC_KEY$|$(awk '{print $1, $2}' "$lab/id.pub")|" \
    bootstrap/init-ansible.sh > "$lab/init.sh"
# 可选的企业 HTTPS 代理 CA 包，仅在临时容器安装测试依赖时使用。
if [[ -n "${LAB_CA_BUNDLE:-}" ]]; then
    docker cp "$LAB_CA_BUNDLE" "$container:/tmp/lab-ca.crt"
fi
docker exec -i "$container" bash -seu <<'SETUP'
ca=/etc/pki/tls/certs/ca-bundle.crt
if [[ -f /tmp/lab-ca.crt ]]; then
    ca=/tmp/lab-ca.crt
fi
dnf -q -y --setopt=sslcacert="$ca" --setopt=install_weak_deps=False install openssh-server python3
ssh-keygen -A
SETUP
if docker exec -i "$container" bash < bootstrap/init-ansible.sh; then
    echo '未替换公钥时应拒绝执行' >&2
    exit 1
fi
docker exec "$container" bash -ec '! getent passwd ansible'
for i in 1 2; do
    docker exec -i "$container" bash < "$lab/init.sh" > "$lab/bootstrap.log"
    grep -q ' ssh-ed25519 ' "$lab/bootstrap.log"
done
docker exec -i "$container" bash -seu <<'SETUP'
cd /home/ansible/.ssh
test "$(id -Gn ansible)" = ansible
test "$(stat -c %U:%a .)" = ansible:700
test "$(stat -c %U:%a authorized_keys)" = ansible:600
test "$(wc -l < authorized_keys)" -eq 1
/usr/sbin/sshd -o PasswordAuthentication=no -o PermitRootLogin=no -o UsePAM=yes
SETUP
endpoint=$(docker port "$container" 22/tcp)
port=${endpoint##*:}
docker cp "$container:/etc/ssh/ssh_host_ed25519_key.pub" "$lab/host.pub"
printf '[127.0.0.1]:%s %s\n' "$port" "$(cat "$lab/host.pub")" > "$lab/known_hosts"
cat > "$lab/hosts.yml" <<EOF
managed:
  hosts:
    rocky-test:
      ansible_host: 127.0.0.1
      ansible_port: $port
      ansible_ssh_private_key_file: $lab/id
      ansible_ssh_common_args: '-o UserKnownHostsFile=$lab/known_hosts'
      ansible_python_interpreter: /usr/bin/python3
EOF
if ansible-playbook -i "$lab/hosts.yml" playbooks/connectivity.yml > "$lab/empty.log" 2>&1; then
    echo '缺少 Limit 时应拒绝执行' >&2
    exit 1
fi
grep -q '请在 Limit' "$lab/empty.log"
export SEMAPHORE_RPM_DIR="$lab"
for play in connectivity inspection; do
    ansible-playbook -i "$lab/hosts.yml" "playbooks/$play.yml" --limit rocky-test \
        -e inspection_collect_packages=true | tee "$lab/$play.log"
    grep -Eq 'changed=0 +unreachable=0 +failed=0' "$lab/$play.log"
done
grep -Eq '"主版本": "9"' "$lab/inspection.log"
grep -Eq '"RPM包名数量": [1-9]' "$lab/inspection.log"
manifest="$lab/$(printf %s rocky-test | sha256sum | cut -d' ' -f1).rpm.tsv"
test -s "$manifest"
test "$(stat -c %a "$manifest")" = 600
awk -F '\t' 'NF != 4 {exit 1}' "$manifest"
