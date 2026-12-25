package pipeline

import (
	"context"
	"fmt"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

// 自动用例少于这个数量的需求较小，一次写完比分步更省。
const minCasesToSplit = 8

type codeStep struct{ name, task string }

// codeSteps 把较大的全栈需求分成两步，每步使用新的 AI 会话，避免上下文不断变长、每次请求都重复发送。
func (c *coding) codeSteps() []codeStep {
	auto := 0
	for _, tc := range c.cases {
		if tc.Kind == "auto" {
			auto++
		}
	}
	if c.repo.Kind != "fullstack" || auto < minCasesToSplit {
		return []codeStep{{}}
	}
	return []codeStep{
		{"后端", `代码分两步编写，这是第 1 步，只实现后端：数据库迁移、接口、业务逻辑和后端的自动测试。
不要修改前端，前端在下一步由新的会话完成。前端因为接口变化而没有通过的检查可以留到下一步，在 summary 中说明。
tests 只返回本步编写的测试；summary 写明新增和变化的接口，供下一步使用。`},
		{"前端", `代码分两步编写，这是第 2 步。后端已经完成，本步实现前端：接口调用、页面、交互和前端的自动测试。
从接口定义了解后端，不需要重新阅读后端的全部实现，只在发现错误时修改后端。
自测用例中没有列出 test_ref 的自动用例还没有测试，本步要补齐，包括遗漏的后端用例；tests 只返回本步新增或变化的测试。`},
	}
}

// writeAll 首次编写代码。每完成一步就提交并记录进度，中断后从未完成的一步继续。
func (c *coding) writeAll(ctx context.Context, msgs []store.Message) (string, error) {
	steps := c.codeSteps()
	var replies []string
	for i := int(c.req.CodeStep); i < len(steps); i++ {
		step := steps[i]
		if step.name != "" {
			c.progress(fmt.Sprintf("第 %d/%d 步：编写%s", i+1, len(steps), step.name))
		}
		reply, err := c.write(ctx, msgs, "", step.task)
		if err != nil {
			return "", err
		}
		replies = append(replies, reply)
		if i < len(steps)-1 {
			// 整理命令没有通过时先不处理，最后会统一检查
			if _, err := c.commit(ctx, 0); err != nil {
				return "", err
			}
			// 每一步使用新的 AI 会话，避免把上一步的完整对话带到下一步，每次请求都重复发送
			if err := c.rotateSession(ctx, c.req, c.progress,
				fmt.Sprintf("第 %d/%d 步完成，下一步使用新的 AI 会话以节省 token", i+1, len(steps))); err != nil {
				return "", err
			}
		}
		if err := c.store.SetCodeStep(ctx, c.req.Id, i+1, i == len(steps)-1); err != nil {
			return "", err
		}
		c.req.CodeStep = int64(i + 1)
	}
	c.req.CodeDone = true
	return strings.Join(replies, "\n\n"), nil
}
