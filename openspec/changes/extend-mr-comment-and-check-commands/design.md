## Context

`yunxiao-cli` 是 Go/Cobra 命令行工具。合并请求服务位于 `internal/yunxiao/merge_request.go`。当前 `GetMergeRequestStatus` 依据 MR detail 及流水线汇总生成状态，`MergeRequest.UnmarshalJSON` 将 `allRequirementsPass` 作为 `mergeable` 的候选值。后者是服务端卡点汇总，冲突或 MR 状态仍可能阻止合并。

现有 `ResolveMergeRequestComment` 对评论资源发送 PUT、payload 为 resolved，但忽略业务响应体。`mr resolve-comment` 和 `mr unresolve-comment` 直接打印文本。配套的 `yunxiao-llm` 变更 `improve-mr-reading-and-review-workflow` 需要复用可确定目标和结果的宿主命令，其 P0 读取通过现有 `yunxiao api` 完成。

## Goals / Non-Goals

**目标**

- 提供带明确 patchset 的 CI 检查查询，包括云效原生流水线、代码扫描、Check Run 及 Commit Status 数据。
- 展示可追溯的合并条件和原因，明确缺失的证据。
- 为编辑评论、解决和重新开启讨论提供统一 API 客户端和结构化回执。
- 供宿主普通用户及 `yunxiao-llm` 使用同一命令契约。

**交付边界**

宿主提供原始资源访问、类型化状态和写操作。讨论树索引、Token 预算、时间线、增量读取及 LLM 评审流程由配套扩展实现。合并写入沿用现有 Codeup 合并请求操作和服务端接口。

## Decisions

### 1. CI 检查按 patchset 查询

增加命令。

```shell
yunxiao mr checks 128 --repo 42 --organization org
yunxiao mr checks 128 --repo 42 --organization org --patch-set PS_NEW \
  --json patchSetBizId,latest,status,itemCount,checkList,checkRuns,checkStatInfo,commitStatuses,displayType
```

沿用 `Root.defaultRepository` 等资源解析方式。引用显式 `--patch-set` 时直接按调用方给出的版本查询，避免再次选择 head。未指定版本时调用现有 `diffs/patches`，从 MERGE_SOURCE（兼容 SOURCE）中确定最新版本。选择依据为可用的版本号（含 versionNo/已支持别名）、时间字段与稳定 ID，识别不一致的同版本候选。无法确认最新源版本时报错并提示指定版本。可提取现有 patchset 解析与选择逻辑，兼顾 MR diff、评论等旧入口的既有测试。

服务调用为 GET，路径由显式解析后的 org/repo/mr 构造，版本 ID 经标准 query 编码。

```text
/oapi/v1/codeup/organizations/{org}/repositories/{repo}/changeRequests/{localId}/ciCheckList?patchSetBizId={bizId}
```

返回数据按 [ListChangeRequestCICheckList API](https://help.aliyun.com/zh/yunxiao/developer-reference/listchangerequestcichicklist-query-merge-request-ci-automated-check-list) 解析，沿用 API 客户端支持的直接及包装响应。

| JSON 字段 | 语义 |
| --- | --- |
| patchSetBizId | 本次实际查询的版本 ID |
| latest | API 是否认为该版本为最新，未提供时为 null |
| status / displayType / itemCount | API 返回的整体状态、展示类型和数量（未知值保留） |
| checkList | CI/扫描检查列表，保留 taskName、required、invalid、state、buildUrl、pipelineId/buildId、质量红线及各扫描问题数等 |
| checkRuns | groupedCheckRuns 与 tiledCheckRuns 等 Check Run 数据，未知的子结构作为 JSON 保留 |
| checkStatInfo | API 返回的统计项，可区分未运行、运行中、失败、异常和成功 |
| commitStatuses | 保留 ID、sha、context、state、required、description、targetUrl 等 commit status |

结构化结果经已有 `--json <fields>`、`--jq`、`--template` 渲染，字段使用表中的 camelCase 名称。真实接口的 snake_case 已知字段映射到相同名称。明确空数组与无法取得的列表分别为 [] 和 null。required、invalid、latest 以及数值字段区分 false/0 与数据缺失。API 未声明的可选子结构保留其现有 JSON 类型，禁止把缺失列表当作全数通过。

服务扩展 `MergeRequestService`，复用 `api.Client.Do`、URL 编码和统一 API 错误处理。人类可读输出在同一结果模型上展示版本、整体状态、有效必需项与其他检查，附可用的构建链接及代码扫描信息，明确旧版本/未知项。若原生 API 返回真正的错误或无法识别的主响应结构，非零退出。未知的 Check Run 子字段不影响已返回数据读取，保留其未知语义。具体检查数据的默认展开通过 `mr checks` 触发。

### 2. 合并条件汇总

扩展 MR detail 规范化结果，保留 `allRequirementsPass`（bool 或 null）、`conflictCheckStatus`（string 或 null）及服务端明确的可合并证据 `serverMergeable`（bool 或 null）。卡点与冲突状态依据各自来源解释。维持当前结构化 `mergeable` 字段的 bool 或 null 类型，按下列观测语义修正其计算，并提供 `mergeabilityReasons` 字符串数组。

| 可观测情况 | mergeable | 可读原因 |
| --- | --- | --- |
| MR 已关闭或已合并 | false | 当前 MR 状态 |
| 明确不可合并、卡点汇总为 false、确认存在冲突（任一） | false | 返回的卡点/冲突/服务端阻塞字段 |
| 冲突检测明确处于 CHECKING 或 FAILED 且无明确阻塞 | null | 冲突检测尚无明确结果 |
| 服务端明确可合并且无已知矛盾，或待合并状态且卡点明确通过、冲突检测明确无冲突 | true | 可观测的合并条件已满足，显示证据来源 |
| 其他（检测中、检测失败、字段缺失、数据冲突等） | null | 对应未知信息，建议读取检查明细 |

冲突或明确阻塞的否定证据优先于正面信息。`UNDER_DEV` 与 `UNDER_REVIEW` 等状态保留原值，只有确定的服务端证据才能确认就绪。对缺少新字段的旧响应仍使用可确认的已有状态和冲突字段。`mr view` 及 `mr status` 使用上述汇总，保留既有 review、pipeline 及 conflicts 字段。status 给出可执行的 `mr checks` 指引以了解具体 CI 卡点。原生 checks 的 `latest=false`、invalid=true 或 SHA 不匹配的记录按其版本/有效性展示。云效合并的实际结果由合并 API 和最终 MR 状态确定。

[MR detail API](https://help.aliyun.com/zh/yunxiao/developer-reference/getchangerequest-query-merge-request)

### 3. 统一现有评论的更新

新增原生命令，保持现有解决类命令的参数形式。

```shell
yunxiao mr comment-edit 128 COMMENT_ID --repo 42 --organization org --body-file reply.md
yunxiao mr resolve-comment 128 ROOT_ID --repo 42 --organization org
yunxiao mr unresolve-comment 128 ROOT_ID --repo 42 --organization org
```

`comment-edit` 接收 `--body` 或 `--body-file`，互斥且正文非空，`--body-file -` 使用命令输入流。保留多行正文及字面换行符。复用现有输入处理逻辑，针对编辑支持 stdin 和在调用远端写操作之前校验。

内部更新请求表达两个可选修改字段 content/resolved，Go 使用可区分未提供和值的类型。共享服务调用 REST PUT。

```text
/oapi/v1/codeup/organizations/{org}/repositories/{repo}/changeRequests/{localId}/comments/{commentBizId}
```

| 命令 | JSON body |
| --- | --- |
| comment-edit | {"content":"完整正文"} |
| resolve-comment | {"content":"当前读取的原正文","resolved":true} |
| unresolve-comment | {"content":"当前读取的原正文","resolved":false} |

真实云效更新接口在仅传 resolved 时返回 HTTP 400 并提示缺少 content。解决及重开动作先通过 `comments/list` 查询确切目标的当前正文，正文缺失、已删除或冲突时停止，再将原文与目标 resolved 一起提交一次 PUT。编辑仅发送 content，保留解决状态。验证业务响应 `result`，成功 HTTP 状态中的 `result:false` 为失败。允许既有 API 客户端支持的合法包装返回，缺少肯定确认的响应作为未验证结果。当前已登录身份由服务端校验编辑权限及评论的 MR 归属。[评论更新 API](https://help.aliyun.com/zh/yunxiao/developer-reference/updatechangerequestcomment)

将 `ResolveMergeRequestComment` 接入同一更新服务，复用已有 renderer/结构化输出，不解析人类可读文本。保持文本模式最初的成功摘要及评论 ID，并为新命令给出相同风格结果。更新操作成功的结构化回执契约如下。

```json
{
  "mergeRequestId": "128",
  "commentId": "ROOT_ID",
  "action": "unresolve",
  "result": true,
  "resolved": false
}
```

`action` 枚举为 edit/resolve/unresolve。编辑对应 resolved 为 null（当未修改解决状态）。上述 result 表示服务端确认，resolved 表示已确认的请求值，扩展需要实际评论内容时凭 ID 另行读取。通过 `--json mergeRequestId,commentId,action,result,resolved` 输出一个 JSON 对象，成功 stdout 与 stderr 诊断分离。

在已发送写入请求后的网络异常、无效回执且可能生效等情形，报告目标和不确定结果，提示读取评论详情核对。只调用一次更新 PUT，沿用现有 HTTP 客户端的非 GET/HEAD 不自动重试策略。显式业务拒绝按错误处理。现有图片创建、全局/行内评论创建和评审提交仍遵循对应操作的返回契约。

### 4. 与 yunxiao-llm 的集成

扩展 P0 使用既有原始 `yunxiao api` 路径。P1 显式读取 checks 时将已获取的源 patchsetBizId 传给宿主，使用本设计的 JSON 字段。扩展自己合并已有 commit status 数据和原生检查证据，保留来源及 head。新写入口由扩展使用原生命令及上述回执字段，扩展根据根讨论信息选择目标并进行读回核对。

宿主新命令的引入作为功能探测依据。与 P1 扩展联调时，使 `mr comment-edit` 的 help、已有解决命令的结构化回执、新 `mr checks` 的 JSON 字段在同一宿主版本均可用。通过本地编译的二进制和 fixture 联调，随后使用该功能完整的正常发布版本供扩展安装。P0 对旧版本有效。扩展的显式 checks 在旧宿主中能展示通过原始 API 取得的 commit status 并提示升级。新写入口对缺失能力给出可操作的升级信息，避免尝试不明确支持机器回执的旧命令。

## Risks / Trade-offs

- 单一卡点汇总为 true 可能与冲突/MR 状态矛盾。输出保留原始汇总和冲突字段，并采用阻塞证据优先的观测判断。
- API 的 checkList、commitStatuses、Check Run 结构并不完全相同。结构化输出保留原生来源及未知状态，扩展只按可验证身份关联。
- 指定版本可能已经不是最新源分支。明确展示本次 patchSetBizId 和 API latest 值，缺失源版本的默认查询报错。
- 更新行为收到超时或无效业务回执时可能已经生效。一次 write、目标明确、后续 read-back 是恢复路径。
- 老版本宿主的 resolve 命令忽略 JSON 输出设置。配套变更集中发布新命令及回执，联调单独检验能力探测与错误路径。

## Migration Plan

1. 读取和更新命令复用现有服务/输出架构，补充 Go 服务、命令、HTTP payload 和结构化输出 fixture。
2. 同一变更交付 checks、comment-edit、resolve/unresolve 的 JSON 以及合并条件汇总，更新 command-reference、api-services、output-contracts 和 README 的对应章节。
3. 在本地联调时编译新宿主，执行 help 和 loopback fixture 测试。P1 扩展在确认契约后接入。
4. 正常宿主版本发布后同步扩展的 README/doctor 提示。出现回退需求时可继续使用老宿主支持的原始 API 读取路径，扩展根据能力显示 P1 状态。

## Open Questions

真实 MR 已核对最新源版本、原生检查的 snake_case 返回形状、评论编辑/解决/重开回执及正文读回。服务端移除正文末尾的换行时，扩展保持未验证结果。解决类操作的正文查询与 PUT 之间缺少接口定义的版本条件，并发编辑仍有竞争窗口。真实旧版本及未展开的 Check Run 子结构继续按返回证据处理。
