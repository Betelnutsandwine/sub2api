# TokenHub 主前端（管理端）AI 开发约束

## 1. 适用范围与目标

- 本文件适用于 `frontend/**`，重点约束 `frontend` 中的管理端开发。
- `frontend` 是默认构建、Docker 发布并由后端嵌入的主前端，同时包含管理端、用户端和公共页面。管理端需求默认只修改管理端直接依赖的代码，不得顺手改造用户端或公共页面。
- `frontend-user/` 是另一套独立的精简用户控制台，不会与本目录自动同步。只有用户明确要求同步两端时，才修改 `frontend-user/`。
- 默认只修改完成需求所必需的文件，不做无关重构、目录迁移、批量格式化、依赖升级或视觉改版。
- 需求、现有实现和后端契约冲突时，以可验证的 handler、service、DTO、实体及迁移为依据，并在交付说明中指出差异；不得凭空发明接口、字段、权限或业务规则。

## 2. 远程分支合并友好约束

- 修改前必须执行 `git status --short` 和相关范围的 `git diff`，识别用户已有改动；不得覆盖、撤销、暂存或提交无关变更。
- 保持 diff 小而聚焦。沿用目标文件现有的引号、缩进、属性顺序和代码组织，不因个人偏好重排整个 import、对象、类型、模板或样式块。
- 禁止对大文件执行全量格式化、全量 ESLint 自动修复或机械重写。`pnpm run lint` 带有 `--fix`，默认使用 `pnpm run lint:check`；确需自动修复时，只对本次修改文件执行并复查 diff。
- `src/router/index.ts`、`src/components/layout/AppSidebar.vue`、`src/api/admin/index.ts`、`src/i18n/locales/{zh,en}/**/index.ts`、`src/types/index.ts`、`package.json` 和 `pnpm-lock.yaml` 是高冲突文件。优先把业务实现放入独立 view、component、API、composable、utility 或 feature 文件，对这些高冲突文件只做必要的最小注册。
- 不为“整理代码”重命名、移动或删除现有路由、组件、API 导出、i18n key 和类型。必须调整公共入口时，尽量保持原导出兼容，并同步所有调用方与测试。
- 没有依赖变化时不得改动 `package.json`、`pnpm-lock.yaml` 或 `pnpm-workspace.yaml`；有依赖变化时使用项目锁定的 pnpm 流程，仅保留与该依赖直接相关的锁文件差异。
- 保持源文件 LF 行尾，不引入整文件换行差异；不得提交构建、缓存、日志或本地环境产物。
- 未经用户明确要求，不执行 merge、rebase、cherry-pick、reset、强制 checkout 或远程分支切换。处理已有冲突时，必须理解两侧业务语义并保留兼容结果，不得用整文件 `ours`/`theirs` 粗暴覆盖。
- 远程变更与本地扩展触及同一功能时，优先复用上游的新接口和抽象，将本地能力作为小范围扩展接回；不得复制一套平行实现来绕开冲突。

## 3. 技术基线

- Vue 3、Composition API、`<script setup lang="ts">`、TypeScript。
- 状态管理使用 Pinia，路由使用 Vue Router，HTTP 使用项目封装的 Axios 客户端，国际化使用 Vue I18n。
- 样式以 Tailwind CSS 和 `src/style.css` 的公共类为基线，同时支持浅色与 `.dark` 深色主题。
- 构建工具为 Vite，包管理器为 pnpm，测试使用 Vitest 与 Vue Test Utils，静态检查使用 ESLint 和 `vue-tsc`。
- 使用 `@/` 指向 `src/`。新增代码优先沿用现有依赖与实现，不为简单功能引入新依赖。
- 新代码应保持明确类型。即使当前 ESLint 兼容部分历史 `any`，也不得新增无依据的 `any`、类型断言、`@ts-ignore` 或通过降低严格度掩盖契约问题；未知输入先用 `unknown` 并收窄。

## 4. 修改前的必做检查

1. 阅读与需求直接相关的 view、component、API、type、store/composable、i18n 和测试，不只看目标文件。
2. 涉及接口时，检查 `src/api/admin/`、相关类型以及对应后端 handler/service/DTO，确认路径、方法、参数、响应、错误码和权限。
   - 遇到 HTTP 400 或“请求参数无效”时，必须先对照浏览器实际 JSON payload 与后端 `ShouldBindJSON`/DTO 字段类型，确认错误发生在参数绑定还是业务校验；不得只根据 TypeScript 声明推断运行时类型。
3. 涉及页面入口时，同时检查路由、`AppSidebar.vue`、路由 meta、功能开关和页面标题，不得只加菜单或只加路由。
4. 涉及共享组件、公共 API 或用户功能时，确认影响管理端、主前端用户端和 `frontend-user` 的边界；没有明确要求时不得扩大同步范围。
5. 查找目标模块已有测试和相邻实现，优先复用既有模式，避免为同类问题建立第二套抽象。

## 5. 目录与职责边界

- `src/views/admin/`：管理端路由级页面，负责页面编排和页面级数据加载；复杂或可复用业务块应拆到组件。
- `src/components/admin/`：管理端业务组件，按 `account`、`channel`、`group`、`organization`、`payment`、`user` 等领域归档。
- `src/components/common/`：跨业务复用的基础组件。只有存在真实的多处复用时才提升到此处，不把领域逻辑塞进通用组件。
- `src/api/admin/`：管理端业务请求与接口类型。按业务域拆分模块，并通过 `src/api/admin/index.ts` 接入 `adminAPI` 或按现有方式导出。
- `src/composables/`：可复用且有明确生命周期或响应式状态的逻辑；无 UI、尽量无副作用的纯逻辑放在 `src/utils/`。
- `src/features/`：边界完整、跨 view/component/API/type 的独立功能域；不得把普通小页面过度包装成 feature。
- `src/stores/`：跨页面共享、需要缓存或持续存在的状态。仅属于一个页面或组件的状态留在本地。
- `src/types/`：真正跨模块共享的领域类型。API 专属类型优先跟随对应 API 模块，组件私有类型留在组件附近。
- `src/i18n/locales/{zh,en}/admin/`：管理端领域文案；通用导航和公共文案按现有命名空间放置，不得在不同模块创建重复 key。
- `src/router/index.ts`：路由注册、认证和功能开关守卫。路由页面必须懒加载，管理端页面路由必须声明 `requiresAuth: true` 与 `requiresAdmin: true`。

禁止在 view/component 中创建新的 Axios 实例或散落原始请求。禁止把纯展示状态无条件提升到 Pinia。

## 6. API、类型与异步状态

- 普通业务请求必须通过 `src/api/client.ts` 的 `apiClient`；文件上传、下载或特殊响应也沿用现有客户端和 API 模块，并显式声明配置。
- `apiClient` 已将 `{ code, message, data }` 成功响应解包到 Axios 的 `response.data`。API 函数使用 `const { data } = await apiClient...` 后直接返回 `data`，不得再次读取 `data.data`。
- 认证头、Token 刷新、`Accept-Language`、GET 请求时区、管理端/用户端请求标记和通用错误结构由客户端处理，不得在页面重复实现。
- API 函数必须声明明确的入参与返回类型；字段命名保持后端契约，不擅自改变 snake_case/camelCase。接口字段变化时同步类型、mock、调用方和测试。
- 表单值必须沿“DOM 控件 → Vue 响应式状态 → API payload → 后端 DTO”逐层核对运行时类型。特别注意：Vue 对 `<input type="number" v-model>` 会自动产生 `number`，即使初始值和 TypeScript 推断是 `string`，`.trim` 也不能保证提交时仍为字符串；checkbox、select、空字符串和可选字段也必须核对实际类型与空值语义。
- 后端为保证十进制精度而使用 `string` 接收金额、费率、汇率、百分比等字段时，必须在 API 边界显式执行 `String(...)` 或集中序列化；后端要求数值时，则在提交前转换并检查 `Number.isFinite`、范围和单位。不得依赖类型断言掩盖运行时 payload 与 DTO 不一致。
- 查询参数不得发送无意义的空字符串、`NaN` 或错误单位。分页沿用接口现有的 `page`、`page_size`、`total`、`pages` 等约定。
- 金额、余额、Token、费率、百分比、时长和日期必须确认后端单位并复用现有格式化工具；不得仅凭字段名猜测分/元、美元/人民币或毫秒/秒。
- 页面查询至少覆盖 loading、success、empty、error 状态；失败文案使用 `extractApiErrorMessage()`、`extractI18nErrorMessage()` 或目标模块已有封装，不直接向用户展示堆栈和原始对象。
- 创建、更新、删除、批量操作和余额变更必须防重复提交，并在 `finally` 恢复 busy/loading 状态。可能出现不确定结果的写操作应沿用后端幂等契约，不得由前端擅自重试。
- 搜索、筛选、分页、自动刷新等并发请求必须防止旧响应覆盖新状态，可使用 `AbortController`、请求序号或已有 composable。
- 组件卸载时清理定时器、事件监听、observer、图表、浮层和未完成请求；自动刷新在页面隐藏或功能关闭时应停止。

## 7. 国际化、路由与功能开关

- 所有新增用户可见文案必须使用 i18n，不在模板、脚本或 Toast 中硬编码中文或英文；`zh` 与 `en` 必须在同一任务中同步增加并保持结构一致。
- i18n key 按现有领域命名空间归档，禁止用整段中文或临时编号充当 key；插值参数名和复数/单位表达需在双语下验证。
- 新增管理端页面时，按需同步路由、路由 meta、侧边栏入口、图标、标题/描述 key 和路由测试。没有菜单入口的详情页或回调页应明确保持隐藏。
- 支付、风控、监控、推广等受功能开关控制的页面，必须同时考虑菜单可见性、直接 URL 访问和加载前后的状态；沿用 `requiresPayment`、`requiresRiskControl` 及现有 feature flag，不另建前端私有开关。
- 自定义菜单、简洁模式和管理端/用户端导航可能同时作用于侧边栏；修改导航时不得破坏已有过滤、排序、折叠和权限逻辑。

## 8. 认证、权限与安全

- 登录态和管理员身份只通过现有 auth API/store 与既有 storage key 管理，不得新增另一套 Token 存储、刷新或角色判断逻辑。
- 路由守卫、菜单隐藏和按钮禁用只改善前端体验，不能替代后端鉴权。新增管理操作必须确认后端具有管理员身份、资源范围和功能权限校验。
- 不记录、展示或持久化密码、完整 Token、refresh token、完整 API Key、支付密钥、上游账号凭据、代理口令或其他秘密；确需查看时沿用现有一次性展示和脱敏方式。
- 不使用 `v-html` 渲染不可信内容。富文本、Markdown、外部 URL、Logo 和嵌入页面必须沿用现有净化及 URL 校验工具。
- 删除、封禁、退款、余额调整、密钥重置、批量更新、恢复备份等高影响操作必须明确展示对象和后果，使用 `ConfirmDialog` 或同等确认，并在执行期间禁用重复操作。
- 管理端列表可能含邮箱、IP、请求内容、密钥片段和审计数据；复制、导出、日志和错误提示必须遵守最小暴露原则。

## 9. Vue、状态与组件约定

- 使用 Composition API。派生值用 `computed`，副作用使用生命周期或边界明确的 `watch`，不要用 watch 代替可直接调用的业务函数。
- props、emits、slots 和模板 ref 必须有类型；不得直接修改 props，表单编辑应复制为本地 draft，并在弹窗重新打开时正确重置。
- 列表使用稳定业务主键作为 key，不使用数组下标充当可变列表 key。选择态、展开态和批量操作在刷新或换页后不得错误关联到其他记录。
- 不在模板中堆叠复杂权限、价格或状态表达式；提取为有语义的 computed、utility 或 view model，并为关键分支补测试。
- 跨路由缓存必须有明确的刷新与失效策略。管理员、筛选条件、租户或功能开关变化后，不得残留上一作用域的数据。
- 优先复用 `AppLayout`、`TablePageLayout`、`DataTable`、`BaseDialog`、`ConfirmDialog`、`Pagination`、`StatusBadge`、`EmptyState`、`LoadingSpinner`、`Select`、`Toggle`、Toast 和现有领域组件，不重复造同类组件。

## 10. UI、响应式与可访问性

- 开发或改造用户端页面时，必须把浅色与 `.dark` 深色模式作为同一需求共同设计、实现和验证，不得只适配当前主题后再补另一主题；背景、文字、边框、图标、表单、浮层以及 hover、focus、disabled、loading、empty、error 等状态均需在两种主题下清晰可辨。
- 深色模式下不得直接沿用仅适合浅色背景的硬编码文字色、背景色、边框色或阴影；正文与背景的对比度至少为 4.5:1，大号文字及关键图标、控件边界至少为 3:1，次要文字、占位符、禁用态和图表标签也必须能够辨认。新增或修改页面必须实际切换到深色模式检查，不得仅以存在 `dark:` 样式或选择器作为通过依据。
- 沿用 Tailwind 配置、`src/style.css` 的公共类和现有颜色/间距/圆角。新增样式必须同时检查浅色与 `.dark` 深色主题。
- 页面需要适配常见桌面宽度和移动端。宽表格应使用项目现有横向滚动、列设置或移动布局，不得让筛选器、弹窗和操作菜单溢出视口。
- 图标使用现有 `Icon`、平台图标或领域图标组件，不使用 emoji、Unicode 字符或临时图片冒充产品图标。
- 不靠颜色单独表达状态；状态需同时有文本、图标或形状。长邮箱、模型名、渠道名、错误信息和标识符需考虑截断及获取完整值的方式。
- 交互元素使用原生 `button`、`a` 和表单控件；button 显式声明 `type`（纯按钮为 `button`）。图标按钮必须提供可理解的 `aria-label` 或 `title`，表单控件必须有关联 label。
- 弹窗、菜单和浮层需要正确处理焦点、Escape、点击外部关闭及卸载清理。loading、disabled、focus-visible、hover、empty 和 error 状态必须清晰可辨。

## 11. 测试与验证

- 修复缺陷时优先增加能复现问题的回归测试；新增关键交互、权限/功能开关分支、数据转换、并发竞态或高影响管理操作时必须补测试。
- 测试放在相邻模块的 `__tests__/` 或现有对应测试目录，验证用户可观察行为与 API 契约，不依赖组件内部实现细节。
- Mock 必须匹配真实的解包后响应和错误结构；不得通过过度 mock 绕过路由、Pinia、i18n 或异步状态中的真实问题。
- 涉及表单到接口的类型转换时，回归测试必须使用控件在浏览器中会产生的真实运行时类型（例如 number input 使用数字），并断言 Axios 收到的完整 payload 及每个字段类型；只用与接口声明完全一致的手写字符串 payload 不能覆盖此类问题。
- 按改动风险执行检查，不得声称未运行的命令已通过：

```powershell
Set-Location frontend
pnpm run lint:check
pnpm run typecheck
pnpm run test:run
pnpm run build
```

- 纯文档改动无需运行前端构建。普通逻辑改动至少运行 `lint:check`、`typecheck` 和相关 Vitest；路由、依赖、构建配置、共享组件或跨模块改动运行完整四项。
- 相关测试可使用 `pnpm exec vitest run <测试文件>`。执行全量 `pnpm run test:run` 前应考虑耗时，但不得用少量测试冒充完整测试结果。
- 完成后执行 `git diff --check` 并复查最终 diff，确保没有整文件格式漂移、调试代码、临时日志、秘密、生成物或任务外修改。

## 12. 禁止项与生成文件

- 不编辑或提交 `dist/`、`node_modules/`、`coverage/`、`*.tsbuildinfo`、Vite 日志、`.env.local` 等本地或生成产物。
- 不手工修改 TypeScript/Vite 生成的 `vite.config.js`、`vite.config.d.ts`；源配置只修改 `vite.config.ts`。
- `audit.json` 由安全扫描生成，只有用户明确要求更新安全审计结果时才修改，普通开发不得顺手刷新。
- 不把真实凭据、Token、API Key、支付信息或生产地址写入源码、测试快照、文档和示例环境变量。
- 不遗留 `console.log`、调试面板、假数据、TODO 占位实现或被注释掉的大段旧代码。
- 不通过降低 TypeScript/ESLint 约束、扩大 CSP、关闭鉴权、吞掉异常、移除测试或放宽功能开关来让检查通过。
- 不因本地构建成功宣称功能已部署；`frontend` 的发布仍取决于完整构建、后端嵌入和实际部署流程。

## 13. Git 与交付规则

- 默认只完成代码修改和必要验证，不自动提交或推送。
- 用户明确说“提交”时，仅暂存本任务相关文件并创建本地提交；不推送。
- 用户明确说“推送”时，先检查 status/diff，提交本任务尚未提交的变更，再推送已配置远程；不得强制推送。
- 未经明确要求，不创建 PR、Draft PR、Issue，也不使用 GitHub App、Connector 或类似发布流程。
- 提交信息使用 Conventional Commits：`<type>(<scope>): <简洁中文说明>`，例如 `feat(admin): 新增组织额度管理`。
- 永远不提交、覆盖或撤销用户已有的无关改动。
- 交付说明应简要列出：完成内容、影响文件、实际运行的验证及结果、未验证项或风险。不要把“代码已修改”描述成“已合并”或“已部署”。

## 14. 完成定义

只有同时满足以下条件才算完成：

- 正常流程、关键异常流程、权限和功能开关分支均已正确处理。
- API、类型、i18n、路由、导航、状态和页面展示保持一致。
- 桌面端、移动端、浅色与深色主题没有明显回归，关键交互满足基本键盘操作与可访问性要求。
- 已执行与风险匹配的验证，或如实说明无法验证的原因。
- 最终 diff 仅包含本次任务相关的小范围改动，且没有生成物、秘密、调试残留和无意义的格式变化。
