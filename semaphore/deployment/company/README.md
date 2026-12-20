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

## 升级到 2.20.26-ops.12

从 ops.11 升级无需新增数据库表。先备份数据库和部署密钥，保留原来的 `SEMAPHORE_ACCESS_KEY_ENCRYPTION`。同步更新 GitLab 中完整的 `roles/inspection`，并重新构建部署。核对生效的镜像标签和仓库提交，各节点保持一致。首次手动采集后请检查资产详情，确保清单关联本次任务，再核对安全公告。

已绑定 BCC 账号的凭据只接受完整的本地登录名和密码。手动更新时将 AK、SK 同时填入对应字段。仅修改负责人、用途或轮换日期时保持「替换密钥」关闭。轮换日期只控制提醒。

## Rocky 官方公告

本目录的 Compose 默认开启 `SEMAPHORE_ROCKY_FEED=true`。请允许 Semaphore 访问 `https://errata.rockylinux.org`，只请求公共公告分页，不上传内部主机或软件包信息。服务启动后同步最新页，约每 6 小时更新最新页，后台每 2 分钟回补一页历史数据。若禁止定时出站，在 `.env` 设置 `SEMAPHORE_ROCKY_FEED=false` 并重新创建应用容器。手动同步仍需访问公告源。直接运行二进制程序时，只有显式配置为 `true` 才启动后台同步。

升级到 2.20.26-ops.9 前备份数据库，迁移新增两张公告表。仅同步公告不会运行 Ansible。主机软件包采集需要按 [Ansible 指南](../../../ansible/README.md) 更新 GitLab 的角色、配置调查变量并人工发起巡检。

## 批量执行 / Run script

从 2.20.26-ops.9 升到 2.20.26-ops.12 前请备份数据库和加密密钥。启动会新增 `project__script_record` 表。功能默认关闭，平台管理员也需要单独授权。首次接入建议只授权一名运维和一个测试清单。

1. 在项目内选定一个已经可用的 BCC 连通性模板。它只提供任务归属、清单和执行权限。启用 Limit，固定清单，关闭清单替换和参数覆盖，移除额外 CLI 参数。使用普通 Ansible 模板，清空模板和清单的 Runner Tag。脚本任务使用平台内置的执行逻辑，不读取仓库中的 playbook、调查变量或环境变量。每次运行无需操作 GitLab。
2. 清单绑定 SSH 私钥，不绑定提权密钥。目标机需安装 Python、Bash 和 GNU timeout，允许 ansible 用户登录。核验主机公钥并填入 `known_hosts`。请先确认 ansible 用户没有免密 sudo、Docker 管理权限或不必要的敏感文件读取权限。平台不请求提权，脚本仍然拥有该账号在系统内的实际权限。控制节点只允许运行可信模板，限制网络和管理员访问。
3. 在对应项目、模板、清单、密钥及成员详情或 API 响应中核对数字 ID。只在部署机的 `.env` 中加入下方一行。示例值均为虚构编号，需逐一替换。不要将 AK/SK、私钥或密码写入授权项、脚本、任务名或输出。

```dotenv
SEMAPHORE_SCRIPT_GRANTS='[{"project_id":101,"template_id":203,"inventory_id":304,"ssh_key_id":405,"user_ids":[506]}]'
```

4. 在本目录运行 `docker compose config -q`，然后执行 `docker compose up -d --build --wait`。使用预构建镜像时先检查 `SEMAPHORE_IMAGE` 指向新版。多节点需使用相同的授权与加密配置。撤权时移除对应 ID 并重建所有应用容器，同时单独检查已启动任务。每个用户在同一项目只配置一个范围，一个清单可包含多个 BCC 账号。
5. 从「批量执行」选机，或在资产中心勾选运行中主机后进入。先在测试机上验证身份、公钥检查、审核结果和错误处理。单机试运行是真实执行。成功后点击「核对剩余主机」，确认列表及脚本后再执行。中途离开页面会丢失未提交的选择和编辑内容。

运行时只复核所选账号与地域的实例，拒绝演示主机、身份变化及非私网 IPv4。默认并发 10、单机超时 300 秒，有失败就停止后续批次。人工停止、超时或断连不保证撤销远端已开始的操作。未确认的机器先核实状态，避免重复执行。脚本从标准输入读取，适用于非交互 Bash。语法检查不能预测影响。

任务名称和主机信息出现在任务历史与审计中。脚本正文及逐机输出用部署中的 `SEMAPHORE_ACCESS_KEY_ENCRYPTION` 加密，只有仍获授权的发起人可查看。七天后不可读取，按小时清理。更换加密密钥前应考虑历史数据和备份恢复。标准输出和错误输出分别最多保留 8192 字符，常见凭据格式会被遮盖，其他敏感内容仍可能出现。导出的 JSON 不含脚本正文，仍需按内部数据保管。审计摘要和备份另按公司的留存制度处理。
