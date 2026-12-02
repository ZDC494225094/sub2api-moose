# 上游 v0.2.26 源码合并记录

- 分支：`codex/my`；合并前位置：`4dc7e9030`，回退分支 `codex/backup-before-v0.2.26-20261202`。
- 上游：[Wei-Shaw/sub2api v0.2.26](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.26)（tag `9494105c7`，VERSION 同步 `f53641e53`），另含发布后 main 上的 3 个 Codex 上下文修复（`bc1a71708`、`638b48c87`、`f84d1d3eb`），合并点 `6ddd0fe8d4e190c6ca12ea6c3af03eefeebac184`；共同基线为 v0.2.25 的 `0f6671457`。
- 增量为 158 个提交（81 个非合并提交）、202 个文件，其中 55 个路径同时有二开改动，8 个文本冲突。147 个仅上游修改的路径与上游逐字一致；同时修改的路径逐行核对，上游新增内容全部进入合并结果。无新增迁移，333 个 SQL 文件未变。

## 冲突处理（重叠部分以上游为准）

1. `gateway_thinking_filter_precheck_test.go`、`openai_ws_v2_passthrough_ttft_mode_test.go`：上游用自己的方式修好了同一批不稳定测试（子进程隔离分配计数；TTFT 夹具按收到的请求放行），采用上游完整文件，并从 `ownership-reviewed.json` 删除这两个已与上游一致的路径。
2. `PendingOAuthCreateAccountForm.vue`：采用上游去掉全局邮箱验证开关门控的修复（#9103，第三方首登建号始终显示发码入口并提交验证码），保留二开的垃圾邮件提示。
3. `AccountsView.vue`：保留二开的上游分组属性；创建事件改接上游 `handleAccountsCreated`（每次创建都刷新代理账号数）。本分支已没有 `reload`，其中列表刷新改调二开的 `refreshAccountsInPlace`，保留滚动位置和展开的上游分组。
4. `AccountsView.sparkShadow.spec.ts`：上游 HelpTooltip 根节点新增 `inline-flex items-center align-middle`，采用上游断言。
5. `UsageView.vue` 导出：保留二开的视频列和调用来源/结果/失败列，加入上游新增的用户名列；`UsageView.spec.ts` 合并两边断言并按新列位置调整。
6. `UsageTable.spec.ts`：两边各自追加的测试块全部保留。

## 实际响应模型

“向用户显示实际模型”（`a1c7be6e9`）是 v0.2.26 新增功能，在 v0.2.25 发布两天后才进入上游，之前本分支停在 v0.2.25，所以没有。合并后已完整接入：渠道表单开关 `features_config.expose_response_model`（默认关闭）、`ChannelService.ResponseModelExposedChannels`（读渠道内存缓存，不加查询）、用户使用记录列表和详情填充 `response_model`、`UsageTable` 展示、Wire 向 `UsageHandler` 注入 `channelService`。用户侧使用记录页与上游一样复用 `UsageTable`，模型单元格模板与上游一致。

## 历史遗漏排查

方法：对合并结果中与上游不同的 472 个非生成文件，逐行找出上游有而本分支没有的代码（忽略对齐空白），用 `git blame` 定位引入它的上游提交，再按“当年合并时就没进来”和“合并后被二开提交删除”分类逐组核对；另做函数、API JSON 字段、路由、i18n 键四项全量比对，以及调用点计数比对（每个上游调用名在合并结果中的调用次数）。

这些方法有共同盲区：只覆盖“上游存在、本分支缺失”的行与符号，看不到二开独有、上游没有的 SQL/查询路径有没有跟进上游新增的列和筛选。实际遗漏正是这一类，见下一节。

- 函数：上游 15198 个非测试 Go 函数全部存在。9 个被等价替换：媒体端点方法迁入 `mediagateway` 模块，注册邮箱白名单/限额改由 `accesspolicy` 策略对象读取，订阅窗口激活并入 `CheckAndActivateWindow`。
- API JSON 字段：上游所有字段都在同一文件中存在。
- 路由：后端 501 条全部存在；前端只有 `/` 改由扩展路由（PremiumHome）接管。
- i18n：上游 zh/en 各 8923 个键全部存在；7 条文案被二开改写，用于描述二开功能（视频计费、单账号探测周期等）。
- 逐行：合并时未进入的 396 行、合并后被删的 1774 行均为二开有意改写或迁移，功能仍在。例如：订阅改为独立实例，原生续期、挂起不复活、行锁串行语义仍在；公告改由 `AnnouncementPanel` 渲染，预览、已读确认和共享 Markdown 样式仍在；注册邮箱别名和白名单代码迁入 `accesspolicy`，与上游逐字一致；Redis 并发脚本改为由 Go 读取 Redis `TIME` 后传入（兼容 Redis 3.0）；DataTable 虚拟化仍只在桌面端启用。
- 与上游有意不同、保留二开的行为：注册提交每次都要求新的验证码凭证（`e41cc98fe`），不像上游那样在邮箱验证码流程中跳过二次校验。

### 发现的遗漏：管理端使用记录缺少上游实际响应模型（已修复）

该遗漏不在上游被删的行里，而在本分支独有、上游没有的 `backend/internal/repository/usage_log_repo_custom.go`：管理端使用记录把 `usage_logs`（成功）、`ops_error_logs`（错误）和 `playground_run_traces`（运行失败）UNION 成一个列表，CTE 自己维护列清单，没有复用上游的 `usageLogSelectColumns`，所以上游后来加的列一直没有进入管理端接口。

- 漏掉的列（11 个）：`upstream_response_model`、`upstream_model_mismatch`、`requested_reasoning_effort`、`image_input_tokens`、`image_input_cost`、`long_context_billing_applied`、`upstream_request_id`、`session_id`、`native_compaction_v2`、`cache_creation_30m_tokens`、`cache_creation_12h_tokens`。结果是管理员在使用记录里看不到上游实际响应模型（上游 `db0bff82c` 的审计列 `upstream_response_model` / `upstream_model_mismatch`），也看不到请求推理强度、原生压缩、上游请求 ID、图片输入 token/费用和 30m/12h 缓存写入等字段。
- 同时漏掉的管理端筛选：`request_id`、按请求模型筛选（`model_filter_source=requested`）、`native_compaction_v2`、`upstream_model_mismatch`、`ip_address`；总数策略也没有按 `ListWithFilters` 的规则在未要求 `exact_total` 且无用户/Key/账号筛选时跳过 `COUNT(*)`。
- 修复：三个 UNION ALL 分支统一先输出完整 `usageLogSelectColumns`（错误/运行行用 NULL/0/false 占位），再用 `scanUsageLog` + `trailingColumnsScanner` 读取合并专用列；筛选与 `ListWithFilters` 对齐；总数策略改用 `shouldUseFastUsageLogTotal`。
- 防回归：新增 `backend/internal/repository/usage_log_repo_custom_test.go`。`TestAdminUsageMergedCTEBranchesMatchUsageColumns` 解析三个分支的输出列名，要求与 `usageLogSelectColumns + adminMergedExtraColumns + sort_model/link_key` 完全一致，以后上游新增列只要没同步进分支就直接失败；另三个 sqlmock 用例覆盖列扫描、筛选和快速总数/模型排序。
- 前端无需改动：`UsageTable.vue` 的 `#cell-model` 与上游一致，`upstream_model_mismatch === true && upstream_response_model` 时显示上游实际响应模型审计行；此前只是接口没有返回这两个字段。

## 验证结果（2026-12-02）

- `go build ./...`、`go vet ./...`、`wire diff ./cmd/server`、`gofmt` 通过。
- Go 全量（普通与 `unit` 标签）：普通 71 个包通过。失败的只有合并前就失败的项，均已在合并前提交 `4dc7e9030` 的干净检出上复现：`customize/migrations` 迁移计数（期望 24，实际 25）、`gatewaylogarchive` 的 `TestArchiveUploadSilentStorageReleasesQueue`，以及 `unit` 标签下 `TestGrokImageEditLocalValidationSyncAndAsync` 的空指针（`accesspolicy/settings.go:111`，调用链上的文件本次未改）。`repository` 的 `TestAliyunCaptchaVerifier_TransportError` 只在全量并行时偶发失败，单独运行通过。三个已知会卡住的 SQLite 测试用 `-skip` 跳过。
- 前端：`vue-tsc --noEmit`、ESLint（排除本地 `tmp/` 调试目录）、Vitest 全量 477 个文件 3779 项通过；生产构建输出到临时目录通过，只有原有的动态导入提示。
- 治理：`customization-audit --check` 仅剩原有的 `VersionBadge.vue`、`style.css` 两个未归类路径；34 项门禁自测通过；基线、运行证据和归属记录已移到 `6ddd0fe8d`。
- 管理端遗漏修复：`gofmt` 无输出，`go build ./...`、`go vet ./internal/repository/`、`wire diff ./cmd/server` 通过；`go test ./internal/repository/ -count=1` 通过（11.6s，含新增用例）；重新生成运行证据后 `customization-audit --check` 归属违规 0（reviewed_paths 169，仍只有上述两个未归类路径）。

未运行 PostgreSQL 迁移、未启动服务、未部署，也未做真实上游请求验证。
