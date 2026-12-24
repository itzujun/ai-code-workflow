# ai-code-workflow

本机运行的 AI 开发工作流平台：从需求到 PRD、TD、编码、测试、评审和合并。

- 设计：[docs/superpowers/specs](docs/superpowers/specs/2026-12-24-ai-code-workflow-design.md)
- 当前进度：第 1 步，仓库管理

## 运行

需要 Go 1.26、Node.js 22、pnpm、git，以及本机正在运行的 PostgreSQL 17。

```bash
make db    # 首次运行，创建数据库
make api   # 后端 http://127.0.0.1:8888，启动时自动执行迁移
make web   # 前端 http://localhost:5173，在另一个终端运行
make test  # 后端和前端测试
```

克隆的仓库保存在 `~/.ai-code-workflow/repos`。访问私有仓库使用本机已有的 git 登录。
