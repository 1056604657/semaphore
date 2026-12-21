# 百度云部署 Semaphore

在能访问国内网站的百度云 Linux 机器上直接构建。生产只启动 **一个 Semaphore 容器**，Ansible 已在镜像里，数据库使用已有的百度云 PostgreSQL。[配置 AK/SK、初始化新机和添加 Playbook](../../../README.md)

## 1. 直接构建

准备 Docker Engine（带 BuildKit 和 Buildx）、OpenSSL、约 20 GB 可用空间。通过内网 GitLab 或源码包把代码放到机器上。进入仓库里的 `semaphore/` 子目录，确认这里有 `go.mod`、`web/` 和 `deployment/`，执行一条命令。

```sh
docker build -f deployment/company/Dockerfile -t "semaphore-ops:$(cat deployment/company/VERSION)" .
```

默认用 DaoCloud 拉取固定摘要的 Node、Go 和 Semaphore 运行镜像，npm 用 npmmirror，Go 模块和校验走 goproxy.cn。官方运行镜像已含 Python 和 Ansible，构建无需 pip 下载。运行时 pip 默认用清华源。只运行随附的两个 Playbook 无需额外安装依赖。

<details>
<summary>网络白名单与公司镜像仓库</summary>

构建机需能访问 `docker.m.daocloud.io`、`registry.npmmirror.com`、`goproxy.cn` 及它们返回的下载地址。国内公共镜像可能限流或重定向。若网络策略阻止拉取，请在上述命令最后的点号之前加对应的 `--build-arg 参数名=值`，使用公司可达的镜像或代理。

| 参数 | 对应内容 |
| --- | --- |
| `NODE_IMAGE`、`GO_IMAGE`、`RUNTIME_IMAGE` | 公司仓库中的 node:24-alpine、golang:1.26.4-alpine、semaphoreui/semaphore:v2.20.26 完整镜像地址，摘要见 [Dockerfile](Dockerfile) |
| `NPM_REGISTRY`、`GOPROXY`、`GOSUMDB` | npm、Go 代理与校验服务。Go 默认不回退直连 |
| `PIP_INDEX_URL` | 默认 `https://pypi.tuna.tsinghua.edu.cn/simple`，可在 `semaphore.env` 设 `PIP_NO_INDEX=1` 禁用 |

不要把凭据写进构建参数。部署机还要能访问 RDS、内网 GitLab、各地域 BCC 接口（HTTPS 443）和目标机内网 SSH（TCP 22）。若打包和部署使用不同主机，只需转移这一个应用镜像（`docker save` / `docker load`）和下一节列出的四个部署文件，保持 CPU 架构相同。

</details>

## 2. 连接百度云 PostgreSQL

在百度云先建独立数据库和普通用户，示例为 `semaphore`。让此用户拥有该库和在目标 schema 建表、建索引、修改表结构的权限，应用首次启动及升级会执行迁移。不要给数据库超级用户权限。将部署机访问 RDS 的实际内网出口地址加入白名单，检查路由、安全组、内网 DNS 和端口。使用数据库控制台给出的内网域名和实际端口。

首次部署时从刚才的源码目录执行以下命令，用独立目录保管配置。请使用有 Docker 和目标目录权限的账号。

```sh
mkdir -p /opt/semaphore-ops
cp deployment/company/run.sh deployment/company/VERSION deployment/company/ssh.conf deployment/company/semaphore.env.example /opt/semaphore-ops/
cd /opt/semaphore-ops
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

## 3. 启动并登录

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

登录后按[首页四步指南](../../../README.md)接入第一台机器。

## 更新和故障排查

- 日常重启用 `docker restart semaphore-ops`。查看健康状态用 `docker inspect -f '{{.State.Health.Status}}' semaphore-ops`。登录后再核对项目和审计。若数据库连接失败，先核对域名、端口、白名单、账号和 CA，再看建表权限。
- 数据库地址、密码、证书、`semaphore.env` 或挂载文件有改动，需要重建应用容器。保留 `semaphore-ops-config`、`semaphore-ops-data` 两个卷和原配置。升级前做数据库快照、卷备份，另行保护 `secrets/`，保留上一版部署包。升级失败时，数据库迁移可能要求配套还原，不能只回切镜像。
- 用第 1 节的命令构建新版本，再按第 2 节复制四个部署文件到原部署目录，保留 `semaphore.env`、`secrets/`、`known_hosts` 和 `pg-ca.crt`。在原目录执行下列命令。

```sh
docker stop semaphore-ops
docker rm semaphore-ops
sh run.sh start
```

- 云端模板默认关闭 Rocky 公告定时同步和批量脚本授权。部署机具备公告出口后再设 `SEMAPHORE_ROCKY_FEED=true`。若使用额外 Python 包、Galaxy 角色或集合，应提前随镜像或内部仓库提供，离线环境不要依赖首次启动在线安装。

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

ops.12 至 ops.15 相对 ops.11 无需新增数据库表。先备份数据库和部署密钥，保留原来的 `SEMAPHORE_ACCESS_KEY_ENCRYPTION`。同步更新 GitLab 中完整的 `roles/inspection`，并重新构建部署。核对生效的镜像标签和仓库提交，各节点保持一致。首次手动采集后请检查资产详情，确保清单关联本次任务，再核对安全公告。

已绑定 BCC 账号的凭据只接受完整的本地登录名和密码。手动更新时将 AK、SK 同时填入对应字段。仅修改负责人、用途或轮换日期时保持「替换密钥」关闭。轮换日期只控制提醒。

## Rocky 官方公告

在项目「安全公告」点「同步公告」。容器需能通过 HTTPS 访问 `errata.rockylinux.org`，只下载公开数据，不上传主机或软件包信息。单容器默认关闭定时同步，手动点击仍会在服务端跑完全部分页，离开页面不影响进度。失败时检查页面上的错误类型及容器出网策略，恢复后点「继续同步」。从旧版升级后请先手动同步一次。

`SEMAPHORE_ROCKY_FEED=true` 开启定时同步（本地 Compose 默认开启），约每 6 小时更新首页、每周刷新全库。设置为 `false` 并重新创建容器可关闭定时更新。已提交的任务仍会继续。公告库只收录 Rocky 8、9、10 的严重和重要安全公告，数量小于官方源总数。

升级到 2.20.26-ops.9 前备份数据库，迁移新增两张公告表。仅同步公告不会运行 Ansible。手动采集主机软件包需要按 [Ansible 指南](../../../ansible/README.md) 更新 GitLab 的角色、配置调查变量并人工发起巡检。

## 每日计划

升级到 `2.20.26-ops.19` 前备份 PostgreSQL 和部署密钥。先停止旧版本，再按本文开头的步骤重新构建并替换容器。从 ops.18 升级无需新增数据库迁移。从更早版本升级时，启动自动执行 `2.20.26.ops8`，新增项目账号及资产表 `project__cloud_state` 和 RPM 表 `project__cloud_packages`。首次写入会合并旧清单快照，旧表保留。避免新旧版本交替写入。升级后先同步云资产、采集 RPM 并重新生成日报，旧日报不会自动重算。

**升级前请更新 GitLab 中整个 Ansible 工程。** System Check 使用 `playbooks/inspection.yml`，在 Rocky 上默认采集 RPM。可删除旧的采集调查变量。升级后先用单台测试机验证资产详情，再重新保存已启用系统巡检的计划。旧授权不能直接用于执行 GitLab 代码。

### 云账号与清单

- **资产中心 → 云账号** 统一管理账号别名、地域和本项目的本地凭据引用。密钥仍在凭据中心。相同账号请复用同一条凭据。轮换时修改原凭据的 AK/SK，换用另一条凭据会被当作新来源。同一地域内不同账号请取不同的别名。
- 项目的全量资产同步包含集中管理的账号和已有共享 BCC 清单里的账号，跳过演示清单和模板私有配置。按凭据 ID 与地域去重，默认并发 10，每个来源独立分页。单独在资产中心选择某份清单，只同步它的来源。云同步不登录主机。
- 旧 `all` 仍为固定清单。要改成动态清单，先在「云账号」把原有条目纳入管理并保存，然后编辑 `all`，账号范围选择 **全部云账号 / All cloud accounts**，核对模板和定时授权。以后新增来源也会进入这份清单及其计划。只允许特定账号时，选择 **指定云账号 / Selected cloud accounts**。不同 SSH 密钥请使用不同清单。
- 同一轮计划中，一台机器只派发给首个成功入队的匹配模板。任务开始前仍按所选来源复核实例身份。跨清单共享主机状态、巡检结果和软件包，逐机审计保留每次实际执行。未同步、云查询失败、失联或超过 24 小时的证据需要核实。CVE 页面按 Rocky 公告的包修复版本核对，不能证明某一 CVE 可被利用。

在 **安全公告 → 待修复 CVE → 每日计划** 配置。各步骤初始关闭，时间可按北京时间修改，启用的步骤按先后顺序设置。

| 预设时间 | 步骤 | 范围 |
| --- | --- | --- |
| 01:00 | 同步 Rocky 公告 | 共享公告库，容器需能访问官方源。与全局定时开关独立。 |
| 02:00 | 同步云资产 | 本项目全部云账号，按凭据和地域去重。 |
| 03:00 | 系统巡检 | 只连接所选清单中身份核验通过的运行中主机，包括后续新增主机。 |
| 04:00 | 生成补丁报告 | 只用数据库中的项目快照和公告，保存最近日报及其相对上一次的变化。 |

### 手动触发一次

- 在每行点 **立即执行 / Run now**，或点 **全部执行 / Run all** 按表格顺序运行。无需开启定时或先保存计划。手动执行不会更改定时时间、计划所有者，也不会替代今天的定时任务。
- 系统巡检及全部执行会弹出确认框。选择本次巡检模板和清单，确认后覆盖所选清单中所有符合条件的主机。单独采集前需要 24 小时内的云资产快照，首次使用可先同步云资产。只想选个别主机时，使用安全公告页顶部的 **运行系统巡检**，在标准任务窗口中选择服务器。
- 手动生成报告将保存并展示最近日报，变化相对于上一次生成的报告计算。同一天多次生成时也会更新对比基线。只想临时查看结果可用 **核对全部服务器**。
- 每个项目同一时间只执行一组计划步骤。关闭页面不取消任务。状态自动刷新，可以按任务编号查看巡检记录。全部执行时，部分成功会继续，失败、超时或权限失效会跳过后续步骤。处理原因后可单独重跑。

### 设置每日定时

1. 使用具备项目读取和资源管理权限的账号配置。采集还要求对应模板的执行权限。每份清单选一个固定 BCC 清单、本地执行、开启 Limit、关闭清单与命令行参数覆盖的 `playbooks/inspection.yml` 模板，绑定 SSH 密钥并核实 `known_hosts`。建议先用测试清单跑通一次。
2. 点击 **保存计划**。已过的时间从次日开始，关闭浏览器不影响执行。后续可回到这里刷新状态、查看采集任务编号。启用项目公告定时同步时，单容器的 `SEMAPHORE_ROCKY_FEED` 可以保持 `false`。要完全停止定时访问官方源，需同时关闭全局开关和各项目公告步骤。
3. 每次计划巡检在独立目录拉取授权 Git 分支最新提交，运行 `playbooks/inspection.yml`，记录提交号。请保护分支并审核后续改动，包括角色和插件。拉取失败会停止。更换模板、仓库、分支、凭据引用或清单配置后请重新核对并保存。动态清单新增账号会自动纳入。
4. 计划使用独立 Ansible 配置、本地执行器和平台生成的目标清单，不传入普通模板的调查变量、额外参数或 Vault。默认角色以 `ansible` 只读巡检，不提权、不升级、不重启。每个任务最多 10 个并行进程，请错峰运行。
5. 查看 **最近日报** 的生成时间和覆盖范围。首次生成建立基线，后续展示新增命中、已达修复版本和待核实。失联、过期和缺少清单均不能视作修复。过期或未完整生成时先检查步骤状态，再按需手动同步、巡检和核对。手动核对不会覆盖日报。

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
