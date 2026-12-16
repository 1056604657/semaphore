# 百度云 BCC 主机选择与 Docker 升级

适用环境为单台 Linux 服务器、Docker Run、Semaphore 本地执行器和外部 PostgreSQL RDS。基于社区版 v2.20.26。首次运行只用示例 Playbook 核对目标，脚本只查询 BCC，示例不会 SSH 登录或修改服务器。

**不要直接覆盖旧容器。** 先核实旧版本，备份 RDS 和原加密配置，用隔离的数据库副本演练。新程序启动时可能自动迁移数据库。切换前暂停调度、Webhook 和外部任务入口，等待在途任务结束。任何时候都不要让两套调度器同时连接同一个生产库。

## 1. 在公司服务器构建镜像

从仓库根目录构建，需要完整源码、Docker BuildKit，以及访问基础镜像源、npm、Go 模块源和 PyPI 的网络。无需在宿主机安装 Go、Node、Python 或 Ansible。使用公司服务器本机架构构建。不要将 Mac ARM64 构建的镜像直接复制给 x86_64 主机。

```bash
git clone --branch main https://github.com/1056604657/semaphore.git
cd semaphore
git rev-parse HEAD
IMAGE=semaphore-bcc:2.20.26-bcc.1
DOCKER_BUILDKIT=1 docker build -f ansible/Dockerfile -t "$IMAGE" .
docker run --rm --entrypoint semaphore "$IMAGE" version
docker run --rm --entrypoint python3 "$IMAGE" -I /opt/bcc/cloud.py --help
docker run --rm --network none --entrypoint python3 \
  -v "$PWD/ansible:/tests:ro" -w /tests "$IMAGE" -B -m unittest discover -s tests -v
```

已拉取整个目录时，直接进入含 go.mod 的目录，从 IMAGE 这一行开始。需要自有 Go 代理时，给 build 增加 `--build-arg GOPROXY=https://你的内部代理`。不要用构建参数传凭证。版本输出应以 `2.20.26-bcc.1` 开头。上游官方镜像自身没有这个功能。

## 2. 核对旧环境并备份

下列命令在 Bash 中执行。将 OLD 换成实际容器名。命令只展示环境变量名，不展示值。

```bash
docker ps --format 'table {{.Names}}\t{{.Image}}\t{{.Ports}}'
OLD=semaphore
docker exec "$OLD" semaphore version
docker inspect -f '{{.Config.Image}} {{.Image}} {{.HostConfig.NetworkMode}} {{.HostConfig.RestartPolicy.Name}}' "$OLD"
docker inspect -f '{{range .Mounts}}{{println .Source "->" .Destination "rw=" .RW}}{{end}}' "$OLD"
docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$OLD" | cut -d= -f1
docker port "$OLD"
```

- 核对真实版本。若旧版比 v2.20.26 新，停止降级。若确为 2.0.x、使用 BoltDB 或跨越多个大版本，先按对应版本升级说明分段演练。这里仅验证了 v2.20.26 同版本换镜像。
- 在百度云控制台创建 PostgreSQL RDS 快照或可恢复备份，记录恢复时间点。在隔离网络恢复到独立测试库并检查可用性。切换前再做一次最终备份。数据库副本包含定时任务和真实凭证，测试时隔离外发网络及生产 Runner，避免触发生产任务。
- 保存原始 docker run 启动脚本、环境文件、挂载的配置目录、加密密钥或 keyring、TLS 证书、反向代理、端口及网络参数。保持原文件权限。若配置只在容器内，可在受控目录执行下列备份。不要将备份放在本仓库。

```bash
umask 077
BACKUP="/var/backups/semaphore-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"
docker cp "$OLD:/etc/semaphore" "$BACKUP/config"
docker inspect -f '{{.Image}}' "$OLD" > "$BACKUP/image-id"
```

**必须保留原来的 SEMAPHORE_ACCESS_KEY_ENCRYPTION 或原 keyring 及其挂载。** 旧密钥丢失时不要随机生成替代品。RDS 保存密文，解密材料必须另外备份。若旧环境未启用加密，先在副本上按原版本的密钥迁移流程处理；本功能在没有活动加密密钥时拒绝读取。不要把 AK/SK、容器完整 inspect 输出或数据库密码发到 Git。

## 3. 演练与正式替换

优先复制原 docker run 命令，只更换镜像，另取新容器名。先使用**独立测试库和隔离配置副本**，核实 config.json、环境变量和文件型 Secret 均指向测试环境。测试容器使用不同端口，不接入生产代理。预演成功后，在维护窗口使用生产配置重复操作。

下面是生产切换示例。假设原容器名 semaphore，网络 bridge，本机反向代理访问 127.0.0.1:3000，配置目录 /srv/semaphore/config，原环境文件 /srv/semaphore/semaphore.env。按第 2 节结果替换路径，补齐原有挂载、网络、时区和端口。保留旧容器以便回退。不要额外挂载旧版二进制覆盖 /usr/local/bin/semaphore。

```bash
# 先检查实际配置再执行。以下命令会停掉旧服务。
OLD=semaphore
NEW=semaphore-bcc
IMAGE=semaphore-bcc:2.20.26-bcc.1
test -f /srv/semaphore/semaphore.env && test -d /srv/semaphore/config || exit 1
docker stop -t 120 "$OLD" || exit 1
docker run -d --name "$NEW" --restart unless-stopped \
  --network bridge -p 127.0.0.1:3000:3000 \
  --env-file /srv/semaphore/semaphore.env \
  --mount type=bind,src=/srv/semaphore/config,dst=/etc/semaphore \
  "$IMAGE"
docker logs --tail 60 "$NEW"
docker exec "$NEW" semaphore version
docker exec "$NEW" semaphore vault check --config /etc/semaphore/config.json
curl -fsS http://127.0.0.1:3000/api/ping
```

检查原环境文件中的 SEMAPHORE_DB_DIALECT 为 postgres，SEMAPHORE_DB_HOST、SEMAPHORE_DB_PORT、SEMAPHORE_DB、SEMAPHORE_DB_USER、SEMAPHORE_DB_PASS 或对应文件、TLS 配置及加密方式保持一致。若使用自定义配置路径或仅靠环境变量启动，沿用原命令。不要重复导入示例项目。确认旧容器不会因重启策略自动复活。

预期健康检查返回 pong。核查数据库迁移日志、原项目、用户及历史任务。`vault check` 检查密钥引用，仍须通过第 5 节验证实际解密。旧配置未确认前不要恢复定时任务。

## 4. 复用项目 Key Store

打开项目的 Key Store，确认存在唯一的 **BAIDU_ACCOUNT**，类型为 **String / 字符串**，使用本地数据库加密存储。保持大小写。变量组中的同名环境变量不会被读取。不要为了试验覆盖原始值。先用假值和隔离账号确认结构。

支持多账号对象列表，也支持单个以账号名为键的 JSON 对象。例中的值均为占位符。

```json
[
  {"ccslocal_stg":{"ak":"EXAMPLE_AK_1","sk":"EXAMPLE_SK_1","region":"gz"}},
  {"ccslocal_prd":{"ak":"EXAMPLE_AK_2","sk":"EXAMPLE_SK_2","regions":["bj","su"]}}
]
```

账号名以小写字母开头，只用小写字母、数字和单下划线，不以单下划线结尾。每个账号只出现一次。必须是合法 JSON，region 需要双引号，数组成员是对象，不能把对象写成字符串。确认旧数据格式后再复用。缺少地域或查询失败时不会回退到全量执行。

地域使用 BCC 服务域名中的代码。广州 gz，北京 bj，苏州 su。示例中的 sz 未在[官方地域表](https://cloud.baidu.com/doc/BCC/s/0jwvyo603)列出，请依据实际账号核对。为 AK/SK 授予所需地域的[查询实例列表](https://intl.cloud.baidu.com/zh/doc/BCC/s/xmx4mzn1j)权限，放通到 bcc.<region>.baidubce.com 的 HTTPS。脚本使用百度云 Python SDK 并按 nextMarker 翻页。

## 5. 在 UI 新建一个验收模板

| 页面 | 设置 |
| --- | --- |
| Key Store | 已有 BAIDU_ACCOUNT 保持原样。另选一个 None 类型密钥供本地示例使用。 |
| Repositories | 新增本地仓库，路径填 /opt/bcc，分支 main，密钥 None。如设置了仓库目录限制，按下面的 Git 方式接入。 |
| Inventory | 新建 File 类型，路径精确填 ansible/inventory/cloud.py。使用模板仓库。示例不需要 SSH 凭证。 |
| Task Templates | App 选 Ansible，使用上述固定 Inventory 和仓库。关闭运行时替换 Inventory。Playbook 填 ansible/playbooks/preview.yml。 |
| Survey Variables | 新增变量，名称 target，标题 Target，类型 Choose hosts / 选择主机，必填，Extra variable，无默认值。 |
| 选项 | 名称可自定义，值为 account_ccslocal_stg 等已授权组名。每个账号一个选项。先仅加入测试账号。 |

如用 Git 仓库，仓库根目录必须包含 ansible/。选用公司自己的受控仓库和经审核的分支或提交，保持上表两个相对路径。本地镜像内置的示例和 Git 中的示例内容一致。不要将不受信任的仓库接入有生产权限的执行器。

点击 Run，选择账号，核对主机名、实例别名、私网 IP、VPC 和 Tag。按标签筛选后勾选两台，确认目标再执行。日志只能出现这两台，changed=0、failed=0。取消、空选、跨账号和失效别名应无法执行。示例只使用 debug，不能证明 SSH 连通。后续执行真实 Playbook 需要单独配置 SSH 凭证和私网路由。

## 6. 数据流和限制

- 账号组由模板显式配置。预览、提交校验及本地任务启动时分别查询所选账号。仅将该账号配置通过标准输入传给镜像中的 /opt/bcc/cloud.py，不向仓库脚本、Playbook 参数或前端提供 AK/SK。替换 cloud.py 后需重新构建镜像。无需旧版 SEMAPHORE_TARGET_ROOT 挂载。
- 以账号、地域、实例 ID 组成稳定别名。使用私网 IPv4，查询包含非运行实例。脚本生成 account_*、tag_*、vpc_* 组，标签中的特殊字符会转换成下划线。弹窗内 Tag 和 VPC 用于筛选。运行时只向 Ansible 交付勾选别名及最新私网 IP，完整分组不会进入运行清单。Playbook 使用 `hosts: "{{ target }}"`。实例消失会阻止执行。
- 单次脚本超时 45 秒，输出上限 32 MiB。地域过多、权限不足、网络错误、实例无有效私网 IPv4 时检查配置。主机、IP 和标签会展示给有模板读取权限的用户，勿把机密写在标签中。单个共享 Secret 不提供账号间的强隔离。
- 本方案只适用于本地执行器及交互式选机。远程 Runner、无人值守调度和工作流未纳入支持范围。仅对指定路径及 hosts 类型的 target 启用。其他普通模板仍走原逻辑。

## 7. 回滚

先停新容器，停止入口流量和调度。检查 RDS 是否已迁移或写入。若已发生不兼容变更或无法确认，先在独立实例恢复切换前备份，核对切换期间新增数据，恢复旧配置和原密钥，使用旧镜像连接已验证的恢复库。不要直接让旧程序连接升级后的未知库。若原库兼容且配置未变，可执行：

```bash
docker stop -t 120 "$NEW"
docker start "$OLD"
docker logs --tail 60 "$OLD"
curl -fsS http://127.0.0.1:3000/api/ping
```

核对登录、密钥解密、任务记录和调度状态后再恢复流量。确认回滚窗口结束后再处理旧容器及备份。

参考 [Semaphore 官方 Docker 部署说明](https://semaphoreui.com/docs/admin-guide/installation/docker)。
