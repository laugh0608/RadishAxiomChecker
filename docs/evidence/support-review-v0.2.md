---
maintenance: living
---

# v0.2 尝试历史、消费策略与结论

[来源检查](../checker-exchange-v0.2-review.md)确定本次调用可以使用哪些材料，[语义复核](semantic-review-v0.2.md)确定每个目标有哪些独立支持。读回执时分别核对义务五态、Evidence 的程序结论和 Checker 对 Evidence 的接受结果。

<a id="history"></a>

## 同一义务的尝试历史

[批次检查](../../internal/bundle/v02_source.go)先核定数值序号、唯一 invocation、来源与执行清单。每次后端执行都要有作用域匹配的运行信任。SAT 与紧随的重放只产生一个终态，重试仍须[独立绑定捕获与观察](../checker-exchange-v0.2-review.md#ownership)。

[历史复核](../../internal/bundle/v02_history.go)按义务隔离尝试。先前完成支持不被后续中止覆盖，多个相容结果取最后一个。同目标 attestation 与独立有效违反见证冲突时按 `proof-support-mismatch` 拒绝。全未决时由最后终态确定原因，引用该原因下全部终态执行。历史不完整时保留不足。见[终态选择与错引测试](../../internal/bundle/v02_history_test.go)。

<a id="policy"></a>

## 生产声明和消费策略

| 声明或请求 | 独立核对 |
| --- | --- |
| 后端 `unsat` 支持 | 核对目标、请求、查询、响应、执行、assumptions 及工具和生成作用域。允许 attestation 时该支持保留 `trusted`，不增加独立证明数 |
| 批次要求证书而只得到 `unsat` | 按未决原因 `incomplete-certificate` 处理。确认缺证书时仍为 `incomplete` |
| 同一份 Evidence 改用消费侧 `certificate-required` | 仅有 attestation 时保留 `attestation-not-allowed` 与不足，不改写生产声明 |
| 消费侧禁用所需信任 | [信任策略](../../internal/bundle/v02_evidence.go)单列 `trust-not-allowed`，确定的非法类别或作用域错绑另行拒绝 |

这些检查不核准真实执行环境，不验证完整 SMT 编码或通用证书。相同 Evidence、不同请求的对照见[策略验收](../status/2026-11-22-exchange.md#results)。

<a id="interruptions"></a>

## 中止原因的独立核对

- 求解中止只在合成 `deadline` 的启动、首因、时间和请求预算均相符时核对超时。流的声明、计数和顺序自洽不能证明真实读取量或超限首因。见[输出中止](../checker-exchange-v0.2-review.md#stderr)。
- [结构化中止](../../internal/bundle/v02_interruption.go)限定为模型重复键、模型 world 字节超限与重放 world 字节超限。前两者从 SAT 原件重建，重放阶段先核对模型再比较所绑定 world 的长度。等于限额不能报告超限。
- Checker 预算不足保留 `source-unavailable`。没有独立依据的生产中止原因仍引用原件并报告 `interruption-cause-unverified`。`component-error` 和其他未覆盖计数维度不能由材料齐全推定成立。

<a id="conclusion"></a>

## 程序结论与接受结果

[程序结论](../../internal/bundle/v02_conclusion.go)核对 `proved`、`checked`、`unknown`、`failed`、`trusted` 各自允许的支撑与引用。对已重建的合法 IR，存在核心失败时重算 `violated` 并引用全部决定性失败。否则有未知则为 `inconclusive` 并引用对应未知。其余为 `satisfied`。结论或决定性引用不符时按 `conclusion-mismatch` 拒绝。结论重算通过仍需逐项核对支持。

[独立结果](../../internal/checkresult/v02.go)保留并存的缺件、检查与剩余信任。已有拒绝优先形成 `rejected`，其次为 `incomplete`。无阻断项且检查种类齐备时，有剩余信任为 `accepted-with-trust`，无剩余信任为 `accepted`。[聚合测试](../../internal/checkresult/v02_aggregate_test.go)覆盖无信任分支，锁定后端原包仍带运行信任。

`accepted-with-trust` 可以对应 `inconclusive`。例如[同一请求重试](../status/2026-12-25-exchange.md#matrix)的两次超时均得到核对，程序的未知仍保留。未产生完整回执时按[调用失败](../exchange/resource-boundaries.md#receipt)处理。
