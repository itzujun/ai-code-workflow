package pipeline

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/checks"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
)

// selfCheck 供 AI 在编写过程中调用：执行与最终检查相同的命令并返回结果。
// 改动尚未提交，因此不写入检查记录，结束后还原检查命令对代码的改动。
func (c *coding) selfCheck(ctx context.Context) string {
	c.progress("AI 正在自检")
	text, err := c.runSelfCheck(ctx)
	switch {
	case ctx.Err() != nil:
		return "检查已取消"
	case err != nil:
		c.progress("自检无法执行")
		return "检查无法执行，修改代码解决不了这个问题。请不要继续尝试，直接结束并在 summary 中说明：\n" + err.Error()
	case text == "":
		c.progress("自检通过")
		return "全部检查通过。"
	}
	c.progress("自检没有通过，AI 继续修改")
	return text
}

func (c *coding) runSelfCheck(ctx context.Context) (string, error) {
	run := func(kind, command string) (string, error) {
		c.progress("自检，正在执行" + kindNames[kind] + "：" + command)
		res, err := checks.Run(ctx, c.opts.Tracker, c.dir, command, c.opts.CheckTimeout)
		if err != nil || res.Passed {
			return "", err
		}
		if err := configProblem(kind, command, res); err != nil {
			return "", err
		}
		return failureText(kind, command, res), nil
	}
	if c.repo.FormatCmd != "" {
		if failure, err := run("format", c.repo.FormatCmd); err != nil || failure != "" {
			return failure, err
		}
	}
	if err := gitops.StageAll(ctx, c.dir); err != nil {
		return "", err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if err := gitops.RestoreStaged(ctx, c.dir); err != nil {
			c.progress("清理检查产生的文件失败：" + err.Error())
		}
	}()
	var failures []string
	for _, k := range c.checkCommands() {
		failure, err := run(k.kind, k.cmd)
		if err != nil {
			return "", err
		}
		if failure != "" {
			failures = append(failures, failure)
			if k.kind == "build" {
				break
			}
		}
	}
	return strings.Join(failures, "\n\n"), nil
}

type checkCommand struct{ kind, cmd string }

// checkCommands 返回已配置的检查命令，按执行顺序排列。
func (c *coding) checkCommands() []checkCommand {
	var out []checkCommand
	for _, k := range []checkCommand{
		{"build", c.repo.BuildCmd}, {"lint", c.repo.LintCmd}, {"test", c.repo.TestCmd}, {"scan", c.repo.ScanCmd},
	} {
		if k.cmd != "" {
			out = append(out, k)
		}
	}
	return out
}

func failureText(kind, command string, res checks.Result) string {
	return fmt.Sprintf("[%s] 命令 %s 没有通过，输出：\n%s", kindNames[kind], command, summarizeOutput(res.Output))
}

var failureLine = regexp.MustCompile(`(?i)error|fail|panic|undefined|cannot use|expected|received|want |assert|exception|traceback|✗|✖|✕|×|●|\.go:\d+|\.(ts|tsx|js|jsx|vue|py):\d+`)

// summarizeOutput 只保留报错相关的行：失败输出会随自动修复的每次请求重复发送。
func summarizeOutput(s string) string {
	const maxLines, maxChars = 60, 3000
	var kept []string
	chars, omitted := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if !failureLine.MatchString(t) || len(kept) >= maxLines || chars+len([]rune(line)) > maxChars {
			omitted++
			continue
		}
		kept = append(kept, line)
		chars += len([]rune(line)) + 1
	}
	if len(kept) == 0 {
		return trimOutput(s)
	}
	if omitted > 0 {
		kept = append(kept, fmt.Sprintf("……（已省略 %d 行无关输出）", omitted))
	}
	return strings.Join(kept, "\n")
}

// trimOutput 保留开头和结尾：这些内容会随 AI 的每次请求重复发送。
func trimOutput(s string) string {
	const head, tail = 500, 1500
	r := []rune(s)
	if len(r) <= head+tail {
		return s
	}
	return string(r[:head]) + "\n……（中间的输出已省略）……\n" + string(r[len(r)-tail:])
}

var (
	shellSyntaxError = regexp.MustCompile(`(?im)^(/bin/)?sh: .*syntax error`)
	makeMissing      = regexp.MustCompile(`(?m)^make(\[\d+\])?: \*\*\* (No rule to make target|No targets specified and no makefile found|No targets\.)`)
	// make 进入/离开目录、等待并行任务和错误退出状态都不是失败原因。
	makeStatus = regexp.MustCompile(`^make(\[\d+\])?: (\*\*\* \[.*\] Error \d+|Entering directory|Leaving directory|Waiting for unfinished jobs)`)
)

// configProblem 识别修改代码解决不了的失败：命令写错，或失败时没有说明原因。
// 这类问题交给 AI 只会反复猜测，应直接提示用户。
func configProblem(kind, command string, res checks.Result) error {
	const where = "在“仓库管理 → 配置”中修改并保存后，再点击继续"
	switch {
	case res.Passed:
		return nil
	case res.NotFound:
		return fmt.Errorf("%s命令无法执行：%s\n系统中找不到其中的命令，请检查拼写或是否已安装。%s", kindNames[kind], command, where)
	case shellSyntaxError.MatchString(res.Output):
		return fmt.Errorf("%s命令有语法错误：%s\n%s\n请检查括号和引号是否成对。%s", kindNames[kind], command, lastLines(res.Output, 5), where)
	case makeMissing.MatchString(res.Output):
		return fmt.Errorf("%s命令无法执行：%s\n仓库中没有 Makefile，或 Makefile 中没有对应的目标：\n%s\n请检查命令配置，或先在仓库中添加 Makefile。%s", kindNames[kind], command, lastLines(res.Output, 3), where)
	case !explains(command, res.Output):
		hint := "请让命令在失败时输出出错的文件和原因。"
		if strings.Contains(res.Output+command, "gofmt -l") {
			hint = "有 Go 文件的格式不正确，但命令没有输出文件名。请在“整理命令”中加入 gofmt -w，平台会自动整理格式。"
		}
		return fmt.Errorf("%s没有通过，但命令没有说明原因：%s\n为避免 AI 反复猜测、浪费 token，已停止。%s%s", kindNames[kind], command, hint, where)
	}
	return nil
}

// explains 判断输出中是否有失败原因，忽略 make 回显的命令、状态行和退出状态。
// make 自己报出的错误（例如找不到目标）是失败原因，不能忽略。
func explains(command, output string) bool {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "", line == command, strings.HasPrefix(line, "exit status "),
			makeStatus.MatchString(line) || strings.Contains(line, " && ") || strings.Contains(line, "$("):
		default:
			return true
		}
	}
	return false
}
