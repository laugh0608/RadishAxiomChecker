---
maintenance: living
---

# Independent Check v0.2 交换验收

本切片基于主仓 RadishAxiom `8d924f0ec6c076f770ba9f8a36ae3263f27e51b7` 与本仓 `15001af778204b1a4fdc379eceeb0e26d02f7bd7`。候选契约原字节摘要为 `sha256:b060d887493f3d7999ad0aeb0464e669b0bd57ef445106bafe5d2b0dc1bd9317`，后端登记原字节摘要为 `sha256:82b1554a842fec6bef7e19be6f5a5618e6cf7271d0bfa8ec6fc70d87c3300a1e`。

按主仓候选公开材料、规范和固定指纹进行本仓独立实现。本仓输入由调用方指定绝对规范路径并提供包外的 request、契约和适用时的 batch pin。包由 `request.jcs`、`manifest.jcs` 和 `blobs/sha256/` 组成。旧协议沿用 `check`，候选使用以下显式入口。

```sh
radishaxiom-independent-checker-go check-v0.2 \
  --bundle-root="<canonical-realpath>" \
  --request-pin="<request-raw-sha256>" \
  --contract-pin="<review-contract-raw-sha256>" \
  --batch-pin="<batch-raw-sha256>"
```

`no-backend` 省略最后一个参数。入口要求空 stdin。可形成回执时 stdout 为规范 v0.2 JCS，语义拒绝与不足均用结果字段表达。缺失 Evidence blob 时回执记录声明的 `expected_content_digest`，实测字节存在时记录 `content_digest`。两个字段都使用原字节摘要域。无法建立真实输入绑定时以非零退出报告调用失败。候选交换载荷上限取请求值与 8 MiB 的较小值，单原件仍受 1 MiB 上限约束。

<a id="launch"></a>

## 启动材料与缺件

2026-12-25，接续 `1c74bef`。旧实现到[语义核对](../internal/bundle/v02_replay.go)才比较三项启动身份。缺少任一原件就无法到达该层。[来源核对](../internal/bundle/v02_source.go)现在沿包外固定的批次、execution 和本次 capture 核对已有声明。要求各角色描述符的格式与版本正确，归档与接受记录还须有本次 P4 请求才能对照。

| 可见声明 | 逐次核对 |
| --- | --- |
| `launch.cli` | 按 execution 的 tool ID 取 Evidence 工具的 artifact。CLI 与监督器同为 `tool-executable`，不能互换。缺请求或缺可执行文件正文时仍可比较两个引用 |
| `launch.archive` | 与请求 `tool.payload_digest` 对照。缺请求时不从其他调用推断 |
| `launch.acceptance` | 与请求 `tool.acceptance_record_digest` 对照。缺 capture 时三项都不从散落原件推断 |

已知矛盾按 `identity / rejected / source-binding-mismatch` 报告，同时保留缺件清单。仅缺件则保留不足。完整错绑包原先在语义层拒绝的，现可更早定位到来源。历史回执保持原身份。限 `simulation`，未认证真实归档成员、装载或用途，也未扩大中止原因的独立核验范围。

[独立测试](../internal/bundle/v02_launch_test.go)在完成与 stderr 超限两种情形各验 21 例。另用测试程序核对 55 组合成交换，32 组拒绝（28 组同时缺件）、22 组不足、1 组带信任接受。源码身份按本批输入重算，已发布制品不变。

<a id="stdin"></a>

## 查询发送中止

2026-12-23 补充 `check-v0.2` 的合成来源核对。主仓 `28dfc44` 记录了本仓 `36ffaed` 对有效短前缀的误拒。保留上述两份契约摘要及 v0.1 入口。本节的 stdin 指向求解器发送的字节，Checker 命令自身仍要求空 stdin。

- 请求、执行输入与查询描述符须绑定同一查询和字节数。已启动时 stdin 恰含 `kind`、`artifact`。完整且确认 EOF 用 `complete`。全量写完但未确认 EOF 用 `prefix`。两者都引用本次查询，只有前者可进入正常响应检查。
- 短 `prefix` 仅用于中止，引用 `raw-stream / 0.1`。长度可以为零，必须短于查询，已交付的原件按字节从查询起点比较。相同摘要沿用唯一描述符和计费。缺文件保留 `artifact-missing`，不从查询合成。已知的类型、长度、内容或标记矛盾触发拒绝，仍列缺件。
- 未启动仅允许 `{kind: absent}`，三流均缺席、无退出值，首因须为 `tool-unavailable`。已启动不能用缺席表示写了零字节。
- [来源检查](../internal/bundle/v02_stdin.go)先核对流和有序失败事实。前缀本身不能确定超时。[历史核验](../internal/bundle/v02_history.go)只为已启动且首因、时间及请求预算均支持的 `deadline` 提供求解中止支持。其他中止原因继续受原验收范围限制。见[回归用例](../internal/bundle/v02_stdin_test.go)。

<a id="stderr"></a>

## 输出中止与可见矛盾

2026-12-24，从 `3a42670` 接续。限定 `check-v0.2` 的 simulation，沿用原契约、回执及限额。先检查仍可绑定到本次尝试的材料，再汇总缺件。缺件本身不能证明矛盾。

| 可取得的材料 | [来源检查](../internal/bundle/v02_source.go)可判定的事实 |
| --- | --- |
| capture 和流描述符 | stdout、stderr 分别以 4 MiB、64 KiB 为上限。若终态指明该流超限，必须是恰好达到上限的 `prefix`。即便没有 observation 或原件也拒绝短一、过长、完整流或缺席。完成响应须有两条完整流 |
| 另有 observation | 同一 invocation、请求和流引用。超限声明须对应超额计数与足额前缀，包括非首个事件。核对观察耗时、同刻顺序和首因。未超限的普通前缀允许留存量小于观察量 |
| 缺 capture | 不能从散落的文件重建尝试。缺 observation 时不填读取量。已有矛盾保留拒绝及缺件列表，只有缺件则报告不足 |

`absent` 只有 kind，另外两种流须指向 `raw-stream / 0.1`。流引用不接受诊断的 ref 字段。错绑按来源拒绝，计数、额度或事件矛盾按 `invalid-state-support` 拒绝。见[独立合成用例](../internal/bundle/v02_output_test.go)。

只凭 65,536 字节的同一 stderr 原件无法分辨读到了 65,537 还是 65,538 字节。两种计数都能满足通用模拟约束。[中止复核](../internal/bundle/v02_history.go)对这类输出归因仍报告 `incomplete / source-unavailable`。独立核实求解中止仍限既有 deadline 条件。真实来源与容量另审。

<a id="stdout"></a>

## stdout 交付与完成响应

2026-12-24，接续 `7aad279`。单件交换上限 1 MiB 与求解输出上限 4 MiB 分开核对。[独立用例](../internal/bundle/v02_output_test.go)覆盖 1 MiB 的普通 deadline 前缀、错误的首发或后发超限声明，以及完成响应的双流绑定。

- 中止时，capture 已声明 `stdout-limit` 但只登记 1 MiB 时，即便缺原件或 observation，仍按 `invalid-state-support` 拒绝。若只有 observation 能显示第二个事件或少报的计数，缺它就保留不足。缺 capture 时不能从孤立的 observation 推断首因。
- 完成时，[来源检查](../internal/bundle/v02_source.go)沿执行的唯一 response 输出核对请求、两条完整流及各自的 `raw-stream / 0.1` 描述符。长度须与已登记字节数的规范十进制字符串一致。登记 6 字节却声明 `5` 或 `06`，即使缺流、observation 或 capture 也按 `source-binding-mismatch` 拒绝，并列出缺件。
- 只有拿到 capture 才比较响应与本次捕获的两个流摘要。缺 response 时保留缺件，禁止用其他尝试的同内容流补造响应。通过这些局部检查不提供求解状态支持。完整路径仍须核对实际字节与历史。

整件 4 MiB 前缀仍超候选交换预算。不能由传输拒收推断求解超限，也不能把前缀当成完整响应或已验证的中止原因。

<a id="ownership"></a>

## 重试时的 stdout 归属

2026-12-24，从 `56ff3fe` 接续。[批次复核](../internal/bundle/v02_source.go)对每个 solve 先核对有序执行、唯一 invocation、请求及 provenance。沿本次 capture 的 stdout 引用查流描述符，再比对同次 observation。以下只适用于现有 v0.2 模拟材料。

| 本批可见的事实 | 判定 |
| --- | --- |
| 两次调用的请求相同，stdout 摘要相同 | 允许复用原字节，仍逐次核对流、观察量和中止事实。若同一流又用作 stderr，须同时满足 64 KiB 上限。超出按 `invalid-state-support` 拒绝 |
| 两个不同 invocation 指向同一 capture，或两个已绑定的 capture 指向同一 observation | 两类记录各自在正文中绑定唯一 invocation。即使缺共享文件也能确定冲突，按 `source-binding-mismatch` 拒绝，仍列缺件 |
| 重试缺 capture | 保留缺件，不能凭前次流摘要或游离 observation 认定重试输出。若中止执行直接声明 response，单凭执行记录即拒绝 |
| 重试把 stdout 同时用作启动策略 | `raw-stream` 不满足 `execution-policy` 的格式要求，即使没有流正文仍拒绝 |

[独立测试](../internal/bundle/v02_output_test.go)中，23 个归属子例含 5 个直接在内存中核对 4 MiB 前缀的用例。这些只测试来源检查，不提供真实读取、首因或跨仓传输证据。缺件时未发现冲突也不产生状态支持。实际交换继续先按 1 MiB / 8 MiB 及请求中更严的限制检查声明总量。

<a id="preflight"></a>

## 整批字节预检与读取顺序

2026-12-24，从 `2735811` 接续。[读取器](../internal/bundle/v02.go)仍只接收模拟包。下列顺序限定在 `check-v0.2` 的输入阶段。

1. [根目录检查](../internal/bundle/verify.go)先核类型与布局。根目录至多取 4 项，`blobs` 至多取 2 项，均含用于识别多余文件的一项。这两层与 v0.1 共用，旧版原件读取流程不变。
2. 读取请求与清单，核对包外固定身份、版本、摘要顺序、唯一性与角色。先按请求和接收端较严者检查每项长度与无溢出的总和。末项超限返回 `resource-limit`，不枚举 `sha256`，不读原件，不在账本留下部分声明费。请求和清单的解析工作已发生。
3. 清单有 N 项时，从 `sha256` 最多取 N+1 项。成功枚举后先按清单登记声明字节，包括缺件。拒绝未列出或重复的名字与可见类型冲突后，按清单顺序读取在场原件。一个摘要有多个用途也只读取一次，后续用途各自复核。目录项上限按 Go 接口返回的项数计算，不保证内核预读量或读取期间的快照隔离。

[包内测试](../internal/bundle/v02_preflight_test.go)分别记录枚举、读取调用、返回字节及[账本](../internal/resourcebudget/ledger.go)。同一账本单独重复两次原件阶段，一件 65,537 字节的原件累计返回 131,074 字节，声明只计 65,537，摘要块和相应语义步数各计 4。常规调用只经过该阶段一次。

| 情况 | 读取与计费 |
| --- | --- |
| 缺件或空件 | 缺件占声明量，均不计摘要块 |
| 普通短件或长件 | 短件已读到实长，长件可在文件大小检查时停止。长度不符均跳过摘要 |
| 等长错件 | 按每件实长向上取整至 64 KiB 块计费，再报摘要错误 |
| Evidence 实长超过声明 | 在单件上限内仍取实际身份，按实长计块并报告长度错误。返回字节可能超过声明总额 |

构造[回执](../internal/checkresult/v02.go)时还会从内存重算 Evidence 摘要。摘要块不能代表所有散列或实际 I/O。集合项和语义步数沿用身份建立期间先累计、激活账本时执行请求限额的规则。

<a id="receipt"></a>

## 集合项与回执资格

2026-12-24，从 `b2f7f8b` 接续。请求与清单分别受单文档解析硬限保护。每个对象成员、数组元素计一项。另按请求的 `collection-items` 累计挂接到账本的工作。激活前已超限时仍保留累计值，激活时才报告。Evidence 身份及部分来源材料单独解析，账本没有计入全部解析工作。

| 已取得的事实 | 当前行为 |
| --- | --- |
| 清单列出 Evidence，目录缺该文件 | 保留预期摘要、缺件检查和实际缺件清单。若还存在确定矛盾则拒绝优先 |
| Evidence 在场且可测，确有格式错误，同时累计预算耗尽 | [命令行回归](../internal/checkercli/exchange_v02_test.go)核对实测摘要与不可用文档身份。拒绝仍优先，同时保留 `state-support / incomplete / source-unavailable` |
| Evidence 在场但超过可测单件上限 | 读取器立即返回 `length-mismatch`，不再读取后件。调用失败，stdout 为空。普通错长原件仍保留诊断并继续检查 |
| Evidence 实长与声明不同但可测 | 保留实测身份。设整批声明 S、Evidence 声明 e、有效单件上限 A，固定目录中原件成功返回量最多为 S−e+A，当前可达 9 MiB。该数值不含请求、清单或系统预读 |

[读取测试](../internal/bundle/v02_preflight_test.go)覆盖累计额度恰限与超一、单文档 10,000 与 10,001 项，以及实长恰限与不可测的差别。主仓的 104 件重试样本累计 777 项后激活，预算 103 与 104 时均读完原件再报告不足。只有后者能通过主仓整包件数检查。当前未改变准入、账本激活时机或容量。

**模拟调用兼容变化。** 单文档解析因硬限停止时，不再以 `invalid-json` 拒绝。若 `EvidenceIdentity` 因此无法建立文档身份，`check-v0.2` 退出 1，stderr 报 `resource-limit`，stdout 为空。若已有身份而 `VerifySource` 因此停止，退出 0，回执保留 `state-support / incomplete / source-unavailable` 和已取得的检查。与累计不足并存时同一检查只记一次，已有确定拒绝优先。调用方仍须独立核对输入，整包中可见的矛盾不会因收到回执而消失。v0.1 与已发布载荷不变。

## 本机合成语义验收

| 本仓实现提交 | 验收结果 |
| --- | --- |
| `091c616` | 显式交换入口、缺件回执、历史运行信任与来源身份。首轮十包为 9 个 `incomplete`、1 个 `rejected`。 |
| `ec3eb6f` | 检查 AX-B01 的独立 P1 / P2。绑定世界上分别复核 guarantee 和 filter / map coverage，拒绝跨目标归因与同目标冲突。 |
| `92960b7` | 公开标量 P4-A 独立重建符号、布局、world 与 Text 类。三个 AX-B01 包各九份模型逐字节匹配。模型、world、符号和布局错绑均拒绝。 |
| `1d8a5d3` | 独立核对 S1 合法结构判定、重建 S2 空效果及 S3 两字段的值、控制和求值闭包。三候选共 12 份支持通过；确定错绑、完成材料超出生产限额均拒绝。 |

P4-B 验收基线的十个原生交接包为 2 个 `rejected`、8 个 `incomplete`。两项拒绝为同目标冲突和缺历史运行信任。当前运行范围为 `simulation`。

## 预算与复现

P4-A 将外部记录及独立重建 JSON 的解析工作记入同一请求账本。预算副本中 `semantic-steps` 为 2,000,000 时，`correct`、`wrong-add`、`wrong-drop-zero` 分别在累计 `collection-items` 为 129,086、127,887 和 130,227 时完成九次模型核对。少 1 项时各保留前八次通过，第九次返回 `incomplete`。S1–S3 单批核对的 `correct` 集合项边界为 3,945；少 1 项保留前三项通过。两次测量各自固定实现基线，包外重新计算预算副本的 request pin。

主仓合成原件及判定按固定提交复现。原请求、Evidence、批次和生产限额均保留原字节。原件生成与验收记录见主仓 `docs/records/2026-11-14-evidence-checker-v0.2-exchange.md`，P4-A 复审固定在 `3432ea3`。


## P4-B 精确目标重放（2026-11-22）

按主仓 `23e72e6` 当前顺位，从本仓 `8f5e65c` 接续。原包分别核对主仓 `packet-fingerprints.json`、`handoff-fingerprints.json` 和 `backend-structured-fingerprints.json` 的包外 pin。本批使用 Go `1.26.7` Darwin arm64。本仓以独立 P1 / P2 与直接解释重建见证，逐项比较规范重放字节及 Evidence 中绑定的反例、前提、执行和信任。

| 目标 | 完整包验收 |
| --- | --- |
| `numeric-range` | `wrong-add` 的 map 算术实际求得 `5 + 100000 = 100005`，按原路径、活动行主键、操作数和结果类型通过。将违反改挂到因程序故障而不可达的 guarantee 算术位置后，按该目标拒绝。Go 回归另覆盖父运算的操作数故障、严格兄弟、未选分支和动态实例数。 |
| `totality` | 指定 map 的本地范围故障、指定 filter 的自身容量故障及该故障向下游 map 传播均通过。将 map 范围故障改挂到成功的 filter 后拒绝。 |
| `key-cardinality` | 变体中 filter 成功选出两行并超过声明容量一。容量见证通过，覆盖仍成立。下游依赖失败和 map 本地范围故障均不能充作键基数违反。后者的 `ready:false` 及实际原因通过。合法的标量片段保键，复合键重复及重复优先于容量的见证用本仓单测注入候选行核对。 |

三份原容量 AX-B01 包分别通过九次 P4-B，其中新增目标各两项，共 18 项。各用包外重新固定的请求副本（150,000 个集合项、2,000,000 步）复跑时，另有 27 次 P4-A 的模型与 world 核对通过。原 `pre-false` 包的 Pre 拒绝通过。十份历史包仍为 2 个 `rejected`、8 个 `incomplete`。

14 个重封装包中，七个预期观察通过，七个错绑或前置条件负例拒绝。包内重新绑定请求、制品、执行、信任、Evidence、manifest 与批次；容量对照使用另行构造的合成 IR，原 AX-B01 输入容量为 100。容量变体沿用原合成查询载荷，验收范围是目标重放及交换绑定，SMT 公式与变体的语义等价性待验。WF 失败与 Pre 失败均阻止目标结论。对 WF 失败包的逐字段输入诊断仍未独立重建。

数值越界包在调用方累计 4,238 步时完成该目标重放，少一步为该目标返回 `source-unavailable / incomplete`。证据包整体可因其他义务或证书材料不足保持 `incomplete`。当时尚待复核的历史、策略、聚合与结构化中止见下节。真实后端、SMT 公式等价性和公共迁移仍待验收。


## Attestation、历史、结论与结构化中止（2026-11-22）

主仓规范与输入基线为 `23e72e6`，Checker 从 `51d0a51` 接续。按固定指纹复跑合成原包，重封装对照重新固定 Evidence、manifest、request 及适用的 batch。生产原包的字节和测试 fixture 保留原样。

| 顺位 | 已复核的实现与回执 |
| --- | --- |
| Attestation 历史 | 按固定批次数值 ordinal 核对同义务尝试，SAT 与随后的重放只形成一个终态。完成支持保留到后续中止，多个相容结果取最后一个。同目标 `unsat` 和独立有效反例冲突时拒绝。旧支持、跨目标引用、缺必要 assumptions、求解限额错绑和删历史的完整包均拒绝。全未决以最后终态决定原因，精确引用该原因下的全部终态。 |
| 消费侧信任策略 | 九项合成 attestation 和四项独立结构支持齐备的原包为 `accepted-with-trust`，保留 19 条原始 trust。使用同一 Evidence 改为 `certificate-required`、禁用全部信任或逐类禁用时均为 `incomplete`，附对应策略原因。证明工具与生成执行 scope 错绑拒绝。 |
| 结论聚合 | 对已重建的合法 IR 义务从五态重算 `violated`、`inconclusive` 或 `satisfied` 及全部决定性引用。变造结论、缺引用、未知原因错误、跨目标 attempt 均拒绝。独立 companion 按拒绝、未完成、带信任接受、接受的顺序聚合，保留并存的缺项与信任。 |
| 结构化中止 | 合成记录确认九条重复键 `model-invalid`、一条 `model-world-limit` 和一条 `replay-world-limit`。用原始 SAT 重新构建 world 或读取已绑定、经模型复核的 world，再判断生产字节上限。合法 SAT 冒充非法模型、117 字节 world 声称耗尽 117 字节限额及阶段或限额错绑均拒绝。Checker 自身预算不足为 `source-unavailable`，无法核实的生产原因继续引用原件并报告 `interruption-cause-unverified`。 |

Go `1.26.7` Darwin arm64 下核对 14 个固定原包与 32 个重封装或请求副本的回执、引用命名空间和身份。十个原生交接包为 7 个 `accepted-with-trust`、2 个 `rejected`、1 个 `incomplete`。给 `model-invalid` 预算副本 150,000 个集合项和 2,000,000 步后，九条原因均确认。相同调用方预算下，原容量三个 AX-B01 包共 27 次 P4-A 和 27 次 P4-B 回归通过。源码验收另跑全量 Go 测试、vet、格式、模块闭包及源码身份。

接受边界仍为合成、有绑定来源的标量 AX-B01。一般 IR、无后端接受、一般证书、完整 SMT 公式等价性与未覆盖的中止因果待验收；例如 `component-error` 和非本批的计数维度。无剩余信任的 `accepted` 聚合分支由单测核对，当前锁定后端包均有显式运行信任。真实 solver、制品资格、完整 M1 和公共迁移继续按主仓门禁推进。
