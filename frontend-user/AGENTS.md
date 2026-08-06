# TokenHub 独立用户端 AI 开发约束

## 1. 适用范围与目标

- 本文件适用于 `frontend-user/**`。
- `frontend-user` 是独立的精简用户控制台，覆盖登录注册、仪表盘、API Key、用量、公告、个人资料、充值和企业空间。
- 它与默认发布使用的 `frontend/` 是两套独立实现，不会自动同步。处理本目录任务时，不得顺手修改 `frontend/`；只有用户明确要求同步两端时才同步。
- 默认只修改完成需求所必需的文件，不做无关重构、批量格式化、依赖升级或视觉改版。
- 需求、现有代码和后端契约冲突时，先以可验证的后端实现和类型定义为依据，并在交付说明中指出差异；不得凭空发明接口、字段、权限或业务规则。

## 2. 技术基线

- Vue 3、Composition API、`<script setup lang="ts">`。
- TypeScript 严格模式；状态管理使用 Pinia，路由使用 Vue Router，HTTP 使用项目封装的 Axios 客户端。
- 构建工具为 Vite，包管理器为 pnpm，测试使用 Vitest 与 Vue Test Utils。
- 使用 `@/` 指向 `src/`。新增代码优先沿用现有依赖与实现，不为简单功能引入新依赖。
- 用户可见文案默认使用简体中文；接口字段名保持后端原始命名，不擅自改成另一种命名风格。

## 3. 修改前的必做检查

1. 阅读与需求直接相关的 view、component、API、store、type 和测试，不只看目标文件。
2. 用 `git status --short` 和 `git diff` 识别用户已有改动；不得覆盖、撤销或提交无关改动。
3. 涉及接口时，检查 `src/api/`、`src/types.ts` 以及对应后端 handler/service/DTO，确认路径、方法、参数、响应和权限。
   - 遇到 HTTP 400 或“请求参数无效”时，必须先对照浏览器实际 JSON payload 与后端 `ShouldBindJSON`/DTO 字段类型，确认错误发生在参数绑定还是业务校验；不得只根据 TypeScript 声明推断运行时类型。
4. 涉及共享用户功能时，明确本次只改独立用户端，还是用户已要求同步 `frontend/`。

## 4. 目录与职责边界

- `src/views/`：路由级页面，负责页面编排和页面级数据加载；复杂、可复用业务块应拆到组件。
- `src/components/`：通用组件；企业空间专用组件放在 `src/components/organizations/`。
- `src/api/`：唯一的业务请求入口。按业务域组织函数，并从 `src/api/index.ts` 统一导出。
- `src/stores/`：跨页面共享、需要缓存或持续存在的状态。仅属于单个组件的状态留在组件内。
- `src/utils/`：无 UI、尽量无副作用的通用逻辑；格式化优先复用 `src/utils/format.ts`。
- `src/types.ts`：共享接口和领域类型。仅在单个文件使用的小类型可以就地声明。
- `src/router/index.ts`：路由、标题、公开页面标记和认证守卫。路由页面必须懒加载。
- `src/styles.css` 与 `src/styles/organization.css`：全局设计令牌和共享样式；页面私有样式优先使用 scoped style。

禁止在 view/component 中创建新的 Axios 实例或散落原始请求。禁止把纯展示状态无条件提升到 Pinia。

## 5. API、类型与异步状态

- 所有普通业务请求必须通过 `src/api/client.ts` 的 `apiClient`；文件下载等特殊响应也沿用该客户端并显式设置 `responseType`。
- `apiClient` 已把 `{ code, message, data }` 成功响应解包到 Axios 的 `response.data`。API 函数直接返回该业务数据，不得再次读取 `data.data`。
- 认证头、Token 刷新、`Accept-Language`、GET 请求时区和通用错误转换由拦截器负责，不得在页面重复实现。
- API 函数必须声明明确的入参与返回类型。不得使用 `any`、无依据的类型断言或 `@ts-ignore` 掩盖契约问题；未知数据先使用 `unknown` 并收窄。
- 表单值必须沿“DOM 控件 → Vue 响应式状态 → API payload → 后端 DTO”逐层核对运行时类型。特别注意：Vue 对 `<input type="number" v-model>` 会自动产生 `number`，即使初始值和 TypeScript 推断是 `string`，`.trim` 也不能保证提交时仍为字符串；checkbox、select、空字符串和可选字段也必须核对实际类型与空值语义。
- 后端为保证十进制精度而使用 `string` 接收金额、费率、汇率、百分比等字段时，必须在 API 边界显式执行 `String(...)` 或集中序列化；后端要求数值时，则在提交前转换并检查 `Number.isFinite`、范围和单位。不得依赖类型断言掩盖运行时 payload 与 DTO 不一致。
- 查询参数不得发送无意义的空字符串、`NaN` 或错误单位。分页沿用 `page`、`page_size`、`total`、`pages` 约定。
- 金额、Token、百分比、时长和日期必须沿用现有单位及格式化函数；不能仅凭字段名猜测分/元、美元/人民币或毫秒/秒。
- 页面请求至少覆盖 loading、success、empty、error 四种状态；首屏加载优先复用 `StateBlock`，错误状态提供可行时应有重试入口。
- 提交操作必须防止重复触发，并在 `finally` 恢复 busy/loading 状态。失败消息统一通过 `errorMessage()` 转换；全局操作反馈使用 notification store。
- 搜索、切页、切换筛选等可能并发的请求必须避免旧响应覆盖新响应，可使用 `AbortController`、请求序号或等价机制。
- 组件卸载时清理定时器、事件监听、observer、图表实例和未完成请求。

## 6. 认证、权限与安全

- 登录态只通过 auth API/store 和现有 localStorage key 管理，不得新增另一套 Token 存储或刷新逻辑。
- 路由守卫只改善前端体验，不能替代后端鉴权。不得只靠隐藏按钮实现权限控制，也不得在前端绕过角色或资源范围检查。
- 登录后跳转必须使用 `internalRedirect()` 或同等的同源校验，禁止把未校验的 query 参数交给 `window.location`。
- 不记录、展示或持久化密码、完整 Token、refresh token、完整 API Key、支付敏感信息等秘密；确需展示 API Key 时遵循现有一次性展示和脱敏行为。
- 不使用 `v-html` 渲染不可信内容。确有富文本需求时必须先使用可信的净化方案，并说明输入来源与安全边界。
- 删除、移除成员、撤销邀请、转移所有权等破坏性操作必须使用 `ConfirmDialog` 或等价确认，并在执行期间禁用重复操作。

## 7. Vue 与状态实现约定

- 使用 Composition API；派生值用 `computed`，副作用用生命周期或有明确边界的 `watch`，不要用 watch 代替可直接调用的业务函数。
- props、emits、slots 和模板 ref 必须有类型。不得直接修改 props；表单编辑先复制为本地状态。
- 列表渲染使用稳定业务主键，不使用数组下标充当可变列表 key。
- 不在模板中堆叠复杂业务表达式；提取为有语义的 computed 或函数。
- 跨路由共享状态由 Pinia 管理；缓存必须有明确失效/刷新策略，用户或工作空间切换后不得残留上一作用域的数据。
- 组织相关功能必须同时考虑个人与组织作用域，并按 `owner`、`admin`、`member` 权限展示操作；不得把组织 ID 或成员 ID 当成可信授权依据。

## 8. UI、响应式与可访问性

- 开发或改造任何用户端页面时，必须把浅色与 `data-theme="dark"` 深色模式作为同一需求共同设计、实现和验证，不得只适配当前主题后再补另一主题；背景、文字、边框、图标、表单、浮层以及 hover、focus、disabled、loading、empty、error 等状态均需在两种主题下清晰可辨。
- 深色模式下不得直接沿用仅适合浅色背景的硬编码文字色、背景色、边框色或阴影；正文与背景的对比度至少为 4.5:1，大号文字及关键图标、控件边界至少为 3:1，次要文字、占位符、禁用态和图表标签也必须能够辨认。新增或修改页面必须实际切换到深色模式检查，不得仅以存在深色主题选择器作为通过依据。
- 优先复用 `UserShell`、`Panel`、`StateBlock`、`BaseDialog`、`ConfirmDialog`、`StatusBadge`、`AppIcon`、分页及通知组件，不重复造同类组件。
- 沿用 `styles.css` 中的 CSS 变量、控件高度、颜色、圆角、阴影和间距。新样式必须同时检查浅色与 `data-theme="dark"` 深色主题。
- 图标使用 `AppIcon`/`ModelIcon`；不要用 emoji、Unicode 符号或临时图片冒充产品图标。
- 所有页面至少支持 320px 宽度。表格在窄屏下应可横向滚动或提供移动卡片视图；关键操作触控区域建议不小于 40×40px。
- 不靠颜色单独表达状态；状态应同时包含文本、图标或形状。长名称、邮箱、模型和 Key 名要考虑截断并保留可获取完整值的方式。
- 交互元素使用原生 `button`、`a`、表单控件；button 显式声明 `type`。禁止仅给 `div` 绑定点击事件模拟按钮。
- 图标按钮必须有可理解的 `aria-label` 或 title；表单控件必须有关联 label；弹窗需支持焦点管理、Escape 和 aria 属性。
- loading、disabled、focus-visible、hover、empty、error 状态都要可辨识；动画需尊重 `prefers-reduced-motion`。
- 用户文案要说明结果和下一步，避免直接展示堆栈、HTTP 原始错误或只写“操作失败”。

## 9. 测试与验证

- 修复缺陷时优先增加能复现问题的回归测试；新增关键交互、权限分支、异步竞态或数据转换时必须补测试。
- 组件测试放在相邻业务目录的 `__tests__/`，测试用户可观察行为，不依赖组件内部实现细节。
- Mock 必须与真实接口契约一致；接口字段变化时同步类型、mock、调用方和测试。
- 涉及表单到接口的类型转换时，回归测试必须使用控件在浏览器中会产生的真实运行时类型（例如 number input 使用数字），并断言 Axios 收到的完整 payload 及每个字段类型；只用与接口声明完全一致的手写字符串 payload 不能覆盖此类问题。
- 按改动风险执行以下命令，不得声称未运行的检查已通过：

```powershell
Set-Location frontend-user
pnpm run typecheck
pnpm run test:run
pnpm run build
```

- 纯文档改动无需运行前端构建。普通逻辑改动至少运行 typecheck 和相关测试；路由、依赖、构建配置或跨模块改动运行完整三项。
- 当前项目没有 lint script，不得虚构 `pnpm run lint` 的验证结果。
- 完成后检查 `git diff --check` 和最终 diff，确保没有调试代码、临时日志、秘密或任务外改动。

## 10. 禁止项与生成文件

- 不编辑或提交 `dist/`、`node_modules/`、`*.tsbuildinfo`、Vite 日志、`.env.local` 等本地/生成产物。
- 不手工修改由 TypeScript/Vite 生成的 `vite.config.js`、`vite.config.d.ts`；源配置只改 `vite.config.ts`。
- 不把真实凭据、Token、API Key、支付信息写入源码、测试快照、文档或示例环境变量。
- 不遗留 `console.log`、调试面板、假数据、TODO 占位实现或被注释掉的大段旧代码。
- 不通过降低 TypeScript 严格度、扩大 CSP、关闭鉴权、吞掉异常或移除测试来让检查通过。
- `frontend-user` 当前不在默认根构建/Docker 发布链中；本地构建成功不等于已随主应用发布，不得作出错误交付声明。

## 11. Git 与交付规则

- 默认只完成代码修改和必要验证，不自动提交或推送。
- 用户明确说“提交”时，仅暂存本任务相关文件并创建本地提交；不推送。
- 用户明确说“推送”时，先检查 status/diff，提交本任务尚未提交的变更，再推送已配置远程；不得强制推送。
- 未经明确要求，不创建 PR、Draft PR、Issue，也不使用 GitHub App/Connector 发布流程。
- 提交信息使用 Conventional Commits：`<type>(<scope>): <简洁中文说明>`，例如 `fix(user): 修复登录跳转异常`。
- 永远不提交、覆盖或撤销用户已有的无关改动。
- 交付说明应简要列出：完成内容、影响文件、实际运行的验证及结果、未验证项或风险。不要把“代码已修改”描述成“已部署”。

## 12. 完成定义

只有同时满足以下条件才算完成：

- 需求的正常流程和关键异常流程均有实现。
- API、类型、权限、状态和页面展示保持一致。
- 桌面端、移动端、浅色与深色主题没有明显回归。
- 关键交互满足基本键盘操作与可访问性要求。
- 已执行与风险匹配的验证，或如实说明无法验证的原因。
- 最终 diff 仅包含本次任务相关改动，且没有生成物、秘密和调试残留。
