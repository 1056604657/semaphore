# Semaphore 运维平台

在百度云运维机上运行一个 Semaphore 容器，连接已有的 PostgreSQL。第一次部署请看 [Docker 构建与启动](semaphore/deployment/company/README.md)。登录后先创建或进入项目。

### 1. 配百度云 AK/SK

打开 **凭据中心（Key Store）→ 新建 → 使用密码登录（Login with password）**。选择本地存储，名称填账号别名，用户名填 **AK**，密码填 **SK**。每个云账号建一条，只需查询 BCC 实例的权限。不要把 AK/SK 写进 Git、镜像或初始化脚本。

在 **资产中心 → 云账号** 选择这条凭据，填账号别名和地域（如 `bj`），点 **添加账号或地域**。同一个账号在不同清单中复用同一条凭据。

### 2. 初始化服务器

1. 在 **凭据中心** 新建 **SSH 密钥**，用户名填 `ansible`，勾选「生成 SSH 密钥对」，保存并复制公钥。
2. 打开 [初始化脚本](ansible/bootstrap/init-ansible.sh)，把 `REPLACE_WITH_ANSIBLE_PUBLIC_KEY` 换成这行**公钥**。在目标机的百度云控制台以 root 粘贴整段脚本执行。它创建普通用户 `ansible`，不授予 sudo。
3. 把控制台输出中匹配该机内网 IP 的主机公钥行追加到部署目录的 `known_hosts`。[查看复制方法](ansible/bootstrap/README.md)。同一清单里的机器使用同一把登录公钥。

### 3. 加机器

进入 **主机清单（Inventory）→ 新建 → 百度云 BCC**，关闭「使用模拟数据」。**用户凭据**选第 2 步的 SSH 密钥，提权凭据留空。**账号范围**选「全部云账号」即可跨账号选机，新账号会自动加入。只允许固定范围时选「指定云账号」。保存后到「资产中心」手动同步，核对主机名和内网 IP。

已有单账号清单和 `all` 可以继续用。要让 `all` 自动纳入新账号，请先在「云账号」将需要的账号纳入管理，再编辑 `all` 的账号范围。

### 4. 添加并运行 Playbook

1. 把 [ansible 目录](ansible/)里的内容作为独立 GitLab 仓库的根目录。在项目 **仓库（Repositories）** 中填 GitLab 地址、分支和只读凭据。
2. 在 **任务模板（Task Templates）** 新建 Ansible 模板，选刚才的仓库和 BCC 清单，确认已启用 **目标范围（Limit）**。连通性填 `playbooks/connectivity.yml`，另建 **System Check（系统巡检）** 模板填 `playbooks/inspection.yml`。使用本地执行和固定清单，关闭清单与命令行参数覆盖。Rocky 巡检默认采集 RPM，无需参数。
3. 先运行连通性，点 **选择服务器（Choose servers）**，核对主机名和 IP，只选一台测试机。成功后再跑巡检。以后新增 Playbook，先提交 YAML 到 GitLab，再按相同步骤添加模板。

### 5. 查看待修复 CVE

在 **安全公告** 依次点 **同步公告 → 同步云资产 → 运行系统巡检**。选服务器，等任务成功后点 **核对全部服务器**。已有 24 小时内的清单可直接核对。点 CVE 查看主机名、IP 和当前及修复版本。未核对的主机请单独检查，不会自动打补丁。

**每日计划** 可单独执行某一步，也可 **全部执行**。巡检会运行 GitLab 指定分支的最新 System Check，覆盖所选清单内全部符合条件的主机。升级时请先同步整个 [ansible 目录](ansible/) 到 GitLab，再核对模板和分支，重新保存已启用巡检的[每日计划](semaphore/deployment/company/README.md#每日计划)。

[Ansible 使用说明](ansible/README.md) · [开发进度](semaphore/AGENTS/plans/v2.20.26/DEVELOPMENT.md)
