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

方法：对合并结果中与上游不同的 472 个非生成文件，逐行找出上游有而本分支没有的代码（忽略对齐空白），用 `git blame` 定位引入它的上游提交，再按“当年合并时就没进来”和“合并后被二开提交删除”分类逐组核对；另做函数、API JSON 字段、路由、i18n 键四项全量比对。

- 函数：上游 15198 个非测试 Go 函数全部存在。9 个被等价替换：媒体端点方法迁入 `mediagateway` 模块，注册邮箱白名单/限额改由 `accesspolicy` 策略对象读取，订阅窗口激活并入 `CheckAndActivateWindow`。
- API JSON 字段：上游所有字段都在同一文件中存在。
- 路由：后端 501 条全部存在；前端只有 `/` 改由扩展路由（PremiumHome）接管。
- i18n：上游 zh/en 各 8923 个键全部存在；7 条文案被二开改写，用于描述二开功能（视频计费、单账号探测周期等）。
- 逐行：合并时未进入的 396 行、合并后被删的 1774 行均为二开有意改写或迁移，功能仍在。例如：订阅改为独立实例，原生续期、挂起不复活、行锁串行语义仍在；公告改由 `AnnouncementPanel` 渲染，预览、已读确认和共享 Markdown 样式仍在；注册邮箱别名和白名单代码迁入 `accesspolicy`，与上游逐字一致；Redis 并发脚本改为由 Go 读取 Redis `TIME` 后传入（兼容 Redis 3.0）；DataTable 虚拟化仍只在桌面端启用。
- 与上游有意不同、保留二开的行为：注册提交每次都要求新的验证码凭证（`e41cc98fe`），不像上游那样在邮箱验证码流程中跳过二次校验。

## 验证结果（2026-12-02）

- `go build ./...`、`go vet ./...`、`wire diff ./cmd/server`、`gofmt` 通过。
- Go 全量（普通与 `unit` 标签）：普通 71 个包通过。失败的只有合并前就失败的项，均已在合并前提交 `4dc7e9030` 的干净检出上复现：`customize/migrations` 迁移计数（期望 24，实际 25）、`gatewaylogarchive` 的 `TestArchiveUploadSilentStorageReleasesQueue`，以及 `unit` 标签下 `TestGrokImageEditLocalValidationSyncAndAsync` 的空指针（`accesspolicy/settings.go:111`，调用链上的文件本次未改）。`repository` 的 `TestAliyunCaptchaVerifier_TransportError` 只在全量并行时偶发失败，单独运行通过。三个已知会卡住的 SQLite 测试用 `-skip` 跳过。
- 前端：`vue-tsc --noEmit`、ESLint（排除本地 `tmp/` 调试目录）、Vitest 全量 477 个文件 3779 项通过；生产构建输出到临时目录通过，只有原有的动态导入提示。
- 治理：`customization-audit --check` 仅剩原有的 `VersionBadge.vue`、`style.css` 两个未归类路径；34 项门禁自测通过；基线、运行证据和归属记录已移到 `6ddd0fe8d`。

未运行 PostgreSQL 迁移、未启动服务、未部署，也未做真实上游请求验证。
