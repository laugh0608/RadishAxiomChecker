---
maintenance: living
---

# 独立检查器架构

[离线架构图](architecture-map.html) · [专题归属](../topics.md) · [当前能力](../status/current.md) · [来源与兼容性](../exchange/source-and-compatibility.md)

主仓生产 Evidence、维护公共规范与 launcher。调用方在生产者之外固定身份、提供只读目录并消费结果。Checker 在独立 Go 进程内重建可核对的事实。两仓之间只传版本化材料，不共享生产解析器、解释器或预期生成逻辑。

<a id="paths"></a>

## 两条调用路径

[产品命令](../../cmd/radishaxiom-independent-checker-go/main.go)进入 [checkercli.Run](../../internal/checkercli/run.go)。它核对参数、绝对规范路径、空 stdin 和运行身份。正式 v0.1 入口与 v0.2 合成入口显式分流，不尝试另一版本。命令输出成功仍须解析结果。

| 环节 | v0.1 · `check` | v0.2 · `check-v0.2` |
| --- | --- | --- |
| 身份与原件 | [InvokeBundle](../../internal/checkresult/invocation.go) 用 [bundle](../../internal/bundle/verify.go) 核对闭包，建立可用身份，处理已知矛盾和内部预算 | [InvokeV02](../../internal/checkresult/v02.go) 核对包外 pin，[InspectV02](../../internal/bundle/v02.go) 预检声明、读取原件并保留缺件 |
| 结构 | [axiomevidence](../../internal/axiomevidence/parser.go) 与 [axiomir](../../internal/axiomir/parser.go) 建立文档与 subject 绑定 | [VerifySource](../../internal/bundle/v02_evidence.go) 核对信任策略与[后端来源](../../internal/bundle/v02_source.go)。[受限 IR](../../internal/axiomir/ax_table_v02.go) 仅覆盖公开标量片段 |
| 语义 | [evaluate](../../internal/checkresult/evaluate.go) 重新读入，按[结果层顺序](v0.1-notes.md#parser)核对义务完整性、状态、world、反例目标、具体输入和输出、结论与证明支撑 | [bundle.VerifyAXTable](../../internal/bundle/v02_semantics.go) 在后端来源通过、原件齐全无诊断且账本激活后，依次核对 [P1 / P2 和 S1–S3](../evidence/semantic-review-v0.2.md)、历史与 [P4-B 目标重放](../evidence/semantic-review-v0.2.md#p4-b)、[结论与中止](../evidence/support-review-v0.2.md)及 [P4-A 模型](../evidence/semantic-review-v0.2.md#p4-a) |
| 结果 | [聚合](../../internal/checkresult/aggregate.go)、[编码](../../internal/checkresult/companion.go)与[严格复读](../../internal/checkresult/companion_parse.go) | [候选回执](../../internal/checkresult/v02.go)保留可判定的检查、缺件与信任。无后端路径仍缺证明支持，不能据此接受 |

### 共用边界

- [strictjson](../../internal/strictjson/parser.go) 负责字节与规范性，[protocol](../../internal/protocol/request.go) 解析版本化请求，[rejection](../../internal/rejection) 提供失败分类。结构通过不授予业务或证明结论。
- [resourcebudget](../../internal/resourcebudget/ledger.go) 计量接入账本的工作。声明总量、实际读取、内部逻辑内存和宿主观测分别核对，见[预算与回执资格](../exchange/resource-boundaries.md)。
- 义务五态、Evidence 的程序结论、独立四态、进程是否产出完整结果分层处理。进程被终止或输出截断由外层记录，不能填成内部 `incomplete`。v0.1 的[进程失败记录](../../internal/checkresult/invocation_failure.go)有独立身份。

<a id="delivery"></a>

## 源码与交付

| 阶段 | 实现 | 产物与边界 |
| --- | --- | --- |
| 源码 | [sourceidentity](../../internal/sourceidentity/sourceidentity.go) | 全仓文件清单含文档和测试。Git 提交只定位来源 |
| 受控构建 | [checkerbuild](../../internal/checkerbuild/build.go) | 指定 Go 归档，两次隔离构建，产出 binary 与 provenance |
| 本地验收 | [checkerartifact](../../internal/checkerartifact/accept.go) | 重建 provenance，复核 Mach-O、构建信息及 v0.1 `check` 的三条路径，不覆盖 `check-v0.2` |
| 内层归档 | [payloadarchive](../../internal/payloadarchive/archive.go) | 验收记录、binary、provenance 与留存清单 |
| 外层分发 | [distributionaccept](../../internal/distributionaccept/accept.go) 与 [payloaddistribution](../../internal/payloaddistribution/distribution.go) | 独立核对候选与法律材料，封装和复验外层 USTAR |

[受控构建](../../cmd/radishaxiom-checker-build)、[制品验收](../../cmd/radishaxiom-checker-accept)、[内层归档](../../cmd/radishaxiom-checker-payload-archive)、[分发验收](../../cmd/radishaxiom-checker-distribution-accept)和[外层分发](../../cmd/radishaxiom-checker-payload-distribution)分别有独立命令。源码清单覆盖所有包，实际运行时可信基按链接依赖和调用路径审阅。构建成功、候选暂存、持久发布、主仓登记和激活分别取证。旧候选见[发布与登记记录](../status/2026-08-30-payload.md)。launcher 的安装选择、系统隔离、进程观察与回收由主仓负责，内部报告不能替代外层证据。

## 维护方式

模块、调用顺序或验收范围变化时，同批核对本页、架构图节点的说明与依据、[专题地图](../topics.md)和[当前状态](../status/current.md)。图上的箭头表示材料或判断的传递，不能用来推导某一版本已经支持全部阶段。实际顺位和阻塞只在状态页维护。
