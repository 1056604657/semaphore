# Ansible 运维工程

## 在家验证

在装有 Docker、OpenSSH 客户端和 Python 3.12 的 Linux 机器上，从本目录运行以下命令。首次执行需要联网下载依赖和 Rocky 镜像。

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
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

Limit 填清单别名，逗号分隔多个名字。显式填写 managed 会覆盖整个受管组。标准 Ansible Limit 支持模式匹配，生产模板仅允许受信任的运维账号编辑。云选机和服务端目标授权仍在计划中。

要验证软件包采集，为巡检命令附加 `-e inspection_collect_packages=true`。需要 RPM 系统及远端 Python 的 rpm 绑定。包清单只在本次执行的内存里使用，日志仅输出包名数量。后续将增加审计和 CVE 比对存储。

## 在 Semaphore 中配置

将本目录作为独立项目导入内部 GitLab，在 Semaphore 创建只读仓库连接、登录名为 ansible 的 SSH 凭据和包含 managed 组的 Inventory。创建两个 Ansible 任务模板，分别指向 playbooks/connectivity.yml 和 playbooks/inspection.yml，启用运行时填写 Limit。若连接整个 GitHub 仓库，两个路径应加 ansible/ 前缀。生产与测试使用独立的项目、凭据及清单。
