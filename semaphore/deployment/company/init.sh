#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
command -v openssl >/dev/null
if [ ! -f .env ]; then
    db_password=$(openssl rand -hex 24)
    admin_password=$(openssl rand -hex 18)
    encryption_key=$(openssl rand -base64 32)
    # Never replace an existing deployment's database password or encryption key.
    (
        set -C
        cat > .env <<EOF
POSTGRES_PASSWORD=$db_password
SEMAPHORE_ADMIN_PASSWORD=$admin_password
SEMAPHORE_ACCESS_KEY_ENCRYPTION=$encryption_key
EOF
    )
fi
if [ ! -f known_hosts ]; then
    touch known_hosts
    chmod 644 known_hosts
fi
echo '初始化完成。请保管 .env，并在 known_hosts 中登记经核实的主机公钥。'
