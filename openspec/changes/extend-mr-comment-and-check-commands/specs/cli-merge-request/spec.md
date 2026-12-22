## MODIFIED Requirements

### Requirement: 合并请求状态检查

CLI SHALL 在合并请求详情和 `mr status` 中展示评审、冲突、流水线和合并条件，保留平台明确返回的原始状态及未知值。

#### Scenario: 查看状态

- **WHEN** 用户执行 `yunxiao mr status <mr>`
- **THEN** CLI MUST 输出 MR 状态、评审、流水线、`mergeable` 的可确认值或未知、具体已知阻塞原因及进一步读取 CI 卡点的命令

#### Scenario: 卡点汇总及冲突状态

- **WHEN** MR detail 返回 allRequirementsPass 和 conflictCheckStatus
- **THEN** CLI 在 `mr view` 及 `mr status` 的输出模型中保留 allRequirementsPass、conflictCheckStatus、serverMergeable 和 mergeabilityReasons，原始可合并证据与推导的 mergeable 可区分

#### Scenario: 存在明确不可合并条件

- **WHEN** MR 已关闭或已合并，或平台返回明确不可合并、卡点未通过、有冲突中的任一证据
- **THEN** CLI 将当前 mergeable 标为 false 并展示理由，即使其他汇总项为 true

#### Scenario: 状态证据不充分

- **WHEN** 卡点汇总为 true，但缺少能够确认可合并的额外证据，或冲突检测处于检测中、失败或信息不完整
- **THEN** CLI 将 mergeable 保持为未知，并呈现现有的卡点和冲突检测状态

#### Scenario: 观测到可合并条件满足

- **WHEN** 平台明确返回可合并且无已知矛盾，或 MR 状态为待合并且卡点明确通过并且冲突检测明确无冲突
- **THEN** CLI 展示当前观测条件通过及其依据

## ADDED Requirements

### Requirement: 按合并请求版本读取原生 CI 检查

CLI SHALL 支持 `yunxiao mr checks <mr> [--patch-set <bizId>]`，查询指定合并请求版本的原生 CI 自动化检查数据。

#### Scenario: 查询当前最新源版本

- **WHEN** 用户执行 `yunxiao mr checks <mr>` 且可识别最新 MERGE_SOURCE 类型的 patchset
- **THEN** CLI 使用其 business ID 调用 ListChangeRequestCICheckList，并展示实际版本和结果
- **AND** 有多个候选版本时根据明确的版本号和可用时间确定最新版本，与 API 列表原始顺序无关

#### Scenario: 显式指定版本

- **WHEN** 用户执行 `yunxiao mr checks <mr> --patch-set <bizId>`
- **THEN** CLI 在该 MR 的 ciCheckList 路径上以标准编码传递此 patchSetBizId，并输出该版本的结果，无需重新选择版本

#### Scenario: 无法确定默认源版本

- **WHEN** 未指定 patch-set，且源 patchset 缺失或无法确认最新源版本
- **THEN** CLI 非零退出并提示指定明确版本

#### Scenario: 获取检查结果的结构化输出

- **WHEN** 用户在 checks 命令指定 `--json patchSetBizId,latest,status,itemCount,checkList,checkRuns,checkStatInfo,commitStatuses,displayType`
- **THEN** CLI 输出合法 JSON 对象，包含实际 patchSetBizId、原生 CI/扫描/Check Run/Commit Status 字段和统计数据
- **AND** checkList 与 commitStatuses 保留各自的 required、invalid（可用时）、state、身份和原生关联信息，并支持现有 jq 与 template 渲染

#### Scenario: 旧版本或未知检查信息

- **WHEN** API 返回 latest=false、失效项、可选 required 缺失、空或缺失检查列表
- **THEN** CLI 明确展示版本和已知状态，区分 false/0/空列表与未知值，不根据未知字段生成通过状态

#### Scenario: CI 查询业务失败或主响应无效

- **WHEN** 远端拒绝 ciCheckList 请求、传输失败或返回无法识别的主响应结构
- **THEN** CLI 以非零状态报告目标 MR、版本及可识别的错误类型

### Requirement: 更新已有合并请求评论

CLI SHALL 支持已有评论正文编辑、解决和重新开启，并复用同一针对确切 MR 与评论 ID 的 UpdateChangeRequestComment API。

#### Scenario: 编辑已有评论的正文

- **WHEN** 用户执行 `yunxiao mr comment-edit <mr> <comment> --body <text>` 或使用 `--body-file <file>`
- **THEN** CLI 通过目标评论资源的单次 PUT 提交仅含 content 属性的 JSON，保留原始正文换行和文本

#### Scenario: 标准输入提供正文

- **WHEN** 用户执行 `yunxiao mr comment-edit <mr> <comment> --body-file -`
- **THEN** CLI 从输入流完整读取正文并传递给相同评论更新方法

#### Scenario: 参数或正文非法

- **WHEN** 编辑同时传入 body/body-file、正文为空或只包含空白、正文读取失败、MR 或评论 ID 缺失
- **THEN** CLI 在远端写请求前返回校验错误

#### Scenario: 解决和重新开启评论

- **WHEN** 用户执行 `yunxiao mr resolve-comment <mr> <comment>` 或 `yunxiao mr unresolve-comment <mr> <comment>`
- **THEN** CLI 先查询确切目标的当前正文，在正文可确认时提交包含原正文与 resolved 属性的单次 PUT，请求的 resolved 值分别为 true 和 false
- **AND** 如果当前正文缺失、已删除或存在冲突，CLI 在写入前失败

### Requirement: 评论更新结果及结构化回执

CLI SHALL 依据评论更新 API 的业务结果报告执行状态，并为扩展提供稳定结构化回执。

#### Scenario: API 明确确认更新

- **WHEN** 任一评论更新收到业务 result=true
- **THEN** CLI 显示对应动作成功、目标 MR 与评论 ID，原解决/重开命令在普通文本模式展示相应成功摘要

#### Scenario: 请求机器可读回执

- **WHEN** 用户在成功的评论更新命令指定 `--json mergeRequestId,commentId,action,result,resolved`
- **THEN** CLI 输出一个 JSON 对象，动作 action 为 edit、resolve 或 unresolve，result 为 true，ID 对应显式目标
- **AND** 编辑动作的 resolved 为 null，解决和重开为相应的请求布尔值

#### Scenario: 业务拒绝

- **WHEN** HTTP 成功响应的业务 result 为 false，或远端返回明确的错误
- **THEN** CLI 以非零状态报告对应动作及目标，不输出成功回执

#### Scenario: 写入结果不确定

- **WHEN** 发出请求后的网络失败、回执缺失或无法确认 result
- **THEN** CLI 以非零状态报告目标与不确定的操作结果，提示读取当前评论核对
- **AND** CLI 不自动重试 PUT
