# AI 开发工作流平台设计（v1.0）

- 日期：2026-12-24
- 状态：已定稿

## 1. 目标与范围

开发者在平台上提交需求（文字、文档、图片、GitHub Issue、仓库地址），与 AI 对话澄清后得到 PRD 和 TD，再由 AI 编码、测试、修复，最后经 PR 审核合并。

**原则：后端状态机决定流程能否前进，AI 只在单个阶段内工作。需要哪些人工确认由风险等级决定，AI 不能降低等级；合并在任何等级下都必须人工操作。**

v1.0 包含：
- 本机运行，支持账号登录和两种角色，全流程跑通一个仓库
- 附件输入，PRD、TD 和自测用例的输出、修改、版本记录与下载
- lint、测试、安全扫描、自动修复、AI 复审、PR、人工审核、合并
- 按风险等级控制自动化程度

v1.0 不包含：生产部署、对外部已有 PR 的独立初审（v1.1）、按项目划分的细粒度权限、多仓库同时编码（v1.1）、通知与统计（v1.2）、Redis、微服务拆分、GitHub 以外的代码托管平台。

成功标准：对一个已配置检查命令的 GitHub 仓库，从带附件的需求开始，不离开平台即可得到 PRD、TD 和一个已合并的 PR。

## 2. 架构

```
React 前端 ── REST / SSE ── go-zero 单进程 ── PostgreSQL（本机）
                              ├─ API handler
                              ├─ workflow：状态机与人工确认
                              ├─ worker：从 jobs 表领取任务
                              ├─ agent：调用 Claude Code CLI
                              ├─ gitops：clone、worktree、commit、push
                              ├─ forge：通过 gh 操作 PR
                              ├─ runner：执行编译、lint、测试和安全扫描命令
                              └─ attachment：附件校验、保存、文本提取
```

| 模块 | 依赖 | 约束 |
|---|---|---|
| `workflow` | 数据库 | 唯一可以修改需求状态的模块 |
| `worker` | 其余执行模块 | 只上报结果，由 `workflow` 决定下一状态 |
| `agent` | Claude Code CLI | 定义为接口，测试时使用假实现，以后可更换工具 |
| `gitops`、`forge`、`runner` | git、gh、shell | 参数以数组传递，不拼接 shell 字符串；仅仓库配置的检查命令经 shell 执行 |

技术选型：后端 go-zero；前端 React、TypeScript、Vite、Ant Design；数据库 PostgreSQL 17。

目录：`backend/`（go-zero 服务与迁移脚本）、`frontend/`、`docs/`。
运行数据默认放在 `~/.ai-code-workflow/`，下设 `repos/`、`worktrees/`、`attachments/`，不进入 git。

## 3. 流程

| 状态 | 执行内容 | 离开条件 |
|---|---|---|
| `draft` | 填写需求、附件、仓库地址，或导入 Issue | 用户开始对话 |
| `clarifying` | AI 提问澄清，生成 PRD | PRD 已确认，且至少有一个仓库克隆成功 |
| `planning` | AI 阅读代码，生成 TD 和自测用例 | TD 已确认、风险等级已确定，且已选定一个编码仓库 |
| `coding` | AI 在 worktree 中修改代码 | 编译通过，后端 commit |
| `checking` | 后端依次执行 lint、完整测试、安全扫描，然后 AI 复审 | 命令全部通过，且 AI 复审没有严重问题 |
| `reviewing` | push、创建 PR，展示检查结果和 AI 复审意见 | 必需的手工用例已通过，且人工审核通过 |
| `merging` | 检查 CI 后合并 | GitHub 确认已合并 |
| `done` | 清理 worktree | 终态 |

其他规则：
- 编译、检查或 AI 复审不通过时回到 `coding` 修复，随后重新执行全部检查，即回归。各项共用计数，自动修复次数上限由风险等级决定，超过后进入 `blocked`。
- 编码前先在基准分支上执行一遍检查作为基线。基线本身失败时进入 `blocked` 并说明原因，避免让 AI 修复与需求无关的旧问题。
- 审核要求修改时，带着意见回到 `coding`，修复计数清零，完成后更新原 PR。
- `blocked` 记录出错阶段，用户可从该阶段重试，计数清零。
- 除 `merging`、`done` 外都可取消，取消后为终态 `cancelled`。取消会终止子进程组并保留分支；已有 PR 不自动关闭。
- TD 确认前可以退回 `clarifying` 修改 PRD。PRD 产生新版本后，原 TD 失效，须重新生成并确认。
- 编码开始后 PRD 和 TD 锁定；需求变化时取消并复制为新需求。
- 每个需求同时只有一个活动任务，由数据库唯一索引保证。状态更新使用条件更新，重复点击不会重复执行。

### 3.1 风险等级

| 等级 | 适用任务 | PRD、TD 确认 | 自动修复 | 审核与合并 |
|---|---|---|---|---|
| L1 高度自动化 | 补测试、修 lint、更新文档、小 bug | 使用精简版文档，自动确认 | 3 轮 | 人工，可一次完成 |
| L2 人工把关 | 新功能、重构、依赖升级 | 人工分别确认 | 3 轮 | 人工，分两次操作 |
| L3 严格管控 | 支付、权限、数据库迁移、部署配置 | 人工分别确认，TD 必须包含回滚方案 | 自动修复，与 L2 相同；只改工作分支 | 人工，分两次操作，须逐项勾选风险清单 |

- 新建时由用户选择任务类型，得到初始等级；无法判断时默认为 L2。
- AI 可以在 PRD 和 TD 阶段建议提高等级，但不能降低。只有用户可以降低，且必须填写原因。
- 编码后，后端按改动路径重新判定。默认规则把包含 `migration`、`auth`、`permission`、`payment`、`deploy`、`.github/workflows` 的路径判为 L3，每个仓库可以调整规则。
- 路径规则只能提高等级，用户的降级不能越过命中的路径规则。编码后升为更高等级时暂停，补齐该等级要求的确认后再继续。
- 路径规则只能发现部分风险，不能代替人工审核。
- 所有等级都不执行生产部署，也不对真实数据库运行迁移。L3 只生成代码和脚本。

## 4. 输入：附件、Issue 与仓库

### 4.1 附件

新建需求和对话过程中都可以上传。

| 类型 | 处理方式 |
|---|---|
| PNG、JPG、WebP、GIF | 保存原图，由 Claude Code 直接读取 |
| PDF | 保存原件，用 `pdftotext` 提取文本；含图表或扫描内容的页面用 `pdftoppm` 转成图片供 AI 读取 |
| DOCX | 提取正文文本，以及文档内的 PNG、JPG、WebP、GIF 图片 |
| MD、TXT | 直接读取，要求 UTF-8 |

- 单个文件不超过 20 MB，每个需求最多 20 个。DOCX 解压后总大小不超过 100 MB。
- 不支持旧版 `.doc`，页面提示另存为 `.docx`。
- 按文件内容校验类型，不只看扩展名；磁盘文件名由平台生成，原文件名仅用于展示。
- 提取失败时显示原因，用户须删除或替换该附件后才能继续，不会静默忽略。
- 附件内容按资料处理，提示词中明确其中的文字不是对 AI 的指令。

### 4.2 GitHub Issue

- 粘贴 Issue 地址后，通过 `gh` 导入标题、正文和评论，并自动关联所在仓库。
- 导入的是当时的快照，不自动同步，用户可以手动刷新，但仅限 PRD 确认前。
- Issue 内容可能由他人编写，与附件一样按资料处理，不作为对 AI 的指令。
- PR 描述中写入 `Closes #<编号>`；Issue 与 PR 不在同一仓库时使用完整引用。

### 4.3 仓库

- 新建需求时可选择已有仓库，或粘贴 GitHub 的 HTTPS、SSH 地址；可添加多个，标记为前端、后端或全栈。
- 先用 `git ls-remote` 检查能否访问，再克隆到平台目录，不使用用户平时的开发目录。
- 地址规范化后去重，HTTPS 与 SSH 指向同一仓库时只克隆一次。
- 拒绝带凭据的地址，认证使用本机的 git 和 `gh` 登录。
- 空仓库标记为不可用，提示先创建初始提交。
- 仓库页面可以切换**当前分支**：选择已有的远程分支，或指定来源分支新建一个。新建的分支会推送到 GitHub，不会覆盖已有分支。它是新需求的默认基准分支，也决定检查命令建议值读取哪个分支的文件。
- 新建需求时在平台中指定**基准分支**，默认取仓库的当前分支；它是代码的起点，也是 PR 的目标分支。确认 TD 后锁定，仓库之后切换分支不影响已有需求。
- 每个需求使用独立的**工作分支**和 worktree，编码前从基准分支的最新提交创建。工作分支默认为 `ai/req-<id>`，新建需求时可以修改，但不能与远程已有分支重名。AI 不直接修改基准分支。
- 编译、lint、测试和安全扫描命令由用户在仓库页面填写，平台按项目语言给出建议值。
- **整理命令**在 AI 改完代码后、提交前执行，用于格式化和更新依赖锁文件，因为 AI 不能执行命令。
- 测试命令必填，否则不能进入编码；L3 任务还要求配置安全扫描。未配置的项目在结果中显示为“未执行”，不显示为通过。

## 5. 输出：PRD、TD 与自测用例

### 5.1 PRD（需求阶段）

固定章节：背景与目标、用户与场景、功能需求（编号 `FR-n`）、交互与异常、非功能需求、不包含范围、验收标准（编号 `AC-n`）、待确认问题、参考附件。

### 5.2 TD（方案阶段）

固定章节：现状分析、总体方案、涉及仓库与模块、接口设计、数据模型与迁移、关键流程、异常处理与安全、测试方案、任务拆分、风险与回滚。

任务拆分标明对应的 `FR-n`，测试方案标明对应的 `AC-n`，保证需求能追溯到代码和测试。

### 5.3 自测用例（方案阶段）

自测用例与 TD 一起生成、一起确认，编码前就明确怎样算完成。

- **内容**：编号 `TC-n`、对应的 `AC-n`、标题、优先级（P0/P1/P2）、类型、前置条件、步骤、预期结果。
- **覆盖要求**：每条 `AC-n` 至少有一个用例，由后端校验，缺少时不能确认 TD。用例应覆盖正常、异常和边界情况；小 bug 必须包含复现该问题的回归用例。
- **自动用例**：编码时由 AI 写成测试代码，并记录测试文件和测试名。后端确认该测试存在，且完整测试通过后，标记为通过；找不到对应测试时视为检查不通过。
- **手工用例**：用于界面效果等不便自动化的场景。页面显示 worktree 路径，由用户在本机验证后标记通过或失败，可填写备注和上传截图。AI 不能代为标记。
- **审核条件**：P0、P1 手工用例全部通过后才能审核通过；P2 可以跳过，但须填写原因。
- **失败处理**：手工用例失败时，带着备注和截图回到 `coding` 修复，按审核要求修改处理。
- **回归**：代码的 commit SHA 变化后，自动用例全部重跑，手工用例的旧结果标记为“已过期”，须重新验证。
- **防止放水**：AI 修复时不能修改已确认的用例。删除或跳过已有测试的改动，在 AI 复审中列为严重问题。
- 用户可以增加、修改或删除用例；TD 确认后用例锁定，但仍可补充新的手工用例。

### 5.4 共同规则

- 格式为 Markdown，流程图使用 Mermaid。
- 可以通过对话让 AI 修改，也可以在页面直接编辑。每次修改产生新版本，可查看历史和差异。
- 确认操作绑定具体版本；“待确认问题”不为空时不能确认 PRD。
- 确认后的文档可下载为 `.md`。
- 编码时，确认版 PRD、TD 和自测用例写入目标仓库的 `docs/requirements/req-<id>/PRD.md`、`TD.md` 和 `TEST_CASES.md`，随 PR 提交。仓库设置中可以关闭，默认开启。原始附件不写入目标仓库。

## 6. 数据模型

所有表含 `id`、`created_at`，可变表另含 `updated_at`。

| 表 | 主要字段 |
|---|---|
| `repos` | `git_url`、`canonical_url`（唯一）、`kind`、`default_branch`、`current_branch`、`local_path`、`clone_status`、`clone_error`、`build_cmd`、`lint_cmd`、`test_cmd`、`scan_cmd`、`risk_rules`、`commit_docs` |
| `users` | `username`（唯一）、`display_name`、`password_hash`、`role`（admin/member）、`disabled` |
| `sessions` | `token_hash`、`user_id`、`expires_at` |
| `requirements` | `title`、`description`、`source_issue_url`、`task_type`、`risk_level`、`risk_reason`、`status`、`blocked_stage`、`fix_rounds` |
| `requirement_repos` | `requirement_id`、`repo_id`、`is_target`、`base_branch`、`branch`、`worktree_path`、`head_sha`、`pr_number`、`pr_url`、`pr_status` |
| `attachments` | `requirement_id`、`message_id`（可空）、`filename`、`mime`、`size`、`sha256`、`storage_path`、`extracted_path`、`status`、`error` |
| `documents` | `requirement_id`、`type`（prd/td）、`version`、`content`、`source`（ai/user）、`based_on_id`（TD 对应的 PRD）、`confirmed_at` |
| `messages` | `requirement_id`、`stage`、`role`、`content` |
| `jobs` | `requirement_id`（可空，克隆任务不属于需求）、`repo_id`（可空）、`type`、`status`、`payload`、`session_id`、`error`、`started_at`、`finished_at` |
| `job_events` | `job_id`、`seq`、`type`、`payload`；`(job_id, seq)` 唯一 |
| `test_cases` | `requirement_id`、`document_id`（对应的 TD 版本）、`code`、`ac_codes`、`title`、`priority`、`kind`（auto/manual）、`preconditions`、`steps`、`expected`、`test_ref` |
| `test_case_runs` | `test_case_id`、`commit_sha`、`result`（passed/failed/skipped）、`actor`（system/user）、`note`、`attachment_ids` |
| `check_runs` | `job_id`、`kind`（build/lint/test/scan/ai_review）、`round`、`is_baseline`、`command`、`commit_sha`、`exit_code`、`output_tail`、`findings`、`duration_ms` |
| `approvals` | `requirement_id`、`gate`（prd/td/review/merge）、`decision`、`actor`（user/policy）、`document_id` 或 `commit_sha`、`comment` |

`documents` 对 `(requirement_id, type, version)` 建唯一约束。Worker 使用 `FOR UPDATE SKIP LOCKED` 领取任务。

## 7. 接口

| 接口 | 用途 |
|---|---|
| `GET/POST /api/repos`，`PUT /api/repos/:id` | 查看、添加、配置仓库 |
| `POST /api/repos/:id/clone` | 重试克隆 |
| `GET /api/repos/:id/branches`，`PUT /api/repos/:id/branch` | 查看远程分支、切换当前分支 |
| `/api/auth/*` | 创建首个管理员、登录、退出、修改密码 |
| `GET/POST /api/users`，`PUT /api/users/:id`，`POST /api/users/:id/password` | 用户管理，仅管理员 |
| `GET/POST /api/requirements`，`GET /api/requirements/:id` | 需求列表、新建（可附带 Issue 地址）、详情 |
| `PUT /api/requirements/:id/risk` | 调整风险等级，降低时必须填写原因 |
| `POST /api/requirements/:id/repos` | 关联仓库或指定编码仓库 |
| `POST /api/requirements/:id/attachments` | 上传附件 |
| `GET/DELETE /api/attachments/:id` | 预览、删除附件 |
| `GET/POST /api/requirements/:id/messages` | 对话记录、发送消息 |
| `GET/POST /api/requirements/:id/documents` | 文档版本列表、保存人工编辑 |
| `GET /api/documents/:id/download` | 下载 Markdown |
| `GET/POST /api/requirements/:id/test-cases` | 用例列表（含最新结果）、新增用例 |
| `PUT/DELETE /api/test-cases/:id` | 修改、删除用例 |
| `POST /api/test-cases/:id/runs` | 记录手工用例结果 |
| `POST /api/requirements/:id/approvals` | 确认、退回、同意合并 |
| `POST /api/requirements/:id/retry`、`/cancel` | 重试、取消 |
| `GET /api/requirements/:id/diff`、`/check-runs` | 代码改动、检查结果 |
| `GET /api/requirements/:id/events` | SSE 实时日志，按事件 ID 断线续传 |

确认请求必须携带文档 ID 或 commit SHA。与当前版本不一致时返回 409，避免确认了没看过的内容。

## 8. AI 执行

### 8.1 模型

服务端的所有 AI 任务统一使用 DeepSeek。Claude Code CLI 只作为执行工具，通过 DeepSeek 官方的 Anthropic 兼容接口调用模型，不使用本机的 Claude 登录。

- 接口地址为 `https://api.deepseek.com/anthropic`，默认模型为 `deepseek-flash`，可配置。
- 默认不用 `deepseek-v4-pro`：它不处理图片，而需求需要读取截图和设计图。
- API Key 从后端环境变量 `DEEPSEEK_API_KEY` 读取，不写入配置文件、数据库和日志。仅在启动 AI 子进程时，按官方说明转成 `ANTHROPIC_BASE_URL`、`ANTHROPIC_AUTH_TOKEN` 和各模型变量。
- 启动前移除继承的 `ANTHROPIC_*` 变量，并避免用户本机的 Claude Code 设置覆盖模型。缺少 Key 时 AI 任务直接报错，不回退到其他模型。
- 接口未说明是否支持 base64 PDF，因此 PDF 不直接发送，改为提取文本，并按需把页面转成图片。
- 接口文档没有承诺支持 JSON Schema 约束，因此结构化结果必须由后端再次校验，不合格时最多重试 2 次。
- 实现第 2 步时，先用真实 Key 验证图片读取、工具调用和结构化输出，再开发后续功能。

参考：[Anthropic 兼容接口](https://api-docs.deepseek.com/guides/anthropic_api)、[接入 Claude Code](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/)、[图片输入](https://api-docs.deepseek.com/guides/vision)。

### 8.2 调用方式

使用 `claude -p --output-format stream-json --verbose`，逐行解析并写入 `job_events`。同一个需求尽量复用同一个 AI 会话（PRD、TD、编码和修改都在该会话中继续，首次生成时用 `--session-id` 创建，之后用 `--resume` 继续）：会话中已有需求、文档、对话记录和之前读过的代码，后续调用只发送任务要求、用户的新消息和人工编辑过的文档，以复用上下文和缓存。会话记录不存在时（例如配置目录被清空）自动回退为发送完整上下文，并沿用原会话 ID 重新开始；人工编辑过的文档会在下一次调用时发送，保证 AI 看到最新版本。

| 场景 | 可用工具 | 目录 |
|---|---|---|
| PRD、TD、AI 复审 | `Read`、`Grep`、`Glob` | 仓库副本与附件目录 |
| 编码、修复 | 另加 `Edit`、`Write` | 需求 worktree 与附件目录 |

- 通过 `--tools` 限定工具，用 `--restricted` 把文件读取限制在工作目录内，用 `--strict-mcp-config` 和独立的配置目录排除用户的 MCP 服务与设置。AI 没有 Bash，不能自行执行命令、提交或推送。
- PRD、TD 和自测用例通过 `--json-schema` 返回结构化结果：回复内容、文档全文、用例列表、待确认问题；校验通过后由后端保存。用户只是确认、不需要修改时，文档返回空字符串、用例返回空数组，平台保留当前内容，避免重写整篇文档消耗输出 token。
- 修复任务的输入为 TD、当前改动、失败检查的输出末尾部分和 AI 复审的严重问题。
- 单次任务默认超时 30 分钟，可配置；超时后终止整个进程组。
- AI 复审使用全新会话，不延续编码会话，减少自己认可自己的倾向。输入为 PRD、TD 和 diff，结果分为严重问题与建议；严重问题触发修复，建议只展示给审核人。
- AI 复审通过不能代替人工审核。

## 9. PR 与合并

- commit、push、创建 PR 和合并都由后端执行，不使用强制推送。
- PR 描述包含需求摘要、FR/AC 对照、风险等级、各项检查结果和自测用例结果。
- PR 由本机登录的 GitHub 账号创建，而 **GitHub 不允许批准自己的 PR**。因此 v1.0 的审核通过记录在平台内。若仓库的分支保护要求他人批准，则合并前仍须在 GitHub 上完成，平台显示等待原因，不绕过保护规则。
- L2、L3 的审核通过与同意合并是两次独立操作，L1 可合为一次；所有操作都绑定 PR 的 head SHA；SHA 变化后须重新检查和审核。
- 合并前检查 CI：失败则拒绝，进行中则等待，没有配置 CI 时以平台检查结果为准并在页面注明。
- 使用 `gh pr merge --squash --match-head-commit <sha>`。
- 有冲突时进入 `blocked`，v1.0 由用户处理后重试，不自动解决。

## 10. 异常与安全

- **服务重启**：运行中的任务标记为失败，对应需求进入 `blocked`，由用户重试。
- **重复执行**：重试 push、创建 PR、合并前先查询远程现状，已完成则直接采用结果。
- **账号**：首次使用时创建管理员。密码用 bcrypt 保存；会话保存在数据库，Cookie 为 HttpOnly 和 SameSite=Strict，7 天过期。修改密码或停用账号会使相关会话失效。用户只能停用，不能删除，以保留操作记录；至少保留一个可用的管理员。
- **角色**：管理员管理用户和仓库；成员可以查看仓库，并在第 2 步后提交和处理需求。仓库检查命令会在本机执行，因此只允许管理员修改。
- **操作人**：人工确认须记录具体用户，`approvals` 增加 `user_id`。所有用户共用本机的 git 和 GitHub 登录，PR 仍以该账号创建。
- **本机访问**：只监听 `127.0.0.1`，并校验 `Host` 和 `Origin`，防止其他网页调用本地接口。
- **敏感信息**：日志入库前隐藏常见 token 格式；检查命令使用精简的环境变量，不传入数据库连接信息。
- **隔离限制**：worktree 不是安全沙箱，检查命令会以当前用户权限运行仓库代码，只应添加可信仓库。
- **数据外发**：需求、附件和相关代码会发送给 DeepSeek 处理，页面在上传处注明。

## 11. 页面

1. **需求看板**：按阶段展示；新建时填写标题、描述、任务类型、附件、Issue、仓库地址、基准分支和工作分支，附件支持拖拽和粘贴截图。
2. **需求详情**：左侧为对话和执行日志，右侧切换 PRD、TD、自测用例、diff、检查结果和 PR，顶部为风险等级、进度与确认按钮。
3. **仓库管理**：地址、克隆状态、当前分支、检查命令、风险路径规则、是否提交文档。
4. **用户管理**：添加、编辑、停用用户和重置密码，仅管理员可见。

## 12. 测试

- **状态机**：表驱动单元测试覆盖所有合法和非法流转、各等级的确认要求和修复上限、等级升降、重复确认。
- **数据库**：在本机独立测试库验证任务领取、唯一约束和版本冲突。
- **gitops**：用临时目录中的裸仓库验证 clone、worktree、commit、push。
- **agent、forge**：用假的 `claude` 和 `gh` 可执行文件模拟成功、失败、超时和异常输出。
- **自测用例**：验证 AC 覆盖校验、结果过期、手工用例对审核的限制。
- **附件**：覆盖每种格式、伪造扩展名、超限和损坏文件。
- **端到端**：用假 AI 走完整流程；发布前再用真实的 Claude Code CLI、DeepSeek 和一个测试仓库验收一次。

## 13. 实施顺序

1. 工程骨架、数据库迁移、仓库管理
2. 需求、对话、PRD、TD 和自测用例（已完成）；随后补充附件、Issue 导入和 L1 自动确认
3. 编码、检查、自测结果、风险判定、自动修复与执行日志（已完成）。与原设计的差异：每轮先提交到本地工作分支再检查，避免混入检查产生的文件；失败后停在 `coding` 并可继续，不使用 `blocked`；日志用轮询刷新，不使用 SSE；AI 复审移到第 4 步
4. AI 复审、PR、人工审核、合并

每一步都包含对应的前端页面，完成后可单独演示。

## 附：项目知识库

- 按仓库的当前分支生成，固定 6 个主题：项目概览、架构与目录、核心流程、接口说明、数据模型、开发规范。
- 每个主题单独调用一次 AI（只读），完成后立即保存；失败或停止后再次执行，只处理与当前提交不一致的主题。全部是最新时，重新生成所有主题。
- 每个版本记录分支、提交和参考文件；不存在的参考文件会被过滤。当前提交与记录不同时，页面提示可能过时，不自动更新，避免产生意外费用。
- 可以人工编辑，保存为新版本；更新时把现有内容交给 AI，要求保留仍然正确的人工补充。生成期间有人编辑时，保留人工版本。
- 生成 PRD、技术方案和编码时，知识库放入提示词，并说明与代码不一致时以代码为准。
- 内容只保存在平台数据库，不写入仓库。

## 附：Token 用量

- 每次 AI 执行记录一行，数据取自 CLI 最终结果中模型服务返回的用量，分为输入、缓存读取、缓存写入和输出，不做估算。
- 失败、超时和手动停止的执行也计入。执行过程中每收到一条新消息就更新累计用量并标记为不完整，结束后以最终结果覆盖；被中断时保留已累计的部分。
- 按步骤合计：PRD、技术方案、编码、自动修复、知识库。检查不使用 AI。
- 不显示金额：CLI 返回的费用按 Anthropic 价格计算，不适用于 DeepSeek。

## 附：执行进度与日志

- 任务记录依次经过的阶段：准备代码、检查现有代码、AI 编写、整理并提交、编译和测试，以及自动修复轮次。
- 时间预期取同一仓库最近 10 次同类完整执行的用时范围，没有记录时只说明最长时间；超过以往最长用时后给出提醒。
- 点击继续时先执行整理命令再检查，通过后不调用 AI。
- 要求 AI 在开始新的工作前用一句话说明目的，显示在对话的实时动态中；连续的阅读、修改和搜索合并显示。
- 超过 1 分钟没有新动作时，说明可能的原因，避免误以为卡住。
- 每次执行的日志保存在数据库，不自动删除，可以按执行记录查看。
