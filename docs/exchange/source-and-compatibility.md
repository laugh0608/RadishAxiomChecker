---
maintenance: living
---

# 交换来源与版本兼容性

复核历史结果时，先确定入口、上游提交和原件摘要。v0.1 的协议样本与四题整包分别锁定，v0.2 候选另有包外绑定。[当前状态](../status/current.md)记录可用范围，[交接计划](real-evidence-handoff.md)规定真实来源的验收条件。

下文以 Checker `0a3ca5c7da6f0c926b2bf083bba50f9c78cea0f4` 的输入和实现为核对基线。所有表中的 SHA-256 都针对文件原始字节。Git 提交定位来源，协议文档域摘要另按版本复算。跨仓链接只供查阅，运行和本仓回归均不读取主仓工作区或联网取件。

<a id="v01"></a>

## v0.1 的两组锁定输入

### 请求与清单

[本仓来源锁](../../internal/protocol/testdata/upstream/SOURCE.lock.jcs)明列主仓 [`3f877ac0b0f853908e4d63c0c99764d85e36ebf7`](https://github.com/laugh0608/RadishAxiom/tree/3f877ac0b0f853908e4d63c0c99764d85e36ebf7/contracts/independent-check-v0.1) 和 14 项文件摘要。

| 核对对象 | 原始 SHA-256 |
| --- | --- |
| 本仓 `SOURCE.lock.jcs` | `643832acb6d3ae79ccdbd15675a639a2428c42a765675632429228a3cd834f00` |
| 上游 `independent-check-v0.1/contract.json` | `8cd14c2078b6f930150ecfdccaa8dad99c7b926cdf173190d8229d79ac53accf` |

本仓 `valid/` 的 request、manifest 和一个 blob 对应上游 `fixtures/strict-evidence-rejection/`。这里的有效范围仅到请求和清单，不能据此接受 Evidence。`negative/` 对应上游同名子目录内的 11 个请求或清单负例。逐项摘要及拒绝码见[协议测试](../../internal/protocol/protocol_test.go)。

### 28 个整包场景

[本仓 bundle 契约](../../internal/bundle/testdata/upstream/contract.json)没有记录来源提交字段。逐路径比较确认主仓 [`e8e8ccf7dce321fb0f11f827ea2c2c0f611bf899`](https://github.com/laugh0608/RadishAxiom/tree/e8e8ccf7dce321fb0f11f827ea2c2c0f611bf899/contracts/keyed-finite-table-checker-bundles-v0.1) 与本仓导入的 556 个文件逐字相同。该提交是可复核的匹配快照，不能从匹配推断唯一导入时点。

| 核对对象 | 原始 SHA-256 |
| --- | --- |
| 本仓与上游的 bundle `contract.json` | `a349152cb2f838cf5acfaa66ef1676554f6d5f453d07314b3cc1b8c5579c7974` |
| 契约所指的上游 `bundle-set.jcs` | `4dd20ef744a7b0b2a50f15dcfa10bff1760d768ef692c29127917363cda94049` |

[整包回归](../../internal/bundle/verify_test.go)固定契约摘要，逐项复算 `files` 中 `s/` 下的 555 个文件，反查场景目录中是否混入未登记文件。契约另列的 `bundle-set.jcs` 和 schema 未随场景导入。本仓的 556 项包括契约自身。

<a id="delta"></a>

## 与主仓指定快照的差异

对照主仓 [`0ca19c0df7cb7efdb96f0881e5b8366bd3bc2d80`](https://github.com/laugh0608/RadishAxiom/tree/0ca19c0df7cb7efdb96f0881e5b8366bd3bc2d80/contracts) 时，按新路径 `independent-check/v0.1/` 和 `keyed-finite-table-checker-bundles/v0.1/` 定位文件。协议契约及 14 个协议样本仍逐字相同。整包契约的原始 SHA-256 已变为 `2f6353e01af05af8ed905b939ae006678d57f4a88bf0574508e11eadb15a4b4b`。

两边各有 555 个场景文件。其中 443 个路径与字节都相同，含各场景原有 IR 和 Evidence。余下 112 项按场景和角色对应，计数不含契约自身。

| 对象 | 项数 | 变化及影响 |
| --- | ---: | --- |
| `radishaxiom-execution-profile-set` | 28 | 同一制品在 28 个场景中更换内容寻址路径。仅 `source_bindings` 中 implementation-readiness、pipeline-artifacts 和 toolchain-adapters 的摘要发生变化 |
| `manifest.jcs` | 28 | 制品引用随之更新 |
| `request.jcs` | 28 | 仅 `bundle_manifest` 变化，请求原始摘要与文档域摘要需重算 |
| `expected-result.jcs` | 27 | 请求绑定及关联检查身份变化，预期 `result.kind` 保持一致 |
| `expected-process-failure.jcs` | 1 | 外层失败记录改绑新请求，仍单独计数 |

这次比对只确认文件差异。可沿用相同原件的来源核对和旧输入下的历史回归记录。预期种类相同不能替代新请求下的实际检查。引用新包的结果前，须按新身份独立运行并核对回执、信任、缺件和外层失败，保留原锁与旧结果。

<a id="v02"></a>

## v0.2 候选交换

[初始交换记录](../checker-exchange-v0.2-review.md)对应主仓 [`8d924f0ec6c076f770ba9f8a36ae3263f27e51b7`](https://github.com/laugh0608/RadishAxiom/tree/8d924f0ec6c076f770ba9f8a36ae3263f27e51b7/docs/evidence/evidence-v0.2-machine-contract/independent-check-v0.2)。下列两个文件在上述 `0ca19c0` 快照中摘要相同。该比较仅覆盖两份契约。

| 上游文件与本仓检查入口 | 原始 SHA-256 |
| --- | --- |
| [交换契约](../../internal/checkresult/v02.go) `contract.json` | `b060d887493f3d7999ad0aeb0464e669b0bd57ef445106bafe5d2b0dc1bd9317` |
| [后端登记](../../internal/bundle/v02_source.go) `backend.json` | `82b1554a842fec6bef7e19be6f5a5618e6cf7271d0bfa8ec6fc70d87c3300a1e` |

调用方在包外固定本次请求和交换契约的原始摘要。`backend-batch` 还要提供本批次摘要。Checker [核对请求与批次](../../internal/bundle/v02.go)，再沿请求中的 `backend_contract` 核对后端登记。`no-backend` 省略批次摘要，不能推导无后端接受能力。两条路径的[来源范围](../../internal/protocol/request.go)均限 `simulation`。[读取预算与回执资格](resource-boundaries.md)同样限于候选交换，真实交接不能复用模拟标签。

<a id="migration"></a>

## 变更准入与回归

1. **固定来源。** 逐版本登记上游完整提交、相对路径、原始长度和摘要，列出新增、变更、缺失的原件及受影响的引用。先区分路径调整、制品身份变化与语义变化。涉及规范、身份、格式、信任或支持范围时，先审阅影响并确认。
2. **保留历史。** 按 [ADR 0009](https://github.com/laugh0608/RadishAxiom/blob/0ca19c0df7cb7efdb96f0881e5b8366bd3bc2d80/docs/adr/0009-axiom-evidence-v0-drift-and-migration.md) 保留 v0.1 规范原字节和域分隔符。v0.1 仅在[锁定 profile](../axiom-evidence-obligation-completeness-v0.1.md#ir-独立生成位置)中对 group 分列 `row-coverage` 和 `group-conservation`。`replay-counterexample` 必须有 `counterexample-replayer` 角色。
3. **独立迁移。** 从 v0.1 迁移至 v0.2 时须严格解析来源，重新生成目标版本义务定义和 ID、执行与工具绑定、Evidence 摘要及独立结果。不得沿用旧版 `proved`、`checked` 或 `trusted`。公共迁移须具备规范、迁移器、正负例和完整演练记录，候选入口通过不能代替这一步。
4. **分组回归。** 原协议样本和原整包照旧重放。新材料单列 group 覆盖与遗漏、工具角色错配、跨版本误投、摘要有效的错误绑定、缺件和超限。分别核对[局部结果](../../internal/checkresult/evaluate_test.go)、[完整调用与进程失败](../../internal/checkresult/invocation_test.go)和[候选入口](../../internal/checkercli/exchange_v02_test.go)，注明实际到达层级、未覆盖项及剩余信任。

文档和 fixture 均计入[源码身份](../checker-source-v0.1.md)。按[本地验证](../../CONTRIBUTING.md#本地验证)复核候选快照与 sidecar。源码身份更新不会重绑已发布制品或授予运行、登记和激活权限。
