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
| 分支、PR、CI、Ruleset 与外部操作停止线 | [docs/repository-governance.md](docs/repository-governance.md) |
| 闭合源码输入清单与摘要重放 | [docs/checker-source-v0.1.md](docs/checker-source-v0.1.md) |
| 贡献流程与完整本地验证门禁 | [CONTRIBUTING.md](CONTRIBUTING.md#本地验证) |
| 全仓文档与代码包职责导航 | [docs/README.md](docs/README.md) |

## 协作与推进规则

- **开工与冻结降级**：先查 `git status` 保护脏工作区；若 `docs/status/current.md` 标注 `PAUSED` / `FROZEN` / `MAINTENANCE`，默认锁定只读。
- **两级方案确认**：审阅保持只读；需求明确且不触及规范、身份规则、依赖或可信基边界时直接实施，否则先独立查证再一次性集中确认。
- **子代理与原子流**：放开只读调研/审阅子代理，并发写入须明确分工与单一整合者；用户可一次授权整条“精确提交 → 推 dev → PR → 合入 master → 快进回流 dev”原子流。

## 操作与授权边界

### 可直接执行
- 受托范围内的代码/文档读写、只读 Git、格式化及完整本地门禁验证。

### 须事前说明并取得当次授权
- 新增依赖、代码生成、`cgo`、动态库与构建时下载（须同步记录可信基影响）。
- 安装、本机环境写入、push、PR、Release 与远端设置（历史记录不延续授权）。

### 默认不执行 / 严禁
- 未要求提交时不自动 commit，不将 push、PR 或部署作为下一步建议或反复追问。
- 严禁未授权改写共享历史、使用 `reset`/`checkout` 破坏工作区，或混入 IDE 与本地缓存文件。

## 本项目长期边界与领域红线

- **源码身份**：文档与脚本均计入[源码身份](docs/checker-source-v0.1.md)；须在仅含候选文件的干净副本核对清单，按[本地验证](CONTRIBUTING.md#本地验证)更新并审阅 sidecar 后重跑完整门禁。
- **TCB 隔离**：与生产 `raxc` 保持仓库、依赖图、发布流水线和进程隔离；严禁导入、复制或生成生产 parser、normalizer、义务生成器、解释器、Evidence 聚合器或测试 helper。
- **来源固定**：规范与 fixture 只按精确来源提交和摘要导入；禁止 submodule、相对路径依赖、Go `replace`、运行时网络、PATH 搜索、当前目录 fallback 或可变 cache key。
- **工具链锁定**：Go module 固定 `go 1.26.0`、`toolchain go1.26.7`、`GOTOOLCHAIN=local`、`CGO_ENABLED=0`，core 只允许标准库。
- **严格 JCS 入口**：严格入口默认拒绝未知字段、tag、版本、重复成员、非法 UTF-8、JSON number、`null`、非规范 JCS、路径别名、symlink、长度或摘要不一致。
- **五态不可互换**：`proved`、`checked`、`unknown`、`failed`、`trusted` 不可互换；测试或 CI 成功不得升级为形式证明。

## Git、验证与高频命令

- 常态串行任务直接在 `dev` 推进（普通 push 不触发 CI，不自动建临时分支或 worktree）；隔离或并行写入使用 `agent/<topic>`。
- `master` 只通过阶段 PR 合并（禁 squash），合并后须立即将 `master` 回流至 `dev`；提交遵循 Conventional Commits，禁 AI 署名。

```sh
./scripts/check-repo.sh
./scripts/check-source-identity.sh
./scripts/check-module-closure.sh
GOTOOLCHAIN=local CGO_ENABLED=0 GOPROXY=off go test -count=1 ./...
```

## 入口文件维护

- 仅跨任务、跨阶段且必须在读取专题前生效的长期约束写入 `AGENTS.md`，阶段状态归 `docs/`；硬上限 `300 行 / 20 KB`。
- `CLAUDE.md` 保持精确 3 行 `@AGENTS.md` 指针模板，不复制正文。
