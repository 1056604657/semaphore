# 用百度云控制台初始化 Rocky Linux 9

脚本不会生成密钥对，也不会自动更新部署机的 `known_hosts`。

- **登录公钥**由 Semaphore 提供。脚本把它写到目标机的 `/home/ansible/.ssh/authorized_keys`，私钥留在 Semaphore。
- **主机公钥**由目标机的 SSH 服务提供。脚本读取并打印已有公钥，管理员核对后追加到部署机的 `/opt/semaphore-ops/known_hosts`。

1. 在 Semaphore 项目「凭据中心」生成用户名为 `ansible` 的 SSH 密钥对。也可导入已有私钥并使用它对应的公钥。私钥只保存在凭据中心，不放到目标机。
2. 打开 [init-ansible.sh](init-ansible.sh)，在本地副本中把 `REPLACE_WITH_ANSIBLE_PUBLIC_KEY` 换成一整行 OpenSSH 公钥，如 `ssh-ed25519 AAAA…`。保留上下两行分隔符。不要提交修改后的脚本。
3. 从百度云控制台登录目标机，保留原管理通道，以 root 粘贴**整个脚本**执行。无需上传文件。确认打印的主机名与 BCC 实例相符。
4. 回到 **Semaphore 部署机**，进入放有 `run.sh` 的部署目录。执行下面两行，然后粘贴目标机输出中以该 BCC 内网 IP 开头的主机公钥行，换行后按 Ctrl+D。若输出为 `BCC_PRIVATE_IP`，粘贴前用实际内网 IP 替换。只复制主机公钥行，跳过提示及指纹。

```sh
cd /opt/semaphore-ops
cat >> known_hosts
```

同一 IP 已有不同的主机密钥时，先核实是否重装或更换了实例。不要关闭 SSH 身份检查。直接追加会立即生效，若用编辑器替换了挂载的整个文件，需重建应用容器。

5. 确认运维机能访问目标机 TCP 22，目标机允许公钥登录并有 Python 3.9 或更高版本。在 Semaphore 运行一次「连通性」，确认登录用户为 `ansible`。

脚本只创建普通账号和配置登录公钥。重复运行保留其他公钥，相同公钥不重复添加。已有账号权限异常时停下人工核对。脚本不安装软件、不设置密码、不改 sudo、不重启 SSH。撤销接入时用原管理账号移除 `/home/ansible/.ssh/authorized_keys` 中对应的公钥。

若创建实例时已用 [cloud-init](cloud-init.example.yml) 写入登录公钥，可重复执行本脚本获取主机公钥。
