# Semaphore 离线打包与百度云部署

公司环境只运行 **一个 Semaphore 应用容器**。它连接已有的百度云 RDS for PostgreSQL，Ansible 在应用容器内执行。部署机只需 Linux、Docker Engine 和 OpenSSL，无需安装 Go、Node、pip、PostgreSQL 或 Compose。以下命令适用于 2.20.26-ops.13。

| 机器 | 需要的条件 | 交付物 |
|---|---|---|
| 联网备料机 | Git、Docker Engine、Buildx，能访问镜像仓库和依赖源 | 源码压缩包、构建环境、运行底座及校验文件 |
| 内网打包机 | Docker Engine、Buildx、GNU coreutils、tar，无需外网 | 部署目录，内含单个应用镜像 `semaphore.tar` |
| 公司部署机 | Docker Engine、OpenSSL，能访问百度云数据库内网端点 | 一个名为 `semaphore-ops` 的容器和两个持久卷 |

三台机器使用相同 Linux CPU 架构，建议用与部署机一致的 Linux/amd64。打包机与部署机可以是同一台。备料和打包使用 Docker 内置的 BuildKit 构建器，建议预留 20 GB 以上空间，VFS 驱动可能需要更多。全程使用有 Docker 权限的同一个系统用户。

## 1. 联网机准备依赖

从 GitHub 克隆后进入第二层 `semaphore` 下的部署目录。首次构建需要从联网机或公司内网镜像仓库取得依赖。完全隔离的机器无法直接访问国内公网源。

```sh
git clone https://github.com/1056604657/semaphore.git
cd semaphore/semaphore/deployment/company
sh offline.sh prepare /data/semaphore-kit
```

输出目录必须是新目录，位于源码树之外。脚本从当前 Git 提交导出公司版构建所需的源码，先提交自己的修改。准备好的目录含 `source.tar.gz`、`dependencies.tar`、`dependencies.sha256`、`commit`、`platform`、`SHA256SUMS`。把**整个目录**通过可信方式传入打包机的 `/data/semaphore-kit`。校验和用于发现传输损坏，不能替代可信来源。

| 依赖 | 默认来源 | 自定义变量 |
|---|---|---|
| Go 模块 | `https://goproxy.cn`，保留校验，不回退直连 | `GOPROXY` |
| npm | `https://registry.npmmirror.com` | `NPM_REGISTRY` |
| pip | `https://pypi.tuna.tsinghua.edu.cn/simple` | `OPS_PIP_INDEX_URL` |
| 基础镜像 | `node:24-alpine`、`golang:1.26.4-alpine`、`semaphoreui/semaphore:v2.20.26` | `NODE_IMAGE`、`GO_IMAGE`、`RUNTIME_IMAGE` |

在执行 `prepare` 的终端用 `export` 设置 Go、npm 源和基础镜像，可改为企业镜像仓库里的对应版本。默认的基础镜像来自 Docker Hub，国内软件源无法替代镜像仓库。不要把密码或访问令牌写入镜像 URL 和构建参数。官方运行底座已包含 Python 和 Ansible，构建时没有 pip 安装步骤。pip 源在执行 `build` 时写入运行镜像，内网启动模板默认 `PIP_NO_INDEX=1`，禁用联网安装。

## 2. 无外网的打包机生成镜像

首次打包使用空的源码目录。此步骤不需要 Git。先校验，再解压。

```sh
cd /data/semaphore-kit
sha256sum -c SHA256SUMS
mkdir -p /data/semaphore-src
tar -xzf source.tar.gz -C /data/semaphore-src
cd /data/semaphore-src/deployment/company
sh offline.sh build /data/semaphore-kit /data/semaphore-release
```

脚本检查平台、依赖清单和文件摘要，加载预备镜像，通过 `docker build --network=none --pull=false` 在本地编译前端及 Go，再断网检查应用版本、Ansible、Bash 和 curl。只改业务代码时可以在内网新版源码的 `deployment/company` 下复用依赖包，选用新的部署输出目录。更改依赖、基础镜像或构建工具链后需要重新备料。

把整个 `/data/semaphore-release` 交给部署机。里面只有应用镜像、启动脚本、配置样例、SSH 配置、版本号、说明及校验文件。没有 PostgreSQL 镜像、公司密码、AK/SK 或 SSH 私钥。

## 3. 公司部署机直连百度云 PostgreSQL

在百度云先建独立数据库和普通用户，示例为 `semaphore`。让此用户拥有该库和在目标 schema 建表、建索引、修改表结构的权限，应用首次启动及升级会执行迁移。不要给数据库超级用户权限。将部署机访问 RDS 的实际内网出口地址加入白名单，检查路由、安全组、内网 DNS 和端口。使用数据库控制台给出的内网域名和实际端口。

首次部署使用独立目录，示例把部署包复制到 `/opt/semaphore-ops`。不要与旧的 Compose 目录混用。

```sh
cd /opt/semaphore-ops
sha256sum -c SHA256SUMS
docker load -i semaphore.tar
sh run.sh init
vi semaphore.env
vi secrets/db_password
```

修改 `semaphore.env` 中的下列字段。地址不带协议、端口或路径。Docker 的 env 文件里不要给值另加引号或写 shell 变量。

```dotenv
SEMAPHORE_DB_HOST=replace-with-rds-private-endpoint
SEMAPHORE_DB_PORT=5432
SEMAPHORE_DB=semaphore
SEMAPHORE_DB_USER=semaphore
SEMAPHORE_DB_OPTIONS={"sslmode":"verify-full"}
```

- 在 `secrets/db_password` 中填写单行数据库原始密码，无需 URL 编码、引号或变量名。脚本会把 `SEMAPHORE_DB` 同步给程序使用的 `SEMAPHORE_DB_NAME`。
- 优先在百度云开启 SSL。默认 `verify-full` 校验证书和主机名。若使用私有 CA，将百度云提供的可信 PEM 证书链保存为当前目录的 `pg-ca.crt`，脚本会自动挂载。域名须匹配证书。实例未开启 SSL 时默认会连接失败。只有公司允许内网明文连接时才手动改成 `SEMAPHORE_DB_OPTIONS={"sslmode":"disable"}`。
- `secrets/admin_password` 保存首次登录用的随机密码。`secrets/access_key_encryption` 是用于保护平台凭据的长期密钥。首次接入已有数据库时须先恢复与该库配套的密钥及配置卷。妥善备份，丢失后无法解密旧凭据。
- 在 `known_hosts` 登记通过可信渠道核对过的 SSH 主机公钥。AK/SK 在登录后的凭据中心配置。初次启动页面可以暂时留空 `known_hosts`，执行 SSH 前必须补全。

```sh
sh run.sh start
docker ps --filter name=semaphore-ops
docker logs --tail 80 semaphore-ops
```

`run.sh start` 内直接调用 `docker run -d --pull=never`，等到健康检查通过才报告就绪。不会创建 PostgreSQL 容器。默认只绑定服务器的 `127.0.0.1:3000`。可在管理电脑上用 SSH 隧道访问，或通过公司内网 HTTPS 反向代理接入。端口冲突时用 `SEMAPHORE_PORT=3001 sh run.sh start`。

```sh
# 在管理电脑执行，将 user 和 host 换为运维机的账号和地址
ssh -N -L 3000:127.0.0.1:3000 user@host
```

打开 http://127.0.0.1:3000 ，用户名 `admin`。在部署机私下查看 `secrets/admin_password`，首次登录后修改密码。文件仅用于初始建号。运行时密码文件单独只读挂载，宿主机的 `secrets/` 目录必须保持 0700。Docker 管理员仍能读取容器配置和密钥。

### 更新和故障排查

- 日常重启用 `docker restart semaphore-ops`。查看健康状态用 `docker inspect -f '{{.State.Health.Status}}' semaphore-ops`。登录后再核对项目和审计。若数据库连接失败，先核对域名、端口、白名单、账号和 CA，再看建表权限。
- 数据库地址、密码、证书、`semaphore.env` 或挂载文件有改动，需要重建应用容器。保留 `semaphore-ops-config`、`semaphore-ops-data` 两个卷和原配置。升级前做数据库快照、卷备份，另行保护 `secrets/`，保留上一版部署包。升级失败时，数据库迁移可能要求配套还原，不能只回切镜像。
- 新版先在单独的暂存目录验证 `SHA256SUMS`，加载 `semaphore.tar`。将新版本的 `run.sh`、`VERSION` 等发布文件更新到原部署目录，保留 `semaphore.env`、`secrets/`、`known_hosts` 和 `pg-ca.crt`。在原目录执行下列命令。

```sh
docker stop semaphore-ops
docker rm semaphore-ops
sh run.sh start
```

- 打包机断网不影响部署机访问内网 GitLab、百度云接口和 SSH。这些运行时访问仍需开通。云端模板默认关闭 Rocky 公告同步和批量脚本授权。部署机具备公告出口后再设 `SEMAPHORE_ROCKY_FEED=true`。若使用额外 Python 包、Galaxy 角色或集合，应提前随镜像或内部仓库提供，离线环境不要依赖首次启动在线安装。

## 可选的本地测试环境

仅在源码目录 `semaphore/deployment/company` 使用下面的 Compose 流程。它会另外启动 PostgreSQL 16，卷、账号与生产环境相互独立。联网构建参数在 `compose.yaml` 的 `build.args` 中。

```sh
sh init.sh
docker compose config -q
docker compose up -d --build --wait
docker compose ps
```

本地管理员密码在 `.env`，沿用原配置卷及密钥。使用 `docker compose stop` 停止。云端单容器部署不读取此文件。

## 从 ops.11 或更早版本升级巡检角色

ops.12 和 ops.13 相对 ops.11 无需新增数据库表。先备份数据库和部署密钥，保留原来的 `SEMAPHORE_ACCESS_KEY_ENCRYPTION`。同步更新 GitLab 中完整的 `roles/inspection`，并重新构建部署。核对生效的镜像标签和仓库提交，各节点保持一致。首次手动采集后请检查资产详情，确保清单关联本次任务，再核对安全公告。

已绑定 BCC 账号的凭据只接受完整的本地登录名和密码。手动更新时将 AK、SK 同时填入对应字段。仅修改负责人、用途或轮换日期时保持「替换密钥」关闭。轮换日期只控制提醒。

## Rocky 官方公告

单容器的 `semaphore.env` 默认关闭后台同步，本地 Compose 默认开启 `SEMAPHORE_ROCKY_FEED=true`。请允许 Semaphore 访问 `https://errata.rockylinux.org`，只请求公共公告分页，不上传内部主机或软件包信息。服务启动后同步最新页，约每 6 小时更新最新页，后台每 2 分钟回补一页历史数据。若禁止定时出站，在 `.env` 设置 `SEMAPHORE_ROCKY_FEED=false` 并重新创建应用容器。手动同步仍需访问公告源。直接运行二进制程序时，只有显式配置为 `true` 才启动后台同步。

升级到 2.20.26-ops.9 前备份数据库，迁移新增两张公告表。仅同步公告不会运行 Ansible。主机软件包采集需要按 [Ansible 指南](../../../ansible/README.md) 更新 GitLab 的角色、配置调查变量并人工发起巡检。

## 批量执行 / Run script

从 2.20.26-ops.9 升到 2.20.26-ops.13 前请备份数据库和加密密钥。启动会新增 `project__script_record` 表。功能默认关闭，平台管理员也需要单独授权。首次接入建议只授权一名运维和一个测试清单。

1. 在项目内选定一个已经可用的 BCC 连通性模板。它只提供任务归属、清单和执行权限。启用 Limit，固定清单，关闭清单替换和参数覆盖，移除额外 CLI 参数。使用普通 Ansible 模板，清空模板和清单的 Runner Tag。脚本任务使用平台内置的执行逻辑，不读取仓库中的 playbook、调查变量或环境变量。每次运行无需操作 GitLab。
2. 清单绑定 SSH 私钥，不绑定提权密钥。目标机需安装 Python、Bash 和 GNU timeout，允许 ansible 用户登录。核验主机公钥并填入 `known_hosts`。请先确认 ansible 用户没有免密 sudo、Docker 管理权限或不必要的敏感文件读取权限。平台不请求提权，脚本仍然拥有该账号在系统内的实际权限。控制节点只允许运行可信模板，限制网络和管理员访问。
3. 在对应项目、模板、清单、密钥及成员详情或 API 响应中核对数字 ID。在单容器部署的 `semaphore.env` 中替换下方设置（本地 Compose 使用 `.env`）。示例值均为虚构编号，需逐一替换。不要将 AK/SK、私钥或密码写入授权项、脚本、任务名或输出。

```dotenv
SEMAPHORE_SCRIPT_GRANTS=[{"project_id":101,"template_id":203,"inventory_id":304,"ssh_key_id":405,"user_ids":[506]}]
```

4. 云端按上面的步骤重建应用容器。本地测试环境执行 `docker compose up -d --build --wait`。多节点需使用相同的授权与加密配置。撤权时移除对应 ID 并重建所有应用容器，同时单独检查已启动任务。每个用户在同一项目只配置一个范围，一个清单可包含多个 BCC 账号。
5. 从「批量执行」选机，或在资产中心勾选运行中主机后进入。先在测试机上验证身份、公钥检查、审核结果和错误处理。单机试运行是真实执行。成功后点击「核对剩余主机」，确认列表及脚本后再执行。中途离开页面会丢失未提交的选择和编辑内容。

运行时只复核所选账号与地域的实例，拒绝演示主机、身份变化及非私网 IPv4。默认并发 10、单机超时 300 秒，有失败就停止后续批次。人工停止、超时或断连不保证撤销远端已开始的操作。未确认的机器先核实状态，避免重复执行。脚本从标准输入读取，适用于非交互 Bash。语法检查不能预测影响。

任务名称和主机信息出现在任务历史与审计中。脚本正文及逐机输出用部署中的 `SEMAPHORE_ACCESS_KEY_ENCRYPTION` 加密，只有仍获授权的发起人可查看。七天后不可读取，按小时清理。更换加密密钥前应考虑历史数据和备份恢复。标准输出和错误输出分别最多保留 8192 字符，常见凭据格式会被遮盖，其他敏感内容仍可能出现。导出的 JSON 不含脚本正文，仍需按内部数据保管。审计摘要和备份另按公司的留存制度处理。
