# ai-code-workflow

**在本机运行的 AI 开发工作流平台：提交一个需求，由 AI 协助完成方案、编码、测试和 PR，关键节点由人确认。**

直接让 AI 写代码，常见的问题是需求没说清、改动难以追溯、测试没跑就提交。本项目把开发过程拆成固定的阶段，由后端控制能否进入下一步：AI 负责执行，人负责决定。

> **项目状态：开发中。** 目前可以从需求走到合并 PR。下文的完整流程是 v1.0 的目标，进度见[开发进度](#开发进度)。

## 工作流程

```mermaid
flowchart LR
    A[需求 / Issue<br/>文档 / 图片] --> B[AI 对话澄清<br/>生成 PRD]
    B --> C{确认 PRD}
    C --> D[AI 生成 TD<br/>和自测用例]
    D --> E{确认 TD}
    E --> F[AI 在独立分支<br/>写代码]
    F --> G[lint / 测试<br/>安全扫描 / AI 复审]
    G -- 不通过 --> F
    G -- 通过 --> H[创建 PR]
    H --> I{人工审核}
    I -- 要求修改 --> F
    I -- 通过 --> J[合并]
```

每个需求会产出三份文档，默认随 PR 提交到目标仓库：

| 文档 | 内容 |
|---|---|
| PRD | 背景、功能需求、验收标准 |
| TD | 技术方案、接口与数据设计、任务拆分、风险与回滚 |
| 自测用例 | 每条验收标准对应的自动或手工用例 |

## 哪些事可以交给 AI

平台按风险决定自动化程度。**无论哪个等级，合并都必须由人操作，平台也不执行生产部署。**

| 等级 | 适用任务 | 处理方式 |
|---|---|---|
| L1 | 补测试、修 lint、更新文档、小 bug | 方案自动确认，人工审核后合并 |
| L2 | 新功能、重构、依赖升级 | 人工确认 PRD 和 TD，再审核、合并 |
| L3 | 支付、权限、数据库迁移、部署配置 | 在 L2 基础上，须有回滚方案，评审时必须确认风险 |

如果实际改动碰到了支付、权限等敏感路径，等级会自动提高。

## 开发进度

- [x] **第 1 步**：工程骨架、数据库迁移、仓库管理、用户管理
- [x] **第 2 步**：需求、AI 对话、PRD、TD 和自测用例
- [ ] **第 2 步补充**：附件、GitHub Issue 导入、L1 自动确认
- [x] **第 3 步**：AI 编码、自动检查与修复、执行日志
- [x] **项目知识库**：为已有项目生成 6 个主题的文档，可编辑，生成 PRD、技术方案和代码时自动参考
- [x] **Token 用量统计**：按需求、技术方案、编码、自动修复和知识库分别统计
- [x] **控制 token 用量**：同一个需求复用同一个 AI 会话（PRD、TD、编码和修改都在该会话中继续），后续只发送新消息和变化的内容，没有修改时不需要重写文档和用例；会话上下文达到上限时自动新开会话，并带上之前的进展摘要；较大的全栈需求分后端、前端两步编写，两步使用不同会话；对话历史、知识库和检查失败输出只保留必要内容，过长的文档会截断；可以随时暂停，继续时接着原来的会话；AI 写代码时可以自己运行检查；每次执行有 token 上限（默认 100 万，只计非缓存的输入和输出，`AI.MaxTokens`）；检查失败但没有说明原因时直接提示用户
- [x] **自动化用例**：默认生成使用 mock 数据的数据驱动测试脚本，由仓库的测试命令执行，不消耗 token；只有必须由人判断的才是手工用例
- [x] **测试用例执行情况**：按需求查看用例的当前结果和每次执行的记录，测试失败时标出对应的用例
- [x] **执行进度**：显示当前步骤、AI 的实时动态和下一步要做什么；每次执行的日志永久保存，可随时查看
- [x] **第 4 步**：AI 复审、PR、人工审核与合并

现在可以使用的功能：添加 GitHub 仓库并自动克隆、切换或新建分支、配置检查命令与风险路径规则；提交需求并指定分支，与 AI 对话生成 PRD、TD 和自测用例，人工编辑与确认；确认后由 AI 在独立分支写代码、运行检查并自动修复，查看代码改动和标记手工用例，也可以随时把当前代码提交并推送到工作分支，在本地拉取查看；检查通过后自动进行 AI 复审，发现严重问题时自动修改并重新复审（最多 2 轮），人工评审后推送分支并提交 PR，可以选择合并到哪个分支，CI 通过后合并（使用本机 `gh` 的 GitHub 登录，推送和合并只在点击按钮后执行）；创建账号、分配管理员或成员角色、停用账号。

## 快速开始

### 环境要求

- Go 1.26、Node.js 22、pnpm、git
- Claude Code CLI（`claude` 命令），以及 [DeepSeek API Key](https://platform.deepseek.com/api_keys)，用于 AI 功能
- [GitHub CLI](https://cli.github.com)（`gh` 命令），并已执行 `gh auth login`，用于提交和合并 PR
- 本机正在运行的 PostgreSQL 17，当前系统用户可以免密连接并创建数据库

目前只在 macOS 上验证过。

### 启动

```bash
git clone https://github.com/itzujun/ai-code-workflow.git
cd ai-code-workflow
make db    # 首次运行：创建开发库和测试库
export DEEPSEEK_API_KEY=你的key   # 不设置也能启动，但不能使用 AI
make api   # 启动后端，自动执行数据库迁移
```

在另一个终端启动前端：

```bash
make web
```

然后打开 <http://localhost:5173>，首次使用时先创建管理员，再点击“添加仓库”。访问私有仓库时使用本机已有的 git 登录，不需要在平台里填写 token。

### 常用命令

| 命令 | 用途 |
|---|---|
| `make db` | 创建数据库，已存在则跳过 |
| `make api` | 启动后端，地址为 `127.0.0.1:8888` |
| `make web` | 安装依赖并启动前端，地址为 `localhost:5173` |
| `make test` | 运行后端和前端测试，需要先执行 `make db` |
| `make build` | 构建后端和前端 |

### 配置

后端配置在 [`backend/etc/workflow.yaml`](backend/etc/workflow.yaml)：

| 配置项 | 说明 |
|---|---|
| `DataSource` | PostgreSQL 连接地址 |
| `DataDir` | 运行数据目录，留空时为 `~/.ai-code-workflow` |
| `AllowedOrigins` | 允许访问后端的前端地址 |
| `Worker.Concurrency` | 同时执行的后台任务数 |
| `Worker.CloneTimeout` | 单次克隆的超时时间 |
| `Worker.CheckTimeout` | 单条检查命令的超时时间 |
| `AI.Model` | 使用的模型，默认 `deepseek-flash` |
| `AI.Timeout` | 单次 AI 任务的超时时间 |
| `AI.ContextLimit` | 单个 AI 会话的上下文上限（token），默认 12 万，达到后自动新开会话；0 表示不限制 |
| `AI.MaxTokens` | 每次执行最多使用的 token，默认 100 万，只计非缓存的输入和输出，达到后暂停等你决定；0 表示不限制 |

运行测试时可以用环境变量 `TEST_DATABASE_URL` 指定其他测试库。

## 技术方案

| 部分 | 选型 |
|---|---|
| 后端 | Go、go-zero |
| 前端 | React、TypeScript、Vite、Ant Design |
| 数据库与任务队列 | PostgreSQL |
| AI | Claude Code CLI 作为执行工具，模型使用 DeepSeek |

```
backend/
  workflow.api         接口定义
  migrations/          数据库迁移，启动时自动执行
  internal/
    handler/ logic/    HTTP 接口与业务逻辑
    store/             数据读写与任务领取
    auth/ middleware/  密码、会话与访问控制
    worker/            后台任务执行
    pipeline/ agent/   AI 各阶段的任务与 Claude Code 调用
    gitops/ giturl/    git 操作与仓库地址校验
    checks/ detect/    执行检查命令、检查命令建议
frontend/
  src/requirements/    需求、对话与文档页面
  src/repos/           仓库管理页面
  src/users/ auth/     用户管理与登录页面
docs/superpowers/
  specs/               设计文档
  plans/               实施计划
```

测试代码与被测代码放在一起。完整设计见[设计文档](docs/superpowers/specs/2026-12-24-ai-code-workflow-design.md)。

## 安全说明

- **只在本机使用**：服务只监听 `127.0.0.1`。登录功能用于区分操作人和权限，不代表可以暴露到局域网或公网。
- **共用 GitHub 身份**：所有平台用户共用本机的 git 和 GitHub 登录。
- **只添加可信仓库**：编译和测试命令（包括 AI 编写的测试）会以当前用户的权限运行，没有沙箱隔离。
- **数据会发送给模型服务**：提交需求后，需求、对话和相关代码会发送给 DeepSeek 处理。
