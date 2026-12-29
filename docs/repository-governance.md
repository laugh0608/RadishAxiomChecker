---
maintenance: normative
---

# RadishAxiom Independent Checker 仓库治理

本文记录协作规则和仓内自动化配置。远程设置与执行结果以对应时间的读取记录为准。

## 目标与边界

本仓库负责独立 checker 的源码、测试和自身发布边界。它与生产 Rust `raxc` 保持独立 Git 仓库、依赖图、CI / 发布流水线和进程，不复用生产实现自证正确。

仓库治理只保证贡献和自动化遵守已声明边界；测试、CI、Git commit、tag 或远程状态不能替代 `checker.source`、checker binary、payload acceptance、Independent Check result 或形式证明。

## 分支与合并

- `master` 是 GitHub 默认稳定主线，只通过 PR 接收阶段性稳定化和 hotfix。
- `dev` 是常态开发与集成分支。串行普通任务由维护者在执行完整本地门禁后直接推进；外部贡献、并行写入、风险隔离或明确评审需求使用 `agent/<topic>` 或对应 topic branch PR。Agent 不自动创建临时分支或额外 worktree。
- 普通拓扑为 `dev -> master -> dev`；需要 topic branch 时在前面增加 `topic -> dev`。`dev -> master` 优先使用 merge commit，进入 `master` 后必须回流到 `dev`。
- 允许 merge commit 和 rebase merge，禁用 squash merge；共享分支禁止 force push、删除和破坏性历史重写。
- 提交遵循 Conventional Commits；语义、Evidence、信任、隔离、构建和 payload 边界变化必须在 PR 中显式说明。

Ruleset 的设计保护范围限于 `master`。配置前须核实远程 CI 已实际成功产生稳定 context `Candidate Quality`，并取得当次授权。仓内模板不能说明远端是否已启用。

## CI 契约

`.github/workflows/pr-check.yml` 在面向 `master` / `dev` 的 PR 和手工触发时运行，普通分支 push（包括直接进入 `dev`）不自动触发，只授予 `contents: read`。两个组件 job 为：

1. [Repository Governance](../.github/workflows/pr-check.yml) 核对必需文件、Agent 入口指针、文档元数据、文本与差异、action 精确固定和稳定聚合名。PR 先按 base 与 head 运行[二进制资产](../.radish-assets/check.sh)和[文件体量](../.radish-size/check.sh)两项 `--range` 检查，并在 PR 与手工触发时均运行[目录结构](../.radish-layout/check.sh) `--audit` 检查，再执行 `./scripts/check-repo.sh --base-ref`（手工触发无基线）。
2. `Checker Go Quality`：精确 `go1.26.7`、`go test`（含[文档导航、专题与架构图检查](STANDARDS.md#5-规划历史与可检查的导航)）、`go vet`、`gofmt`、`checker.source` 和零第三方 module 闭包。

`.github/workflows/checker-payload-candidate.yml` 是隔离的手工候选流程，不进入常规 push / PR CI。它只接受显式 source、version 与上传确认，在 `macos-15` arm64 runner 上复跑门禁并走受控 build → payload acceptance → inner pack → distribution acceptance → outer pack，然后以 direct-file Actions artifact 保留唯一 distribution candidate 最多 90 天；独立 read-back job 只按 artifact ID 下载、运行严格 distribution verifier 并复核 provider API 元数据。该文件进入默认分支、触发 workflow、下载 Go archive、构建与上传都不是仓库内配置自行获得的授权，详见 [payload 候选归档与留存边界 v0.1](checker-payload-retention-v0.1.md)和 [runtime distribution package v0.1](checker-payload-distribution-v0.1.md)。

唯一供后续 Ruleset 绑定的稳定聚合 context 是 `Candidate Quality`。组件可在不改变该 context 的前提下扩展，但不得加入生产 Rust、solver、Node 或其他与 checker 无关的门禁。

CI 使用以下精确固定的官方 GitHub Actions：

- `actions/checkout` v6.0.2，commit `de0fac2e4500dabe0009e67214ff5f5447ce83dd`；
- `actions/setup-go` v7.0.0，commit `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e`；
- 手工候选上传使用 `actions/upload-artifact` v7.0.1，commit `043fb46d1a93c77aae656e7c1c64a875d1fc6a0a`；
- 手工候选回读使用 `actions/download-artifact` v8.0.1，commit `3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c`。

`setup-go` 在隔离 CI runner 中取得官方 Go distribution，这是显式 CI 供应链依赖；`cache: false`，后续命令同时使用 `GOTOOLCHAIN=local` 与 `GOPROXY=off`，禁止 Go 自动切换工具链或取得 module。该 CI 工具链只提供测试和静态检查证据，不充当受控 payload builder 或已验收 `checker.artifact`。

## 提交检查范围

[本地 commit-msg](../.githooks/commit-msg)同时检查标题和消息中的 AI 署名。它允许 `style`、含大写的 scope 和更宽的首字符。[PR 检查](../scripts/check-repo.sh)在 `--base-ref` 到 HEAD 的提交范围内只检查标题，常规类型不含 `style`，scope 须以小写字母或数字起始且不含大写。`Merge` 和 `Revert` 标题也有独立匹配规则。请按[贡献指南](../CONTRIBUTING.md#提交信息)使用两边共通的格式并遵守署名要求。

<a id="资产与体量"></a>

## 资产、体量与目录

本仓采用 [Radish 系列资产规则 v1](https://github.com/RadishIntelligence/.github/tree/main/asset-policy/v1)、[单文件体量规则 v1](https://github.com/RadishIntelligence/.github/tree/main/size-policy/v1) 与 [目录结构约定 v1](https://github.com/RadishIntelligence/.github/tree/main/layout-policy/v1)。单个二进制超过 5 MiB 时须登记例外，新增二进制合计超过 10 MiB 时提示复核。输出路径与例外见[资产策略](../.radish-assets/policy.tsv)，目录结构策略与基线见[目录策略](../.radish-layout/policy.tsv)（当前 0 例外）。新克隆可用 `git config --local core.hooksPath .githooks` 启用本地钩子。直接进入 `dev` 的普通 push 不触发 CI，须自行执行本地门禁。

本地启用仓内钩子后，[pre-commit](../.githooks/pre-commit) 按暂存区检查资产、体量与目录，[pre-push](../.githooks/pre-push) 按拟推送引用检查三者。体量检查依据[采用基线](../.radish-size/policy.tsv)和文件类别，逐项限制行数、总字节数、最长行与非空行平均字节数。已有超限维度不得增长。更新治理文件（含 [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md) 与 `.radish-layout/`）也会改变源码摘要，按[本地验证](../CONTRIBUTING.md#本地验证)核对清单和完整门禁。

## 远程建仓决策单

[2026-08-29 建仓决策单](status/2026-08-29-governance.md)和[开发版 payload 发布与登记](status/2026-08-30-payload.md)分别记录当时的设置选择和制品身份。历史授权不延续。

## 停止线

- 建仓、设置 remote、首次 push、修改远程设置、启用私密漏洞报告和创建 Ruleset 都是分别授权的外部动作。
- required context 没有在真实 CI 中成功产生前不创建 Ruleset。
- 不自动发布、创建 tag / Release、上传 binary、登记 payload、安装工具链或运行产品 checker。
- 不让 GitHub commit、workflow 成功或 repository visibility 冒充 `checker.source`、binary identity、acceptance 或 runtime companion。

## 规划与进度来源

[开发计划](development-plan.md)维护整体目标与验收标准，[能力专题地图](topics.md)登记大专题、子专题的主要归属及协同关系。版本化检查切片保留原设计、锁定范围与证据；不因目录归组修改字节绑定规范或历史结论。

实际能力、任务状态、阻塞与近期顺位仅在 [current](status/current.md)维护；地图只引用来源，切片结果记录注明当时身份与范围。每项工作区分方案状态、执行状态和验证 / 交付事实；局部通过、有限场景通过、独立证明、精确 payload 发布分别报告。任务切片不无限递归为更多专题。

活跃子专题复用稳定章节，明确输入、范围、失败边界、任务、通过标准和证据；远期事项仅登记边界与进入条件。完成声明要能追到实际版本与结果，未验证项继续可见。历史记录放入 `docs/status/` 下带日期的记录；不共享主仓可变任务源或复制其生产实现。

文档整理后检查链接、锚点、原编号、原规范与近期顺位保留情况；执行既有仓库门禁并按原脚本更新、重放唯一源码 sidecar。所有文档继续进入 `checker.source`；不通过排除文档避开身份变化，也不自动重建、发布或激活 payload。
