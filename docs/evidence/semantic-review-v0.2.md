---
maintenance: living
---

# v0.2 合成 AX-B01 语义复核

本页说明 [`check-v0.2`](../checker-exchange-v0.2-review.md) 如何从合法 IR 重建目标并核对有限见证。范围限公开标量片段。材料的来源绑定、有限世界中观察到的事实、后端正向证明各需独立证据。原包与变体的测量见 [11 月验收](../status/2026-11-22-exchange.md)。

<a id="p1-p2"></a>

## P1 严格 IR 与 P2 义务

[`InvokeV02`](../../internal/checkresult/v02.go) 在后端批次来源通过、原件齐全、没有原件诊断且账本可激活时调用 [`VerifyAXTable`](../../internal/bundle/v02_semantics.go)。

1. 按 Evidence 的 subject 取 `axiom-ir` 0.2 原件，核对 document digest 和语义指纹。[标量入口](../../internal/axiomir/ax_table_v02.go)限制类型、节点与表达式，复用 Checker 自有解析与求值。输入、filter、map 子集之外的构造不推定受支持。确定的字节或绑定错误可拒绝，超出当前解析能力不能据此判错。
2. 用 IR 的 `StaticObligationDefinitions` 逐个生成规范 definition 及义务 ID。核对 P2 的 IR 身份、profile、集合大小、排序与具体定义。Evidence 中另按 trust 条目核对 `trust-boundary` 义务，检查各执行对目标与输入的引用。
3. 原容量 AX-B01 的 13 项核心义务分为 4 项结构支持和 9 项后端目标。此分母不含信任义务，也不限定其他 IR 的义务数。`rejected-ir` 的确定性失败重演另行验收。

<a id="s1-s3"></a>

## S1–S3 结构支持

[支持检查](../../internal/bundle/v02_core_support.go)按执行序号逐项核对规则、来源、材料与生产限额，再将独立重建结果与声明比较。

| 目标 | 核对内容 | 完整材料的负例 |
| --- | --- | --- |
| S1 结构 | 合法 IR 的结构观察与文档身份 | 换成另一份文档的结构观察 |
| S2 空效果 | [重建空效果推导](../../internal/axiomir/ax_core_derivation.go) | 推导根错绑 |
| S3 字段来源 | [重建值、控制和求值三根及闭包](../../internal/axiomir/ax_core_origin.go)，按输出字段区分 | 互换 `order_id` 与 `net_cents`，或删去求值边 |

生产者声称完成却超出其声明的限额，属于支持矛盾。Checker 自身耗尽预算时只能报告不足。生产 P1 计数包含根、对象键和值，和 Checker 解析账本分开核对。参见[局部计数测试](../../internal/bundle/v02_core_support_test.go)与[整包预算](../status/2026-11-22-exchange.md#budget)。

<a id="p4-a"></a>

## P4-A 从 SAT 模型还原输入

[模型复核](../../internal/bundle/v02_model.go)按 [IR 布局](../../internal/axiomir/ax_model_layout.go)核对自由符号和输入槽位，从[原始 SAT 响应](../../internal/bundle/v02_model_sat.go)重建规范 world 与 Text 类，比较所绑定的原件字节。相同类型的符号也不能交换来源。模型能还原目标输入，只说明本次解码与所给材料一致，完整 SMT 公式与 IR 目标的等价性仍需单独验收。

[模型测试](../../internal/bundle/v02_model_test.go)分别覆盖别名、缺自由符号、来源错绑及累计集合项。外部记录和独立重建 JSON 的解析都消耗预算。模型核对与目标重放分别记录抵达层级，一个成功不能补足另一个。

<a id="p4-b"></a>

## P4-B 在绑定世界上重放指定目标

[独立解释](../../internal/axiomir/ax_replay.go)先核完整输入的 WF 和各项 Pre。任一失败都阻止目标判断。再按目标、节点、契约或路径生成观察，由[重放检查](../../internal/bundle/v02_replay.go)核对 Evidence 的反例、前提、执行、信任和规范重放字节。

| 目标 | 如何区分别处的失败 |
| --- | --- |
| `contract-guarantee` | 只核指定契约。保证失败仍可能伴随正确的 filter / map 覆盖 |
| `row-coverage` | 按前驱、过滤谓词或保键投影核对双向覆盖。行数减少本身不足以归因 |
| `numeric-range` | 按运算位置、活动行、操作数和结果类型核对。不可达的表达式不能借用其他位置的故障 |
| `totality` | 按目标节点区分本地故障与依赖传播，不能把下游失败改挂到成功前驱 |
| `key-cardinality` | 检查候选行是否可用、完整主键及容量。上游或本地求值失败时不虚构键冲突 |

[局部测试](../../internal/axiomir/ax_replay_test.go)可注入重复键候选行。[完整包和容量变体](../status/2026-11-22-exchange.md#targets)另核目标错绑及输入阻断。WF 失败的逐字段输入见证尚未独立重建。上述五类目标在核对[尝试历史](support-review-v0.2.md#history)时重放，实际调度见[两版调用路径](../architecture/overview.md#paths)。这些结论不可外推到 v0.1 的[待复核归因](../status/current.md#待复核反例目标归因)。
