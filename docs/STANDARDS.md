---
maintenance: normative
---

# RadishAxiomChecker 文档编写标准与规范（轻量版）

本规范对齐 [RadishIntelligence/.github `agent-policy/v1`](https://github.com/RadishIntelligence/.github/tree/main/agent-policy/v1)，定义 `docs/` 下文档的元数据、同步分级、导航索引与生命周期约定。文档变更历史由 Git 维护，不在 Markdown 内手工维护语义版本号或文末版本表。

## 1. 极简 Frontmatter 元数据

新建文档或对存量文档做实质性改写时，在文件顶部声明 YAML frontmatter；存量未触碰文档不要求批量补写，触碰时顺手补齐。

```yaml
---
maintenance: living
status: blocked
statusNote: 等待上游契约确认
---
```

### 字段约定（正交职责，互不替代）

| 字段 | 回答的问题 | 受控取值 | 说明 |
| --- | --- | --- | --- |
| `maintenance` | 这份文档由谁负责保持现状正确？ | `frozen` / `living` / `normative` | 新建及实质改写文档必填：`frozen`=定格留档（只勘误不追更）；`living`=随代码或阶段进展同步更新；`normative`=长期约束（动相关代码前必读） |
| `status` | 这项方案或任务做完了没有？ | `open` / `partial` / `done` / `blocked` / `closed` | 计划与方案类文档使用；**只写受控词本身**，严禁混入表情、日期或叙述 |
| `statusNote` | 对当前状态的简短补充说明 | 非空单行文本 | `status` 为 `partial` 或 `blocked` 时必填；无补充则省略整行，不可留空字符串 |
| `authority` | 这份文档能否作为本仓开发依据？ | 缺省或 `reference` | 缺省即本仓权威；仅外来材料、个人笔记或外部调研标 `reference`（仅参考，不据此排期或改代码） |
| `projectLifecycle` | 整个项目当前处于什么推进状态？ | `active` / `maintenance` / `paused` / `frozen` | **仅项目状态主文档（`current.md`）使用**，与文档级 `maintenance` 正交：`active`=持续主线迭代（发正式版 ≠ 转维护）；`maintenance`=发布后观察维护（**非只读，不代表停止迭代**）；`paused`=外部阻塞暂缓（**非只读**）；`frozen`=整仓只读归档（**唯一**只读锁定态）。**AI 不得因发版或收口自行切换，须由萝卜SAMA当次明确决定** |
| `lifecycleNote` | 对项目生命周期状态的简短补充 | 非空单行文本 | `projectLifecycle` 为 `paused` 或 `frozen` 时必填；存在时须同时声明 `projectLifecycle`，不可为空字符串 |

- **判定顺序**：目录级参考/归档分区（如 `reference/`、`third-party/`、`archive/`、`deprecated/`）优先于单文件字段。外来参考材料如需升级为正式规范，必须按本规范完成内容改造后再移出，禁止只删 `authority` 的“假提级”。
- **豁免文件**：`AGENTS.md`、`CLAUDE.md`、`README.md`、`CHANGELOG.md`、`SKILL.md`、第三方原件与自动生成产物不加上述 frontmatter。
- **机械校验**：[仓库检查](../scripts/check-repo.sh)对 `docs/` 中的 Markdown 检查闭合分隔行、必填的 `maintenance`、上述六个键的唯一性、枚举与 `statusNote` / `lifecycleNote`。使用每行一个键的简单标量。旧切片与早期记录按脚本中的明确路径保留原字节。新增第三方原件或生成物若需豁免，随来源审查登记精确路径。

## 2. 三类文档入口与职责分离

| 入口角色 | 回答的问题 | 典型承载 |
| --- | --- | --- |
| **约束入口** | 动这块代码前不能违反什么红线与契约？ | 根 `AGENTS.md`、架构/领域 `normative` 专题 |
| **维护入口** | 当前做到哪一步、活跃阻塞与下一步是什么？ | `docs/status/current.md` |
| **接入入口** | 新增一类同类模块具体要改哪些文件与注册点？ | 复杂子系统的 Onboarding/接入清单（按需建立，不与红线混写） |

## 3. 代码与文档的 A / B / C 分级同步义务

| 分级 | 触发条件 | 必需同步动作 |
| --- | --- | --- |
| **A 级** | 改变架构分层、公开契约、安全/隐私边界、数据格式或他人按文档做事的方式 | 同批更新对应专题正文与 `docs/status/current.md`，涉及模块、上下游或验收范围时一并更新架构说明和图 |
| **B 级** | 推进既有计划进度、完成阶段验收或切换活跃阻塞 | 更新 `docs/status/current.md`，必要时补带日期的记录。若图中展示对应进度，同批同步节点、依据和提示 |
| **C 级** | 纯内部实现微调、局部修缺陷、不影响既有文档口径 | 仅写清晰的 Conventional Commit，不制造冗余文档改动 |

## 4. 纯导航索引、`deprecated/` 留档与方案写法

- **纯导航 `README.md`**：`docs/README.md` 及各子目录 `README.md` 仅承担导航职责（链接 + 简短标题），不在索引内堆叠长摘要、历史流水或易漂移的文档篇数；子目录已有独立 `README.md` 时，上级索引收敛为一行指针。
- **`deprecated/` 留档区**：已评估并明确决定不再实施、但保留了有价值实测数据或排错证据的方案，归入 `docs/deprecated/`（若尚未建立则按需新建）并标注 `status: closed` 与 `maintenance: frozen`，避免留在活跃规划目录误导后续会话。
- **方案与 ADR 写法**：
  - 待执行的实施计划直接给出唯一最优方案（不并列多方案推给执行者），写清**契约、边界、数据流与可验证验收标准**，不写死易过期的源码行号与整段改前改后代码；
  - ADR（架构决策记录）保持“结论前置 + 简述被否决替代方案及取舍理由”，防止后续重复踩坑。
- **坚守证据与测试底线**：文档中的验收口径必须与真实可执行测试/运行证据挂钩，严格区分静态检查、合成测试与真实环境验证，不以“静态复核”替代必要的运行测试。

## 5. 规划、历史与可检查的导航

- [开发计划](development-plan.md)维护阶段与完成标准。[专题地图](topics.md)用大专题、子专题主要归属和活跃工作三张表连接原切片、实现与验收。每个入口按文件与片段确定唯一主要归属。协同关系另列，勿重复登记。
- [当前状态](status/current.md)维护实际能力、顺位和阻塞。已发生的测量和决策按时间及身份归入[记录索引](status/README.md)。旧切片保留当时的证据，后续变化写入现行专题或[勘误](architecture/v0.1-notes.md)，不要改写历史身份。
- 文档从 [docs 索引](README.md)经 Markdown 链接可达。仓内链接使用相对路径和行内链接格式。章节使用 `#` 标题，跨文档长期引用可用独立的 `<a id="handoff"></a>` 锚点。路径含空格、括号时用 URL 编码。表格单元格内避免未编码的竖线。
- [架构说明](architecture/overview.md)给出调用顺序和职责。[离线图](architecture/architecture-map.html)在 `map-data` 中维护节点、适用范围、本地依据与关联。修改后复核两版调用与交付路径、搜索、详情、键盘关闭和窄屏布局。图中进度与状态页同步，不新增独立待办。
- [文档测试](../scripts/doccheck)随 `go test -count=1 ./...` 执行，检查本地文件与章节、索引可达性、专题归属、计划与状态链接、图数据及其引用。检查针对上述写法，不解析完整 Markdown 或 YAML，也不联网核实外部链接。语义、证据等级与实际交互仍需人工复核。命令见[本地验证](../CONTRIBUTING.md#本地验证)。
