package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/checks"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

const (
	maxFixRounds = 3
	gitTimeout   = 5 * time.Minute
)

// coding 是一次编码任务的上下文。
type coding struct {
	*Pipeline
	job      *store.Job
	req      *store.Requirement
	repo     *store.Repo
	dir      string
	base     string // 分叉点
	head     string
	prd, td  *store.Document
	cases    []store.TestCase
	kb       []store.KnowledgeDoc
	progress func(string)
}

// code 编写代码并执行检查，不通过时自动修复。所有改动只提交到本地工作分支，不推送。
func (p *Pipeline) code(ctx context.Context, job *store.Job, progress func(string)) error {
	c, err := p.prepare(ctx, job, progress)
	if err != nil {
		return err
	}
	msgs, err := p.store.Messages(ctx, c.req.Id)
	if err != nil {
		return err
	}
	dirty, err := gitops.Dirty(ctx, c.dir)
	if err != nil {
		return err
	}

	started := c.head != c.base
	failure, reply := "", "代码已通过全部检查。"
	needAI := true
	switch {
	case !started && !dirty:
		// 先确认原有代码能通过检查，避免让 AI 修复与需求无关的旧问题。
		if err := c.store.SetPhase(ctx, job.Id, phasePrecheck, 0); err != nil {
			return err
		}
		if failure, err = c.runChecks(ctx, 0, true); err != nil {
			return err
		}
		if failure != "" {
			return fmt.Errorf("基准分支 %s 的代码本身没有通过检查，AI 尚未开始修改。请先修复后再点击继续。\n\n%s", c.req.BaseBranch, lastLines(failure, 20))
		}
	case c.req.CodeDone && !pendingMessage(msgs):
		// 重试时先检查：上次可能是环境或命令配置的问题，不一定要改代码。
		if err := c.store.SetPhase(ctx, job.Id, phasePrecheck, 0); err != nil {
			return err
		}
		// 先整理并提交上次中断留下的改动：只是格式问题时，不需要让 AI 处理。
		if failure, err = c.commit(ctx, 0); err != nil {
			return err
		}
		if failure == "" {
			if failure, err = c.check(ctx, 0); err != nil {
				return err
			}
		}
		needAI = failure != ""
		if !needAI {
			if err := c.setSession(ctx, ""); err != nil {
				return err
			}
		}
	}

	for round := 0; needAI; round++ {
		if err := c.store.EnterStatus(ctx, job, store.StatusCoding); err != nil {
			return err
		}
		if err := c.store.SetPhase(ctx, job.Id, phaseWrite, round); err != nil {
			return err
		}
		if round > 0 {
			progress(fmt.Sprintf("开始第 %d 轮自动修复", round))
		}
		if c.req.CodeDone {
			reply, err = c.write(ctx, msgs, failure, "")
		} else {
			reply, err = c.writeAll(ctx, msgs)
		}
		if err != nil {
			return err
		}
		if err := c.store.SetPhase(ctx, job.Id, phaseCommit, round); err != nil {
			return err
		}
		if failure, err = c.commit(ctx, round); err != nil {
			return err
		}
		if c.head == c.base {
			return errors.New("AI 没有修改任何代码。请在对话中说明要怎么做，再让它继续")
		}
		if failure == "" {
			if err := c.store.SetPhase(ctx, job.Id, phaseCheck, round); err != nil {
				return err
			}
			if failure, err = c.check(ctx, round); err != nil {
				return err
			}
		}
		if failure == "" {
			break
		}
		if round >= maxFixRounds {
			return fmt.Errorf("已自动修复 %d 轮，检查仍未通过。请查看检查结果，可以在对话中给出建议，或点击继续", maxFixRounds)
		}
	}
	return p.store.FinishCode(ctx, job, c.td.Id, c.head, reply)
}

// load 读取编码、复审和提交 PR 需要的内容。
func (p *Pipeline) load(ctx context.Context, job *store.Job, progress func(string)) (*coding, error) {
	req, err := p.store.GetRequirement(ctx, job.RequirementId)
	if err != nil {
		return nil, err
	}
	if req.Stage() != store.StageCode {
		return nil, store.ErrState
	}
	c := &coding{Pipeline: p, job: job, req: req, dir: p.opts.worktree(req.Id), progress: progress}
	if c.repo, err = p.store.GetRepo(ctx, req.RepoId); err != nil {
		return nil, err
	}
	docs, err := p.store.Documents(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	c.prd, c.td = latest(docs, store.DocPRD), latest(docs, store.DocTD)
	if c.prd == nil || c.td == nil || !c.td.Confirmed {
		return nil, store.ErrState
	}
	if c.cases, err = p.store.TestCases(ctx, c.td.Id); err != nil {
		return nil, err
	}

	if c.kb, err = p.store.Knowledge(ctx, req.RepoId); err != nil {
		return nil, err
	}
	return c, nil
}

func (p *Pipeline) prepare(ctx context.Context, job *store.Job, progress func(string)) (*coding, error) {
	c, err := p.load(ctx, job, progress)
	if err != nil {
		return nil, err
	}
	req := c.req
	progress("正在准备工作分支 " + req.WorkBranch)
	gitCtx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	unlock := gitops.Lock(req.RepoPath)
	c.base, err = gitops.StartBranch(gitCtx, req.RepoPath, c.dir, req.BaseBranch, req.WorkBranch)
	unlock()
	if err != nil {
		return nil, err
	}
	return c, c.updateHead(ctx)
}

func (c *coding) updateHead(ctx context.Context) (err error) {
	if c.head, err = gitops.Head(ctx, c.dir); err != nil {
		return err
	}
	return c.store.SetCommits(ctx, c.req.Id, c.base, c.head)
}

type codeOutput struct {
	Summary string `json:"summary"`
	Tests   []struct {
		Code string `json:"code"`
		File string `json:"file"`
		Name string `json:"name"`
	} `json:"tests"`
}

// write 让 AI 修改代码，并保存用例与测试的对应关系。step 是分步编写时本步的要求。
func (c *coding) write(ctx context.Context, msgs []store.Message, failure, step string) (string, error) {
	c.progress("AI 正在编写代码")
	files, err := gitops.DiffStat(ctx, c.dir, c.base, c.head)
	if err != nil {
		return "", err
	}
	pending, err := gitops.ChangedFiles(ctx, c.dir)
	if err != nil {
		return "", err
	}
	stage := store.StageCode
	if failure != "" {
		stage = store.UsageFix
	}
	session, resume, err := c.session(ctx, msgs, failure)
	if err != nil {
		return "", err
	}
	raw, err := c.callAI(ctx, c.job, stage, agent.Request{
		Dir: c.dir, Write: true, System: codeSystemPrompt, Schema: codeSchema,
		Prompt: buildCodePrompt(c, files, pending, msgs, failure, step), Check: c.selfCheck,
		SessionID: session, ResumePrompt: resume,
	}, c.progress)
	// 只有暂停和服务停止时保留会话。出错或用量超限时，下次用新的会话，避免带着过长或走偏的上下文。
	if ctx.Err() == nil {
		if err := c.setSession(ctx, ""); err != nil {
			return "", err
		}
	}
	if err != nil {
		return "", err
	}
	var out codeOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("AI 返回的结果格式错误：%w", err)
	}
	refs := map[string]string{}
	for _, t := range out.Tests {
		refs[t.Code] = t.File + "::" + t.Name
	}
	for i, tc := range c.cases {
		if ref, ok := refs[tc.Code]; ok && tc.Kind == "auto" {
			c.cases[i].TestRef = ref
		} else {
			delete(refs, tc.Code)
		}
	}
	if out.Summary = strings.TrimSpace(out.Summary); out.Summary == "" {
		out.Summary = "已完成代码修改。"
	}
	return strings.ReplaceAll(out.Summary, "\x00", ""), c.store.SetTestRefs(ctx, c.td.Id, refs)
}

// commit 整理并提交改动。整理命令失败时返回失败原因，改动仍会提交。
func (c *coding) commit(ctx context.Context, round int) (string, error) {
	failure := ""
	if c.repo.FormatCmd != "" {
		var err error
		if failure, err = c.runCommand(ctx, "format", c.repo.FormatCmd, round, false); err != nil {
			return "", err
		}
	}
	// 只有文档改动不算修改了代码，因此先判断再写入文档。
	dirty, err := gitops.Dirty(ctx, c.dir)
	if err != nil {
		return "", err
	}
	if !dirty && c.head == c.base {
		return failure, nil
	}
	if c.repo.CommitDocs {
		if err := c.writeDocs(); err != nil {
			return "", err
		}
	}
	msg := fmt.Sprintf("feat: %s\n\n由 AI 开发工作流生成，需求 #%d", oneLine(c.req.Title), c.req.Id)
	if c.head != c.base {
		msg = fmt.Sprintf("fix: 修正“%s”\n\n由 AI 开发工作流生成，需求 #%d", oneLine(c.req.Title), c.req.Id)
	}
	if err := gitops.CommitAll(ctx, c.dir, msg); err != nil {
		return "", err
	}
	if err := c.updateHead(ctx); err != nil {
		return "", err
	}
	return failure, c.raiseRisk(ctx)
}

// raiseRisk 在改动命中风险路径时，把需求提升到 L3。
func (c *coding) raiseRisk(ctx context.Context) error {
	if c.req.RiskLevel == "L3" {
		return nil
	}
	var rules []string
	if err := json.Unmarshal([]byte(c.repo.RiskRules), &rules); err != nil {
		return err
	}
	files, err := gitops.DiffStat(ctx, c.dir, c.base, c.head)
	if err != nil {
		return err
	}
	for _, f := range files {
		if strings.HasPrefix(f.Path, "docs/requirements/") {
			continue
		}
		for _, rule := range rules {
			if strings.Contains(strings.ToLower(f.Path), strings.ToLower(rule)) {
				reason := fmt.Sprintf("改动了 %s，命中风险规则“%s”", f.Path, rule)
				c.progress("风险等级提高到 L3：" + reason)
				c.req.RiskLevel = "L3"
				return c.store.RaiseRisk(ctx, c.req.Id, reason)
			}
		}
	}
	return nil
}

func (c *coding) writeDocs() error {
	dir := filepath.Join(c.dir, "docs", "requirements", fmt.Sprintf("req-%d", c.req.Id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, body := range map[string]string{
		"PRD.md": c.prd.Content, "TD.md": c.td.Content, "TEST_CASES.md": casesMarkdown(c.cases),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.TrimSpace(body)+"\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// check 执行全部检查，返回失败原因；全部通过时为空。
func (c *coding) check(ctx context.Context, round int) (string, error) {
	if err := c.store.EnterStatus(ctx, c.job, store.StatusChecking); err != nil {
		return "", err
	}
	failure, err := c.runChecks(ctx, round, false)
	if err != nil {
		return "", err
	}
	if missing := c.missingTests(); missing != "" {
		if err := c.store.AddCheckRun(ctx, c.job, store.CheckRun{Kind: "cases", Round: int64(round),
			CommitSha: c.head, Output: missing}); err != nil {
			return "", err
		}
		failure += "\n\n" + casesFailure + " 没有通过：\n" + missing
	}
	return strings.TrimSpace(failure), nil
}

func (c *coding) runChecks(ctx context.Context, round int, baseline bool) (string, error) {
	var failures []string
	for _, k := range c.checkCommands() {
		failure, err := c.runCommand(ctx, k.kind, k.cmd, round, baseline)
		if err != nil {
			return "", err
		}
		if failure != "" {
			failures = append(failures, failure)
			if k.kind == "build" {
				break // 编译失败时，后面的检查只会重复报错
			}
		}
	}
	// 改动都已提交，清除检查命令留下的文件，避免混入后续提交。
	return strings.Join(failures, "\n\n"), gitops.DiscardChanges(ctx, c.dir)
}

// casesFailure 标记用例缺少对应测试的失败。
const casesFailure = "[自测用例]"

var kindNames = map[string]string{"format": "整理", "build": "编译", "lint": "Lint", "test": "测试", "scan": "安全扫描"}

func (c *coding) runCommand(ctx context.Context, kind, command string, round int, baseline bool) (string, error) {
	text := "正在执行" + kindNames[kind] + "："
	if baseline {
		text = "正在检查原有代码，" + kindNames[kind] + "："
	}
	c.progress(text + command)
	res, err := checks.Run(ctx, c.opts.Tracker, c.dir, command, c.opts.CheckTimeout)
	if err != nil {
		return "", err
	}
	if err := c.store.AddCheckRun(ctx, c.job, store.CheckRun{Kind: kind, Round: int64(round), IsBaseline: baseline,
		Command: command, CommitSha: c.head, Passed: res.Passed, Output: res.Output,
		DurationMs: res.Duration.Milliseconds()}); err != nil {
		return "", err
	}
	if res.Passed {
		return "", nil
	}
	if kind == "test" && !baseline {
		if err := c.store.AddCaseFailures(ctx, c.td.Id, c.head, failedCases(c.cases, res.Output)); err != nil {
			return "", err
		}
	}
	if err := configProblem(kind, command, res); err != nil {
		return "", err
	}
	return failureText(kind, command, res), nil
}

var failLine = regexp.MustCompile(`\bFAIL(ED)?\b|[×✗✖✕]`)

// failedCases 从测试输出中找出失败的用例。通过的测试通常不会列出，因此没有找到不代表通过。
func failedCases(cases []store.TestCase, output string) []string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if failLine.MatchString(line) {
			lines = append(lines, line)
		}
	}
	var codes []string
	for _, tc := range cases {
		_, name, _ := strings.Cut(tc.TestRef, "::")
		if tc.Kind == "auto" && name != "" && slices.ContainsFunc(lines, func(l string) bool { return containsName(l, name) }) {
			codes = append(codes, tc.Code)
		}
	}
	return codes
}

// containsName 判断 line 中是否有完整的测试名，避免 TestA1 匹配到 TestA10。
func containsName(line, name string) bool {
	for {
		i := strings.Index(line, name)
		if i < 0 {
			return false
		}
		line = line[i+len(name):]
		if next, _ := utf8.DecodeRuneInString(line); line == "" || next != '_' && !unicode.IsLetter(next) && !unicode.IsDigit(next) {
			return true
		}
	}
}

// missingTests 确认每个自动用例对应的测试确实存在。
func (c *coding) missingTests() string {
	var missing []string
	for _, tc := range c.cases {
		if tc.Kind != "auto" {
			continue
		}
		file, name, _ := strings.Cut(tc.TestRef, "::")
		if file == "" || name == "" {
			missing = append(missing, fmt.Sprintf("%s（%s）没有对应的测试", tc.Code, tc.Title))
			continue
		}
		var body []byte
		if filepath.IsLocal(file) {
			body, _ = os.ReadFile(filepath.Join(c.dir, file))
		}
		if !strings.Contains(string(body), name) {
			missing = append(missing, fmt.Sprintf("%s（%s）对应的测试不存在：%s", tc.Code, tc.Title, tc.TestRef))
		}
	}
	return strings.Join(missing, "\n")
}

// pendingMessage 表示编码阶段最后一条消息来自用户，AI 尚未处理。
func pendingMessage(msgs []store.Message) bool {
	last := len(msgs) - 1
	return last >= 0 && msgs[last].Stage == store.StageCode && msgs[last].Role == "user"
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func casesMarkdown(cases []store.TestCase) string {
	var b strings.Builder
	b.WriteString("# 自测用例\n")
	for _, c := range cases {
		kind := "手工"
		if c.Kind == "auto" {
			kind = "自动"
		}
		fmt.Fprintf(&b, "\n## %s %s\n\n- 验收标准：%s\n- 优先级：%s\n- 类型：%s\n", c.Code, c.Title, strings.Join(c.AcCodes, "、"), c.Priority, kind)
		if c.Preconditions != "" {
			fmt.Fprintf(&b, "- 前置条件：%s\n", c.Preconditions)
		}
		if c.TestRef != "" {
			fmt.Fprintf(&b, "- 对应测试：`%s`\n", c.TestRef)
		}
		b.WriteString("\n步骤：\n\n")
		for i, s := range c.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s)
		}
		fmt.Fprintf(&b, "\n预期结果：%s\n", c.Expected)
	}
	return b.String()
}
