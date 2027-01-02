---
maintenance: living
projectLifecycle: active
---

# Checker 当前状态与能力边界

更新日期 2026-12-28。分仓 v0.2 仅接受限定的合成来源。

用途：供协作者读取当前能力、近期顺位和待复核问题。专题入口见[文档索引](../README.md)，可验收目标见[开发计划](../development-plan.md)。本页不是新语义或公共格式，也不记录某次 payload 的可执行授权。

[离线架构图](../architecture/architecture-map.html)和[两版调用路径](../architecture/overview.md)给出代码入口。由[能力专题地图](../topics.md#活跃工作任务与验收链)定位以下工作的牵头专题、原切片与验收标准；本页仍是近期顺位与实际能力的唯一状态入口。

## 阶段判断

当前实现是围绕 AX-B01–AX-B04 锁定语料形成的独立语义与证据检查器。它能从 IR 独立重建义务并解释有限 world，已超过纯格式校验；但尚未完成全首域支持、一般义务目标的充分反例归因或独立正向证明链。

v0.1 公共读取限锁定 profile。group 同时重建行覆盖和分组守恒，[位置表差异](../axiom-evidence-obligation-completeness-v0.1.md#ir-独立生成位置)按 ADR 0009 保留，跨版本不沿用旧结果。v0.1 的历史能力盘点以 `f960603` 为基线。v0.2 通过独立的 `check-v0.2` simulation 入口验收，进度见下表。

## v0.1 能力矩阵

| 层面 | 已实现的范围 | 尚不能据此声明 |
| --- | --- | --- |
| 字节与身份 | 严格 JSON / JCS、request / manifest、文件类型 / 路径 / 长度 / 摘要、制品闭包和 subject 绑定 | 制品中的业务或证明声明为真 |
| IR 与义务 | 独立类型与 DAG 检查，从 IR / profile / execution 边界重建义务 definition / ID 并核对 completeness | 所有 IR v0.1 构造均被支持，或义务已被证明 |
| 有限语义 | `bool`、`int`、`text`、`enum`，5 类 node、18 类 expression、`count` / `sum`，输入 `WF ∧ Pre` 和具体输出比较 | `fixed`、一般可声明 `option` / `record`、全输入性质或资源外推；精确列表见 [IR profile](../axiom-ir-structure-v0.1.md) |
| 反例 | 锁定 8 个 proof-failure target 的有限重放、paired-world 非干扰检查，以及输入 / 宿主输出失败检查 | 一般目标归因、反例 minimality 或普遍证明；归因待复核见下文 |
| 正向支撑 | obligation-set / query envelope / response / execution / tool / trust 的绑定审计 | SMT term 与义务等价、kernel rule replay 或 certificate 检查；独立证明能力集合为空 |
| 结论与 CLI | production conclusion 重算、十类检查、四态 companion、累计预算与自身 artifact 身份绑定 | `accepted` 等于程序 `satisfied`，或退出码 `0` 等于证据被接受 |
| 资源与交付 | 内部 wall-clock / semantic steps / logical bytes，受控构建、payload acceptance 与分发包实现 | Go heap 精确上界、OS hard isolation、产品 qualification 或当前 HEAD 已有发布 artifact |

具体数据解码仍按输入接口名称映射四题 benchmark ID，见 [benchmark_data.go](../../internal/axiomir/benchmark_data.go)。同域新题、接口改名和节点新组合尚未形成独立泛化验收，不能从已有运算支持直接推导任意同域程序可用。

[锁定语料](../exchange/source-and-compatibility.md#v01)共有 28 个 bundle，IR 入口覆盖 12 份唯一 IR。历史证明材料审计中的 213 个 producer `proved` claim 分为 65 个 attestation-only 和 148 个缺少可检查材料的 kernel claim，独立证明数为 0；原 25 个进入结果层且具有 expected companion 的场景为 22 个 `accepted-with-trust`、2 个 `incomplete`、1 个 `rejected`。[调用顺序](../architecture/v0.1-notes.md#parser)与[计数口径](../architecture/v0.1-notes.md#counts)分开核对，依据见[证明支撑](../axiom-evidence-proof-support-v0.1.md)和[结果聚合](../independent-result-aggregation-v0.1.md)。

## v0.2 合成 AX-B01 候选

| 层面 | 已复核 | 待验收 |
| --- | --- | --- |
| 交换与来源 | 包外 request / contract / batch pin。[预检与回执](../checker-exchange-v0.2-review.md#receipt)区分缺件、超限与拒绝。[启动身份](../checker-exchange-v0.2-review.md#launch)可见错绑优先拒绝，仍列缺件 | 实际 I/O 硬限、制品资格与真实来源待验 |
| [查询发送中止](../checker-exchange-v0.2-review.md#stdin) | 按本次查询核对完整、短前缀、实测空前缀与 EOF 未确认，区分缺件与错件。仅合成 `deadline` 可按既有规则核对超时 | 短前缀不支持正常响应。真实捕获、其他求解中止的独立归因待审 |
| [输出中止](../checker-exchange-v0.2-review.md#stderr)与[完成响应](../checker-exchange-v0.2-review.md#stdout) | 按可见声明、计数和事件拒绝矛盾并列缺件。缺 capture 时仍核对执行直接绑定的响应与流描述符 | 只核对声明一致性。真实前缀、读取量及首因待取证。交换仍限单件 1 MiB、合计 8 MiB，容不下完整 4 MiB stdout 前缀 |
| [stdout 归属](../checker-exchange-v0.2-review.md#ownership) | 同请求重试可共用流字节。每次调用独立绑定 capture 和 observation，逐用途核对类型及限额 | 缺 capture 不借用前次记录。4 MiB 前缀仅在内存中核对引用，未开放大件交换 |
| [P1 / P2 与 S1–S3](../evidence/semantic-review-v0.2.md#p1-p2) | 公开标量片段的严格 IR，13 项核心义务重建。三候选各四项结构、空效果和两字段来源支持 | 一般 IR 构造、rejected-ir 确定性失败重演、公共迁移 |
| [P4-A / B](../evidence/semantic-review-v0.2.md#p4-a) | 原始 SAT 模型到规范 world 与 Text 类，绑定世界上的 guarantee、row-coverage、数值范围、节点总性和键基数；完整包错绑和同目标冲突拒绝 | 完整 SMT 公式等价性、一般 IR 与输入拒绝的逐字段见证 |
| [回执与预算](../exchange/resource-boundaries.md#receipt) | [2026-11-22（`e4ff16f`）](2026-11-22-exchange.md#results)的十个合成交接包为 7 个 `accepted-with-trust`、2 个 `rejected`、1 个 `incomplete`。预算充足时 `model-invalid` 完成核对。逐义务支持、消费策略、合法 IR 结论与三类结构化中止已复核 | 通用证书、一般 IR 与来源、产品资格和无后端接受路径 |

现行[交换入口](../checker-exchange-v0.2-review.md)及[策略与结论](../evidence/support-review-v0.2.md)按版本核对。[12 月对照](2026-12-25-exchange.md#matrix)记录来源、预算与回执的复验范围。

## 待复核：反例目标归因

v0.2 的 `wrong-drop-zero` 区分例已通过。保证失败时 filter / map 的覆盖仍成立，重封装后错挂到覆盖的失败被拒绝。下述疑点适用于仍保留的 v0.1 路径。

[ReplayFailureTarget](../../internal/axiomir/target_replay.go) 对 `contract-guarantee` 检查指定契约，对 `key-cardinality` 匹配指定节点和失败种类；但 `row-coverage`、`field-origin`、`group-conservation` 将局部特征与 `anyGuaranteeFalse` 组合。行数减少、字段引用缺失或字段值合并，加上其他保证失败，是否足以反驳所声明义务，需要按规范逐项核实。

待构造的区分例是：过滤器正确移除无需保留的行，后续金额计算出错；Evidence 却把失败指向过滤器。测试须保留合法 IR、`WF ∧ Pre`、完整身份和 trace 绑定，确认能抵达目标判断。字段来源还需核对限定接口和传递依赖；分组需核对目标前驱、分组键和聚合守恒，不能只依靠全输入同名字段的值数差异。

具体规范若不足以定义目标谓词，先形成跨仓语义决策；既有窄场景已通过不等于一般归因已被证明，也不能以收窄叙述替代必要的实现修复。见[归因勘误](../architecture/v0.1-notes.md#targets)与[复现和关闭标准](../development-plan.md#一反例目标归因)。

## 近期顺位

**首项仍为 [AX-B01 真实交接](../development-plan.md#handoff)，当前受阻。** 主仓未交付 `correct` 的 9 项实际后端结果，制品和运行宿主资格、真实来源版本、交付与复核预算尚待确认。现行 v0.2 [请求](../../internal/protocol/request.go)、[批次](../../internal/bundle/v02_source.go)和[回执](../../internal/checkresult/companion.go)仅支持合成候选。收到原件可先清点，真实来源需按[交接计划](../exchange/real-evidence-handoff.md)完成版本审阅、入口实现与兼容验证后才能复核。

现有[合成交换验收](../checker-exchange-v0.2-review.md#attestation历史结论与结构化中止2026-11-22)覆盖精确重放、attestation 历史、消费策略、结论聚合和三类结构化中止。等待期间保留该基线，暂不因缺包扩大证明或分发范围。

若 v0.1 仍用于实际判断，优先按[反例目标归因计划](../development-plan.md#一反例目标归因)补齐前述“过滤正确、金额算错、错误归给过滤器”的有效整包区分例，记录是否抵达目标判断。若仅作历史重放，保留归因限制。两种情况下都不把 v0.2 首题结果外推到旧版。

1. 真实来源满足上述条件并收到完整交接包后，先核对约定版本、包外绑定和同一份 Evidence 的摘要。独立重建 13 项核心义务，对照 9 项后端结果与 4 项结构支持，逐项报告目标归因、支持材料缺口和剩余信任。区分程序结论与证据接受结果，缺件或预算不足时沿用现有规则。
2. 验收同域可复用能力：选取独立合成新题、接口改名与已有节点组合，明确 benchmark 与语义输入的版本化边界。
3. 打通首条完整后端正向独立证明链：选择一个小规则集，完整连接义务、逻辑编码和可检查证明，并保留剩余信任。
4. 完善结果解释：让消费者同时看清程序结论、证据接受结果、逐义务覆盖、材料缺口与外层隔离依据。

测试与能力矩阵随各切片更新；资源和分发工作优先回答真实负载与来源问题。上述是 Checker 语义线顺位，不改变主仓 runtime / launcher 的现行前置和授权。

## 停止线与验证

- 不因本文扩大 parser tag、义务规则、certificate 支持集合或 assurance policy；上游 Evidence 漂移按其 ADR 0009 和版本化迁移处理。
- `accepted` / `accepted-with-trust` 接受的是 Evidence 对程序结论的表达；决定性失败可能先于其他证明缺口，不能宣称全部 proof claim 已验证。
- `isolation-report` 的内部结果不能替代 launcher 实施与观测 OS 隔离的证据。内部逻辑预算与外层硬限制分别验收。
- 当前源码与[已发布 payload](2026-08-30-payload.md)按精确身份区分。修改本文会改变 `checker.source`，不会改写已有 binary、provenance、acceptance 或主仓 inactive 登记。
- 分仓独立、标准库限制、工具链和外部动作边界继续遵循根入口与治理文档。新增规划不授权下载、运行产品 payload、发布或激活。

文档检查至少包括链接、文本、`git diff --check`、仓库门禁与源码身份重放。正式 Go 质量门禁要求精确 `go1.26.7`；其他版本的检查只作标注版本的补充。[文档测试](../../scripts/doccheck)覆盖仓内导航、专题与架构图，命令见[本地验证](../../CONTRIBUTING.md#本地验证)。
