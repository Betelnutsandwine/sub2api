# 首次部署

## 变更输入

在连接主机或创建运行时文件前，确认并记录：客户与环境、目标主机与运维账号、应用目录、目标镜像 tag/digest、对外端口或反向代理、健康检查路径、数据备份责任与路径、维护窗口（Asia/Shanghai）以及回滚负责人。

`.env` 中的密码、管理员账号、Token、代理 URL 和生成的密钥属于本地凭据。仅保存在受控主机或密码库，设置最小权限，不写入 Git、命令行参数、终端存档或记录。

## 只读预检

在已获准连接的目标主机，以日常运维账号执行：

```bash
whoami
hostname -f
date
df -hT
free -h
docker version
docker compose version
findmnt <app-dir>
```

确认 Docker Compose 可用、应用目录所在磁盘有足够空间、目标端口未被占用，以及 PostgreSQL、Redis 和应用数据的持久化位置可被备份。首次部署也必须明确故障时是移除新建应用容器，还是恢复已有反向代理配置。

## 准备文件与密钥

在目标应用目录创建受限权限的 `.env`，以 `assets/.env.example` 为清单填入批准的值。不要使用 `cat .env`、`printenv` 或会展开完整 Compose 配置的命令验证它。

将 `assets/docker-compose.yml.template` 复制为 `docker-compose.yml`，然后逐项确认：应用镜像、容器端口、应用数据挂载、数据库/Redis 镜像、数据卷和应用所需环境变量是否与当前 Sub2API 版本一致。对分支项目，先以其官方 Compose 或源码配置为准。

若需在主机本地生成随机密钥，写入受限文件而不要将值输出到终端，例如：

```bash
umask 077
printf '\nJWT_SECRET=' >> .env
openssl rand -hex 32 | tr -d '\n' >> .env
printf '\nTOTP_ENCRYPTION_KEY=' >> .env
openssl rand -hex 32 | tr -d '\n' >> .env
printf '\n' >> .env
chmod 600 .env
```

生成前确保 `.env` 不存在，或通过受控编辑器逐项更新，避免重复追加键值。

## 镜像与启动

先核对批准镜像的 tag 和 digest。目标主机无法直接拉取时，仅在已授权的中转主机导出镜像，并在导入前后核对 SHA256 与 image digest：

```bash
# 受控中转主机
docker pull <approved-image>
docker image inspect <approved-image> --format 'image={{.RepoTags}} digest={{.RepoDigests}}'
docker save <approved-image> | gzip > /tmp/sub2api-image.tar.gz
sha256sum /tmp/sub2api-image.tar.gz

# 目标主机
sha256sum /tmp/sub2api-image.tar.gz
gzip -dc /tmp/sub2api-image.tar.gz | docker load
docker image inspect <approved-image> --format 'image={{.RepoTags}} digest={{.RepoDigests}}'
```

只有在镜像来源、完整性、版本和导入结果均匹配变更单后才执行：

```bash
cd <app-dir>
docker compose config --quiet
docker compose up -d
docker compose ps
```

## 验证

确认三个服务均处于预期状态，记录实际应用镜像并仅查看脱敏日志片段：

```bash
cd <app-dir>
docker compose ps
docker inspect "$(docker compose ps -q sub2api)" \
  --format 'image={{.Config.Image}} status={{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{end}}'
docker compose logs --tail 200 sub2api
curl -fsS --max-time 10 http://127.0.0.1:<app-port>/<health-path>
```

再执行经批准的业务验收。若验证失败，不要清理卷或数据库；保留脱敏证据，按已确认的回滚方案处理。
