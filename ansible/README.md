# Ansible 运维工程

## 先接入一台服务器

1. 在 Semaphore 项目「凭据中心」按百度云账号新建「使用密码登录」凭据，用户名填 AK，密码填 SK。再创建用户名为 `ansible` 的 SSH 密钥对。
2. 在 [初始化脚本](bootstrap/init-ansible.sh) 里替换一行公钥，到目标机的百度云控制台以 root 执行全文。[登记主机公钥](bootstrap/README.md)后再运行任务。
3. 在 BCC 清单中分别选择云凭据和 SSH 用户凭据。将本目录作为 GitLab 仓库根目录，按[模板说明](#在-semaphore-中配置)添加连通性和巡检任务。

## 在家验证

在装有 Docker、OpenSSH 客户端和 Python 3.12 的 Linux 机器上，从本目录运行以下命令。首次执行需要联网下载依赖和 Rocky 镜像。

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -i https://pypi.tuna.tsinghua.edu.cn/simple -r requirements.txt
bash tests/smoke.sh
```

测试脚本在本机临时创建 Rocky Linux 9 容器，生成一次性密钥、验证主机身份、使用普通 ansible 账号登录并执行两个入口。结束时清理测试容器和密钥。它还验证遗漏 Limit 时能拒绝执行。主机上的 Docker 须使用本地引擎。若公司代理使用内部 CA，可通过 LAB_CA_BUNDLE 指定受信任的完整 CA 文件路径。

## 目录与入口

- inventories 区分 test 和 prod。managed 组存放受管主机，group_vars/all.yml 设置各环境阈值。仓库中的地址仅供示例。
- playbooks 是任务入口。roles 存放可复用的执行步骤。两个入口都先核对登录用户，均使用 SSH 密钥和普通权限。
- [首次接入](bootstrap/README.md)说明新机与存量机的准备方式。
- connectivity.yml 验证目标范围、SSH 登录用户、Python 和 Ansible 模块。inspection.yml 还读取发行版、内核、资源使用率、失败服务与时间同步状态。未运行 systemd 的机器会显示待核实。

## 连接已授权的测试机

将 inventories/test/hosts.example.yml 复制到同目录的 hosts.yml，换成内部测试机的实际地址。先通过可信通道核对主机公钥，登记到执行端的 known_hosts。为 SSH agent 加载测试环境的 ansible 私钥。从本目录执行：

```sh
ansible-playbook -i inventories/test/hosts.yml playbooks/connectivity.yml --limit test-web-01
ansible-playbook -i inventories/test/hosts.yml playbooks/inspection.yml --limit test-web-01
```

Limit 填清单别名，逗号分隔多个名字。显式填写 managed 会覆盖整个受管组。标准 Ansible Limit 支持模式匹配，生产模板仅允许受信任的运维账号编辑。使用二开版 Semaphore 的真实 BCC 清单时，运行前在选机窗口勾选目标或输入主机名和私网 IP。平台核验所选来源并生成本次执行清单。

要验证软件包采集，为巡检命令附加 `-e inspection_collect_packages=true`。受管机需要可用的 Python 和 rpm 命令。任务日志仅输出包名数量。直接从命令行运行不会写入 Semaphore。通过二开版 Semaphore 的真实 BCC 模板运行并启用此参数后，资产中心会保存每台机器最近一次采集的包名、版本（含 epoch 和 release）、架构和 RPM 厂商。

## 在 Semaphore 中配置

将本目录作为独立项目导入内部 GitLab，在 Semaphore 创建只读仓库连接、登录名为 ansible 的 SSH 凭据和包含 managed 组的 Inventory。创建两个 Ansible 任务模板，分别指向 playbooks/connectivity.yml 和 playbooks/inspection.yml，启用运行时填写 Limit。若连接整个 GitHub 仓库，两个路径应加 ansible/ 前缀。生产与测试使用独立的项目、凭据及清单。

## 在资产中心查看结果

1. 使用 2.20.26-ops.7 或更新的二开版，在项目的“资产中心 / Assets”选择 BCC 清单。点击“同步云资产 / Sync cloud”只读取云端实例资料。演示清单只提供模拟资产，不能执行任务。
2. 在任务模板选择同一真实 BCC 清单，先对一台授权的测试机运行连通性检查，再手动运行系统巡检。任务结束后用资产中心标题旁的刷新按钮读取已保存的数据。点主机名查看详情。未采集到的字段留空，保留的旧记录带采集时间。
3. 保留本目录的两个入口文件名和角色中的 `semaphore_asset_*` 标签。平台只在真实 BCC 本地执行任务中临时加载回调，静态清单、命令行和普通任务不写资产库。包采集默认关闭，按需在模板变量中设置 `inspection_collect_packages: true`。包版本和系统信息对有项目读取权限的用户可见，生产项目只授权给受信任的人员。

## 从任务追溯到主机

2.20.26-ops.8 起，本地执行的 Ansible 任务结束后，有项目读取和全局审计查看权限的用户可打开「逐机审计 / Host audit」。可通过任务编号查整批结果，通过主机名、IP 或操作人查历史。真实 BCC 清单还可以从资产详情按实例 ID 反查。云端同步不会启动 SSH，写入执行记录也不会额外运行 Playbook。

- 将本次两个角色的更新同步到内部 GitLab。保留 `semaphore_audit_*` 和 `semaphore_asset_*` 标签，可在详情中看到中英文步骤说明。自定义步骤默认显示模块名，受保护步骤仅显示状态。平台负责加载回调，无需在 GitLab 保存额外凭据。
- 排查时先看每台主机的结果，再看单步和原任务。标记“错误已处理”表示有忽略或救援的错误，需要按业务含义判断。记录不完整时请核对原任务和执行器日志。原始任务日志仍应使用 `no_log: true` 保护敏感步骤，避免在任务名、主机别名、路径和调试输出中写入机密。
- 命令行直接运行、远程 Runner 和升级前的历史任务不产生这类记录。逐机审计记录的是 Ansible 回调报告的操作，不覆盖服务器上的手工登录或其他进程。

## 为 Rocky 公告准备软件包清单

**安全公告 → 每日计划** 中的定时执行、立即执行和全部执行共用[内置只读采集](../semaphore/deployment/company/README.md#每日计划)。这里选择模板是为了校验权限并定位 BCC 清单和 SSH 密钥，采集逻辑不受 GitLab 文件或调查变量影响。

以下步骤适用于页面顶部的 **采集软件包** 和手动运行仓库里的巡检模板。

从 2.20.26-ops.12 起请同时更新 Semaphore 镜像和 GitLab 中的整个 `roles/inspection` 目录，包含新增的 `tasks/rpm.yml`。旧版任务即便显示成功，也可能缺少软件包数据。升级后先检查一台测试机的资产详情，核对软件包数量、版本、厂商和采集任务编号。

启用采集时，角色用 `no_log` 保护查询结果。Semaphore 自动提供本次任务的临时目录 `SEMAPHORE_RPM_DIR`。请勿在模板、清单或部署环境中自行配置此变量。每台主机的清单由控制端以 0600 写入，完成后随任务临时目录清理。未指定目录时只统计包名数量。

1. 把本目录的角色更新同步到内部 GitLab。保持任务模板的 Playbook 为 `playbooks/inspection.yml`，绑定固定 BCC 清单，允许指定 Limit。先在资产中心手动同步云资产。
2. 在巡检模板的调查变量（Survey Variables）里增加字符串 `inspection_collect_packages`，标题可用“Collect RPMs”。使用默认的 Ansible 额外变量目标，不设为环境变量。默认值可填 `false`，也可以使用有 `true` 和 `false` 两个字符串值的单选项。
3. 在「安全公告 / Security advisories」点击「采集软件包」。选择可执行的巡检模板后，标准任务窗口会预填 `true`。核对目标、手动选择服务器并确认运行。选择范围由操作人决定。首次上线只对一台授权测试机执行，确认 Rocky 版本、RPM 厂商、内核版本均正确后再扩大范围。
4. 在「安全公告」同步官方公告。巡检和同步完成后，点「核对全部服务器」。默认仅列出有主机低于关联公告修复版本的 CVE。点击 CVE 查看主机名、IP、账号和包版本。「官方公告库」还可以按单条公告核对并导出。这个动作只使用项目中已保存的清单，不发起 SSH。软件包或云清单超过 24 小时、SSH 不可达、来源不明等情况要单独复核。旧版没有采集厂商，升级后请重新采集。单条公告的报告可导出为 JSON，含主机名、私网 IP 和软件包版本，仅供内部保管。
5. `inspection_collect_packages` 默认为关闭。启用后只读运行一次 `rpm -qa`，同时获取包名、完整版本、架构和厂商。没有安装、升级或重启步骤。安全公告提供版本核对依据，实际变更前请按内部流程核对启用的仓库、模块流、版本锁和更新公告。
