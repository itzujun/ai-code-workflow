# AI 开发工作流平台设计（v1.0）

- 日期：2026-12-24
- 状态：待审阅

## 1. 目标与范围

开发者在平台上提交需求（文字、文档、图片、仓库地址），与 AI 对话澄清后得到 PRD 和 TD，再由 AI 编码、测试、修复，最后经 PR 审核合并。

**原则：后端状态机决定流程能否前进，AI 只在单个阶段内工作，人工确认不可跳过。**

v1.0 包含：
- 本机单人使用，全流程跑通一个仓库
- 附件输入，PRD 和 TD 输出、修改、版本记录与下载
- 自动测试、最多 3 轮自动修复、PR、审核、合并

v1.0 不包含：账号与权限、多仓库同时编码（v1.1）、通知与统计（v1.2）、Redis、微服务拆分、GitHub 以外的代码托管平台。

成功标准：对一个有测试命令的 GitHub 仓库，从带附件的需求开始，不离开平台即可得到 PRD、TD 和一个已合并的 PR。

## 2. 架构

```
React 前端 ── REST / SSE ── go-zero 单进程 ── PostgreSQL（本机）
                              ├─ API handler
                              ├─ workflow：状态机与人工确认
                              ├─ worker：从 jobs 表领取任务
                              ├─ agent：调用 Claude Code CLI
                              ├─ gitops：clone、worktree、commit、push
                              ├─ forge：通过 gh 操作 PR
                              ├─ runner：执行编译和测试命令
                              └─ attachment：附件校验、保存、文本提取
```

| 模块 | 依赖 | 约束 |
|---|---|---|
| `workflow` | 数据库 | 唯一可以修改需求状态的模块 |
| `worker` | 其余执行模块 | 只上报结果，由 `workflow` 决定下一状态 |
| `agent` | Claude Code CLI | 定义为接口，测试时使用假实现，以后可更换工具 |
| `gitops`、`forge`、`runner` | git、gh、shell | 参数以数组传递，不拼接 shell 字符串；仅仓库配置的编译和测试命令经 shell 执行 |

技术选型：后端 go-zero；前端 React、TypeScript、Vite、Ant Design；数据库 PostgreSQL 17。

目录：`backend/`（go-zero 服务与迁移脚本）、`frontend/`、`docs/`。
运行数据默认放在 `~/.ai-code-workflow/`，下设 `repos/`、`worktrees/`、`attachments/`，不进入 git。

## 3. 流程

| 状态 | 执行内容 | 离开条件 |
|---|---|---|
| `draft` | 填写需求、附件、仓库地址 | 用户开始对话 |
| `clarifying` | AI 提问澄清，生成 PRD | 人工确认 PRD，且至少有一个仓库克隆成功 |
| `planning` | AI 阅读代码，生成 TD | 人工确认 TD，且已选定一个编码仓库 |
| `coding` | AI 在 worktree 中修改代码 | 编译通过，后端 commit |
| `testing` | 后端执行完整测试命令 | 退出码为 0 |
| `reviewing` | push、创建 PR、AI 预审 | 人工审核通过 |
| `merging` | 检查 CI 后合并 | GitHub 确认已合并 |
| `done` | 清理 worktree | 终态 |

其他规则：
- 编译或测试失败时回到 `coding` 修复，随后重新执行完整测试，即回归。编译与测试共用计数，自动修复最多 3 轮，之后进入 `blocked`。
- 审核要求修改时，带着意见回到 `coding`，修复计数清零，完成后更新原 PR。
- `blocked` 记录出错阶段，用户可从该阶段重试，计数清零。
- 除 `merging`、`done` 外都可取消，取消后为终态 `cancelled`。取消会终止子进程组并保留分支；已有 PR 不自动关闭。
- TD 确认前可以退回 `clarifying` 修改 PRD。PRD 产生新版本后，原 TD 失效，须重新生成并确认。
- 编码开始后 PRD 和 TD 锁定；需求变化时取消并复制为新需求。
- 每个需求同时只有一个活动任务，由数据库唯一索引保证。状态更新使用条件更新，重复点击不会重复执行。

## 4. 输入：附件与仓库

### 4.1 附件

新建需求和对话过程中都可以上传。

| 类型 | 处理方式 |
|---|---|
| PNG、JPG、WebP、GIF | 保存原图，由 Claude Code 直接读取 |
| PDF | 保存原件，由 Claude Code 直接读取；同时用 `pdftotext` 提取文本供页面预览 |
| DOCX | 提取正文文本，以及文档内的 PNG、JPG、WebP、GIF 图片 |
| MD、TXT | 直接读取，要求 UTF-8 |

- 单个文件不超过 20 MB，每个需求最多 20 个。DOCX 解压后总大小不超过 100 MB。
- 不支持旧版 `.doc`，页面提示另存为 `.docx`。
- 按文件内容校验类型，不只看扩展名；磁盘文件名由平台生成，原文件名仅用于展示。
- 提取失败时显示原因，用户须删除或替换该附件后才能继续，不会静默忽略。
- 附件内容按资料处理，提示词中明确其中的文字不是对 AI 的指令。

### 4.2 仓库

- 新建需求时可选择已有仓库，或粘贴 GitHub 的 HTTPS、SSH 地址；可添加多个，标记为前端、后端或全栈。
- 先用 `git ls-remote` 检查能否访问，再克隆到平台目录，不使用用户平时的开发目录。
- 地址规范化后去重，HTTPS 与 SSH 指向同一仓库时只克隆一次。
- 拒绝带凭据的地址，认证使用本机的 git 和 `gh` 登录。
- 空仓库标记为不可用，提示先创建初始提交。
- 每个需求使用独立分支 `ai/req-<id>` 和独立 worktree，编码前从最新的默认分支创建。
- 编译和测试命令由用户在仓库页面填写。测试命令必填，否则不能进入编码。

## 5. 输出：PRD 与 TD

### 5.1 PRD（需求阶段）

固定章节：背景与目标、用户与场景、功能需求（编号 `FR-n`）、交互与异常、非功能需求、不包含范围、验收标准（编号 `AC-n`）、待确认问题、参考附件。

### 5.2 TD（方案阶段）

固定章节：现状分析、总体方案、涉及仓库与模块、接口设计、数据模型与迁移、关键流程、异常处理与安全、测试方案、任务拆分、风险与回滚。

任务拆分标明对应的 `FR-n`，测试方案标明对应的 `AC-n`，保证需求能追溯到代码和测试。

### 5.3 共同规则

- 格式为 Markdown，流程图使用 Mermaid。
- 可以通过对话让 AI 修改，也可以在页面直接编辑。每次修改产生新版本，可查看历史和差异。
- 确认操作绑定具体版本；“待确认问题”不为空时不能确认 PRD。
- 确认后的文档可下载为 `.md`。
- 编码时，确认版 PRD 和 TD 写入目标仓库的 `docs/requirements/req-<id>/PRD.md` 和 `TD.md`，随 PR 提交。仓库设置中可以关闭，默认开启。原始附件不写入目标仓库。

## 6. 数据模型

所有表含 `id`、`created_at`，可变表另含 `updated_at`。

| 表 | 主要字段 |
|---|---|
| `repos` | `git_url`、`canonical_url`（唯一）、`kind`、`default_branch`、`local_path`、`clone_status`、`clone_error`、`build_cmd`、`test_cmd`、`commit_docs` |
| `requirements` | `title`、`description`、`status`、`blocked_stage`、`fix_rounds` |
| `requirement_repos` | `requirement_id`、`repo_id`、`is_target`、`branch`、`worktree_path`、`head_sha`、`pr_number`、`pr_url`、`pr_status` |
| `attachments` | `requirement_id`、`message_id`（可空）、`filename`、`mime`、`size`、`sha256`、`storage_path`、`extracted_path`、`status`、`error` |
| `documents` | `requirement_id`、`type`（prd/td）、`version`、`content`、`source`（ai/user）、`based_on_id`（TD 对应的 PRD）、`confirmed_at` |
| `messages` | `requirement_id`、`stage`、`role`、`content` |
| `jobs` | `requirement_id`（可空，克隆任务不属于需求）、`repo_id`（可空）、`type`、`status`、`payload`、`session_id`、`error`、`started_at`、`finished_at` |
| `job_events` | `job_id`、`seq`、`type`、`payload`；`(job_id, seq)` 唯一 |
| `test_runs` | `job_id`、`round`、`command`、`commit_sha`、`exit_code`、`output_tail`、`duration_ms` |
| `approvals` | `requirement_id`、`gate`（prd/td/review/merge）、`decision`、`document_id` 或 `commit_sha`、`comment` |

`documents` 对 `(requirement_id, type, version)` 建唯一约束。Worker 使用 `FOR UPDATE SKIP LOCKED` 领取任务。

## 7. 接口

| 接口 | 用途 |
|---|---|
| `GET/POST /api/repos`，`PUT /api/repos/:id` | 查看、添加、配置仓库 |
| `POST /api/repos/:id/clone` | 重试克隆 |
| `GET/POST /api/requirements`，`GET /api/requirements/:id` | 需求列表、新建、详情 |
| `POST /api/requirements/:id/repos` | 关联仓库或指定编码仓库 |
| `POST /api/requirements/:id/attachments` | 上传附件 |
| `GET/DELETE /api/attachments/:id` | 预览、删除附件 |
| `GET/POST /api/requirements/:id/messages` | 对话记录、发送消息 |
| `GET/POST /api/requirements/:id/documents` | 文档版本列表、保存人工编辑 |
| `GET /api/documents/:id/download` | 下载 Markdown |
| `POST /api/requirements/:id/approvals` | 确认、退回、同意合并 |
| `POST /api/requirements/:id/retry`、`/cancel` | 重试、取消 |
| `GET /api/requirements/:id/diff`、`/test-runs` | 代码改动、测试结果 |
| `GET /api/requirements/:id/events` | SSE 实时日志，按事件 ID 断线续传 |

确认请求必须携带文档 ID 或 commit SHA。与当前版本不一致时返回 409，避免确认了没看过的内容。

## 8. AI 执行

使用 `claude -p --output-format stream-json --verbose`，逐行解析并写入 `job_events`。同一阶段的后续对话用 `--resume` 延续会话。

| 场景 | 可用工具 | 目录 |
|---|---|---|
| PRD、TD、AI 预审 | `Read`、`Grep`、`Glob` | 仓库副本与附件目录 |
| 编码、修复 | 另加 `Edit`、`Write` | 需求 worktree 与附件目录 |

- 通过 `--tools` 限定工具，用 `--strict-mcp-config` 排除用户的 MCP 服务。AI 没有 Bash，不能自行执行命令、提交或推送。
- PRD 和 TD 通过 `--json-schema` 返回结构化结果：回复内容、文档全文、待确认问题；校验通过后由后端保存。
- 修复任务的输入为 TD、当前改动和测试输出末尾部分。
- 单次任务默认超时 30 分钟，可配置；超时后终止整个进程组。
- AI 预审只给出意见，不影响人工审核结果。

## 9. PR 与合并

- commit、push、创建 PR 和合并都由后端执行，不使用强制推送。
- PR 描述包含需求摘要、FR/AC 对照和测试结果。
- PR 由本机登录的 GitHub 账号创建，而 **GitHub 不允许批准自己的 PR**。因此 v1.0 的审核通过记录在平台内。若仓库的分支保护要求他人批准，则合并前仍须在 GitHub 上完成，平台显示等待原因，不绕过保护规则。
- 审核通过与同意合并是两次独立操作，都绑定 PR 的 head SHA；SHA 变化后须重新测试和审核。
- 合并前检查 CI：失败则拒绝，进行中则等待，没有配置 CI 时以平台测试结果为准并在页面注明。
- 使用 `gh pr merge --squash --match-head-commit <sha>`。
- 有冲突时进入 `blocked`，v1.0 由用户处理后重试，不自动解决。

## 10. 异常与安全

- **服务重启**：运行中的任务标记为失败，对应需求进入 `blocked`，由用户重试。
- **重复执行**：重试 push、创建 PR、合并前先查询远程现状，已完成则直接采用结果。
- **本机访问**：只监听 `127.0.0.1`，并校验 `Host` 和 `Origin`，防止其他网页调用本地接口。
- **敏感信息**：日志入库前隐藏常见 token 格式；编译和测试命令使用精简的环境变量，不传入数据库连接信息。
- **隔离限制**：worktree 不是安全沙箱，编译和测试会以当前用户权限运行仓库代码，只应添加可信仓库。
- **数据外发**：需求、附件和相关代码会发送给 Claude 处理，页面在上传处注明。

## 11. 页面

1. **需求看板**：按阶段展示；新建时填写标题、描述、附件和仓库地址，附件支持拖拽和粘贴截图。
2. **需求详情**：左侧为对话和执行日志，右侧切换 PRD、TD、diff、测试结果和 PR，顶部为进度与确认按钮。
3. **仓库管理**：地址、克隆状态、编译和测试命令、是否提交文档。

## 12. 测试

- **状态机**：表驱动单元测试覆盖所有合法和非法流转、修复上限、重复确认。
- **数据库**：在本机独立测试库验证任务领取、唯一约束和版本冲突。
- **gitops**：用临时目录中的裸仓库验证 clone、worktree、commit、push。
- **agent、forge**：用假的 `claude` 和 `gh` 可执行文件模拟成功、失败、超时和异常输出。
- **附件**：覆盖每种格式、伪造扩展名、超限和损坏文件。
- **端到端**：用假 AI 走完整流程；发布前再用真实 Claude Code 和一个测试仓库验收一次。

## 13. 实施顺序

1. 工程骨架、数据库迁移、仓库管理
2. 需求、附件、对话、PRD 和 TD
3. 编码、测试、自动修复与实时日志
4. PR、审核、合并

每一步都包含对应的前端页面，完成后可单独演示。
