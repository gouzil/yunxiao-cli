## 1. 契约与 fixture

- [x] 1.1 固定 ListChangeRequestCICheckList 与 UpdateChangeRequestComment 的 URL、参数、返回形状和业务状态 fixture，覆盖直接响应、包装响应、明确空值及缺失字段。
- [x] 1.2 检查已有 MR detail、patchset 选择、评论 payload 与输出测试，记录 `resolve-comment`、`unresolve-comment` 及 `mr view/status` 的文本和结构化兼容要求。

## 2. P1 · 原生 CI 检查与合并条件

- [x] 2.1 扩展 patchset 响应解析及最新源版本选择逻辑，覆盖 versionNo/时间、排序不同的响应、明确指定版本、缺失/冲突候选。保留已有 diff 和评论创建入口的功能。
- [x] 2.2 扩展 MergeRequestService 及 HTTP 客户端调用，读取指定 patchSetBizId 的 ciCheckList，保留 checkList、checkRuns、checkStatInfo、commitStatuses、latest/status/itemCount/displayType 及未知值。
- [x] 2.3 注册 `yunxiao mr checks <mr> [--patch-set <id>]`，复用资源解析与 renderer，生成常规终端展示及约定的结构化 JSON/jq/template 输出。
- [x] 2.4 扩展 MR detail 状态模型和 view/status 展示，补充 allRequirementsPass、conflictCheckStatus、明确服务端的 mergeable 证据及阻塞原因，按契约处理冲突、卡点失败、检测中/失败、未知和终态。
- [x] 2.5 使用 httptest 与命令 fixture 验证 URL、query、显式版本避免重复选择、最新版本身份、缺失与空列表、旧/无效检查、required false、API 错误、JSON 投影和状态解释。

## 3. P1 · 已有评论更新与回执

- [x] 3.1 实现共享评论更新请求模型与服务方法，确保 false 正确编码且编辑 payload 仅含 content，解决类操作按真实接口要求预读并携带原正文。解析业务 result 并分类错误/不确定结果。
- [x] 3.2 在已有命令注册位置新增 `mr comment-edit <mr> <comment>`，支持互斥的 `--body` 与 `--body-file`（含标准输入），校验正文和目标，保持传递正文的字节与换行。
- [x] 3.3 将 resolve/unresolve 接入共享服务和 renderer，保留其文本成功摘要，提供 edit/resolve/unresolve 的 mergeRequestId、commentId、action、result、resolved 结构化回执。
- [x] 3.4 覆盖 PUT 路径、三种确切 payload、文本与 JSON 回执、stdin、空正文、业务 result=false、回执缺失及网络异常测试。断言非 GET/HEAD 写入仍为单次，并回归原评论、附图及评审流程。

## 4. 跨仓库接入与验证

- [x] 4.1 更新 README、command-reference、api-services、output-contracts 和对应 skill 命令引用，说明版本选择、JSON 字段、未知状态和写入结果确认。
- [x] 4.2 运行 `go test ./...`、`go vet ./...` 和现有格式/静态检查。本地构建同一宿主版本，检查新命令 help 以及解决/重开的 JSON 输出。
- [x] 4.3 使用 loopback fixture 向配套 yunxiao-llm change 提供 checks 和评论更新回执契约，验证新旧宿主的能力边界及显式版本参数。
- [x] 4.4 在独立测试 MR 核对实际源版本检查、原生 CI 返回形状及评论更新业务结果（写入目标为明确指定的测试 MR），记录实测响应和配套宿主功能版本。

本轮使用本地宿主构建及用户指定真实 MR 完成验证。已验证原生 CI snake_case 映射、临时草稿的编辑/解决/重开、业务回执和读回；删除草稿后评论计数恢复。真实写入限于临时草稿，其他作者评论的写入权限未作在线验证。
