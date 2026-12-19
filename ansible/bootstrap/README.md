# 主机首次接入

新机在云控制台的用户数据中使用 cloud-init.example.yml，先替换完整公钥。私钥只交给执行端的凭据管理。保留原有管理登录通道。

存量机先由管理员核对现有 ansible 账号、组和公钥。仅限从未创建该用户的 Rocky 主机，以管理员身份执行以下步骤。将经核对的公钥文件预先放到 /root/ansible.pub。

```sh
set -eu
ssh-keygen -lf /root/ansible.pub
useradd --create-home --shell /bin/bash ansible
install -d -m 700 -o ansible -g ansible /home/ansible/.ssh
install -m 600 -o ansible -g ansible /root/ansible.pub /home/ansible/.ssh/authorized_keys
restorecon -RF /home/ansible/.ssh
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

将最后一步的指纹经可信管理通道交给平台管理员。验证服务器有 Python 3.9 或以上版本，先跑连通性任务。两个任务均以普通用户执行。回退时通过原管理通道移除本次添加的公钥，检查平台任务和访问记录。
