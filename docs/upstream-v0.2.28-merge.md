# 上游 v0.2.28 源码合并记录（2026-12-12）

`codex/my` 合并前为 `7b9b41064`（`v0.2.26-7`），共同基线为 `6ddd0fe8d`。目标为 [v0.2.28](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.28) 的源码提交 `aa5d53fe81509314f371d53e3b3aa6495ac88b00`，包含 v0.2.27。合并范围为 318 个提交、580 个上游变更路径，其中 123 个路径双方都有修改，14 个文件发生文本冲突。不含发布后 `origin/main` 到 `b87e26728` 的 10 个提交。

## 合并取舍

- 账号：采用上游 Ollama Cloud 凭据、价格和月额度校验以及账号自动停调配置；保留二开上游分组权限、计费探测周期校验与批量预取。新增的弹窗测试复用本地 Pinia 初始化。
- 网关：采用上游跨平台账号池和协议地址选择；保留画布的模型与平台列表、Anthropic 请求体版本清理。Veo 跳过不支持的账号时释放已取得的并发槽，对可用账号执行上游选后审核。
- 计费：先将画布账本编号写入扣费命令，再规范化并生成上游余额通知去重键。Gemini 的 Chat 和 Responses 共享上游转换流程，非流式断连后不再向客户端写响应，但保留用量与按需保存的会话状态，另有回归测试。
- 支付：采用上游过期已付款订单的补单和查单失败延期处理；两边的支付、营销履约测试均保留。
- 前端：CC Switch 使用上游选择弹窗和 Codex HTTP/WebSocket 配置，保留 Claude Code/Desktop、Antigravity、独立 Magpie 导入及多分组识别。管理端 Excel 采用上游数值型费用列，保留视频、调用来源、结果和失败详情列。

## 本地验证与部署边界

- 前端 `vue-tsc -b`、`src` ESLint、Vite 生产构建和 Vitest（481 个文件、3882 项）通过。发布脚本在 Linux 下 12 项测试通过。
- 后端 `go build ./...`、`go vet ./...`、`wire diff ./cmd/server` 通过。按上游增量筛出的 676 个新 Go 测试函数中，675 个普通或 `unit` 测试通过；另一个 Ollama Cloud 调度缓存同步用例需要 Docker，`integration` 仓储测试仅编译，未执行。
- 全量 Go 测试未全绿：既有二开迁移计数断言、归档 SQLite 阻塞、`unit` 下 Grok 图片编辑用例空指针。仓储包补齐 Git `sh` 环境后两种模式均通过。未修改这些无关逻辑和断言。
- 新增 `backend/migrations/243_ollama_cloud_channel_monitor_provider.sql`，未改历史 SQL。未执行数据库迁移或部署，发布前应在数据库副本验证迁移、历史订单与真实渠道计费。上游发布流程现在要求标签版本与提交中的 `backend/cmd/server/VERSION` 一致，带二开后缀的发布标签也需提前对齐。
