## Why

当前 `yunxiao mr status` 主要展示 MR 详情中的状态汇总，使用者难以从 CLI 获取指定版本的流水线、代码扫描及必需检查项。现有解决评论命令已经具备写入能力，但缺少评论编辑以及供扩展可靠消费的结构化回执。

## What Changes

- 增加 `yunxiao mr checks <mr> [--patch-set <bizId>]`，按指定版本读取 Codeup MR CI 自动化检查，默认使用最新源 patchset，并提供常规终端及结构化输出。
- 在 `mr view` 和 `mr status` 中补充来自 MR detail 的卡点汇总、冲突检测原始状态和可解释的合并条件。修正仅依据 `allRequirementsPass` 就报告可合并的情形。
- 增加 `yunxiao mr comment-edit <mr> <comment> --body/--body-file`，支持多行文件及标准输入。
- 复用同一评论更新 API 实现编辑和现有 `resolve-comment`、`unresolve-comment`，提供包含目标评论、动作、结果的结构化回执，保留文本模式的操作提示。
- 补全对 API 业务失败、未知检查数据、旧版本检查结果和不确定写入结果的处理与测试。

## Capabilities

### New Capabilities

### Modified Capabilities

- `cli-merge-request` — 按 patchset 查询 CI 检查、解释合并条件、编辑评论及结构化解决状态操作。

## Impact

- `internal/yunxiao/merge_request.go`、MR 服务接口与映射模型、`internal/app/mr_commands.go`、`internal/output/`、相关测试及命令参考。
- 复用现有认证、资源解析、HTTP 客户端、参数编码和输出框架。接口使用 [ListChangeRequestCICheckList](https://help.aliyun.com/zh/yunxiao/developer-reference/listchangerequestcichicklist-query-merge-request-ci-automated-check-list) 和 [UpdateChangeRequestComment](https://help.aliyun.com/zh/yunxiao/developer-reference/updatechangerequestcomment)。
- 与 `yunxiao-llm` 的 `improve-mr-reading-and-review-workflow` 变更共享命令、字段和错误契约。宿主命令也可供 CLI 用户独立使用。
