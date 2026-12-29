# 参与 RadishAxiom Independent Checker

本仓库只实现与生产 `raxc` 分离的独立 checker。贡献必须保留仓库、依赖图、发布流水线和进程隔离，不得为了复用方便引入生产 parser、normalizer、义务生成器、解释器、Evidence 聚合器或测试 helper。

开始前请阅读 [README](README.md)、[协作约定](AGENTS.md)、[仓库治理](docs/repository-governance.md)和[行为准则](CODE_OF_CONDUCT.md)。安全问题不要创建公开 Issue，请遵循 [SECURITY.md](SECURITY.md)。

## 分支与 PR

- `master` 是默认稳定主线，只接收阶段性稳定化或 hotfix，只通过 PR 更新。
- `dev` 是常态开发与集成分支；项目所有者或已授权维护者串行推进普通任务时，在执行完整本地门禁后直接在 `dev` 开发和提交。
- 外部贡献、并行写入、风险隔离或明确需要评审时，从 `agent/<topic>`、`feature/*`、`fix/*`、`docs/*`、`proposal/*`、`experiment/*` 或 `chore/*` 向 `dev` 发起 PR；Agent 不因默认流程自动创建 `codex/*` 分支或额外 worktree。
- `dev -> master` 使用可审计的阶段 PR；合并后必须把 `master` 回流到 `dev`，再开始下一批开发。
- 禁止 force push 或破坏性重写共享分支；不使用 squash merge 压平可审计提交。

PR 应说明目标、范围、实际验证、未验证内容、信任边界、风险和回滚。协议、Evidence、验证状态、资源限制、构建身份或发布边界变化还必须说明兼容性、失败模式和独立复核影响。

## 提交信息

提交使用 Conventional Commits，例如：

```text
feat(checker): 重放新的反例目标
fix(parser): 拒绝重复成员
docs(checker): 澄清 trusted 边界
ci(repo): 建立独立质量门禁
```

常用类型为 `feat`、`fix`、`docs`、`refactor`、`test`、`chore`、`ci`、`build`、`perf` 和 `revert`。提交使用贡献者自己的 Git 身份，不添加 AI 协作者署名。scope 使用小写字母或数字开头，后续仅用小写字母、数字及 `._/-`。见[本地与 PR 的检查差异](docs/repository-governance.md#提交检查范围)。

## 本地验证

模块声明 `go 1.26.0` 和 `toolchain go1.26.7`。使用已安装的精确工具链，`go`、`gofmt` 和 `go env GOROOT` 应指向同一安装。缓存和临时目录须在源码树之外。

```sh
export GOTOOLCHAIN=local CGO_ENABLED=0 GOPROXY=off GOWORK=off
go version
go env GOROOT
```

文档改动可先执行 `./scripts/check-repo.sh` 和 `go test -count=1 ./scripts/doccheck`，检查入口、元数据、仓内导航、专题及架构图。两项检查不需要更新 sidecar。交接前仍须核对完整候选。

### 先核对候选与源码身份

[源码身份](docs/checker-source-v0.1.md)只排除根 `.git` 和唯一 sidecar。文档、测试、钩子及脚本都参与计算。工作区即使 `git status` 干净，也可能有 `.idea` 等 ignored 文件。保留这些本机文件，在仅含候选内容的副本验证。

1. 核对 HEAD、暂存区、未暂存和未跟踪文件。若已有精确候选索引，先用 `git diff --cached --check` 和 `git diff --cached --stat` 确认范围。共享工作区使用独立临时索引，避免混入其他改动。
2. 在仓库外的新空目录展开候选树，保留文件模式。下面示例只读取已审阅的索引，未暂存的变更不会随之导出。也可用干净的 Git 副本逐项覆盖本批候选文件。
3. 仅在有意改变输入时，在副本中运行更新脚本。逐项核对清单中变动的路径、模式、长度和摘要。意外条目应查清来源，不能放宽排除规则。确认后只回填 `source-identity/checker-source-v0.1.jcs` 并将其纳入最终候选。

```sh
(
  set -eu
  candidate=$(git write-tree)
  scratch=$(mktemp -d)
  mkdir "$scratch/tree"
  git -c tar.umask=0022 archive --format=tar "$candidate" > "$scratch/source.tar"
  tar -xf "$scratch/source.tar" -C "$scratch/tree"
  cd "$scratch/tree"
  pwd
  ./scripts/update-source-identity.sh
)
```

### 完整门禁

在包含已核对清单、具有独立 Git 上下文的干净候选副本中运行。上面的 tar 展开目录本身没有 Git 元数据。确认 Git 根目录指向候选副本，工作树与候选索引一致。仅验证现有候选时直接重放，不运行更新脚本。

```sh
git rev-parse --show-toplevel
git diff --exit-code
git diff --cached --check
bash .radish-assets/check.sh --staged
bash .radish-size/check.sh --staged
bash .radish-layout/check.sh --staged
bash .radish-layout/check.sh --audit
./scripts/check-repo.sh
go test -count=1 ./...
go vet ./...
test -z "$(gofmt -l .)"
./scripts/check-source-identity.sh
./scripts/check-module-closure.sh
```

`gofmt -l .` 应无输出。PR 还需按[仓库治理](docs/repository-governance.md#ci-契约)核对实际提交范围。记录实际版本、执行结果与缺口。测试通过不能替代形式证明、可发布 payload 或跨平台验证。

## 许可证与第三方材料

除非另有明确书面约定，贡献按 [Apache License 2.0](LICENSE) 提交和分发。新增第三方代码、action、数据或 fixture 必须记录精确来源、版本、许可证与可信基影响；Go core 继续只允许标准库，新增依赖或构建时下载需要单独审查和授权。
