# SQLite 备份与恢复

`db-backup` 与网站一起在开发机编译。演练用临时私库，以下 Linux 路径对应部署示例。[编译与目录](README.md)

## 在线备份

网站和接收程序可继续运行。备份取一个已提交的 SQLite 读快照，同时读主库与 WAL。正在写入但尚未提交的批次会留到下一份备份。

1. 在私有文件系统准备仅服务用户可读写的目录，预留至少一份完整数据库的空闲空间，并给活跃写入期间可能增长的 WAL 留出余量。
2. 用新文件名运行下面的命令。输出 `SQLite integrity_check: ok` 且退出码为 0 后，可使用该快照。
3. 记录备份时间、所用程序版本及密钥版本。单独保管对应的固定加密密钥、会话密钥和绑定配置。刷新令牌在快照中仍为密文，行程、地点和站内设置属于私有明文数据。

```sh
sudo install -d -m 0700 -o tesla-site -g tesla-site /var/lib/tesla-site/backups
snap="/var/lib/tesla-site/backups/owner-$(date -u +%Y%m%dT%H%M%SZ).sqlite"
sudo -u tesla-site /opt/tesla-site/bin/db-backup backup /var/lib/tesla-site/owner.sqlite "$snap"
```

工具使用 SQLite 的 `VACUUM INTO` 生成一致快照，执行完整性检查和车主库结构检查，之后同步数据并发布单文件结果。快照权限为 0600。目标目录使用支持硬链接的本地文件系统，例如 ext4。若指定文件或同名 SQLite 辅助文件已经存在，命令会拒绝写入。

长期或异机归档需要加密。可在加密卷保存本地快照，或使用备份接收方的公钥加密，再把密文转移到归档位置。例如在已备有 `age` 的机器上，由可读取快照并写入归档目录的账号执行下列命令。解密私钥另行保管，归档和网站公开目录分开放置。

```sh
umask 077
age -r "$BACKUP_RECIPIENT" -o "$ARCHIVE_PATH" "$snap"
```

## 恢复与核对

1. 使用密文归档时，在私有目录设置新的 `snap` 文件路径，以拥有解密私钥的账号执行 `age -d -i "$BACKUP_IDENTITY_FILE" -o "$snap" "$ARCHIVE_PATH"`，将解密结果交给服务用户并限制权限为 0600。也可以直接使用刚完成的本地快照。为恢复选择全新的目录和库名。
2. 下列命令在新目录生成恢复库并重新执行完整性检查。旧库及其 WAL 原样保留，可用于回退。

```sh
newdir="$(sudo -u tesla-site mktemp -d /var/lib/tesla-site/recovery.XXXXXX)"
sudo -u tesla-site /opt/tesla-site/bin/db-backup restore "$snap" "$newdir/owner.sqlite"
```

3. 实际切换时，先暂停新的接收批次，等待正在处理的一批结束，再停止网站和接收单元。在 `/etc/tesla-site/shared.env` 中将 `PRIVATE_DB_PATH` 改为恢复文件的完整路径。保持对应的绑定和密钥，确认服务用户可以读写恢复目录，以便 SQLite 在同一目录维护 WAL 和 SHM。
4. 快照包含备份时的网站会话和授权状态。真实环境从旧快照回退时，应在启用外部访问前使旧会话失效。例如维护人员可在已恢复、尚未启用的库上执行 `DELETE FROM sessions;`。若备份后授权曾轮换或撤销，按实际授权状态重新授权。
5. 启动网站，核对最近记录、选定日和月的里程、电量、费用以及导出。确认后恢复接收。若核对失败，停止服务，切回原 `PRIVATE_DB_PATH`，重新启动网站；保留两个库以便检查。

本机演练在独立私库上执行备份、重启和恢复，通过私有接口再次查询并比较恢复前后的业务结果。[本机演练](drill.sh)
