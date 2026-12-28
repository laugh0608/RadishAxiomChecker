---
maintenance: living
---

# v0.2 交换限额、读取与回执资格

仅适用于 [`check-v0.2` 模拟入口](../checker-exchange-v0.2-review.md)。先分清单件与整批声明、进程实际读取、累计逻辑预算、生产执行限额。后两项各自约束 Checker 和生产者，均不能替代宿主观测。

<a id="preflight"></a>

## 整批字节预检与读取顺序

[读取器](../../internal/bundle/v02.go)对 `request.jcs` 先限 64 KiB，`manifest.jcs` 先限 1 MiB。原件上限取 `artifact-bytes` 与 1 MiB 中较小者，整批原件声明上限取 `bundle-bytes` 与 8 MiB 中较小者。后端允许的 4 MiB stdout 前缀无法作为一件原件通过此入口。

1. [根目录检查](../../internal/bundle/verify.go)先核类型与布局。根目录至多取 4 项，`blobs` 至多取 2 项，均含用于识别多余文件的一项。这两层与 v0.1 共用，旧版原件读取流程不变。
2. 读取请求与清单，核对包外固定身份、版本、摘要顺序、唯一性与角色。先按请求和接收端较严者检查每项长度与无溢出的总和。末项超限返回 `resource-limit`，不枚举 `sha256`，不读原件，不在账本留下部分声明费。请求和清单的解析工作已发生。
3. 清单有 N 项时，从 `sha256` 最多取 N+1 项。成功枚举后先按清单登记声明字节，包括缺件。拒绝未列出或重复的名字与可见类型冲突后，按清单顺序读取在场原件。一个摘要有多个用途也只读取一次，后续用途各自复核。目录项上限按 Go 接口返回的项数计算，不保证内核预读量或读取期间的快照隔离。

## 读取和计费

| 情况 | 读取与计费 |
| --- | --- |
| 缺件或空件 | 缺件占声明量，均不计摘要块 |
| 普通短件或长件 | 短件已读到实长，长件可在文件大小检查时停止。长度不符均跳过摘要 |
| 等长错件 | 按每件实长向上取整至 64 KiB 块计费，再报摘要错误 |
| Evidence 实长超过声明 | 在单件上限内仍取实际身份，按实长计块并报告长度错误。返回字节可能超过声明总额 |

构造[回执](../../internal/checkresult/v02.go)时还会从内存重算 Evidence 摘要。摘要块不能代表所有散列或实际 I/O。集合项和语义步数沿用身份建立期间先累计、激活账本时执行请求限额的规则。

固定只读目录中，设 S 为整批声明、e 为 Evidence 声明、A 为有效单件上限。原件接口成功返回量最多为 S−e+A，可达 9 MiB。该数值不含请求、清单、回执、系统预读或读中变更。[读取测试](../../internal/bundle/v02_preflight_test.go)分别记录枚举、读取和[账本](../../internal/resourcebudget/ledger.go)。复用同一账本重复读取与正常单次调用的区别见[固定样本](../status/2026-12-25-exchange.md#budget)。

<a id="receipt"></a>

## 集合项与回执资格

请求与清单各受[单文档解析硬限](../../internal/bundle/verify.go)保护。一个对象成员或数组元素计一项。`collection-items` 另对挂有账本的操作累计收费。激活前超限仍保留累计值，激活时才报告。Evidence 身份及部分来源材料单独解析，累计值不覆盖全部解析工作。

| 已取得的事实 | [处理结果](../../internal/checkresult/v02.go) |
| --- | --- |
| 清单列出 Evidence，目录缺该文件 | 用 `expected_content_digest` 记录预期原字节摘要并列缺件。有确定矛盾时拒绝优先 |
| Evidence 在场且可测 | `content_digest` 记录实测原字节摘要。即使长度与声明不同也保留实测身份和诊断 |
| Evidence 超出可测单件上限 | 立即停止，不读后件。退出 1，诊断 `length-mismatch`，stdout 为空。普通错长原件则记录诊断并继续 |
| Evidence 可测且确有格式错误，同时累计预算耗尽 | 保留实测摘要、不可用的文档身份与确定拒绝，同时列 `state-support / incomplete / source-unavailable` |
| `EvidenceIdentity` 因单文档硬限停止 | 缺必需文档身份，退出 1，诊断 `resource-limit`，stdout 为空 |
| 已建立身份，`VerifySource` 因单文档硬限停止 | 可编码回执时退出 0，保留已取得的检查与 `state-support / incomplete / source-unavailable`。与累计不足并存时同一项只记一次，确定拒绝优先 |

[命令行回归](../../internal/checkercli/exchange_v02_test.go)核对缺失身份、语法拒绝及无回执失败。回执还需满足编码和严格重读限制。调用方独立核对整包，Checker 已有回执不保证主仓整包准入。参见 [12 月解析兼容变化](../status/2026-12-25-exchange.md#budget)与[程序结论和接受结果](../evidence/support-review-v0.2.md#conclusion)。
