---
name: sub2api-deployment
description: Plan and execute safe first deployments, coordinated admin and user frontend releases, upgrades, configuration changes, health checks, and rollbacks for Sub2API, TokenHub, or compatible Docker Compose AI gateway stacks backed by PostgreSQL and Redis. Use when deploying a branch or release, preparing deployment files, reviewing a release, or troubleshooting an existing deployment.
---

# Sub2API Deployment

将部署视为一项受控变更。先识别是首次部署还是已有环境升级；未确认客户、环境、主机、服务、目标镜像、维护窗口、备份、健康检查和回滚负责人时，只能执行只读预检。

## 工作流

1. 首次部署：读取 `references/initial-deployment.md`，将 `assets/docker-compose.yml.template` 和 `assets/.env.example` 复制到目标应用目录后再填入批准的镜像与本地凭据。
2. 已有环境升级、回滚或运行时配置变更：读取 `references/release-and-rollback.md`。先形成可恢复的备份点，只更新应用与前端服务，不重建 PostgreSQL 或 Redis。
3. 记录真实变更：从 `assets/change-record.md.template` 新建一份带日期的记录；不要将计划或历史聊天写成已执行事实。

## 关键边界

- 在执行前以项目当前文档、实际 `docker compose config --services` 和挂载路径为准；模板中的容器端口、镜像、环境变量和数据路径只适用于标准 Sub2API，需要为兼容分支逐项核对。
- TokenHub 同时存在嵌入应用镜像的管理端 `frontend/` 和独立静态用户端 `frontend-user/`。用户要求发布分支或“更新部署”且未明确限定单组件时，必须从同一目标提交构建并部署两端；不得仅因 Git diff 未涉及其中一个目录而跳过该端，也不得在两端均完成验证前宣告部署成功。
- 使用 `docker compose config --quiet` 校验配置，禁止输出 `docker compose config` 的完整内容，因为它可能展开密钥。
- 将 `.env`、运行时 `config.yaml`、凭据和备份留在受控主机或密码库；设置最小权限，绝不提交、打印或贴入聊天、日志和变更记录。
- 不将 `docker compose down -v`、`docker system prune`、`docker image prune`、删除 volume、重建数据库或 Redis 作为部署步骤。
- 应用健康检查失败时，依次检查容器状态、实际镜像、应用日志、运行时配置挂载和上游网络；不要把重启当作默认修复方式。

## 资源

- `references/initial-deployment.md`：首次部署的输入清单、预检、镜像导入和验证步骤。
- `references/release-and-rollback.md`：已有环境的双前端发布、运行时配置变更、验证和回滚步骤。
- `assets/docker-compose.yml.template`：标准 Sub2API 三服务 Compose 模板。
- `assets/.env.example`：仅含占位符的环境变量清单。
- `assets/change-record.md.template`：脱敏变更记录模板。
