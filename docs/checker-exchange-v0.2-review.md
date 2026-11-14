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

十个合成包适用包外固定指纹。九个包返回 `incomplete`，其中四个包含尚未独立复核的重放中止。缺历史运行信任的包返回 `rejected`。冲突包的两个记录可绑定到同一目标，反例因果和证明支持需要独立语义核验，当前返回 `incomplete`。此切片的运行范围为 `simulation`。
