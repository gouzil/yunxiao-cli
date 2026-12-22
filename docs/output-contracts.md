# Yunxiao CLI 输出契约

所有面向人的输出都由同一份类型化模型渲染；`--json`、`--jq` 和 `--template` 也使用这份模型。

## 通用规则

- 列表命令使用稳定表格输出。
- 空列表命令输出 `No <resource> found.`
- 详情命令输出标题和稳定字段名。
- `--json <fields>` 接收逗号分隔的 camelCase JSON 字段，字段来自类型化结果。
- `repo list --json id,name,path,webUrl,defaultBranch` 会按仓库条目输出数组；如需响应包装和分页元数据，使用 `--json repositories,meta`。
- `--jq <expr>` 只会在 `--json` 之后执行。
- `--template <tmpl>` 使用类型化结果值执行 Go template。
- token 和凭据在展示前会被脱敏。

## `yunxiao api`

`yunxiao api <method> <path>` 是脚本和扩展的逃生口。它的 stdout 契约不同于一等资源命令：

- 默认 stdout 只包含原始 OpenAPI 响应体。
- 如果响应体是 JSON，`--jq <expr>` 会直接过滤这份响应 JSON。
- `--verbose` 把请求诊断信息写到 stderr，而不是 stdout。
- 扩展作者应通过这个命令复用宿主认证，不要直接接收 token。

## MR 检查和更新回执

`mr checks` 支持 `patchSetBizId,latest,status,itemCount,checkList,checkRuns,checkStatInfo,commitStatuses,displayType`。
数组明确为空时为 `[]`，缺失值为 `null`。检查项保留原生标识和字段。
云效接口返回的已知 snake_case 字段统一映射到这些 camelCase 字段，未知字段按返回值保留。
`mr view` 和 `mr status` 的 `allRequirementsPass`、`conflictCheckStatus`、`serverMergeable`、
`mergeabilityReasons` 与推导的 `mergeable` 一起表达已知证据和未知状态。

评论编辑、解决及重开成功时可返回如下 JSON。

```json
{"mergeRequestId":"42","commentId":"ROOT_ID","action":"unresolve","result":true,"resolved":false}
```

编辑的 action 为 edit，resolved 为 null。解决/重开的 action 分别为 resolve/unresolve，
resolved 是对应的请求值。result 表示服务端明确确认，实际评论正文或解决状态可通过查询读回。
失败或未确认的更新以非零退出状态和 stderr 诊断表示。

## 初始 Golden 覆盖

当前重点测试覆盖：

| 范围 | 测试文件 |
| --- | --- |
| HTTP token 注入、响应元数据、API 错误格式、debug 脱敏 | `internal/api/client_test.go` |
| 配置优先级：显式参数、环境变量、仓库配置、全局配置、默认值 | `internal/config/config_test.go` |
| JSON 字段选择、jq 渲染、空表输出 | `internal/output/output_test.go` |
| headless 环境下 `--web` fallback 行为 | `internal/browser/browser_test.go` |
| API 原始 JSON stdout 和扩展命令分发 | `internal/app/command_test.go` |

后续可以按命令继续补充 golden 测试，表格定义在 `internal/output/views.go`。
