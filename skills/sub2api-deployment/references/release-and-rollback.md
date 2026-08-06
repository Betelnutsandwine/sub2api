# 已有环境的发布、配置变更与回滚

## 只读预检

先确认真实服务名、当前镜像、静态目录挂载、日志和健康检查。不要假定模板与当前部署相同：

```bash
cd <app-dir>
docker compose config --quiet
docker compose config --services
docker compose ps
docker image ls --digests
docker compose logs --tail 200 <application-service>
curl -fsS --max-time 10 http://127.0.0.1:<app-port>/<health-path>
```

记录当前应用 image tag/digest、目标 image tag/digest、独立用户端服务与实际静态目录、两端主资源指纹、应用数据与 PostgreSQL/Redis 持久化位置，以及健康检查与业务基线。若健康检查短暂显示 `starting`，等待后复查，不能据此直接重启或回滚。

## 双前端发布范围

TokenHub 的一次分支发布默认包含两个交付物：

- 管理端：`frontend/`，由 `deploy/Dockerfile` 构建并嵌入 `tokenhub` 应用镜像。
- 用户端：`frontend-user/`，构建为独立静态目录并由 `frontend-user` 服务提供。

从同一目标提交的干净快照构建两端，分别执行适用的类型检查、测试和生产构建，并记录应用镜像摘要及两端入口资源指纹。用户未明确限定单组件时，即使 Git diff 只涉及一端，也必须重新构建、部署并验证两端，避免线上版本来源不一致。

## 形成可回滚点

获得维护窗口和回滚负责人确认后，备份应用 Compose、运行时配置、当前应用镜像和独立用户端静态目录。以下示例不替代数据库备份：

```bash
set -euo pipefail
cd <app-dir>
TS="$(date +%Y%m%d%H%M%S)"
cp -a docker-compose.yml "docker-compose.yml.bak.$TS"
test -f data/sub2api/config.yaml && \
  cp -a data/sub2api/config.yaml "data/sub2api/config.yaml.bak.$TS"
test -d frontend-user-dist && \
  cp -a frontend-user-dist "frontend-user-dist.bak.$TS"
docker tag <current-application-image> <rollback-application-image>
ls -ld "docker-compose.yml.bak.$TS" data/sub2api/config.yaml* frontend-user-dist*
```

将备份路径、旧镜像、目标镜像、用户端静态目录和数据备份责任记录到变更单。不得打印或复制 `config.yaml` 内容。

## 部署管理端与用户端

人工复核应用镜像与用户端构建产物后，先部署管理端所在的应用服务并等待健康，再将用户端构建产物切换到实际挂载的静态目录并重建独立用户端服务。只操作这两个服务，且不要因为前端或应用升级而重建 PostgreSQL 或 Redis：

```bash
set -euo pipefail
cd <app-dir>
docker compose config --quiet
docker compose up -d --no-deps --force-recreate <application-service>
docker compose ps <application-service>
docker inspect "$(docker compose ps -q <application-service>)" \
  --format 'image={{.Config.Image}} status={{.State.Status}} started={{.State.StartedAt}}'
docker compose logs --tail 200 <application-service>

# 将已验证的 frontend-user 构建产物切换到实际挂载目录后：
docker compose up -d --no-deps --force-recreate <user-frontend-service>
docker compose ps <user-frontend-service>
docker compose logs --tail 200 <user-frontend-service>
```

用户端静态目录先复制到同一文件系统内的版本化临时目录，核对入口文件和主资源后再原子切换；覆盖前确认源、目标和备份路径均位于目标应用目录。只有变更单明确包含运行时配置时，才修改实际挂载进容器的配置文件。修改源码、临时文件或未挂载副本不会生效。

## 验证与回滚

验证两个容器、实际镜像、两端主资源指纹、日志、本地健康检查和批准的业务路径。必须从正式域名验证管理端入口和用户端 `/home`、`/login` 等路径，确认页面加载的是本次构建资源，而不是只看 HTTP 200。将两端视为同一个发布集合；任一端失败时默认同时回滚两端，除非变更单已证明单端回滚仍保持兼容。出现容器无法启动或循环重启、健康检查持续失败、持续异常日志、资源指纹不匹配、业务验收失败或窗口内无法恢复时，停止扩大影响并回滚：

```bash
set -euo pipefail
cd <app-dir>
cp -a docker-compose.yml.bak.<timestamp> docker-compose.yml
# 仅在本次改动了运行时配置时恢复：
# cp -a data/sub2api/config.yaml.bak.<timestamp> data/sub2api/config.yaml
# 恢复旧应用镜像标签，并恢复用户端静态目录：
# docker tag <rollback-application-image> <target-application-image>
# 将 frontend-user-dist.bak.<timestamp> 原子切换为实际挂载目录
docker compose config --quiet
docker compose up -d --no-deps --force-recreate <application-service>
docker compose up -d --no-deps --force-recreate <user-frontend-service>
docker compose ps <application-service>
docker compose ps <user-frontend-service>
docker compose logs --tail 200 <application-service>
docker compose logs --tail 200 <user-frontend-service>
curl -fsS --max-time 10 http://127.0.0.1:<app-port>/<health-path>
curl -fsS --max-time 10 http://127.0.0.1:<user-port>/<health-path>
```

回滚前确认旧镜像和用户端静态目录备份均可用；回滚后重新执行两端业务验收。若故障指向上游代理、DNS、网络、账号或第三方服务，保留脱敏证据并交由对应责任方，不要反复重启应用。
