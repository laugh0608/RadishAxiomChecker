---
maintenance: living
---

# 能力专题与检查切片地图

本页是能力归属与来源导航。整体目标、里程碑与验收要求见[开发计划](development-plan.md)，实际能力、开放问题和近期顺位只维护在[当前状态](status/current.md)。原切片中的冻结范围、历史结果与字节绑定身份保持原样，不因归组获得新能力。

## 层级与状态来源

- 整体规划：开发计划描述独立复核目标与验收出口，current 选择当前工作。
- 大专题：本页五条能力主线，跨越多次实现与版本；名称不是新协议或包边界。
- 子专题：复用既有版本化切片与开发计划的稳定章节；一次任务可分设计、实现和验收切片，不另建第四层专题。
- 执行与证据：current 是跨切片任务状态的唯一维护入口；开发计划保存验收标准，原切片及其引用保存已发生的结果。没有独立任务 ID 的条目沿用章节定位，不伪造编号或完成记录。

每个下表入口只有一个主要归属；协同只引用来源。方案已确认、实现已完成、精确版本已验证与 payload 已发布分别记录。旧锁定切片通过不代表一般语义、独立证明或未来版本通过。

## 大专题

[离线架构图](architecture/architecture-map.html)按实际调用和制品流向定位实现。下表按负责验收的能力划分，同一个包可参与不同专题。

| 大专题 | 价值、范围与依据 | 依赖 / 协同 | 验收边界 |
| --- | --- | --- | --- |
| 输入与身份校验 | 严格字节、闭合制品与 IR 结构入口；[两版路径](architecture/overview.md#paths)、[IR profile](axiom-ir-structure-v0.1.md) | 为语义、结果和调用提供有效输入；源码身份由构建分发维护 | 指定 profile 的结构、类型与身份正负例通过；不据此接受业务真值 |
| 语义与证据复核 | 独立重建义务、有限解释、反例 / 输出复核与证明支撑；[目标归因](development-plan.md#一反例目标归因) | 使用严格入口；向结果主线提供实际检查事实 | 各已支持目标有规范依据和摘要有效的区分测试；泛化与正向证明按各自验收关闭 |
| 结论与能力声明 | 重算程序结论、聚合接受结果、解释覆盖与缺口；[结果解释](development-plan.md#四结果解释与外层保证) | 消费语义检查；协同调用边界表达无结果失败 | 程序结论、四态结果、缺口和剩余信任不混淆；有限接受不升级为程序证明 |
| 调用与资源边界 | 正式与候选调用、累计逻辑预算、deadline 与外层失败 | 消费输入身份与结果；外层 OS 隔离仍由主仓负责 | 指定负载的拒绝、incomplete、not-produced 与资源观察可复验；内部预算不充当外层硬隔离 |
| 构建与分发 | 源码身份、受控构建、候选归档与分发验收 | 为 CLI 提供 binary 身份；独立于运行时语义支持 | 精确 source / artifact / acceptance / 分发材料关联；当前文档重算不重绑旧 payload |

## 子专题主要归属

下表列设计与既有证据入口，不复制其中的支持数量或执行状态。同一专题跨版本时，先确认入口、profile 和所用证据的身份。阅读旧切片时一并核对[v0.1 实现勘误](architecture/v0.1-notes.md)和[历史登记](status/2026-08-30-payload.md)。

| 主要归属 | 子专题 / 原来源 | 协同与交付边界 |
| --- | --- | --- |
| 输入与身份校验 | [严格 JSON 与 JCS](../internal/strictjson/parser_test.go)、[请求与清单](../internal/protocol/protocol_test.go)、[制品闭包](../internal/bundle/verify_test.go) | 解析、身份、缺件分开核对 |
| 输入与身份校验 | [IR 严格结构与类型](axiom-ir-structure-v0.1.md)、[Evidence 结构与身份](axiom-evidence-structure-v0.1.md) | 结构与身份通过后才进入语义复核 |
| 语义与证据复核 | [义务完整性](axiom-evidence-obligation-completeness-v0.1.md)、[state / support](axiom-evidence-state-support-v0.1.md) | 按 IR 和显式边界重建，生产者声明不自证 |
| 语义与证据复核 | [反例 world / WF](axiom-evidence-counterexample-worlds-v0.1.md)、[具体输入 / Pre](axiom-evidence-concrete-inputs-v0.1.md)、[目标重放](axiom-evidence-counterexample-targets-v0.1.md)、[具体输出](axiom-evidence-concrete-outputs-v0.1.md) | 共享 Checker 自有有限解释；完整调用与局部测试分开 |
| 语义与证据复核 | [proof support](axiom-evidence-proof-support-v0.1.md) | 材料绑定、attestation 与独立证明分别验收，不改锁定能力 |
| 结论与能力声明 | [程序结论重算](axiom-evidence-conclusion-v0.1.md)、[结果聚合](independent-result-aggregation-v0.1.md)、[canonical companion](canonical-companion-v0.1.md) | companion 拥有结果编码；调用主线协同处理外层 failure |
| 调用与资源边界 | [invocation 资源预算](invocation-resource-budget-v0.1.md)、[v0.1 产品 CLI](checker-cli-v0.1.md) | 内部计量、退出码和实际进程身份；不包含主仓 launcher 实现 |
| 构建与分发 | [源码身份](checker-source-v0.1.md)、[artifact 构建](checker-artifact-build-v0.1.md)、[候选留存](checker-payload-retention-v0.1.md)、[分发包](checker-payload-distribution-v0.1.md) | 文档也属于源码闭包；每个新 artifact 重新验收，历史身份不改写 |
| 输入与身份校验 | [来源与版本兼容](exchange/source-and-compatibility.md)、[v0.2 交换与来源](checker-exchange-v0.2-review.md)、[启动材料](checker-exchange-v0.2-review.md#launch) | 调用方固定请求、契约与适用的批次，逐次绑定原件 |
| 语义与证据复核 | [v0.2 义务、模型及重放](evidence/semantic-review-v0.2.md)、[历史](evidence/support-review-v0.2.md#history)与[中止](evidence/support-review-v0.2.md#interruptions) | 核对目标、尝试和可独立确认的失败原因 |
| 结论与能力声明 | [消费策略](evidence/support-review-v0.2.md#policy)与[程序结论和回执](evidence/support-review-v0.2.md#conclusion)、[版本能力矩阵](status/current.md#v02-合成-ax-b01-候选) | 区分结构支持、重放、后端声明与证明 |
| 调用与资源边界 | [候选 CLI](../internal/checkercli/run.go)、[查询](checker-exchange-v0.2-review.md#stdin)、[输出及重试](checker-exchange-v0.2-review.md#ownership)、[预检与回执资格](exchange/resource-boundaries.md) | 声明、读取、内部预算与外层观测分开计量 |

## 活跃工作、任务与验收链

顺序引用 [current 近期顺位](status/current.md#近期顺位)，本表不生成第二份待办状态。原开发计划五节保留原编号；第五节是跨专题验证要求，不是排在第四项之后才开始的功能。

| 子专题 | 牵头 / 协同 | 任务与验收标准 | 唯一状态与证据入口 |
| --- | --- | --- | --- |
| AX-B01 真实交接 | 输入与身份校验牵头，语义、结果、资源协同，构建提供 Checker 身份 | [里程碑三](development-plan.md#handoff)按[交接计划](exchange/real-evidence-handoff.md)核对真实来源和预算准入、同摘要逐义务复核、两种消费策略对照 | [阻塞与恢复条件](status/current.md#近期顺位)及[合成基线](status/current.md#v02-合成-ax-b01-候选) |
| v0.1 反例目标归因（若用于实判） | 语义与证据复核；输入与身份校验 | [计划第一节](development-plan.md#一反例目标归因)：声明目标成立而别处失败、目标确实违反、完整身份 bundle 与抵达层级 | [待复核问题](status/current.md#待复核反例目标归因)；[旧重放证据与停止线](axiom-evidence-counterexample-targets-v0.1.md#资源验证与停止线)不能关闭新疑点 |
| 同域泛化 | 语义与证据复核；输入与身份校验、结论与能力声明 | [计划第二节](development-plan.md#二同域泛化与能力声明)：独立新题、接口改名、节点组合与完整 invocation | [v0.1 能力矩阵](status/current.md#v01-能力矩阵)及近期顺位，不改四题 fixture |
| 首条正向证明链 | 语义与证据复核；结论与能力声明 | [计划第三节](development-plan.md#三首条完整正向证明链)：义务、命题、规则 / certificate、side condition 与错误命题负例 | [当前能力](status/current.md#v01-能力矩阵)；[旧 proof 结果](axiom-evidence-proof-support-v0.1.md#已锁定能力)不代表正向证明完成 |
| 结果解释 | 结论与能力声明；调用与资源边界 | [计划第四节](development-plan.md#四结果解释与外层保证)：程序结论、四态接受、逐义务覆盖、缺口与外层依据 | [近期顺位](status/current.md#近期顺位)；[结果聚合边界](independent-result-aggregation-v0.1.md)与原 companion 切片 |
| 测试、资源与可信基 | 调用与资源边界；其余四条主线 | [计划第五节](development-plan.md#五测试资源与可信基)：有效摘要的语义欺骗、真实负载与运行依赖视图 | [停止线](status/current.md#停止线与验证)；验证命令见[本地验证](../CONTRIBUTING.md#本地验证)，每批记录实际工具链和未运行面 |

## 跨仓与维护边界

Checker 的任务、验证和状态独立维护；上游公共规范按精确提交与摘要导入，主仓的运行登记不成为本仓可变任务源。扩展语义、格式、支持集合、资源或隔离必须沿原决策流程；本地图只提供阅读关系。

原切片的结果属于当时 profile 与身份。新工作完成后在本仓记录其版本、范围、结果和限制，由 current 引用；不得为同步措辞改写冻结切片。维护规则见[规划与进度](repository-governance.md#规划与进度来源)。
