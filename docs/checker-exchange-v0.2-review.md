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

## 本机合成语义验收

| 本仓实现提交 | 验收结果 |
| --- | --- |
| `091c616` | 显式交换入口、缺件回执、历史运行信任与来源身份。首轮十包为 9 个 `incomplete`、1 个 `rejected`。 |
| `ec3eb6f` | 检查 AX-B01 的独立 P1 / P2。绑定世界上分别复核 guarantee 和 filter / map coverage，拒绝跨目标归因与同目标冲突。 |
| `92960b7` | 公开标量 P4-A 独立重建符号、布局、world 与 Text 类。三个 AX-B01 包各九份模型逐字节匹配。模型、world、符号和布局错绑均拒绝。 |
| `1d8a5d3` | 独立核对 S1 合法结构判定、重建 S2 空效果及 S3 两字段的值、控制和求值闭包。三候选共 12 份支持通过；确定错绑、完成材料超出生产限额均拒绝。 |

最终十个原生交接包为 2 个 `rejected`、8 个 `incomplete`。两项拒绝为同目标冲突和缺历史运行信任。checker 仍将未实现的证书、未核实的结构化中止原因、其余目标和完整历史聚合留为未决。当前运行范围为 `simulation`。

## 预算与复现

P4-A 将外部记录及独立重建 JSON 的解析工作记入同一请求账本。预算副本中 `semantic-steps` 为 2,000,000 时，`correct`、`wrong-add`、`wrong-drop-zero` 分别在累计 `collection-items` 为 129,086、127,887 和 130,227 时完成九次模型核对。少 1 项时各保留前八次通过，第九次返回 `incomplete`。S1–S3 单批核对的 `correct` 集合项边界为 3,945；少 1 项保留前三项通过。两次测量各自固定实现基线，包外重新计算预算副本的 request pin。

主仓合成原件及判定按固定提交复现。原请求、Evidence、批次和生产限额均保留原字节。原件生成与验收记录见主仓 `docs/records/2026-11-14-evidence-checker-v0.2-exchange.md`，P4-A 复审固定在 `3432ea3`。
