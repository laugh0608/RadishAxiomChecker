---
maintenance: frozen
---

# 2026-12-28 文档审阅与整改记录

以 Checker `0a3ca5c7da6f0c926b2bf083bba50f9c78cea0f4` 和主仓 `0ca19c0df7cb7efdb96f0881e5b8366bd3bc2d80` 的本地快照为基线。保留原有开发顺位和语义边界。实际阶段仍查[当前状态](current.md)。

## 处置与理由

| 批次 | 审阅发现 | 处置 |
| --- | --- | --- |
| A · 规划 | 近期首项真实交接在原五节中缺少独立验收入口，旧能力矩阵链接失效 | [计划](../development-plan.md#handoff)列准入和完成标准，[专题表](../topics.md#活跃工作任务与验收链)关联牵头方和状态。保留原编号与条件性归因复查 |
| B · 专题 | v0.2 的规则、当时测量与未来交付混读。两个版本无法共用一条调用路径 | 保留[原交换入口](../checker-exchange-v0.2-review.md)和既有锚点，分出语义、支撑、资源、[来源差异](../exchange/source-and-compatibility.md#delta)与[真实交接](../exchange/real-evidence-handoff.md)。历史测量按批次存放，补[架构说明与图](../architecture/overview.md) |
| C · 历史与治理 | 早期切片中的局部检查顺序、测试分母、首次候选与后来登记容易混淆。入口重复维护验证命令 | 原 v0.1 切片全部保留，新增[实现勘误](../architecture/v0.1-notes.md)。[建仓决策](2026-08-29-governance.md)与[发布登记](2026-08-30-payload.md)单独存放。移除重复摘要和建仓前提，验证步骤归[贡献指南](../../CONTRIBUTING.md#本地验证) |
| D · 机械检查 | 原文本检查无法发现失效章节、重复归属与图中断开的引用 | [仓库检查](../../scripts/check-repo.sh)核对入口和元数据，[文档测试](../../scripts/doccheck)随已有 Go 质量任务运行。保留单仓离线验证 |

## 验证边界

- 在独立候选副本使用 `go1.26.7 darwin/arm64` 按贡献指南检查资产、体量、仓库、测试、vet、格式、源码身份和模块闭包。旧版切片、生产包、协议、fixture 及依赖不变。仓内忽略的本机文件不进入候选，生成器的排除规则不变。
- 候选变更通过体量检查。全仓 `--audit` 仍列出 `internal/checkerartifact/accept.go`、`internal/checkerartifact/accept_test.go` 和 `internal/checkerbuild/build.go` 三个既有单行超限文件。它们与体量基线 `7aad279` 一致，本批未调整。
- 在临时副本逐次引入 15 项错误，覆盖路径、章节、孤立记录、主归属、计划、图节点及元数据，均由对应检查拦截。另用本地 Git 对照固定提交链接，未核实远端实时状态。
- 用无界面 Chromium 在 320、390、768、1050、1440 像素宽度检查页面和详情布局。验证四种筛选、搜索、20 个节点及关联跳转、键盘关闭。浏览器交互复核独立于 Go 静态检查。
- 旧版目标归因仍需有效整包区分测试。未运行真实求解器、虚拟机或产品 payload，未复现历史跨仓验收、构建发布或激活。文档变动会产生新的源码身份，不能继承历史制品资格。
