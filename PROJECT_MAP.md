# TokenHub 代码地图

> 目的：在接手需求、定位缺陷或评估影响范围时，先用本文找到入口，再阅读具体实现。本文描述代码位置与调用关系；环境配置、CI 和本地踩坑见 [`DEV_GUIDE.md`](DEV_GUIDE.md)。

## 1. 一分钟定位法

1. 根据请求路径到 `backend/internal/server/routes/` 找路由和中间件。
2. 根据路由绑定的方法到 `backend/internal/handler/` 找参数解析、响应格式和流程编排。
3. 到 `backend/internal/service/` 找业务规则、调度、计费和上游转发。
4. 到 `backend/internal/repository/` 找 PostgreSQL、Redis、缓存及外部客户端实现。
5. 数据结构优先看 `backend/ent/schema/`；`backend/ent/` 其余大部分是生成代码。
6. 页面问题从 `frontend/src/router/index.ts` 找页面，再沿 `views` → `components` → `api` → 后端路由追踪。

常规后端调用链：

```text
HTTP 请求
  → internal/server/middleware
  → internal/server/routes
  → internal/handler
  → internal/service
  → internal/repository
  → PostgreSQL / Redis / 上游 AI 或支付服务
```

## 2. 仓库顶层目录

| 路径 | 作用 |
| --- | --- |
| `backend/` | Go 后端、Ent Schema/生成代码、SQL 迁移和内嵌前端资源 |
| `frontend/` | 主 Vue 3 应用，包含公开页、用户端和管理端；默认发布构建使用它 |
| `frontend-user/` | 独立的精简用户控制台，单独构建到自身 `dist/`，不在默认根构建/Docker 发布链中 |
| `deploy/` | Docker Compose、systemd、安装/升级脚本和部署配置示例 |
| `docs/` | 支付等专题文档和集成接口说明 |
| `skills/tokenhub-admin/` | TokenHub 管理 CLI 的 Codex Skill 与脚本 |
| `tools/` | Windows 重建/重启和依赖审计辅助脚本 |
| `.github/workflows/` | 后端 CI、安全扫描和发布流程 |
| `README.md` | 产品能力和部署说明 |
| `DEV_GUIDE.md` | 开发环境、验证命令与常见坑 |

## 3. 启动、装配与路由入口

| 入口 | 说明 |
| --- | --- |
| `backend/cmd/server/main.go` | 进程入口；处理版本、首次设置、正常启动和优雅退出 |
| `backend/cmd/server/wire.go` | Google Wire 依赖注入声明 |
| `backend/cmd/server/wire_gen.go` | Wire 生成结果；不要手工修改 |
| `backend/internal/server/http.go` | HTTP Server/Application 的创建与后台服务清理 |
| `backend/internal/server/router.go` | 全局中间件、内嵌前端和各类路由的总装配 |
| `backend/internal/server/routes/common.go` | `/health`、setup 状态等公共路由 |
| `backend/internal/server/routes/auth.go` | 注册、登录、刷新令牌和 OAuth 路由 |
| `backend/internal/server/routes/user.go` | 用户资料、Key、用量、订阅、公告和组织路由 |
| `backend/internal/server/routes/admin.go` | `/api/v1/admin/**` 管理接口 |
| `backend/internal/server/routes/payment.go` | 用户支付、回调及管理端支付接口 |
| `backend/internal/server/routes/gateway.go` | Claude/OpenAI/Gemini 兼容网关路由及无 `/v1` 别名 |
| `backend/internal/setup/` | 首次启动的 Web/CLI 设置流程 |

主要路由空间：

| 路径前缀 | 用途 | 鉴权 |
| --- | --- | --- |
| `/api/v1/auth` | 登录注册、OAuth、Token 生命周期 | 公开或流程态校验 |
| `/api/v1/user`、`/keys`、`/usage` 等 | 用户控制台 API | JWT |
| `/api/v1/admin` | 管理后台 API | 管理员 JWT |
| `/api/v1/payment` | 订单、套餐和结算 | JWT；webhook 另行验签 |
| `/v1` | Anthropic/OpenAI 兼容入口，含 messages、responses、chat、images、videos | API Key |
| `/v1beta` | Gemini 原生兼容入口 | API Key |
| `/responses`、`/models` 等 | Codex/OpenAI 客户端兼容别名 | API Key |
| `/backend-api/codex` | Codex 直连兼容入口 | API Key |
| `/antigravity` | Antigravity 专用模型与网关入口 | API Key |

## 4. 后端分层

### `internal/handler`：HTTP 边界

- `handler.go` 汇总所有用户端、网关和管理端 Handler。
- 根目录下的 `auth_*`、`user_*`、`usage_*`、`payment_*`、`organization_*` 处理用户 API。
- `gateway_*` 处理 Claude 兼容请求；`openai_*` 处理 OpenAI/Codex/Grok 兼容请求；`gemini_*` 处理 Gemini 协议。
- `admin/` 是管理后台接口；文件名通常与管理页面/资源同名。
- `dto/` 负责 API DTO、Ent/服务模型映射和敏感字段脱敏。
- `quotaview/` 放置配额展示的公共转换逻辑。

Handler 应主要负责：校验输入、取认证上下文、调用 Service、选择 HTTP/协议响应。核心业务规则应继续下沉到 Service。

### `internal/service`：业务核心

该目录按“功能前缀 + 拆分文件”组织，不是一项功能一个子目录。定位时优先按前缀搜索，例如 `openai_gateway_*`、`payment_*`、`ops_*`。

- `gateway_*`：Claude/通用网关转发、调度、请求改写、响应处理和用量计费。
- `openai_gateway_*`：OpenAI Responses、Chat Completions、Codex、Grok 兼容及协议桥接。
- `antigravity_gateway_*`：Antigravity 专用转发。
- `account_*`、`token_refresh_*`：上游账号、凭证、额度、OAuth Token 刷新。
- `scheduler_*`、`openai_account_scheduler.go`：账号快照、事件/outbox、账号选择和调度缓存。
- `api_key_*`、`group_*`、`channel_*`：Key、分组、模型可用范围和渠道展示。
- `usage_*`、`billing_*`、`pricing_*`：用量记录、价格计算、额度扣减、缓存和清理。
- `payment_*`：订单生命周期、履约、退款、支付配置与统计。
- `organization_*`：组织、成员、邀请、组织 Key、余额和配额。
- `subscription_*`、`user_subscription_*`：套餐订阅、到期与配额重置。
- `ops_*`：实时流量、指标聚合、告警、错误日志、系统日志和清理。
- `channel_monitor_*`、`scheduled_test_*`：渠道探测、定时检测和聚合。
- `setting_*`：公开/管理设置、运行时开关及更新回调。
- `batch_image_*`：批量图片任务、队列、worker、计费保留/结算和下载。
- `content_moderation_*`：内容审核、关键词、脱敏与通知。
- `proxy_*`、`redeem_*`、`promo_*`、`announcement_*`：对应独立业务模块。
- `wire.go`：Service ProviderSet；部分后台 worker 在 Provider 中启动。

### `internal/repository`：基础设施实现

- `*_repo.go`：Ent/PostgreSQL 持久化。
- `*_cache.go`：Redis 或进程内缓存。
- `http_upstream.go`、`req_client_pool.go`：上游 HTTP 请求设施。
- `openai_oauth_service.go`、`gemini_*client.go`、`grok_oauth_client.go`：外部账号/OAuth 客户端。
- `usage_log_repo_*`、`ops_repo_*`、`dashboard_*`：高频查询和聚合通常被拆成多文件。
- `ent.go`、`redis.go`、`db_pool.go`：数据库与 Redis 初始化。
- `wire.go`：Repository ProviderSet。

Service 中声明的接口通常在 Repository 中实现；要找实现可搜索接口方法名或 Wire 绑定。

### 数据模型与迁移

- `backend/ent/schema/*.go`：实体定义，是理解表字段与关系的首选位置。
- `backend/ent/schema/mixins/`：时间戳、软删除等通用字段。
- `backend/ent/`：Ent 生成代码。Schema 变化后执行 `go generate ./ent`，不要只改生成文件。
- `backend/migrations/*.sql`：历史增量迁移；必须幂等，已发布迁移不要回写。
- `backend/migrations/migrations.go`：将 SQL 迁移嵌入二进制。
- `backend/resources/model-pricing/`：默认模型价格和上下文窗口数据。

### 公共协议与基础组件

`backend/internal/pkg/` 中值得优先查看的目录：

- `claude/`、`openai/`、`openai_compat/`、`gemini/`、`geminicli/`、`antigravity/`、`xai/`：协议模型、转换和平台客户端。
- `apicompat/`：跨协议兼容辅助。
- `oauth/`：OAuth 公共能力。
- `httpclient/`、`proxyurl/`、`proxyutil/`、`tlsfingerprint/`：上游连接、代理和 TLS 指纹。
- `errors/`、`response/`、`ctxkey/`：错误、统一响应和请求上下文键。
- `logger/`、`servertiming/`、`usagestats/`：日志、性能与用量统计基础设施。

## 5. 按功能反查文件

| 功能 | 后端入口与核心 | 数据/外部实现 | 主前端 |
| --- | --- | --- | --- |
| 登录、注册、OAuth、2FA | `routes/auth.go`；`handler/auth_*`、`totp_handler.go`；`service/auth_*`、`oauth_*`、`totp_*` | `repository/user_*`、`identity_*`；`ent/schema/user.go`、`auth_identity*.go`、`pending_auth_session.go` | `views/auth/`、`api/auth.ts`、`stores/auth.ts` |
| 用户与资料 | `routes/user.go`；`handler/user_*`；`service/user_*` | `repository/user_repo.go`；用户相关 Schema | `views/user/ProfileView.vue`、`api/user.ts` |
| API Key | `routes/user.go`/`admin.go`；`handler/api_key_handler.go`、`admin/apikey_handler.go`；`service/api_key_*` | `repository/api_key_*`；`ent/schema/api_key.go` | `views/user/KeysView.vue`、`api/keys.ts`、`api/admin/apiKeys.ts` |
| 分组、渠道、模型范围 | `admin.go`；`admin/group_handler.go`、`channel_handler.go`；`service/group_*`、`channel_*` | `repository/group_repo.go`、`channel_repo*`；`group.go`、`account_group.go` Schema | `views/admin/GroupsView.vue`、`ChannelsView.vue` |
| 上游账号与 OAuth 导入 | `admin.go`；`admin/account_*`、各平台 OAuth Handler；`service/account_*`、各平台 OAuth Service | `repository/account_repo.go`、各平台 OAuth client；`ent/schema/account.go` | `views/admin/AccountsView.vue`、`api/admin/accounts.ts` |
| 网关转发与故障切换 | `routes/gateway.go`；`handler/gateway_*`、`openai_*`、`gemini_*`；`service/gateway_*`、`openai_gateway_*`、`antigravity_gateway_*` | `repository/http_upstream.go`、调度/并发缓存；`internal/pkg` 协议目录 | 通常无页面；配置位于分组、账号和设置页 |
| 调度、粘性会话、并发/限流 | 网关 Handler；`service/gateway_scheduling.go`、`scheduler_*`、`sticky_session*`、`concurrency_*`、`ratelimit_*` | `repository/scheduler_*`、`concurrency_cache.go`、`session_limit_cache.go`、`rpm_cache.go` | 账号/分组设置与 Ops 页面 |
| 用量、计费、价格 | `handler/usage_*`、`gateway_key_billing.go`；`service/usage_*`、`billing_*`、`pricing_*`、`gateway_usage_billing.go` | `repository/usage_*`、`billing_cache.go`；`usage_log.go` Schema；`resources/model-pricing/` | 用户/管理 `UsageView.vue`、仪表盘、`api/usage.ts` |
| 订阅、兑换码、优惠码 | 用户/管理路由与对应 Handler；`service/subscription_*`、`redeem_*`、`promo_*` | 对应 Repo 与 `subscription_plan.go`、`user_subscription.go`、`redeem_code.go`、`promo_code*.go` | 用户订阅/兑换页，管理订阅/兑换/优惠码页 |
| 支付、订单、退款 | `routes/payment.go`；用户/回调/管理 Payment Handler；`service/payment_*`；`internal/payment/` | `internal/payment/provider/`；支付相关 Schema；`docs/PAYMENT.md` | `views/user/*Payment*`、`UserOrdersView.vue`、`views/admin/orders/`、`api/payment.ts` |
| 组织、成员、组织账务 | `routes/user.go`；用户/管理 `organization_handler.go`；`service/organization_service.go` | `ent/schema/organization*.go`、`organization_member*.go`、`organization_balance_transaction.go` | 主前端 `api/admin/organizations.ts`；完整用户界面主要在 `frontend-user` 的 organizations 页面/组件 |
| 运维监控与告警 | `admin.go`；`admin/ops_*`；`service/ops_*` | `repository/ops_repo_*`；Redis/SQL 聚合 | `views/admin/ops/`、`api/admin/ops.ts` |
| 渠道监控、定时测试 | 用户/管理路由；`channel_monitor_*handler.go`；`service/channel_monitor_*`、`scheduled_test_*` | `repository/channel_monitor_*`、`scheduled_test_repo.go`；监控相关 Schema | `ChannelMonitorView.vue`、`ChannelStatusView.vue` |
| 系统设置与功能开关 | 公开/管理 Setting Handler；`service/setting_*` | `repository/setting_repo.go`；`ent/schema/setting.go` | `views/admin/SettingsView.vue`、`stores/app.ts`、`stores/adminSettings.ts` |
| 公告 | 用户/管理 Announcement Handler；`service/announcement_*` | `repository/announcement_*`；公告 Schema | 公告 store、弹窗和管理页 |
| 代理、TLS 指纹 | 管理 Proxy/TLS Handler；`service/proxy_*`、`tls_fingerprint_*` | 对应 Repo/cache；`proxy.go`、`tls_fingerprint_profile.go` Schema | `ProxiesView.vue`、账号/设置相关组件 |
| 批量图片 | `routes/gateway.go`；`batch_image_handler.go`；`service/batch_image_*` | `repository/batch_image_*`；`batch_image_*` Schema | `BatchImageGuideView.vue`、`api/batchImage.ts` |
| 首次安装 | `cmd/server/main.go`；`internal/setup/` | 配置写入与连接检查 | `views/setup/SetupWizardView.vue`、`api/setup.ts` |

## 6. 前端代码地图

### 默认主前端：`frontend/`

- `src/main.ts`：应用启动，初始化 Pinia、公开设置、i18n 和 Router。
- `src/router/index.ts`：所有页面路由、认证/管理员守卫和功能开关判断。
- `src/views/user/`：用户控制台页面。
- `src/views/admin/`：管理页面；Ops 与订单有自己的子目录。
- `src/views/auth/`、`src/views/setup/`、`src/views/public/`：认证、首次设置和公开页面。
- `src/components/`：复用组件，通常按业务模块分目录。
- `src/api/client.ts`：Axios 实例、JWT 注入、Token 刷新和标准响应解包。
- `src/api/*.ts`、`src/api/admin/*.ts`：用户端/管理端 API 封装。
- `src/stores/`：Pinia 状态；站点设置看 `app.ts`，登录态看 `auth.ts`。
- `src/i18n/locales/{zh,en}/`：中英文案；新增文案通常两边都要补。
- `src/types/`、`src/constants/`、`src/utils/`：共享类型、业务常量和纯工具。
- `vite.config.ts`：开发代理；生产输出到 `backend/internal/web/dist`。

生产构建通过 `backend/internal/web/embed_on.go` 将 `frontend` 产物嵌入 Go 二进制，并在返回 `index.html` 时注入公开设置和 CSP nonce。API/网关路径必须同步维护在其中的绕过列表，避免被 SPA fallback 截获。

### 独立用户前端：`frontend-user/`

该目录是只覆盖用户功能的独立 Vue 应用，重点包括 dashboard、Key、用量、充值和组织工作区。入口和布局比主前端简化：

- `src/router/index.ts`：用户路由。
- `src/views/`：用户页面。
- `src/components/organizations/`：组织仪表盘、成员、Key、账务和设置分区。
- `src/api/`、`src/stores/`：独立的 API 和状态层。
- `vite.config.ts`：开发端口默认 5174，产物输出到自身 `dist/`。

修改用户页面前先确认需求指的是默认 `frontend/src/views/user/`，还是独立的 `frontend-user/`；两套实现不会自动同步。

## 7. 构建、生成与验证

当前版本约束以源码为准：`backend/go.mod` 声明 Go 1.26.5；前端使用 pnpm。

```powershell
# 后端编译/测试（Windows 无 make 时直接执行）
Set-Location backend
go test ./...
go test -tags=unit ./...
go test -tags=integration ./...

# Ent Schema 或 Wire 声明变化后
go generate ./ent
go generate ./cmd/server

# 默认主前端
Set-Location ../frontend
pnpm run typecheck
pnpm run test:run
pnpm run build

# 独立用户前端
Set-Location ../frontend-user
pnpm run typecheck
pnpm run build
```

按风险选择验证范围，不必为纯文档改动执行全量测试。改 `package.json` 时同步 lockfile；改接口时同步所有 stub/mock；改 Schema 时检查生成代码和迁移。

## 8. 常用搜索命令

```powershell
# 从 API 路径找注册位置
rg -n '要查找的路径片段' backend/internal/server/routes backend/internal/setup

# 从 Go 方法/类型找定义和调用
rg -n '方法名|类型名' backend/internal -g '*.go'

# 按功能前缀列业务文件
rg --files backend/internal/service | rg 'payment|organization|scheduler'

# 找数据库字段/实体
rg -n '字段名|edge\.To|edge\.From' backend/ent/schema backend/migrations

# 从前端路由或接口找页面调用
rg -n '路由名|接口片段' frontend/src frontend-user/src

# 排除测试文件查看生产实现
rg -n '关键词' backend/internal -g '*.go' -g '!**/*_test.go'
```

## 9. 修改时的联动检查

- 新增/修改 API：检查 route、middleware、handler、service、前端 API 类型和调用方。
- 新增网关路径：检查 `routes/gateway.go`、Vite dev proxy、`web/embed_on.go` 的 SPA bypass。
- 修改协议字段：检查 Claude/OpenAI/Gemini 转换、流式与非流式响应、用量提取和错误映射。
- 修改计费：检查价格来源、长上下文/图片/视频等倍率、预扣/结算、UsageLog 和前端展示。
- 修改账号状态：检查调度快照、缓存失效、Token 刷新、临时不可调度和 Ops 指标。
- 修改设置：检查公开设置 DTO、HTML 注入、Pinia 初始化、运行时更新回调和默认值。
- 修改支付：同时覆盖创建订单、异步回调、主动查询、幂等、履约、退款和审计日志。
- 修改组织功能：同时检查个人 Key 与组织 Key 的授权/计费差异及成员角色权限。
- 修改数据库：优先改 Schema，生成 Ent 代码；需要兼容已有实例时追加幂等迁移。
- 修改共享用户功能：确认是否需要同步 `frontend` 与 `frontend-user` 两套页面。

## 10. 文档维护约定

以下变化发生时同步更新本文：新增顶层模块、调整路由前缀、重构核心调用链、切换默认前端、增加关键后台 worker，或改变生成/构建方式。只新增某个同前缀业务文件时通常无需逐文件登记。
