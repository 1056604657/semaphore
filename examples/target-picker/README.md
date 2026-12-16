# Ansible 运行时选择主机

在 Task Templates 打开 **Preview selected hosts**，点击 Run，选择账号组。按主机名或 IP 搜索，结合 VPC 和 Tag 筛选。勾选主机，确认后核对清单名称，再点击 Run。表头复选框作用于当前页。切换账号会清空已选主机。

示例使用文档保留地址。Playbook 关闭事实采集，只输出 inventory_hostname。示例脚本不访问云 API。

## 本地启动

在仓库根目录运行以下命令。需要 Docker Compose、OpenSSL 和可用的镜像及模块源。编译出的 Linux 程序将覆盖容器内同名程序。前端构建会重新生成 api/public。

```sh
docker run --rm -v "$PWD:/src" -w /src/web node:22-alpine sh -ec 'npm ci && npm run build'
git restore -- api/public/.gitkeep
docker run --rm -v "$PWD:/src" -w /src -v semaphore-go:/go -v semaphore-build:/root/.cache/go-build -e CGO_ENABLED=0 golang:1.26-alpine go build -tags netgo -ldflags "-s -w -X github.com/semaphoreui/semaphore/util.Ver=2.20.26" -o bin/semaphore ./cli
if [ ! -e bin/demo.env ]; then
  (umask 077 && printf 'SEMAPHORE_ADMIN_PASSWORD=%s\nSEMAPHORE_ACCESS_KEY_ENCRYPTION=%s\n' "$(openssl rand -hex 12)" "$(openssl rand -base64 32)" >bin/demo.env)
fi
docker compose --env-file bin/demo.env -f examples/target-picker/compose.yml up -d --force-recreate
```

打开 http://127.0.0.1:13000/project/1/templates ，用户名 admin。用以下命令查看本地初始密码。

```sh
grep '^SEMAPHORE_ADMIN_PASSWORD=' bin/demo.env
```

保留 bin/demo.env。禁止提交此文件。配置与 SQLite 数据保存在 Docker 命名卷中。只在首次初始化时导入项目，示例预期项目和清单 ID 均为 1。停止并保留数据可运行以下命令。

```sh
docker compose --env-file bin/demo.env -f examples/target-picker/compose.yml down
```

## 接入自己的清单

1. Ansible 模板使用固定的 File Inventory，指向原仓库的 inventory/cloud.py。关闭运行时替换 Inventory。保持脚本可执行。
2. 在每台 Semaphore Web 服务上设置 SEMAPHORE_TARGET_ROOT 为绝对路径，例如 /targets。将受信任的同版本脚本及依赖只读挂载到 /targets/项目ID/清单ID/，入口文件名为 cloud.py。管理员负责同步版本。预览不会自动检出 Git 仓库。脚本以服务用户身份执行，使用 python3 cloud.py --list，工作目录与 HOME 均为该挂载目录。环境只包含 PATH、HOME 和 PYTHONDONTWRITEBYTECODE。按脚本约定单独配置只读云凭证，避免提交到仓库。Runner 执行所需凭证另行配置。
3. 编辑 Survey Variables，添加名为 target 的必填变量，类型选“选择主机”（Choose hosts），选项值填 account_ccslocal_stg 等真实账号组名。原来的 Select、Enum 和手填变量保持原行为。已有模板需主动更换字段类型。
4. Playbook 使用 `hosts: "{{ target }}"`。传入值为逗号分隔的清单主机名。其他 play 若写死 hosts: all，仍会按其自身范围执行。此功能不自动设置全局 --limit。

### 数据及权限

- 预览通过 GET /api/project/{project_id}/templates/{template_id}/targets?group=account_ccslocal_stg 读取，要求项目读取权限。只接受该模板配置的组。提交任务时服务端重新读取，校验所有主机同属一个允许的组。开始执行时 Ansible 再读取动态清单。三次查询之间清单可能变化，请使用稳定且唯一的主机别名。
- 脚本标准输出应为 JSON。组支持 hosts 和 children 数组。_meta.hostvars 支持 hostname、name、instance_name，ansible_host、private_ip、ip，vpc_id、vpc、vpc_name 及 tags 字符串、字符串数组或字符串字典。也可使用 tag_ 和 vpc_ 开头的分组。标签对有读取权限的成员可见，禁止包含敏感信息。
- 主机名仅允许英文字母、数字、下划线、点和连字符。首字符只能为字母、数字或下划线。禁止 all、ungrouped 和与组重名的别名。IPv6 请使用清单别名。单次脚本限制 45 秒、32 MiB 输出，每个 Web 进程最多并发 4 次。
- 适用于交互式任务运行和 POST /tasks。没有扩展工作流、定时任务或其他触发入口。不要将此功能作为云账号的权限隔离机制。
