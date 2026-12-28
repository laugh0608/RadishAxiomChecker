---
maintenance: living
---

# Independent Check v0.2 交换验收

`check-v0.2` 只接收 `simulation`。调用方在包外固定身份，Checker 核对可见的来源、同次调用的流与启动材料，再按原件完整性和预算决定能否复核语义。v0.1 产品入口仍为 [`check`](checker-cli-v0.1.md)。真实材料的准入条件见[交接计划](development-plan.md#handoff)，当前顺位见[状态页](status/current.md#近期顺位)。

| 要核对的内容 | 阅读入口 |
| --- | --- |
| 整批准入、实读字节与回执资格 | [资源边界](exchange/resource-boundaries.md) |
| IR、义务、结构支持与反例 | [语义复核](evidence/semantic-review-v0.2.md) |
| 尝试历史、策略、程序结论与接受结果 | [支持与结果](evidence/support-review-v0.2.md) |
| 固定版本的合成验收 | [11 月语义与结果](status/2026-11-22-exchange.md) · [12 月来源与预算](status/2026-12-25-exchange.md) |

## 入口与固定身份

主仓 RadishAxiom [`8d924f0` 的候选目录](https://github.com/laugh0608/RadishAxiom/tree/8d924f0ec6c076f770ba9f8a36ae3263f27e51b7/docs/evidence/evidence-v0.2-machine-contract/independent-check-v0.2)提供固定字节。两项摘要用途不同，运行时不从主仓下载。

| 原件 | 原字节 SHA-256 | 核对位置 |
| --- | --- | --- |
| `contract.json` | `sha256:b060d887493f3d7999ad0aeb0464e669b0bd57ef445106bafe5d2b0dc1bd9317` | [`InvokeV02`](../internal/checkresult/v02.go) 对照包外 `--contract-pin` |
| `backend.json` | `sha256:82b1554a842fec6bef7e19be6f5a5618e6cf7271d0bfa8ec6fc70d87c3300a1e` | [`verifyBatch`](../internal/bundle/v02_source.go) 对照后端登记与本批声明 |

调用方提供绝对规范路径，目录内为 `request.jcs`、`manifest.jcs` 和 `blobs/sha256/`。[参数解析](../internal/checkercli/run.go)要求固定顺序和空 stdin。各 pin 用 `sha256:` 加原字节摘要，来自调用方独立确认的材料。

```sh
radishaxiom-independent-checker-go check-v0.2 \
  --bundle-root="<canonical-realpath>" \
  --request-pin="<request-raw-sha256>" \
  --contract-pin="<review-contract-raw-sha256>" \
  --batch-pin="<batch-raw-sha256>"
```

[请求来源](../internal/protocol/request.go)为 `backend-batch` 时必须提供本批 `--batch-pin`。`no-backend` 省略该项，不能据此获得完整语义接受。能形成回执时，stdout 输出规范 v0.2 JCS，拒绝和不足也可退出 0。无法建立必需身份时非零退出，调用方不得按成功回执消费。

<a id="launch"></a>

## 启动材料与缺件

[来源核对](../internal/bundle/v02_source.go)沿包外固定的批次、execution 和本次 capture 核对已有声明。各角色描述符须有正确的格式与版本。归档与接受记录还须取得本次 P4 请求才可对照。

| 可见声明 | 逐次核对 |
| --- | --- |
| `launch.cli` | 按 execution 的 tool ID 取 Evidence 工具的 artifact。CLI 与监督器同为 `tool-executable`，不能互换。缺请求或缺可执行文件正文时仍可比较两个引用 |
| `launch.archive` | 与请求 `tool.payload_digest` 对照。缺请求时不从其他调用推断 |
| `launch.acceptance` | 与请求 `tool.acceptance_record_digest` 对照。缺 capture 时三项都不从散落原件推断 |

已知矛盾按 `identity / rejected / source-binding-mismatch` 报告，同时保留缺件清单。仅缺件则保留不足。完整包另有[语义层复核](../internal/bundle/v02_replay.go)。这些核对无法认证真实归档成员、装载或用途。[启动测试](../internal/bundle/v02_launch_test.go)覆盖完成和 stderr 超限两种情形。

<a id="stdin"></a>

## 查询发送中止

本节的 stdin 是向求解器发送的字节。Checker 命令自身仍要求空 stdin。

- 请求、执行输入与查询描述符须绑定同一查询和字节数。已启动时 stdin 恰含 `kind`、`artifact`。完整且确认 EOF 用 `complete`。全量写完但未确认 EOF 用 `prefix`。两者都引用本次查询，只有前者可进入正常响应检查。
- 短 `prefix` 仅用于中止，引用 `raw-stream / 0.1`。长度可以为零，必须短于查询，已交付的原件按字节从查询起点比较。相同摘要沿用唯一描述符和计费。缺文件保留 `artifact-missing`，不从查询合成。已知的类型、长度、内容或标记矛盾触发拒绝，仍列缺件。
- 未启动仅允许 `{kind: absent}`，三流均缺席、无退出值，首因须为 `tool-unavailable`。已启动不能用缺席表示写了零字节。
- [来源检查](../internal/bundle/v02_stdin.go)先核对流和有序失败事实。前缀本身不能确定超时。[历史核验](../internal/bundle/v02_history.go)只为已启动且首因、时间及请求预算均支持的 `deadline` 提供求解中止支持。其他中止原因继续受原验收范围限制。见[回归用例](../internal/bundle/v02_stdin_test.go)。

<a id="stderr"></a>

## 输出中止与可见矛盾

先检查仍可绑定到本次尝试的材料，再汇总缺件。缺件本身不能证明矛盾。

| 可取得的材料 | [来源检查](../internal/bundle/v02_source.go)可判定的事实 |
| --- | --- |
| capture 和流描述符 | stdout、stderr 分别以 4 MiB、64 KiB 为上限。若终态指明该流超限，必须是恰好达到上限的 `prefix`。即便没有 observation 或原件也拒绝短一、过长、完整流或缺席。完成响应须有两条完整流 |
| 另有 observation | 同一 invocation、请求和流引用。超限声明须对应超额计数与足额前缀，包括非首个事件。核对观察耗时、同刻顺序和首因。未超限的普通前缀允许留存量小于观察量 |
| 缺 capture | 不能从散落的文件重建尝试。缺 observation 时不填读取量。已有矛盾保留拒绝及缺件列表，只有缺件则报告不足 |

`absent` 只有 kind，另外两种流须指向 `raw-stream / 0.1`。流引用不接受诊断的 ref 字段。错绑按来源拒绝，计数、额度或事件矛盾按 `invalid-state-support` 拒绝。见[独立合成用例](../internal/bundle/v02_output_test.go)。

只凭 65,536 字节的同一 stderr 原件无法分辨读到了 65,537 还是 65,538 字节。两种计数都能满足通用模拟约束。[中止复核](../internal/bundle/v02_history.go)对这类输出归因仍报告 `incomplete / source-unavailable`。独立核实求解中止仍限既有 deadline 条件。真实来源与容量另审。

<a id="stdout"></a>

## stdout 交付与完成响应

单件交换上限 1 MiB 与求解输出上限 4 MiB 分开核对。[独立用例](../internal/bundle/v02_output_test.go)覆盖 1 MiB 普通 deadline 前缀、首发或后发超限声明，以及完成响应的双流绑定。

- 中止时，capture 已声明 `stdout-limit` 但只登记 1 MiB 时，即便缺原件或 observation，仍按 `invalid-state-support` 拒绝。若只有 observation 能显示第二个事件或少报的计数，缺它就保留不足。缺 capture 时不能从孤立的 observation 推断首因。
- 完成时，[来源检查](../internal/bundle/v02_source.go)沿执行的唯一 response 输出核对请求、两条完整流及各自的 `raw-stream / 0.1` 描述符。长度须与已登记字节数的规范十进制字符串一致。登记 6 字节却声明 `5` 或 `06`，即使缺流、observation 或 capture 也按 `source-binding-mismatch` 拒绝，并列出缺件。
- 只有拿到 capture 才比较响应与本次捕获的两个流摘要。缺 response 时保留缺件，禁止用其他尝试的同内容流补造响应。通过这些局部检查不提供求解状态支持。完整路径仍须核对实际字节与历史。

整件 4 MiB 前缀仍超候选交换预算。不能由传输拒收推断求解超限，也不能把前缀当成完整响应或已验证的中止原因。

<a id="ownership"></a>

## 重试时的 stdout 归属

[批次复核](../internal/bundle/v02_source.go)对每个 solve 先核对有序执行、唯一 invocation、请求及 provenance。沿本次 capture 的 stdout 引用查流描述符，再比对同次 observation。

| 本批可见的事实 | 判定 |
| --- | --- |
| 两次调用的请求相同，stdout 摘要相同 | 允许复用原字节，仍逐次核对流、观察量和中止事实。若同一流又用作 stderr，须同时满足 64 KiB 上限。超出按 `invalid-state-support` 拒绝 |
| 两个不同 invocation 指向同一 capture，或两个已绑定的 capture 指向同一 observation | 两类记录各自在正文中绑定唯一 invocation。即使缺共享文件也能确定冲突，按 `source-binding-mismatch` 拒绝，仍列缺件 |
| 重试缺 capture | 保留缺件，不能凭前次流摘要或游离 observation 认定重试输出。若中止执行直接声明 response，单凭执行记录即拒绝 |
| 重试把 stdout 同时用作启动策略 | `raw-stream` 不满足 `execution-policy` 的格式要求，即使没有流正文仍拒绝 |

[归属测试](../internal/bundle/v02_output_test.go)通过内存引用覆盖完整前缀，实际交换仍执行原件和整批限额。可见材料没有冲突也不能补足缺件或核实首因。

<a id="preflight"></a>

## 整批字节预检与读取顺序

[整批预检](exchange/resource-boundaries.md#preflight)区分声明额、目录枚举、原件实读与摘要计费。

<a id="receipt"></a>

## 集合项与回执资格

[回执资格](exchange/resource-boundaries.md#receipt)区分缺失、不可测、拒绝、预算不足和调用失败。

## 本机合成语义验收

[11 月实现与原件](status/2026-11-22-exchange.md#inputs)列出各批版本及固定指纹。[12 月复验](status/2026-12-25-exchange.md#matrix)单列调用和局部子例。

## 预算与复现

[模型与结构预算](status/2026-11-22-exchange.md#budget)和[来源与读取预算](status/2026-12-25-exchange.md#budget)分别记录所测版本、请求副本和边界。

## P4-B 精确目标重放（2026-11-22）

[逐目标对照](status/2026-11-22-exchange.md#targets)保留完整包、重封装包和候选行注入的证据差别。

## Attestation、历史、结论与结构化中止（2026-11-22）

[交接结果](status/2026-11-22-exchange.md#results)保留十包分布、消费策略、结构化中止与未覆盖范围。
