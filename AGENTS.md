# RadishAxiom Independent Checker 协作约定

本文件与 [RadishIntelligence/.github `agent-policy/v1`](https://github.com/RadishIntelligence/.github/tree/main/agent-policy/v1) 对齐，且**单仓完全自包含**（单仓会话启动时无需跨仓读取外部文件）。

## 称呼、语言与基本原则

- 对话开始或结束总结时称呼 `萝卜SAMA`；默认使用简体中文讨论与编写文档，代码、路径、协议字段与外部名称保留原文。
- `docs/` 为正式文档源，按路由只读最少文档；当次明确要求优先于默认流程，触及规范、身份或可信基边界须先确认。
- 严格区分设计、实现、静态、合成、实机及已提交/已推送/已发布状态；结论不得超过本轮证据，严禁删断言或静默吞错。

## 任务文档路由

| 任务 | 优先读取 |
| --- | --- |
| 当前能力、顺位、停止线与待复核问题 | [docs/status/current.md](docs/status/current.md) |
| 总体规划、专题归属与调用路径 | [开发计划](docs/development-plan.md)、[专题地图](docs/topics.md)、[架构说明与图](docs/architecture/overview.md) |
| 分支、PR、CI、Ruleset 与外部操作停止线 | [docs/repository-governance.md](docs/repository-governance.md) |
| 文档编写标准、元数据与 A/B/C 同步 | [docs/STANDARDS.md](docs/STANDARDS.md) |
| 闭合源码输入清单与摘要重放 | [docs/checker-source-v0.1.md](docs/checker-source-v0.1.md) |
| 贡献流程与完整本地验证门禁 | [CONTRIBUTING.md](CONTRIBUTING.md#本地验证) |
| 全仓文档与代码包职责导航 | [docs/README.md](docs/README.md) |

## 协作与推进规则

- **开工与生命周期口径**：先查 `git status` 保护脏工作区；项目生命周期以 `docs/status/current.md` frontmatter 的 `projectLifecycle` 为准（`active` 持续迭代、`maintenance` 观察维护且不停止迭代、`paused` 外部阻塞暂缓、`frozen` 整仓只读），**仅 `frozen` 锁定整仓只读**，且不得因发版或收口自行切换。
- **两级方案确认**：审阅保持只读；需求明确且不触及规范、身份规则、依赖或可信基边界时直接实施，否则先独立查证再一次性集中确认。
- **带建议提问**：遇到无法确定、需要项目所有者决策的事项时，提出问题的同时须附带推荐方案或建议及简短理由。
- **原子工作流包**：用户可一次授权整条“精确提交 → 推 dev → PR → 合入 master → 快进回流 dev”原子流。

## 子代理调度

- 默认由主代理独立完成任务；仅当存在边界清晰、低耦合、可并行或适合独立验证的子问题时，才派发子代理。任务难度本身不是增派子代理的理由，难而耦合紧密的工作由主代理亲自推进。
- 每个子代理只承担一个明确的交付物，派发时说明目标、范围、输出格式和停止条件；需要写文件时，各子代理的写入范围不得重叠。
- 控制规模：简单任务不派；一般任务允许派 1～2 个；确有多个独立子问题时再并行派发 3～4 个，单轮任务最大并发不超过 5 个，如需更大并发可向用户申请增派；非用户明确要求不做多层嵌套。
- 子代理只回传结论、关键证据（文件路径与行号、命令或测试结果）、不确定性和未完成项；不回传原始日志、大段代码和探路过程。
- 主代理负责汇总、决策、写回和最终验收；子代理的结论须核对关键证据后方可采信。

## 操作与授权边界

### 可直接执行
- 受托范围内的代码/文档读写、只读 Git、格式化及完整本地门禁验证。

### 须事前说明并取得当次授权
- 新增依赖、代码生成、`cgo`、动态库与构建时下载（须同步记录可信基影响）。
- 安装、本机环境写入、push、PR、Release 与远端设置（历史记录不延续授权）。

### P0 不可逾越红线
- 严禁未要求提交时自动 commit、未授权改写共享历史，或使用 `reset` / `checkout` 破坏脏工作区。
- 严禁破坏 TCB 隔离：不得导入、复制或生成生产 `raxc` 的 parser、normalizer、义务生成器、解释器、Evidence 聚合器或测试 helper，严禁生产实现自证正确。
- 严禁破坏纯净标准库与来源固定：core 仅允许 Go 标准库，禁止第三方依赖、submodule、相对路径依赖、Go `replace`、运行时网络或 PATH/CWD fallback。
- 严禁降级五态语义：`proved`、`checked`、`unknown`、`failed`、`trusted` 不可互换，测试或 CI 成功不得升级为形式证明。
- 严禁通过删除断言、静默吞错或放宽严格 JCS 检查掩盖失败与漂移。

## 本项目长期边界与领域红线

- **源码身份**：文档与脚本均计入[源码身份](docs/checker-source-v0.1.md)；须在仅含候选文件的干净副本核对清单，按[本地验证](CONTRIBUTING.md#本地验证)更新并审阅 sidecar 后重跑完整门禁。
- **隔离与来源固定**：与生产 `raxc` 保持仓库、依赖图、发布流水线和进程隔离；规范与 fixture 只按精确来源提交和摘要导入。
- **工具链锁定**：Go module 固定 `go 1.26.0`、`toolchain go1.26.7`、`GOTOOLCHAIN=local`、`CGO_ENABLED=0`。
- **严格 JCS 入口**：严格入口默认拒绝未知字段、tag、版本、重复成员、非法 UTF-8、JSON number、`null`、非规范 JCS、路径别名、symlink、长度或摘要不一致。

## Git、验证与高频命令

- 常态串行任务直接在 `dev` 推进（普通 push 不触发 CI，不自动建临时分支或 worktree），隔离或并行写入使用 `agent/<topic>`；`master` 只通过阶段 PR 合并（禁 squash），合并后须立即将 `master` 回流至 `dev`。
- 提交卫生（Conventional Commits）与 AI 署名由 `.githooks/commit-msg` 强制拦截；编码格式、模块闭包与源码身份由下方检查脚本兜底；默认不将 push、PR 或部署作为下一步建议或反复追问。
- 单文件源码与文档体量由共享门禁 `.radish-size/check.sh`（`.radish-size/policy.tsv`）在 Git 钩子与 CI 强制约束（行数、UTF-8 字节数、最长单行与非空行平均字节数四维硬上限；存量超标文件只许缩小或持平，禁止压成长行规避）。
- 仓库目录结构由共享门禁 `.radish-layout/check.sh`（`.radish-layout/policy.tsv`）在 Git 钩子与 CI 强制检查。

```sh
./scripts/check-repo.sh
./scripts/check-source-identity.sh
./scripts/check-module-closure.sh
GOTOOLCHAIN=local CGO_ENABLED=0 GOPROXY=off go test -count=1 ./...
```

## 入口文件维护

- 仅跨任务、跨阶段且必须在读取专题前生效的长期约束写入 `AGENTS.md`，阶段状态归 `docs/`；硬上限 `300 行 / 20 KB`。
- `CLAUDE.md` 保持精确 3 行 `@AGENTS.md` 指针模板，不复制正文。
