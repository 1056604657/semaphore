# Semaphore 本地部署

在 Linux 主机上准备 Docker BuildKit、Docker Compose v2 和 OpenSSL，在本目录运行：

```sh
sh init.sh
docker compose config -q
docker compose up -d --build --wait
docker compose ps
```

本机打开 http://127.0.0.1:3000 。账号为 admin，首次登录密码是本目录 .env 里的 SEMAPHORE_ADMIN_PASSWORD。初始化脚本只在文件缺失时生成随机值。重建应用容器后沿用原有数据库和配置卷。首次登录后在页面修改密码。若端口冲突，在 .env 中增加 SEMAPHORE_PORT=3001。

- Compose 从本仓库构建前端和 Go 程序，沿用官方 v2.20.26 的 Ansible 运行环境并连接 PostgreSQL 16。首次升级前备份数据库和 .env。预构建部署时，用 docker load 导入定制镜像，将 SEMAPHORE_IMAGE 设为对应本地标签，再用 docker compose up -d --no-build --wait 启动。仅发布回环端口，内网访问由管理机 HTTPS 反向代理接入。
- 通过可信渠道核实受管主机的 SSH 公钥后，在本目录 known_hosts 中登记。SSH 客户端启用严格校验。若以替换文件的方式更新绑定挂载，执行 docker compose up -d --force-recreate semaphore 重新挂载。
- GitLab 仓库建议用验证服务器证书的 HTTPS 只读连接。设置模板时参考 [Ansible 指南](../../../ansible/README.md)。本地执行模式下，模板和 Inventory 的 Runner Tag 均留空。
- 首次登录后，在审计日志中核对登录事件。为每个安装实例配置不同的 SEMAPHORE_AUDIT_INSTANCE_ID，保留期限按内部要求配置。
- 定期备份 PostgreSQL 和 semaphore_config 配置卷，单独加密保管 .env 及其中的凭据保护密钥。保留数据库与密钥配套的恢复版本。初始化脚本生成的新密钥不能解密以前保存的凭据。
- 使用 docker compose stop 停止，docker compose start 启动。数据库卷、配置卷和 .env 均需持久保存。

## Rocky 官方公告

本目录的 Compose 默认开启 `SEMAPHORE_ROCKY_FEED=true`。请允许 Semaphore 访问 `https://errata.rockylinux.org`，只请求公共公告分页，不上传内部主机或软件包信息。服务启动后同步最新页，约每 6 小时更新最新页，后台每 2 分钟回补一页历史数据。若禁止定时出站，在 `.env` 设置 `SEMAPHORE_ROCKY_FEED=false` 并重新创建应用容器。手动同步仍需访问公告源。直接运行二进制程序时，只有显式配置为 `true` 才启动后台同步。

升级到 2.20.26-ops.9 前备份数据库，迁移新增两张公告表。仅同步公告不会运行 Ansible。主机软件包采集需要按 [Ansible 指南](../../../ansible/README.md) 更新 GitLab 的角色、配置调查变量并人工发起巡检。
